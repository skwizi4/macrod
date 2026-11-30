package finanzagentur

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"macro-collector/internal/sources/httpx"
	"macro-collector/internal/xlsx"
)

func debtFixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", SourceDebt, DebtFixture))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The recorded workbook (2026-11-29, data to 2026-10): stocks and sums
// since the start of the year, in millions of euros, a month dated its
// first day.
func TestParseDebt(t *testing.T) {
	rows, err := ParseDebt(debtFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	oct := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	for key, want := range map[string]float64{
		"rpgDebt|Financing Federal budget, special funds; loan financing FMS & ESF": 1_911_400,
		"rpgDebt|Federal securities":              1_903_600,
		"rpgDebt|up to 1 year":                    300_200,
		"rpgDebt|Special Fund for the Bundeswehr": 59_400,
		"rpgBorrowing|Financing Federal budget, special funds; loan financing FMS & ESF":   436_800,
		"rpgRedemptions|Financing Federal budget, special funds; loan financing FMS & ESF": -319_200,
		"rpgInterest|Financing Federal budget, special funds; loan financing FMS & ESF":    -38_800,
	} {
		obs := rows[key]
		if len(obs) == 0 {
			t.Errorf("no row %q", key)
			continue
		}
		last := obs[len(obs)-1]
		if !last.Date.Equal(oct) || math.Abs(last.Value-want) > 60 {
			t.Errorf("%s: last %s %.0f, want 2026-10 ≈%.0f", key, last.Date.Format(time.DateOnly), last.Value, want)
		}
		if first := obs[0].Date; first.Year() != 1995 || first.Day() != 1 {
			t.Errorf("%s starts %s", key, first.Format(time.DateOnly))
		}
	}
}

// Rows are found by their labels wherever the sheet puts them; a workbook
// without a "Date" row is an error, not an empty source.
func TestParseDebtLayout(t *testing.T) {
	dates := []string{"Date"}
	vals := []string{"Federal securities"}
	for m := 1; m <= 12; m++ {
		dates = append(dates, time.Date(2026, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Format(time.DateOnly))
		vals = append(vals, "1000000000")
	}
	b := xlsx.Build("rpgDebt", [][]string{{"Note"}, {}, {}, dates, {"Spacer"}, vals})
	rows, err := ParseDebt(b)
	if err != nil {
		t.Fatal(err)
	}
	if obs := rows["rpgDebt|Federal securities"]; len(obs) != 12 || obs[11].Value != 1000 || obs[11].Date.Month() != time.December {
		t.Errorf("rows %v", rows)
	}
	if _, err := ParseDebt(xlsx.Build("rpgDebt", [][]string{{"Datum", "2026-01-31"}, vals})); err == nil || !strings.Contains(err.Error(), "layout changed") {
		t.Errorf("err %v", err)
	}
}

func TestDebtFetchSince(t *testing.T) {
	body := debtFixture(t)
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		w.Write(body)
	}))
	defer srv.Close()
	c := NewDebt(srv.URL+"/schuldenbericht_en.xlsx", httpx.New(httpx.WithInterval(0), httpx.WithRetries(0, time.Millisecond)), nil)
	since := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	obs, err := c.FetchSeries(context.Background(), "rpgBorrowing|Financing Federal budget, special funds; loan financing FMS & ESF", since)
	if err != nil {
		t.Fatal(err)
	}
	if len(obs) != 10 || !obs[0].Date.Equal(since) {
		t.Errorf("%d months from %v", len(obs), obs)
	}
	if _, err := c.FetchSeries(context.Background(), "rpgDebt|No such row", since); err == nil {
		t.Error("unknown row")
	}
	if n != 1 {
		t.Errorf("%d downloads, want 1 (memo)", n)
	}
}
