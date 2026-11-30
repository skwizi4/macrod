package ff

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Recorded 2026-11-23 (LOOKUP CN1): USD and EUR of W48 and two AUD events.
func TestParseFixture(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "ff", "thisweek.json"))
	if err != nil {
		t.Fatal(err)
	}
	all, err := Parse(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := Parse(b, []string{"USD", "EUR"})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != len(evs)+2 {
		t.Errorf("all %d, USD+EUR %d", len(all), len(evs))
	}
	find := func(area, title string) int {
		for i, e := range evs {
			if e.Area == area && e.Title == title {
				return i
			}
		}
		t.Fatalf("no %s %s", area, title)
		return -1
	}
	pmi := evs[find("EUR", "German Flash Manufacturing PMI")]
	if pmi.Forecast != "54.1" || pmi.Previous != "54.2" || pmi.Impact != "Medium" ||
		!pmi.ScheduledAt.Equal(time.Date(2026, 11, 23, 8, 30, 0, 0, time.UTC)) || pmi.Source != Source {
		t.Errorf("PMI = %+v", pmi)
	}
	if h := evs[find("USD", "Bank Holiday")]; h.Impact != ImpactHoliday {
		t.Errorf("holiday = %+v", h)
	}
	if pce := evs[find("USD", "Core PCE Price Index m/m")]; pce.Forecast != "0.3%" || pce.Impact != "High" {
		t.Errorf("PCE = %+v", pce)
	}
	if _, err := Parse([]byte(`[{"title":"x","date":"soon"}]`), nil); err == nil {
		t.Error("bad date accepted")
	}
}
