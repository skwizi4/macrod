package yahoo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"macro-collector/internal/sources/httpx"
)

func fixture(t *testing.T, symbol string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "yahoo", Fixture{Symbol: symbol}.File()))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// After the recording (Saturday 2026-10-24): every session is closed.
var saturday = time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)

func closes(s Series) map[string]float64 {
	m := map[string]float64{}
	for _, b := range s.Bars {
		m[b.Date.Format(time.DateOnly)] = b.Close
	}
	return m
}

func TestParseIndexAndFutures(t *testing.T) {
	ndx, err := Parse(fixture(t, "^NDX"), saturday)
	if err != nil {
		t.Fatal(err)
	}
	if ndx.Symbol != "^NDX" || ndx.Type != "INDEX" || ndx.Currency != "USD" || len(ndx.Bars) != 352 {
		t.Fatalf("ndx = %s %s %s %d bars", ndx.Symbol, ndx.Type, ndx.Currency, len(ndx.Bars))
	}
	c := closes(ndx)
	// Dates are New York days, not the UTC day of the 09:30 timestamp.
	if v := c["2026-10-23"]; v != 28957.53 {
		t.Errorf("ndx 10-23 = %v", v)
	}
	// Futures bars are stamped at 00:00 New York.
	zq, err := Parse(fixture(t, "ZQX26.CBT"), saturday)
	if err != nil {
		t.Fatal(err)
	}
	if v := closes(zq)["2026-10-23"]; v != 96.095 {
		t.Errorf("ZQX26 10-23 = %v", v)
	}
	if vols := zq.Volumes(); len(vols) == 0 || vols[len(vols)-1].Value != 264868 {
		t.Errorf("volumes = %v", vols[len(vols)-1:])
	}
	// VIX: null closes are skipped, not stored as zero; the real one-day
	// spike of 2025-10-16 (20.64 → 25.31 → 20.78) is kept.
	vix, err := Parse(fixture(t, "^VIX"), saturday)
	if err != nil {
		t.Fatal(err)
	}
	if len(vix.Bars) != 299-8 || len(vix.Dropped) != 0 {
		t.Errorf("vix bars %d, dropped %+v", len(vix.Bars), vix.Dropped)
	}
	// BTC trades every day; dates are UTC.
	btc, _ := Parse(fixture(t, "BTC-USD"), saturday)
	if _, ok := closes(btc)["2026-10-24"]; ok {
		t.Error("BTC 10-24 session still open at 12:00 UTC but kept")
	}
	if _, ok := closes(btc)["2026-10-23"]; !ok {
		t.Error("BTC 10-23 missing")
	}
}

// B1: a currency pair and a sector ETF (recorded 2026-11-23, 2026-09-01 …
// 2026-10-23). FX bars are stamped 00:00 London — 23:00 UTC of the day
// before in summer — so their dates are London days, as the pairs'
// exchange_tz says. Yahoo names the pair USDJPY=X in meta; the series is
// stored under the configured symbol.
func TestParseCurrencyAndETF(t *testing.T) {
	for _, tt := range []struct {
		symbol, meta, typ, currency string
		close                       float64
	}{
		{"JPY=X", "USDJPY=X", "CURRENCY", "JPY", 156.494},
		{"XLK", "XLK", "ETF", "USD", 183.23},
	} {
		s, err := Parse(fixture(t, tt.symbol), saturday)
		if err != nil {
			t.Fatal(err)
		}
		if s.Symbol != tt.meta || s.Type != tt.typ || s.Currency != tt.currency || len(s.Bars) < 35 {
			t.Fatalf("%s = %s %s %d bars", tt.symbol, s.Type, s.Currency, len(s.Bars))
		}
		last := s.Bars[len(s.Bars)-1]
		if d := last.Date.Format(time.DateOnly); d != "2026-10-23" || last.Close < tt.close-0.001 || last.Close > tt.close+0.001 {
			t.Errorf("%s last bar = %s %v, want 2026-10-23 %v", tt.symbol, d, last.Close, tt.close)
		}
		for _, b := range s.Bars {
			if wd := b.Date.Weekday(); wd == time.Saturday || wd == time.Sunday {
				t.Errorf("%s bar on %s", tt.symbol, b.Date.Format("Mon 2006-01-02"))
			}
		}
	}
}

