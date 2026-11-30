package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"macro-collector/internal/consensus"
	"macro-collector/internal/model"
)

// Consensus sources.
const (
	ConsensusFF     = "ff"
	ConsensusNasdaq = "nasdaq"
)

// ConsensusRow is a stored consensus event with its parsed values.
type ConsensusRow struct {
	model.ConsensusEvent
	ForecastValue *consensus.Value // nil: no forecast
	ActualValue   *consensus.Value // nil: no actual
	FirstSeen     time.Time
	LastSeen      time.Time
}

// ConsensusResult counts what UpsertConsensus did.
type ConsensusResult struct {
	Inserted, Updated, Frozen int
}

// UpsertConsensus stores a read of a consensus calendar. A Forex Factory
// event whose release time has passed is frozen: its stored forecast is
// the last snapshot before the release and is not overwritten (D31).
// Nasdaq events are always refreshed: the actual value comes after the
// release and history may be loaded later.
func UpsertConsensus(tx *sql.Tx, evs []model.ConsensusEvent, now time.Time) (ConsensusResult, error) {
	var res ConsensusResult
	for _, e := range evs {
		at := formatSched(e.ScheduledAt)
		var seen string
		err := tx.QueryRow(`SELECT first_seen FROM consensus WHERE source = ? AND area = ? AND title = ? AND scheduled_at = ?`,
			e.Source, e.Area, e.Title, at).Scan(&seen)
		exists := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return res, fmt.Errorf("consensus %s %s %s: %w", e.Source, e.Area, e.Title, err)
		}
		if exists && e.Source == ConsensusFF && !now.Before(e.ScheduledAt) {
			res.Frozen++
			continue
		}
		fv, fok := consensus.Parse(e.Forecast)
		av, aok := consensus.Parse(e.Actual)
		unit := ""
		switch {
		case fok:
			unit = fv.Unit
		case aok:
			unit = av.Unit
		}
		args := []any{e.Impact, e.Forecast, e.Previous, e.Actual, nullValue(fv, fok), nullValue(av, aok), unit, formatTS(now)}
		if exists {
			_, err = tx.Exec(`UPDATE consensus SET impact = ?, forecast = ?, previous = ?, actual = ?, forecast_value = ?, actual_value = ?, unit = ?, last_seen = ?
				WHERE source = ? AND area = ? AND title = ? AND scheduled_at = ?`, append(args, e.Source, e.Area, e.Title, at)...)
			res.Updated++
		} else {
			_, err = tx.Exec(`INSERT INTO consensus (impact, forecast, previous, actual, forecast_value, actual_value, unit, last_seen, source, area, title, scheduled_at, first_seen)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, append(args, e.Source, e.Area, e.Title, at, formatTS(now))...)
			res.Inserted++
		}
		if err != nil {
			return res, fmt.Errorf("consensus %s %s %s: %w", e.Source, e.Area, e.Title, err)
		}
	}
	return res, nil
}

func nullValue(v consensus.Value, ok bool) any {
	if !ok {
		return nil
	}
	return v.V
}

// PruneConsensus removes the future events of source in [from, to] that
// the latest read (at now) no longer lists: moved or cancelled.
func PruneConsensus(tx *sql.Tx, source string, from, to, now time.Time) (int, error) {
	r, err := tx.Exec(`DELETE FROM consensus WHERE source = ? AND scheduled_at >= ? AND scheduled_at <= ? AND scheduled_at > ? AND last_seen < ?`,
		source, formatSched(from), formatSched(to), formatSched(now), formatTS(now))
	if err != nil {
		return 0, fmt.Errorf("prune consensus %s: %w", source, err)
	}
	n, err := r.RowsAffected()
	return int(n), err
}

// Consensus are the stored events of both sources in [from, to), by time.
func (s *Store) Consensus(ctx context.Context, from, to time.Time) ([]ConsensusRow, error) {
	rows, err := s.read.QueryContext(ctx, `SELECT source, area, title, scheduled_at, impact, forecast, previous, actual, first_seen, last_seen
		FROM consensus WHERE scheduled_at >= ? AND scheduled_at < ? ORDER BY scheduled_at, source, area, title`,
		formatSchedBound(from), formatSchedBound(to))
	if err != nil {
		return nil, fmt.Errorf("consensus: %w", err)
	}
	defer rows.Close()
	var out []ConsensusRow
	for rows.Next() {
		var r ConsensusRow
		var at, first, last string
		if err := rows.Scan(&r.Source, &r.Area, &r.Title, &at, &r.Impact, &r.Forecast, &r.Previous, &r.Actual, &first, &last); err != nil {
			return nil, fmt.Errorf("consensus: %w", err)
		}
		if r.ScheduledAt, err = time.Parse(time.RFC3339, at); err != nil {
			return nil, fmt.Errorf("consensus time %q: %w", at, err)
		}
		if r.FirstSeen, err = parseTS(first); err != nil {
			return nil, fmt.Errorf("consensus: %w", err)
		}
		if r.LastSeen, err = parseTS(last); err != nil {
			return nil, fmt.Errorf("consensus: %w", err)
		}
		if v, ok := consensus.Parse(r.Forecast); ok {
			r.ForecastValue = &v
		}
		if v, ok := consensus.Parse(r.Actual); ok {
			r.ActualValue = &v
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
