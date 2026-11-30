package collect

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/logging"
	"macro-collector/internal/model"
	"macro-collector/internal/sources/ff"
	"macro-collector/internal/sources/httpx"
	"macro-collector/internal/sources/nasdaq"
	"macro-collector/internal/store"
)

// fetch_state keys of the consensus sources.
const (
	ConsensusFFState     = "consensus:" + ff.Source
	ConsensusNasdaqState = "consensus:" + nasdaq.EconomicSource
)

// ConsensusClients read the consensus calendars (D31).
type ConsensusClients struct {
	FF     *ff.Client
	Nasdaq *nasdaq.Client
}

// NewConsensusClients returns the clients; nil when consensus is disabled.
func NewConsensusClients(cfg *config.Config, root *slog.Logger) *ConsensusClients {
	if !cfg.Consensus.Enabled {
		return nil
	}
	flog := logging.For(root, ConsensusFFState)
	nlog := logging.For(root, ConsensusNasdaqState)
	return &ConsensusClients{
		FF:     ff.New(cfg.Consensus.FFURL, httpx.New(httpx.WithLogger(flog))),
		Nasdaq: nasdaq.New("", httpx.New(httpx.WithLogger(nlog), httpx.WithInterval(time.Second)), nlog),
	}
}

// ConsensusReport summarises a run.
type ConsensusReport struct {
	Events int
	store.ConsensusResult
	Pruned int
	// Actuals: observations written from Nasdaq's actual values (D33),
	// new or revised.
	Actuals int
	// Calendar: what the sync of the feed's events into releases did (B10).
	Calendar store.SyncResult
}

// RunConsensusFF stores a snapshot of the Forex Factory week. Events moved
// or dropped since the last read are removed (future ones only).
func RunConsensusFF(ctx context.Context, cfg *config.Config, st *store.Store, c *ConsensusClients, now time.Time) (ConsensusReport, error) {
	var rep ConsensusReport
	evs, err := c.FF.Week(ctx, cfg.Consensus.CurrencyList())
	if err == nil && len(evs) == 0 {
		err = errors.New("ff week: no events")
	}
	if err != nil {
		recordFetchError(ctx, st, ConsensusFFState, err, now)
		return rep, err
	}
	rep.Events = len(evs)
	from, to := evs[0].ScheduledAt, evs[0].ScheduledAt
	for _, e := range evs {
		from, to = minTime(from, e.ScheduledAt), maxTime(to, e.ScheduledAt)
	}
	// The common calendar (B10): events of the other sources around the
	// week decide which aliases of our series need an event of their own.
	around, err := st.Releases(ctx, from.Add(-24*time.Hour), to.Add(24*time.Hour))
	if err != nil {
		return rep, fmt.Errorf("consensus ff: %w", err)
	}
	cal := ConsensusReleases(cfg, evs, around)
	err = st.Write(ctx, func(tx *sql.Tx) error {
		var err error
		if rep.ConsensusResult, err = store.UpsertConsensus(tx, evs, now); err != nil {
			return err
		}
		if rep.Pruned, err = store.PruneConsensus(tx, store.ConsensusFF, from, to, now); err != nil {
			return err
		}
		if rep.Calendar, err = syncConsensusReleases(tx, cal, around, from, to); err != nil {
			return err
		}
		return store.SetFetchOK(tx, ConsensusFFState, to.Format(time.DateOnly), now)
	})
	if err != nil {
		return rep, fmt.Errorf("consensus ff: %w", err)
	}
	return rep, nil
}

// RunConsensusNasdaq stores Nasdaq's events of the days from..to (calendar
// days in UTC−5, inclusive). A failed day does not stop the others; the
// run fails if any day failed.
func RunConsensusNasdaq(ctx context.Context, cfg *config.Config, st *store.Store, c *ConsensusClients, from, to, now time.Time) (ConsensusReport, error) {
	var rep ConsensusReport
	var evs []model.ConsensusEvent
	var errs []error
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		day, err := c.Nasdaq.EconomicDay(ctx, cfg.Consensus.NasdaqURL, d, cfg.Consensus.CountryList())
		if err != nil {
			if ctx.Err() != nil {
				return rep, ctx.Err()
			}
			errs = append(errs, err)
			continue
		}
		evs = append(evs, day...)
	}
	rep.Events = len(evs)
	fetchErr := errors.Join(errs...)
	err := st.Write(ctx, func(tx *sql.Tx) error {
		var err error
		if rep.ConsensusResult, err = store.UpsertConsensus(tx, evs, now); err != nil {
			return err
		}
		if fetchErr != nil {
			return store.SetFetchError(tx, ConsensusNasdaqState, fetchErr, now)
		}
		return store.SetFetchOK(tx, ConsensusNasdaqState, to.Format(time.DateOnly), now)
	})
	if err != nil {
		return rep, fmt.Errorf("consensus nasdaq: %w", err)
	}
	if rep.Actuals, err = StoreNasdaqActuals(ctx, cfg, st, now); err != nil {
		return rep, fmt.Errorf("consensus nasdaq: %w", err)
	}
	if fetchErr != nil {
		return rep, fmt.Errorf("consensus nasdaq: %w", fetchErr)
	}
	return rep, nil
}