// The bar of a session in progress is left out; futures sessions run to
// 23:59 New York, so on Friday evening their Friday bar is not final yet.
func TestParseDropsOpenSession(t *testing.T) {
	friEvening := time.Date(2026, 10, 23, 20, 30, 0, 0, time.UTC) // 16:30 ET, 22:30 Bratislava
	ndx, _ := Parse(fixture(t, "^NDX"), friEvening)
	if _, ok := closes(ndx)["2026-10-23"]; !ok {
		t.Error("NDX closed at 16:00 ET, its Friday bar must be kept")
	}
	zq, _ := Parse(fixture(t, "ZQX26.CBT"), friEvening)
	if _, ok := closes(zq)["2026-10-23"]; ok {
		t.Error("ZQ session open until 23:59 ET, Friday bar must wait")
	}
	if _, ok := closes(zq)["2026-10-22"]; !ok {
		t.Error("ZQ Thursday missing")
	}
}

func chart(ts []int64, cl []any) []byte {
	b, _ := json.Marshal(map[string]any{"chart": map[string]any{
		"result": []any{map[string]any{
			"meta":       map[string]any{"symbol": "X", "currency": "USD", "instrumentType": "INDEX", "exchangeTimezoneName": "America/New_York"},
			"timestamp":  ts,
			"indicators": map[string]any{"quote": []any{map[string]any{"close": cl}}},
		}},
		"error": nil,
	}})
	return b
}

func TestCleanAnomalies(t *testing.T) {
	var ts []int64
	for _, d := range []int{12, 13, 14, 15, 16, 19, 20} { // weekdays
		ts = append(ts, time.Date(2026, 10, d, 13, 30, 0, 0, time.UTC).Unix())
	}
	// 10-14 zero, 10-16 a one-day spike that returns; 10-20 a real jump
	// that stays.
	s, err := Parse(chart(ts, []any{100.0, 101.0, 0.0, 100.5, 180.0, 101.0, 140.0}), saturday)
	if err != nil {
		t.Fatal(err)
	}
	got := closes(s)
	if len(s.Dropped) != 2 || s.Dropped[0].Reason != "zero close" || !strings.HasPrefix(s.Dropped[1].Reason, "spike") {
		t.Fatalf("dropped = %+v", s.Dropped)
	}
	if _, ok := got["2026-10-16"]; ok {
		t.Error("spike kept")
	}
	if got["2026-10-20"] != 140 || len(s.Bars) != 5 {
		t.Errorf("bars = %v", got)
	}
}

func TestFetchErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.RawQuery, "interval=1d") || !strings.Contains(r.URL.RawQuery, "period1=") {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		switch r.URL.Path {
		case "/chart/BAD":
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"chart":{"result":null,"error":{"code":"Not Found","description":"No data found, symbol may be delisted"}}}`))
		case "/chart/LIMIT":
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"chart":{"result":null,"error":{"code":"Bad Request","description":"Invalid input"}}}`))
		case "/chart/^GSPC":
			w.Write(chart(nil, nil))
		}
	}))
	defer srv.Close()
	c := New(srv.URL+"/chart/{symbol}", httpx.New(httpx.WithInterval(0), httpx.WithRetries(0, 0)), nil)
	ctx := context.Background()
	if _, err := c.Fetch(ctx, "BAD", saturday.AddDate(0, -1, 0), saturday); err == nil || !strings.Contains(err.Error(), "yahoo BAD") {
		t.Errorf("404 err = %v", err)
	}
	if _, err := c.Fetch(ctx, "LIMIT", saturday.AddDate(0, -1, 0), saturday); err == nil || !strings.Contains(err.Error(), "Invalid input") {
		t.Errorf("400 err = %v", err)
	}
	s, err := c.Fetch(ctx, "^GSPC", saturday.AddDate(0, -1, 0), saturday)
	if err != nil || len(s.Bars) != 0 {
		t.Errorf("empty = %+v, %v", s, err)
	}
}

// The Euronext MTS yields have one valued bar a day at the hourly interval
// (17:00 Amsterdam) and nulls around it: the day's bar is that value.
func TestParseHourlyYield(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "yahoo", Fixture{Symbol: "MIT10.AS", Hourly: true}.File()))
	if err != nil {
		t.Fatal(err)
	}
	// Tuesday 2026-11-10 12:00 Amsterdam: the session of the day is open.
	s, err := Parse(body, time.Date(2026, 11, 10, 11, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Bars) != 28 || len(s.Dropped) != 0 { // weekdays of 1 October – 9 November
		t.Fatalf("bars = %d, dropped %v", len(s.Bars), s.Dropped)
	}
	got := closes(s)
	if got["2026-11-09"] != 4.3 || got["2026-10-01"] == 0 {
		t.Errorf("2026-11-09 = %v, 2026-10-01 = %v", got["2026-11-09"], got["2026-10-01"])
	}
	for _, b := range s.Bars {
		if wd := b.Date.Weekday(); wd == time.Saturday || wd == time.Sunday {
			t.Errorf("bar on %s", b.Date.Format(time.DateOnly))
		}
	}
	if s.Currency != "EUR" || s.Type != "INDEX" {
		t.Errorf("meta = %s %s", s.Currency, s.Type)
	}
}

