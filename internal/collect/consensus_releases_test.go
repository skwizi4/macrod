package collect

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/model"
	"macro-collector/internal/sources/ff"
	"macro-collector/internal/store"
)

// B10: the feed's events of W48 (recorded, LOOKUP CN1) in the common
// calendar of the EU preset: aliases with calendar: true, Ifo (an alias of
// our series that no calendar of ours carries), unaliased High/Medium under
// title and currency; the M3 alias is carried by the ECB event and stays out.
func TestConsensusReleases(t *testing.T) {
	t.Setenv(config.EnvDataDir, "")
	root := filepath.Join("..", "..")
	cfg, err := config.LoadAt(filepath.Join(root, "presets", "eu-equities.yaml"), root)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(root, "testdata", "ff", "thisweek.json"))
	if err != nil {
		t.Fatal(err)
	}
	evs, err := ff.Parse(body, cfg.Consensus.CurrencyList())
	if err != nil {
		t.Fatal(err)
	}
	at := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	m3 := model.ReleaseEvent{Source: "ecb_statscal", Name: "Денежные агрегаты еврозоны (M3, ЕЦБ)", ScheduledAt: at("2026-11-26T09:00:00Z"), Region: "eu",
		Importance: "medium", Status: model.StatusScheduled, Related: model.Related{Series: []string{"M3_YOY"}}}
	got := ConsensusReleases(cfg, evs, []model.ReleaseEvent{m3})
	names := map[string]model.ReleaseEvent{}
	for _, r := range got {
		if r.Source != ConsensusSource || r.Region != "eu" {
			t.Errorf("event %+v", r)
		}
		names[r.Name] = r
	}
	pmi, ok := names["PMI обраб. промышленности Германии (флеш, HCOB)"]
	if !ok || pmi.Importance != "high" || !pmi.ScheduledAt.Equal(at("2026-11-23T08:30:00Z")) || pmi.Related.Consensus != "EUR|German Flash Manufacturing PMI" {
		t.Errorf("PMI %+v", pmi)
	}
	if ifo, ok := names["Ifo: деловой климат"]; !ok || len(ifo.Related.Series) != 1 || ifo.Related.Series[0] != "IFO_CLIMATE" {
		t.Errorf("Ifo %+v (%v)", ifo, ok)
	}
	if _, ok := names["M3, г/г"]; ok {
		t.Error("M3 carried by the ECB event is written again")
	}
	for n := range names {
		if n == "Belgian NBB Business Climate" || n == "Belgian NBB Business Climate (EUR)" {
			t.Error("a Low unaliased event is written")
		}
	}
	// Without the ECB event M3 gets its own.
	if r := ConsensusReleases(cfg, evs, nil); !containsName(r, "M3, г/г") {
		t.Error("M3 without an event of ours is missing")
	}
}

func containsName(evs []model.ReleaseEvent, name string) bool {
	for _, e := range evs {
		if e.Name == name {
			return true
		}
	}
	return false
}

// The sync: a second read without an event marks it rescheduled; a US bank
// holiday is not written where the region lists its exchanges' closures.
func TestSyncConsensusReleases(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	at := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	from, to := at("2026-11-22T21:45:00Z"), at("2026-11-27T13:30:00Z")
	ev := func(name, when string) model.ReleaseEvent {
		return model.ReleaseEvent{Source: ConsensusSource, Name: name, ScheduledAt: at(when), Region: "eu", Importance: "high", Status: model.StatusScheduled}
	}
	sync := func(evs ...model.ReleaseEvent) store.SyncResult {
		t.Helper()
		stored, err := st.Releases(ctx, from, to.Add(time.Second))
		if err != nil {
			t.Fatal(err)
		}
		var res store.SyncResult
		if err := st.Write(ctx, func(tx *sql.Tx) (err error) {
			res, err = syncConsensusReleases(tx, evs, stored, from, to)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return res
	}
	if r := sync(ev("PMI", "2026-11-23T08:30:00Z"), ev("GfK", "2026-11-26T07:00:00Z")); r.Inserted != 2 {
		t.Fatalf("first %+v", r)
	}
	if r := sync(ev("PMI", "2026-11-23T08:30:00Z")); r.Rescheduled != 1 {
		t.Fatalf("second %+v", r)
	}
	stored, _ := st.Releases(ctx, from, to.Add(time.Second))
	for _, e := range stored {
		if e.Name == "GfK" && e.Status != model.StatusRescheduled {
			t.Errorf("GfK %+v", e)
		}
	}

	t.Setenv(config.EnvDataDir, "")
	root := filepath.Join("..", "..")
	cfg, err := config.LoadAt(filepath.Join(root, "config.example.yaml"), root)
	if err != nil {
		t.Fatal(err)
	}
	hol := []model.ConsensusEvent{{Source: ff.Source, Area: "USD", Title: "Bank Holiday", ScheduledAt: at("2026-11-26T13:00:00Z"), Impact: ff.ImpactHoliday}}
	withHolidays := len(cfg.MarketHolidaysOf("usa")) > 0
	if got := ConsensusReleases(cfg, hol, nil); (len(got) == 0) != withHolidays {
		t.Errorf("holiday events %+v with market_holidays %v", got, withHolidays)
	}
}