// actualsLookback: the stored Nasdaq events read for consensus.actuals on
// every run — two months, so a series is filled from the table even when
// the release fell outside the run's own days (first run after a deploy).
const actualsLookback = 62 * 24 * time.Hour

// StoreNasdaqActuals writes Nasdaq's actual values of the releases in
// consensus.actuals as observations nasdaq/<series> dated the first day of
// the release's month (D33): they complete a series whose source has not
// got that month yet. A later release of the same month (UMich final after
// preliminary) replaces the earlier one and is logged as a revision.
// Values with a unit other than none or % are skipped.
func StoreNasdaqActuals(ctx context.Context, cfg *config.Config, st *store.Store, now time.Time) (int, error) {
	if !cfg.Consensus.Enabled || len(cfg.Consensus.Actuals) == 0 {
		return 0, nil
	}
	rows, err := st.Consensus(ctx, now.Add(-actualsLookback), now.Add(24*time.Hour))
	if err != nil {
		return 0, err
	}
	et := time.FixedZone("UTC-5", -5*3600)
	byMonth := map[string]map[time.Time]float64{} // series → month → the latest release's value
	for _, r := range rows {
		a, ok := cfg.Consensus.ActualFor(r.Area, r.Title)
		if r.Source != store.ConsensusNasdaq || !ok || r.ActualValue == nil || (r.ActualValue.Unit != "" && r.ActualValue.Unit != "%") {
			continue
		}
		y, m, _ := r.ScheduledAt.In(et).Date()
		if byMonth[a.Series] == nil {
			byMonth[a.Series] = map[time.Time]float64{}
		}
		byMonth[a.Series][time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)] = r.ActualValue.V // rows are in time order
	}
	if len(byMonth) == 0 {
		return 0, nil
	}
	metas := map[string]store.SeriesMeta{}
	for id := range byMonth {
		m := store.SeriesMeta{Source: config.SourceNasdaq, SeriesID: id, Label: id + " (Nasdaq)", Frequency: "m"}
		if def, ok := cfg.ResolveSeries(id); ok {
			own, found, err := st.Meta(ctx, def.Source, id)
			if err != nil {
				return 0, err
			}
			if found {
				m.Label, m.Agent, m.Units = own.Label+" (Nasdaq)", own.Agent, own.Units
			}
		}
		metas[id] = m
	}
	n := 0
	err = st.Write(ctx, func(tx *sql.Tx) error {
		n = 0
		for id, months := range byMonth {
			if err := store.UpsertSeriesMeta(tx, metas[id]); err != nil {
				return err
			}
			var obs []model.Observation
			for d, v := range months {
				obs = append(obs, model.Observation{Date: d, Value: v})
			}
			slices.SortFunc(obs, func(a, b model.Observation) int { return a.Date.Compare(b.Date) })
			res, err := store.UpsertObservations(tx, config.SourceNasdaq, id, obs, now)
			if err != nil {
				return err
			}
			n += res.Inserted + res.Revised
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("nasdaq actuals: %w", err)
	}
	return n, nil
}

// NasdaqWindow is the default window of a Nasdaq run: the last
// consensus.nasdaq_days days up to today, in UTC−5.
func NasdaqWindow(cfg *config.Config, now time.Time) (from, to time.Time) {
	y, m, d := now.In(time.FixedZone("UTC-5", -5*3600)).Date()
	to = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return to.AddDate(0, 0, 1-cfg.Consensus.NasdaqDays), to
}

func recordFetchError(ctx context.Context, st *store.Store, key string, err error, now time.Time) {
	if ctx.Err() != nil {
		return
	}
	_ = st.Write(ctx, func(tx *sql.Tx) error { return store.SetFetchError(tx, key, err, now) })
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func maxTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
