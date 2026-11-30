package ustcurve

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"macro-collector/internal/sources/httpx"
)

func fixture(t *testing.T, month string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", Source, fixtureFile(month)))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestParseRecentMonth(t *testing.T) {
	days, err := Parse(fixture(t, "2026-11"))
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 13 {
		t.Fatalf("%d days, want 13 (2–19 November 2026)", len(days))
	}
	last := days[len(days)-1]
	if last.Date.Format(time.DateOnly) != "2026-11-19" {
		t.Fatalf("last day %s", last.Date.Format(time.DateOnly))
	}
	want := map[string]float64{"BC_1YEAR": 4.62, "BC_2YEAR": 4.76, "BC_5YEAR": 4.86, "BC_10YEAR": 5.04, "BC_30YEAR": 5.40}
	for k, v := range want {
		if last.Rates[k] != v {
			t.Errorf("%s = %v, want %v", k, last.Rates[k], v)
		}
	}
	if _, ok := last.Rates["BC_30YEARDISPLAY"]; ok {
		t.Error("BC_30YEARDISPLAY is stored")
	}
}

func TestParseMonthWithoutThirtyYear(t *testing.T) {
	days, err := Parse(fixture(t, "2004-03"))
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 23 {
		t.Fatalf("%d days, want 23", len(days))
	}
	for _, d := range days {
		if _, ok := d.Rates["BC_30YEAR"]; ok {
			t.Fatalf("%s has a 30-year rate; it was not issued in 2004", d.Date.Format(time.DateOnly))
		}
		if _, ok := d.Rates["BC_10YEAR"]; !ok {
			t.Fatalf("%s has no 10-year rate", d.Date.Format(time.DateOnly))
		}
	}
}

func TestParseVariants(t *testing.T) {
	const head = `<?xml version="1.0"?><feed xmlns:d="d" xmlns:m="m" xmlns="http://www.w3.org/2005/Atom">`
	entry := func(date, rest string) string {
		return `<entry><content><m:properties><d:NEW_DATE m:type="Edm.DateTime">` + date + `</d:NEW_DATE>` + rest + `</m:properties></content></entry>`
	}
	ok := head + entry("2026-11-18T00:00:00", `<d:BC_2YEAR m:type="Edm.Double">4.80</d:BC_2YEAR><d:BC_30YEAR m:null="true" />`) + `</feed>`
	days, err := Parse([]byte(ok))
	if err != nil || len(days) != 1 || days[0].Rates["BC_2YEAR"] != 4.80 {
		t.Fatalf("days = %v, err %v", days, err)
	}
	if _, has := days[0].Rates["BC_30YEAR"]; has {
		t.Error("m:null value is stored")
	}
	if days, err := Parse([]byte(head + `</feed>`)); err != nil || len(days) != 0 {
		t.Errorf("empty feed: %v, %v", days, err)
	}
	for name, body := range map[string]string{
		"html":         "<html><body>Service unavailable</body></html>",
		"broken":       head + `<entry>`,
		"no date":      head + `<entry><m:properties><d:BC_2YEAR>4.8</d:BC_2YEAR></m:properties></entry></feed>`,
		"bad value":    head + entry("2026-11-18T00:00:00", `<d:BC_2YEAR>abc</d:BC_2YEAR>`) + `</feed>`,
		"out of order": head + entry("2026-11-18T00:00:00", `<d:BC_2YEAR>4.8</d:BC_2YEAR>`) + entry("2026-11-17T00:00:00", `<d:BC_2YEAR>4.8</d:BC_2YEAR>`) + `</feed>`,
	} {
		if _, err := Parse([]byte(body)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestURLs(t *testing.T) {
	c := New("https://example.org/xml/", nil, nil)
	now := time.Date(2026, 11, 20, 7, 0, 0, 0, time.UTC)
	got := c.URLs(time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC), now)
	want := []string{
		"https://example.org/xml?data=daily_treasury_yield_curve&field_tdr_date_value_month=202610",
		"https://example.org/xml?data=daily_treasury_yield_curve&field_tdr_date_value_month=202611",
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("recent: %v", got)
	}
	got = c.URLs(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), now)
	if len(got) != 3 || !strings.HasSuffix(got[0], "field_tdr_date_value=2024") || !strings.HasSuffix(got[2], "=2026") {
		t.Errorf("history: %v", got)
	}
	if got := c.URLs(time.Time{}, now); len(got) != 2026-1990+1 {
		t.Errorf("zero since: %d requests", len(got))
	}
}

// One request serves every maturity of a run.
func TestFetchSeriesSharesRequest(t *testing.T) {
	body := fixture(t, "2026-11")
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Query().Get("field_tdr_date_value_month") != "202611" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	c := New(srv.URL, httpx.New(httpx.WithRetries(0, 0)), nil)
	c.now = func() time.Time { return time.Date(2026, 11, 20, 7, 0, 0, 0, time.UTC) }
	since := time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC)
	ten, err := c.FetchSeries(context.Background(), "BC_10YEAR", since)
	if err != nil {
		t.Fatal(err)
	}
	if len(ten) != 3 || ten[0].Date.Format(time.DateOnly) != "2026-11-17" || ten[2].Value != 5.04 {
		t.Fatalf("10Y = %v", ten)
	}
	two, err := c.FetchSeries(context.Background(), "BC_2YEAR", since)
	if err != nil || len(two) != 3 || two[2].Value != 4.76 {
		t.Fatalf("2Y = %v, %v", two, err)
	}
	if n := hits.Load(); n != 1 {
		t.Errorf("%d requests, want 1", n)
	}
	if _, err := c.FetchSeries(context.Background(), "DGS10", since); err == nil {
		t.Error("a key that is not a BC_ element: no error")
	}
}

