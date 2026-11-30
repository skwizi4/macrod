package store

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"macro-collector/internal/model"
)

func TestConsensusFreezeAndPrune(t *testing.T) {
	ctx := context.Background()
	st := openTest(t)
	pmi := time.Date(2026, 11, 23, 8, 30, 0, 0, time.UTC)
	ifo := time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC)
	ff := func(title string, at time.Time, forecast string) model.ConsensusEvent {
		return model.ConsensusEvent{Source: ConsensusFF, Area: "EUR", Title: title, ScheduledAt: at, Impact: "Medium", Forecast: forecast, Previous: "54.2"}
	}
	put := func(now time.Time, evs ...model.ConsensusEvent) (res ConsensusResult, pruned int) {
		t.Helper()
		if err := st.Write(ctx, func(tx *sql.Tx) (err error) {
			if res, err = UpsertConsensus(tx, evs, now); err != nil || evs[0].Source != ConsensusFF {
				return err
			}
			pruned, err = PruneConsensus(tx, ConsensusFF, pmi.Add(-48*time.Hour), ifo.Add(48*time.Hour), now)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return
	}
	moved := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	if r, _ := put(pmi.Add(-24*time.Hour), ff("German Flash Manufacturing PMI", pmi, "54.0"), ff("German ifo Business Climate", ifo, "90.5"), ff("GfK", moved, "-29")); r.Inserted != 3 {
		t.Fatalf("first: %+v", r)
	}
	// Before the release the forecast is updated; GfK is no longer listed.
	if r, p := put(pmi.Add(-time.Hour), ff("German Flash Manufacturing PMI", pmi, "54.1"), ff("German ifo Business Climate", ifo, "90.6")); r.Updated != 2 || p != 1 {
		t.Fatalf("second: %+v pruned %d", r, p)
	}
	// After the release the PMI forecast is frozen.
	if r, _ := put(pmi.Add(time.Hour), ff("German Flash Manufacturing PMI", pmi, "99"), ff("German ifo Business Climate", ifo, "90.7")); r.Frozen != 1 || r.Updated != 1 {
		t.Fatalf("third: %+v", r)
	}
	nq := model.ConsensusEvent{Source: ConsensusNasdaq, Area: "Germany", Title: "HCOB Germany Manufacturing PMI", ScheduledAt: pmi, Forecast: "54.1", Previous: "54.2", Actual: "55.0"}
	if r, _ := put(pmi.Add(2*time.Hour), nq); r.Inserted != 1 {
		t.Fatalf("nasdaq: %+v", r)
	}
	got, err := st.Consensus(ctx, pmi.Add(-time.Hour), ifo.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("rows %d: %+v", len(got), got)
	}
	if g := got[0]; g.Source != ConsensusFF || g.Forecast != "54.1" || g.ForecastValue == nil || g.ForecastValue.V != 54.1 || g.ActualValue != nil {
		t.Errorf("ff pmi: %+v", g)
	}
	if g := got[1]; g.Source != ConsensusNasdaq || g.ActualValue == nil || g.ActualValue.V != 55 {
		t.Errorf("nasdaq pmi: %+v", g)
	}
	if g := got[2]; g.Forecast != "90.7" {
		t.Errorf("ifo: %+v", g)
	}
}