func TestHourlySymbolRequest(t *testing.T) {
	var queries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.Path+"?"+r.URL.RawQuery)
		w.Write(chart(nil, nil))
	}))
	defer srv.Close()
	c := New(srv.URL+"/chart/{symbol}", httpx.New(httpx.WithInterval(0), httpx.WithRetries(0, 0)), nil)
	c.SetHourly([]string{"MIT10.AS"})
	ctx := context.Background()
	history := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, sym := range []string{"MIT10.AS", "^GDAXI"} {
		if _, err := c.Fetch(ctx, sym, history, saturday); err != nil {
			t.Fatal(err)
		}
	}
	// Hourly bars exist for the last 730 days only: the request starts there.
	first := saturday.Add(-HourlyHistory).Unix()
	if q := queries[0]; !strings.Contains(q, "interval=1h") || !strings.Contains(q, "period1="+strconv.FormatInt(first, 10)) {
		t.Errorf("hourly query = %s", q)
	}
	if q := queries[1]; !strings.Contains(q, "interval=1d") || !strings.Contains(q, "period1="+strconv.FormatInt(history.Unix(), 10)) {
		t.Errorf("daily query = %s", q)
	}
}

// Batch B7: Yahoo serves a CME €STR future with only the bar of the
// session in progress (recorded 2026-11-23 evening, session 2026-11-23).
// A closed-session parse stores nothing; a snapshot symbol keeps the bar.
func TestSnapshotKeepsOpenSession(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "yahoo", "chart_ESRZ26.CME.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 23, 21, 50, 0, 0, time.UTC) // in the session
	if s, err := Parse(body, now); err != nil || len(s.Bars) != 0 {
		t.Fatalf("closed sessions only: %+v, %v", s.Bars, err)
	}
	s, err := Parse(body, time.Time{})
	if err != nil || len(s.Bars) != 1 || s.Bars[0].Close != 97.3125 || s.Bars[0].Date.Format(time.DateOnly) != "2026-11-23" {
		t.Fatalf("snapshot: %+v, %v", s.Bars, err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(body) }))
	defer srv.Close()
	c := New(srv.URL+"/{symbol}", httpx.New(), nil)
	c.SetSnapshot(func(sym string) bool { return sym == "ESRZ26.CME" })
	got, err := c.Fetch(context.Background(), "ESRZ26.CME", now.AddDate(0, 0, -10), now)
	if err != nil || len(got.Bars) != 1 {
		t.Errorf("fetch snapshot: %+v, %v", got.Bars, err)
	}
	if got, _ := c.Fetch(context.Background(), "OTHER", now.AddDate(0, 0, -10), now); len(got.Bars) != 0 {
		t.Errorf("not a snapshot symbol: %+v", got.Bars)
	}
}

// chartWith is a daily chart of symbol with one close per timestamp.
func chartWith(symbol string, days []string) []byte {
	var ts, cl []string
	for i, d := range days {
		t, _ := time.Parse(time.DateOnly, d)
		ts = append(ts, fmt.Sprint(t.Add(21*time.Hour).Unix()))
		cl = append(cl, fmt.Sprintf("%.2f", 6.6+float64(i)/100))
	}
	return []byte(`{"chart":{"result":[{"meta":{"symbol":"` + symbol + `","currency":"CNY","instrumentType":"CURRENCY","exchangeTimezoneName":"Europe/London"},` +
		`"timestamp":[` + strings.Join(ts, ",") + `],"indicators":{"quote":[{"close":[` + strings.Join(cl, ",") + `]}]}}],"error":null}}`)
}

// Yahoo has weekend bars of CNY=X (2026-11-14/15, 21/22): no trading
// day, dropped; a crypto pair keeps its weekend.
func TestParseDropsWeekendBars(t *testing.T) {
	days := []string{"2026-11-20", "2026-11-21", "2026-11-22", "2026-11-23"}
	s, err := Parse(chartWith("CNY=X", days), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, b := range s.Bars {
		got = append(got, b.Date.Format(time.DateOnly))
	}
	if strings.Join(got, " ") != "2026-11-20 2026-11-23" {
		t.Errorf("CNY=X bars %v", got)
	}
	if len(s.Dropped) != 2 || s.Dropped[0].Reason != reasonWeekend {
		t.Errorf("dropped %v", s.Dropped)
	}
	c, err := Parse(chartWith("BTC-USD", days), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Bars) != 4 || len(c.Dropped) != 0 {
		t.Errorf("BTC-USD: %d bars, dropped %v", len(c.Bars), c.Dropped)
	}
}