// A closed year is kept for a week; the current one is read again.
func TestPastYearsCached(t *testing.T) {
	body := fixture(t, "2026-11")
	byYear := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		y := r.URL.Query().Get("field_tdr_date_value")
		byYear[y]++
		if y == "2025" {
			_, _ = w.Write([]byte(`<feed xmlns="http://www.w3.org/2005/Atom"></feed>`))
			return
		}
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	c := New(srv.URL, httpx.New(httpx.WithRetries(0, 0)), nil)
	now := time.Date(2026, 11, 20, 7, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	since := time.Date(2025, 11, 19, 0, 0, 0, 0, time.UTC)
	for _, after := range []time.Duration{0, time.Hour} {
		c.now = func() time.Time { return now.Add(after) }
		if _, err := c.FetchSeries(context.Background(), "BC_10YEAR", since); err != nil {
			t.Fatal(err)
		}
	}
	if byYear["2025"] != 1 || byYear["2026"] != 2 {
		t.Errorf("requests by year = %v, want 2025 once and 2026 twice", byYear)
	}
}

// B2: the real par yield curve is its own feed, picked by the TC_ prefix;
// its history starts in 2003.
func TestFetchRealCurve(t *testing.T) {
	body := fixture(t, "real-2026-11")
	days, err := Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	last := days[len(days)-1]
	if last.Date.Format(time.DateOnly) != "2026-11-20" || last.Rates["TC_10YEAR"] != 2.77 || last.Rates["TC_5YEAR"] != 2.53 {
		t.Fatalf("last day = %+v", last)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("data") != "daily_treasury_real_yield_curve" || q.Get("field_tdr_date_value_month") != "202611" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	c := New(srv.URL, httpx.New(httpx.WithRetries(0, 0)), nil)
	c.now = func() time.Time { return time.Date(2026, 11, 23, 7, 0, 0, 0, time.UTC) }
	obs, err := c.FetchSeries(context.Background(), "TC_10YEAR", time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC))
	if err != nil || len(obs) != 2 || obs[1].Value != 2.77 {
		t.Fatalf("real 10Y = %v, %v", obs, err)
	}
	if got := c.urls(realCurve, time.Time{}, c.now()); len(got) != 2026-2003+1 || !strings.HasSuffix(got[0], "field_tdr_date_value=2003") {
		t.Errorf("real history: %d requests, first %v", len(got), got[:1])
	}
}

// fixtureFile: "2026-11" or "real-2026-11".
func fixtureFile(name string) string {
	if m, ok := strings.CutPrefix(name, "real-"); ok {
		return Fixture{Month: m, Real: true}.File()
	}
	return Fixture{Month: name}.File()
}
