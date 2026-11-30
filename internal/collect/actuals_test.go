package collect

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/model"
	"macro-collector/internal/store"
)

// D33: Nasdaq's actual UMich values become nasdaq/UMCSENT and nasdaq/MICH
// by the month of the release; the final release replaces the preliminary
// one as a revision. A release without an actual and one not in
// consensus.actuals are not stored.
func TestStoreNasdaqActuals(t *testing.T) {
	t.Setenv(config.EnvDataDir, "")
	root := filepath.Join("..", "..")
	cfg, err := config.LoadAt(filepath.Join(root, "config.example.yaml"), root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	st := openStore(t)
	put := func(now time.Time, evs ...model.ConsensusEvent) int {
		t.Helper()
		if err := st.Write(ctx, func(tx *sql.Tx) error {
			_, err := store.UpsertConsensus(tx, evs, now)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		n, err := StoreNasdaqActuals(ctx, cfg, st, now)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	at := func(s string) time.Time { x, _ := time.Parse(time.RFC3339, s); return x }
	ev := func(title, when, actual string) model.ConsensusEvent {
		return model.ConsensusEvent{Source: store.ConsensusNasdaq, Area: "United States", Title: title, ScheduledAt: at(when), Actual: actual}
	}
	// Preliminary, 6 November.
	if n := put(at("2026-11-07T05:00:00Z"),
		ev("Michigan Consumer Sentiment", "2026-11-06T15:00:00Z", "50.3"),
		ev("Michigan 1-Year Inflation Expectations", "2026-11-06T15:00:00Z", "4.0%"),
		ev("Michigan Current Conditions", "2026-11-06T15:00:00Z", "49.0"), // not in actuals
	); n != 2 {
		t.Errorf("preliminary: %d written, want 2", n)
	}
	// Final, 20 November; the next release has no actual yet.
	if n := put(at("2026-11-21T05:00:00Z"),
		ev("Michigan Consumer Sentiment", "2026-11-20T15:00:00Z", "51.5"),
		ev("Michigan 1-Year Inflation Expectations", "2026-11-20T15:00:00Z", "3.7%"),
		ev("Michigan Consumer Sentiment", "2026-12-04T15:00:00Z", ""),
	); n != 2 {
		t.Errorf("final: %d written, want 2", n)
	}
	nov := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	for id, want := range map[string]float64{"UMCSENT": 51.5, "MICH": 3.7} {
		obs, err := st.Observations(ctx, config.SourceNasdaq, id, time.Time{})
		if err != nil {
			t.Fatal(err)
		}
		if len(obs) != 1 || !obs[0].Date.Equal(nov) || obs[0].Value != want {
			t.Errorf("%s = %v, want 2026-11-01 %v", id, obs, want)
		}
	}
	revs, err := st.Revisions(ctx, config.SourceNasdaq, "UMCSENT", at("2026-11-01T00:00:00Z"), at("2026-12-01T00:00:00Z"))
	if err != nil || len(revs) != 1 || revs[0].Old != 50.3 || revs[0].New != 51.5 {
		t.Errorf("revisions = %+v, %v; want preliminary 50.3 → final 51.5", revs, err)
	}
	// A repeat run writes nothing.
	if n, err := StoreNasdaqActuals(ctx, cfg, st, at("2026-11-21T06:00:00Z")); err != nil || n != 0 {
		t.Errorf("repeat: %d, %v", n, err)
	}
}
