package ofr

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
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "ofr", FixtureName(name)))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The recorded total of all money market funds (2026-11-30): monthly from
// 2010-11, the last month 2026-10 at $8.47 trillion, in millions of
// dollars on the first day of the month.
func TestParse(t *testing.T) {
	obs, err := Parse(fixture(t, "MMF-MMF_TOT-M"))
	if err != nil {
		t.Fatal(err)
	}
	first, last := obs[0], obs[len(obs)-1]
	if first.Date.Format(time.DateOnly) != "2010-11-01" || last.Date.Format(time.DateOnly) != "2026-10-01" {
		t.Errorf("months %s … %s", first.Date.Format(time.DateOnly), last.Date.Format(time.DateOnly))
	}
	if math.Abs(last.Value-8_473_378.24) > 1 {
		t.Errorf("last %.2f, want ≈ 8 473 378 (millions)", last.Value)
	}
}

func TestParseRejects(t *testing.T) {
	for name, body := range map[string]string{
		"empty":    `[]`,
		"order":    `[["2026-10-31", 1], ["2026-09-30", 2]]`,
		"not json": `<html>`,
	} {
		if _, err := Parse([]byte(body)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	obs, err := Parse([]byte(`[["2026-08-31", 1e9], ["2026-09-30", null], ["2026-10-31", 2e9]]`))
	if err != nil || len(obs) != 2 || obs[1].Value != 2000 {
		t.Errorf("null month: %v %v", obs, err)
	}
}

func TestFetchSince(t *testing.T) {
	body := fixture(t, "MMF-MMF_T_TOT-M")
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.RawQuery
		w.Write(body)
	}))
	defer srv.Close()
	c := New(srv.URL+"/v1/", []string{"MMF-MMF_T_TOT-M"}, httpx.New(httpx.WithInterval(0), httpx.WithRetries(0, time.Millisecond)), nil)
	obs, err := c.FetchSeries(context.Background(), "MMF-MMF_T_TOT-M", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(obs) != 10 || !strings.Contains(asked, "mnemonic=MMF-MMF_T_TOT-M") {
		t.Errorf("%d months, query %q", len(obs), asked)
	}
}
