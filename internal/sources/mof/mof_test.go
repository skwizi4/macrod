package mof

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"macro-collector/internal/sources/httpx"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "mof", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func day(s string) time.Time { d, _ := time.Parse(time.DateOnly, s); return d }

// Recorded 2026-11-23 (LOOKUP B6-JP): the current month as published
// (title row, notes that are not UTF-8) and the history file cut to its
// first three days (1974, "-" for 10Y…40Y) and its last 25.
func TestParseFixtures(t *testing.T) {
	cur, err := Parse(fixture(t, CurrentFile))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(cur.Days); n == 0 || !cur.Days[0].Equal(day("2026-11-02")) || !cur.Days[n-1].Equal(day("2026-11-19")) {
		t.Fatalf("days %v", cur.Days)
	}
	if v := cur.Rates["2Y"][len(cur.Days)-1]; v != 1.853 {
		t.Errorf("2Y on 2026-11-19 = %v", v)
	}
	hist, err := Parse(fixture(t, "jgbcme_all.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if !hist.Days[0].Equal(day("1974-09-24")) || hist.Rates["2Y"][0] != 9.362 || !math.IsNaN(hist.Rates["10Y"][0]) {
		t.Errorf("1974: %v 2Y %v 10Y %v", hist.Days[0], hist.Rates["2Y"][0], hist.Rates["10Y"][0])
	}
	bom := append([]byte(bom), fixture(t, CurrentFile)...)
	if b, err := Parse(bom); err != nil || len(b.Days) != len(cur.Days) {
		t.Errorf("with a BOM: %d days, %v", len(b.Days), err)
	}
	for _, bad := range []string{"Interest Rate,,\n2026/11/2,1.6\n", "Date,1Y\n2026/11/3,1.6\n2026/11/2,1.6\n", "Date,1Y\n2026/11/2,abc\n"} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestFetchSeries(t *testing.T) {
	asked := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked[r.URL.Path]++
		switch {
		case strings.HasSuffix(r.URL.Path, "/"+HistoryFile):
			w.Write(fixture(t, "jgbcme_all.csv"))
		case strings.HasSuffix(r.URL.Path, "/"+CurrentFile):
			w.Write(fixture(t, CurrentFile))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := New(srv.URL+"/rates/", httpx.New(), nil)
	ctx := context.Background()
	// Within the month: the current file only.
	obs, err := c.FetchSeries(ctx, "2Y", day("2026-11-10"))
	if err != nil || len(obs) == 0 || obs[len(obs)-1].Value != 1.853 || asked["/rates/"+HistoryFile] != 0 {
		t.Fatalf("%v %v %v", obs, err, asked)
	}
	// History: both files once for two maturities (cached), the overlap
	// taken once, "-" days skipped.
	two, err := c.FetchSeries(ctx, "2Y", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	ten, err := c.FetchSeries(ctx, "10Y", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if asked["/rates/"+HistoryFile] != 1 || asked["/rates/"+CurrentFile] != 1 {
		t.Errorf("requests %v", asked)
	}
	if !two[0].Date.Equal(day("1974-09-24")) || ten[0].Date.Before(day("2026-01-01")) {
		t.Errorf("first 2Y %v, first 10Y %v", two[0], ten[0])
	}
	for i := 1; i < len(two); i++ {
		if !two[i].Date.After(two[i-1].Date) {
			t.Fatalf("not increasing at %v", two[i].Date)
		}
	}
	if _, err := c.FetchSeries(ctx, "99Y", time.Time{}); err == nil {
		t.Error("unknown maturity accepted")
	}
}

// The recorded history keeps the title and header, the first and the last
// days; the current file is saved as served. The fixture in testdata is
// already this size: trimming it changes nothing.
func TestRecordFixtures(t *testing.T) {
	full := []byte(bom + "Interest Rate,,,(Unit : %)\r\nDate,1Y,2Y,10Y\r\n")
	d0 := time.Date(1974, 9, 24, 0, 0, 0, 0, time.UTC)
	for i := range 100 {
		full = fmt.Appendf(full, "%s,%.3f,%.3f,-\r\n", d0.AddDate(0, 0, i).Format(dateLayout), 9+float64(i)/100, 8+float64(i)/100)
		if i == 50 {
			full = append(full, "\r\n"...) // a blank line between days
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/"+HistoryFile):
			w.Write(full)
		case strings.HasSuffix(r.URL.Path, "/"+CurrentFile):
			w.Write(fixture(t, CurrentFile))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	got, err := New(srv.URL, httpx.New(httpx.WithInterval(0)), nil).RecordFixtures(context.Background(), dir)
	if err != nil || !slices.Equal(got, []string{CurrentFile, "jgbcme_all.csv"}) {
		t.Fatalf("recorded %v, %v", got, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, CurrentFile)); !bytes.Equal(b, fixture(t, CurrentFile)) {
		t.Error("current file differs from the served one")
	}
	b, err := os.ReadFile(filepath.Join(dir, "jgbcme_all.csv"))
	if err != nil {
		t.Fatal(err)
	}
	trimmed, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	whole, _ := Parse(full)
	if n := len(trimmed.Days); n != fixtureHeadDays+fixtureTailDays {
		t.Errorf("%d days kept, want %d", n, fixtureHeadDays+fixtureTailDays)
	}
	if !trimmed.Days[0].Equal(whole.Days[0]) || !trimmed.Days[len(trimmed.Days)-1].Equal(whole.Days[len(whole.Days)-1]) ||
		trimmed.Rates["2Y"][len(trimmed.Days)-1] != whole.Rates["2Y"][len(whole.Days)-1] {
		t.Errorf("trimmed history %v…%v", trimmed.Days[0], trimmed.Days[len(trimmed.Days)-1])
	}
	if !bytes.HasPrefix(b, []byte(bom+"Interest Rate")) || !bytes.Contains(b, []byte("\r\n")) {
		t.Error("title, BOM or line endings lost")
	}
	if fx := fixture(t, "jgbcme_all.csv"); !bytes.Equal(TrimHistory(fx, fixtureHeadDays, fixtureTailDays), fx) {
		t.Error("the testdata history is not a trimmed copy")
	}
}
