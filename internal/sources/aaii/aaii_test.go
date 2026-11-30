package aaii

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The recorded workbook (2026-11-30): the last survey 2026-11-19 — bullish
// 33.3%, neutral 24.4%, bearish 42.2%. The rows before 2000 are incomplete
// in the file and skipped; the project's history starts in 2000 anyway.
func TestParse(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "aaii", FixtureFile))
	if errors.Is(err, fs.ErrNotExist) {
		// The public snapshot leaves AAII's workbook out (its terms).
		t.Skip("testdata/aaii not in this tree (public snapshot)")
	}
	if err != nil {
		t.Fatal(err)
	}
	cols, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]float64{Bullish: 33.3333, Neutral: 24.4444, Bearish: 42.2222} {
		obs := cols[key]
		last := obs[len(obs)-1]
		if last.Date.Format(time.DateOnly) != "2026-11-19" || last.Value < want-0.01 || last.Value > want+0.01 {
			t.Errorf("%s: last %s %.4f, want 2026-11-19 %.4f", key, last.Date.Format(time.DateOnly), last.Value, want)
		}
		if obs[0].Date.Year() != 2000 || len(obs) < 1300 {
			t.Errorf("%s starts %s, %d weeks", key, obs[0].Date.Format(time.DateOnly), len(obs))
		}
	}
}

func TestParseRowsRejects(t *testing.T) {
	head := []string{"Date", "Bullish", "Neutral", "Bearish"}
	row := func(d string, b, n, s string) []string { return []string{d, b, n, s} }
	if _, err := parseRows([][]string{head, row("2026-11-12T00:00:00Z", "0.5", "0.3", "0.3")}); err == nil || !strings.Contains(err.Error(), "add up") {
		t.Errorf("sum: %v", err)
	}
	if _, err := parseRows([][]string{head, row("2026-10-01T00:00:00Z", "0.3", "0.3", "0.4"), row("2026-11-19T00:00:00Z", "0.3", "0.3", "0.4")}); err == nil || !strings.Contains(err.Error(), "days after") {
		t.Errorf("gap: %v", err)
	}
	if _, err := parseRows([][]string{{"Datum", "Bullish"}}); err == nil {
		t.Error("no header")
	}
	cols, err := parseRows([][]string{head, row("2026-11-12T00:00:00Z", "0.3", "0.3", "0.4"), row("2026-11-26T00:00:00Z", "", "", "")})
	if err != nil || len(cols[Bullish]) != 1 || cols[Bullish][0].Value != 30 {
		t.Errorf("a date without a survey: %v %v", cols, err)
	}
}
