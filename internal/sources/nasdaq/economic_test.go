package nasdaq

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"macro-collector/internal/sources/httpx"
)

func economicFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "nasdaq", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Recorded 2026-11-23 (LOOKUP CN2): date=D lists the events of D−1 in UTC−5.
func TestEconomicDay(t *testing.T) {
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Query().Get("date")
		w.Write(economicFixture(t, "economic_"+asked+".json"))
	}))
	defer srv.Close()
	c := New("", httpx.New(), nil)
	day := time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC)
	evs, err := c.EconomicDay(context.Background(), srv.URL+"?date={date}", day, []string{"Germany", "Euro Zone", "United States"})
	if err != nil {
		t.Fatal(err)
	}
	if asked != "2026-11-18" {
		t.Errorf("asked date %s", asked)
	}
	var zew bool
	for _, e := range evs {
		if e.Area == "Japan" {
			t.Errorf("country filter: %+v", e)
		}
		if e.Area == "Germany" && e.Title == "German ZEW Economic Sentiment" {
			zew = true
			// 05:00 UTC−5 = 10:00 UTC = 11:00 CET
			if !e.ScheduledAt.Equal(time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)) || e.Actual != "35.6" || e.Forecast != "28.8" || e.Previous != "28.1" {
				t.Errorf("ZEW = %+v", e)
			}
		}
	}
	if !zew {
		t.Error("no ZEW")
	}
}

func TestParseEconomic(t *testing.T) {
	day := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)
	evs, err := ParseEconomic(economicFixture(t, "economic_2026-11-24.json"), day, nil)
	if err != nil {
		t.Fatal(err)
	}
	var us, pmi bool
	for _, e := range evs {
		switch {
		case e.Title == "S&P Global Manufacturing PMI":
			us = true
			// before the release: no actual, "&nbsp;" is blank
			if e.Actual != "" || e.Forecast != "54.5" || !e.ScheduledAt.Equal(time.Date(2026, 11, 23, 14, 45, 0, 0, time.UTC)) {
				t.Errorf("US PMI = %+v", e)
			}
		case e.Title == "S&P Global Composite PMI" && e.Forecast != "":
			t.Errorf("blank consensus: %q", e.Forecast)
		case e.Area == "Germany" && e.Title == "HCOB Germany Manufacturing PMI":
			pmi = e.Actual == "55.0" && e.Forecast == "54.1"
		}
	}
	if !us || !pmi {
		t.Errorf("us %v pmi %v", us, pmi)
	}
	if evs, err := ParseEconomic(economicFixture(t, "economic_2026-11-08_empty.json"), day, nil); err != nil || len(evs) != 0 {
		t.Errorf("empty day: %v %v", evs, err)
	}
	if _, err := ParseEconomic([]byte(`{"data":null,"status":{"rCode":400}}`), day, nil); err == nil {
		t.Error("error response accepted")
	}
}
