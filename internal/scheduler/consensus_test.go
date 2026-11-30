package scheduler

import (
	"context"
	"database/sql"
	"log/slog"
	"testing"
	"time"

	"macro-collector/internal/model"
	"macro-collector/internal/store"
)

// B10: a Forex Factory event of the common calendar is done at its time,
// and one missed by the poller (daemon down) is done, not "не получено".
func TestConsensusEventDone(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	add := func(name string, at time.Time) int64 {
		ev := model.ReleaseEvent{Source: "consensus", Name: name, ScheduledAt: at, Region: "eu", Importance: "high"}
		if err := st.Write(ctx, func(tx *sql.Tx) error {
			_, err := store.SyncReleases(tx, ev.Source, ev.Name, at, at.Add(time.Second), []model.ReleaseEvent{ev})
			return err
		}); err != nil {
			t.Fatal(err)
		}
		evs, _ := st.Releases(ctx, at, at.Add(time.Second))
		return evs[0].ID
	}
	due := add("PMI", t0)
	missed := add("GfK", t0.Add(-3*24*time.Hour))
	clock := &fakeClock{now: t0.Add(time.Minute)}
	ev := &Events{Store: st, Clock: clock, Log: slog.New(slog.DiscardHandler),
		Routes: []Route{{Source: "consensus", Handler: ConsensusEvent{}}}, spawn: func(f func()) { f() }}
	ev.Dispatch(ctx)
	if s := eventOf(t, st, due).Status; s != model.StatusDone {
		t.Errorf("due event %s", s)
	}
	if s := eventOf(t, st, missed).Status; s != model.StatusDone {
		t.Errorf("missed event %s", s)
	}
}
