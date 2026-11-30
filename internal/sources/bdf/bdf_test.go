package bdf

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"macro-collector/internal/sources/httpx"
)

const tec10 = "FM.D.FR.EUR.FR2.BB.FRMOYTEC10.HSTA"

// The recorded TEC 10 since 2026-10-01 (2026-11-29): days in order, the
// first one 4.903%; another series' response is refused.
func TestParse(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "bdf", FixtureName(tec10)))
	if err != nil {
		t.Fatal(err)
	}
	obs, err := Parse(b, tec10)
	if err != nil {
		t.Fatal(err)
	}
	if len(obs) < 30 || obs[0].Date.Format(time.DateOnly) != "2026-10-01" || obs[0].Value != 4.903 {
		t.Errorf("%d obs, first %v", len(obs), obs[:1])
	}
	if last := obs[len(obs)-1].Date; last.Before(time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("last day %s", last.Format(time.DateOnly))
	}
	if _, err := Parse(b, "FM.D.FR.EUR.FR2.BB.FRMOYTEC2.HSTA"); err == nil {
		t.Error("another series accepted")
	}
}

// Without a key the API answers with an error object, not an empty array.
func TestParseKeyError(t *testing.T) {
	_, err := Parse([]byte(`{ "error_code": "NotFoundResource", "message": "The requested dataset observations does not exist." }`), tec10)
	if err == nil || !strings.Contains(err.Error(), "API key") {
		t.Errorf("err %v", err)
	}
	// What the API answers without the header (2026-11-29).
	if _, err := Parse([]byte(`{"error": "API key is empty"}`), tec10); err == nil || !strings.Contains(err.Error(), "API key is empty") {
		t.Errorf("empty key: %v", err)
	}
}

// The key goes in the Authorization header, never in the URL; the query
// refines by series and starts at since.
func TestFetchSendsKeyInHeader(t *testing.T) {
	var auth, query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, query = r.Header.Get(AuthHeader), r.URL.RawQuery
		w.Write([]byte(`[{"series_key": "` + tec10 + `", "time_period_start": "2026-11-27", "obs_value": 3.487}]`))
	}))
	defer srv.Close()
	h := httpx.New(httpx.WithInterval(0), httpx.WithRetries(0, time.Millisecond), httpx.WithHeader(AuthHeader, "Apikey secret-test"))
	c := New(srv.URL+"/api/explore/v2.1/", h, nil)
	obs, err := c.FetchSeries(context.Background(), tec10, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || len(obs) != 1 {
		t.Fatalf("%v %v", obs, err)
	}
	if auth != "Apikey secret-test" {
		t.Errorf("auth header %q", auth)
	}
	q, _ := url.ParseQuery(query)
	if q.Get("refine") != `series_key:"`+tec10+`"` || q.Get("where") != "time_period_start>=date'2026-11-01'" || strings.Contains(query, "secret") {
		t.Errorf("query %s", query)
	}
}
