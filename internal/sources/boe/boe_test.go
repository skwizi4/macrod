package boe

import (
	"archive/zip"
	"bytes"
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"macro-collector/internal/sources/httpx"
	"macro-collector/internal/xlsx"
)

func fixture(t *testing.T, file string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", Source, file))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestParseLatest(t *testing.T) {
	cv, err := ParseArchive(fixture(t, LatestFile), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(cv.Days) != 14 || cv.Days[0].Format(time.DateOnly) != "2026-11-02" {
		t.Fatalf("%d days from %v, want 14 from 2026-11-02", len(cv.Days), cv.Days[0])
	}
	last := len(cv.Days) - 1
	if cv.Days[last].Format(time.DateOnly) != "2026-11-19" {
		t.Fatalf("last day %s", cv.Days[last].Format(time.DateOnly))
	}
	// The sheet keeps full precision; the values shown on the Bank's site
	// for 19 November 2026 round to these.
	for key, want := range map[string]float64{"1": 4.462, "2": 4.735, "5": 4.945, "10": 5.303, "30": 5.783} {
		if got := cv.Rates[key][last]; math.Abs(got-want) > 0.0005 {
			t.Errorf("%sY = %v, want %v", key, got, want)
		}
	}
}

func TestParseHistory(t *testing.T) {
	cv, err := ParseArchive(fixture(t, ArchiveFile), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(cv.Days) != fixtureArchiveDays {
		t.Fatalf("%d days, want %d", len(cv.Days), fixtureArchiveDays)
	}
	if last := cv.Days[len(cv.Days)-1]; last.Year() != 2026 || last.Month() != time.October {
		t.Errorf("history ends %s, want October 2026 (the archive is updated monthly)", last.Format(time.DateOnly))
	}
	if _, err := ParseArchive(fixture(t, ArchiveFile), false); err == nil {
		t.Error("history archive read as the latest one: no error")
	}
}

func workbook(rows [][]string) []byte { return xlsx.Build(Sheet, rows) }

func TestParseWorkbookVariants(t *testing.T) {
	head := [][]string{{"", "UK nominal spot curve"}, {}, {"Maturity"}, {"years:", "0.5", "1", "2"}, {"#VALUE!"}}
	ok := append(append([][]string{}, head...), []string{"46328", "4.2", "", "4.6"}, []string{"46329", "4.1", "4.3", "4.5"})
	cv, err := ParseWorkbook(workbook(ok))
	if err != nil {
		t.Fatal(err)
	}
	if len(cv.Days) != 2 || !math.IsNaN(cv.Rates["1"][0]) || cv.Rates["1"][1] != 4.3 || cv.Rates["0.5"][0] != 4.2 {
		t.Fatalf("curve = %+v", cv)
	}
	if cv, err := ParseWorkbook(workbook(head)); err != nil || len(cv.Days) != 0 || cv.Rates["2"] == nil {
		t.Errorf("a month not started: %+v, %v", cv, err)
	}
	for name, rows := range map[string][][]string{
		"no years row":  {{"46328", "4.2"}},
		"bad maturity":  {{"years:", "one"}},
		"bad value":     append(append([][]string{}, head...), []string{"46328", "x"}),
		"out of order":  append(append([][]string{}, head...), []string{"46329", "4.1"}, []string{"46328", "4.2"}),
		"no maturities": {{"years:"}},
	} {
		if _, err := ParseWorkbook(workbook(rows)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := ParseWorkbook(xlsx.Build("other sheet", ok)); err == nil {
		t.Error("no spot curve sheet: no error")
	}
}

func zipOf(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// The current month comes from the latest archive; an earlier start adds
// the history archive, and an overlapping day is taken from the latest.
func TestFetchSeries(t *testing.T) {
	head := [][]string{{"years:", "1", "10"}}
	latest := zipOf(t, latestMember, workbook(append(head, []string{"46328", "4.39", "5.18"}, []string{"46329", "4.40", "5.23"})))
	hist := zipOf(t, archivePrefix+"2025 to present.xlsx", workbook(append(head, []string{"46325", "4.30", "5.10"}, []string{"46328", "4.00", "5.00"})))
	var hits, histHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch {
		case strings.HasSuffix(r.URL.Path, "/"+LatestFile):
			_, _ = w.Write(latest)
		case strings.HasSuffix(r.URL.Path, "/"+ArchiveFile):
			histHits.Add(1)
			_, _ = w.Write(hist)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := New(srv.URL+"/", httpx.New(httpx.WithRetries(0, 0)), nil)
	ctx := context.Background()

	recent, err := c.FetchSeries(ctx, "10", time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC))
	if err != nil || len(recent) != 1 || recent[0].Value != 5.23 {
		t.Fatalf("recent = %v, %v", recent, err)
	}
	if histHits.Load() != 0 {
		t.Error("a recent start read the history archive")
	}
	all, err := c.FetchSeries(ctx, "1", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || all[0].Date.Format(time.DateOnly) != "2026-10-30" || all[1].Value != 4.39 || all[2].Value != 4.40 {
		t.Fatalf("history = %v", all)
	}
	if _, err := c.FetchSeries(ctx, "10", time.Time{}); err != nil {
		t.Fatal(err)
	}
	if n := hits.Load(); n != 2 {
		t.Errorf("%d requests, want 2 (each archive once)", n)
	}
	// Later polls within a week reuse the history; the latest is read again.
	now := time.Now()
	c.now = func() time.Time { return now.Add(time.Hour) }
	if _, err := c.FetchSeries(ctx, "1", time.Time{}); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 3 || histHits.Load() != 1 {
		t.Errorf("after an hour: %d requests, %d of the history", hits.Load(), histHits.Load())
	}
	c.now = func() time.Time { return now.Add(8 * 24 * time.Hour) }
	if _, err := c.FetchSeries(ctx, "1", time.Time{}); err != nil {
		t.Fatal(err)
	}
	if histHits.Load() != 2 {
		t.Errorf("after 8 days: history read %d times, want 2", histHits.Load())
	}
	if _, err := c.FetchSeries(ctx, "7", time.Time{}); err == nil {
		t.Error("a maturity not in the sheet: no error")
	}
}
