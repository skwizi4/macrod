package boc

import (
	"bytes"
	"context"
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
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "boc", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Recorded 2026-11-23 (LOOKUP B6-CA), 2025-12-22 … 2026-01-06: a request
// of one series leaves its holidays out (25–26.12, 1.01 for the yield);
// the overnight target is published every business day.
func TestParseFixtures(t *testing.T) {
	ca, err := Parse(fixture(t, "bd.cdn.2yr.dq.yld_2025-12.json"), "BD.CDN.2YR.DQ.YLD")
	if err != nil {
		t.Fatal(err)
	}
	if len(ca) != 9 || ca[0].Value != 2.60 || ca[0].Date.Format(time.DateOnly) != "2025-12-22" || ca[len(ca)-1].Date.Format(time.DateOnly) != "2026-01-06" {
		t.Errorf("CA 2Y = %+v", ca)
	}
	rate, err := Parse(fixture(t, "v39079_2025-12.json"), "V39079")
	if err != nil {
		t.Fatal(err)
	}
	if len(rate) != 10 || rate[6].Date.Format(time.DateOnly) != "2026-01-01" || rate[6].Value != 2.25 {
		t.Errorf("V39079 = %+v", rate)
	}
	if _, err := Parse(fixture(t, "unknown.json"), "NOPE.SERIES"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("unknown series: %v", err)
	}
	if _, err := Parse(fixture(t, "bd.cdn.2yr.dq.yld_2025-12.json"), "V39079"); err == nil {
		t.Error("a response of another series accepted")
	}
}

// Several series in one response: the date sits next to the series
// objects; a missing key or a null value is a day without data.
func TestParseHolidays(t *testing.T) {
	body := `{"seriesDetail":{"A":{},"B":{}},"observations":[
		{"d":"2025-12-31","A":{"v":"2.58"},"B":{"v":"2.25"}},
		{"d":"2026-01-01","B":{"v":"2.25"}},
		{"d":"2026-01-02","A":null,"B":{"v":"2.25"}},
		{"d":"2026-01-05","A":{"v":null},"B":{"v":""}},
		{"d":"2026-01-06","A":{"v":"2.57"},"B":{"v":"2.25"}}]}`
	a, err := Parse([]byte(body), "A")
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != 2 || a[1].Value != 2.57 {
		t.Errorf("A = %+v", a)
	}
	if _, err := Parse([]byte(`{"seriesDetail":{"A":{}},"observations":[{"d":"2026-01-02","A":{"v":"x"}}]}`), "A"); err == nil {
		t.Error("a bad value accepted")
	}
}

func TestFetchSeriesURL(t *testing.T) {
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.String()
		w.Write(fixture(t, "bd.cdn.2yr.dq.yld_2025-12.json"))
	}))
	defer srv.Close()
	c := New(srv.URL+"/valet/", httpx.New(), nil)
	since := time.Date(2025, 12, 22, 0, 0, 0, 0, time.UTC)
	obs, err := c.FetchSeries(context.Background(), "BD.CDN.2YR.DQ.YLD", since)
	if err != nil || len(obs) != 9 {
		t.Fatalf("%d %v", len(obs), err)
	}
	if asked != "/valet/observations/BD.CDN.2YR.DQ.YLD/json?start_date=2025-12-22" {
		t.Errorf("asked %s", asked)
	}
	if _, err := c.FetchSeries(context.Background(), "BD.CDN.2YR.DQ.YLD", time.Time{}); err != nil || !strings.Contains(asked, "start_date=1990-01-01") {
		t.Errorf("history: %s %v", asked, err)
	}
}

// RecordFixtures saves each key's response from the first day of the
// previous month under its fixture name; a series missing from the
// response is an error, not a file.
func TestRecordFixtures(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.String())
		switch {
		case strings.Contains(r.URL.Path, "/BD.CDN.2YR.DQ.YLD/"):
			w.Write(fixture(t, "bd.cdn.2yr.dq.yld_2025-12.json"))
		case strings.Contains(r.URL.Path, "/V39079/"):
			w.Write(fixture(t, "v39079_2025-12.json"))
		default:
			w.Write(fixture(t, "unknown.json"))
		}
	}))
	defer srv.Close()
	c := New(srv.URL+"/valet", httpx.New(httpx.WithInterval(0)), nil)
	dir := t.TempDir()
	now := time.Date(2026, 1, 20, 12, 0, 0, 0, time.UTC)
	got, err := c.RecordFixtures(context.Background(), dir, []string{"BD.CDN.2YR.DQ.YLD", "V39079"}, now)
	if err != nil || !slices.Equal(got, []string{"bd.cdn.2yr.dq.yld_2025-12.json", "v39079_2025-12.json"}) {
		t.Fatalf("recorded %v, %v", got, err)
	}
	if asked[0] != "/valet/observations/BD.CDN.2YR.DQ.YLD/json?start_date=2025-12-01" {
		t.Errorf("asked %s", asked[0])
	}
	if b, _ := os.ReadFile(filepath.Join(dir, got[1])); !bytes.Equal(b, fixture(t, "v39079_2025-12.json")) {
		t.Error("recorded body differs from the response")
	}
	if _, err := c.RecordFixtures(context.Background(), dir, []string{"NOPE.SERIES"}, now); err == nil {
		t.Error("an unknown series recorded")
	}
}
