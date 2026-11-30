package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"macro-collector/internal/model"
)

// ReplaceMaturities writes the MSPD snapshots inside tx: each record date
// present in ms replaces what was stored for it (a statement is final, but
// a re-run must not leave a stale class). Returns the rows written.
func ReplaceMaturities(tx *sql.Tx, ms []model.Maturity, now time.Time) (int, error) {
	done := map[time.Time]bool{}
	for _, m := range ms {
		if done[m.RecordDate] {
			continue
		}
		done[m.RecordDate] = true
		if _, err := tx.Exec(`DELETE FROM ust_maturities WHERE record_date = ?`, formatDate(m.RecordDate)); err != nil {
			return 0, fmt.Errorf("maturities %s: %w", formatDate(m.RecordDate), err)
		}
	}
	for _, m := range ms {
		if _, err := tx.Exec(`INSERT INTO ust_maturities (record_date, maturity_date, class, amount_mn, fetched_at)
			VALUES (?, ?, ?, ?, ?)`,
			formatDate(m.RecordDate), formatDate(m.MaturityDate), m.Class, m.AmountMn, formatTS(now)); err != nil {
			return 0, fmt.Errorf("maturity %s %s %s: %w", formatDate(m.RecordDate), formatDate(m.MaturityDate), m.Class, err)
		}
	}
	return len(ms), nil
}

// LastMaturityRecord is the latest MSPD record date stored; ok is false if
// none.
func (s *Store) LastMaturityRecord(ctx context.Context) (time.Time, bool, error) {
	var d sql.NullString
	if err := s.read.QueryRowContext(ctx, `SELECT max(record_date) FROM ust_maturities`).Scan(&d); err != nil {
		return time.Time{}, false, fmt.Errorf("last maturity record: %w", err)
	}
	if !d.Valid {
		return time.Time{}, false, nil
	}
	t, err := parseDate(d.String)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("last maturity record: %w", err)
	}
	return t, true, nil
}

// Maturities is the latest MSPD snapshot with record_date <= asOf, by
// maturity day and class; nil when there is none.
func (s *Store) Maturities(ctx context.Context, asOf time.Time) ([]model.Maturity, error) {
	rows, err := s.read.QueryContext(ctx, `SELECT record_date, maturity_date, class, amount_mn FROM ust_maturities
		WHERE record_date = (SELECT max(record_date) FROM ust_maturities WHERE record_date <= ?)
		ORDER BY maturity_date, class`, formatDate(asOf))
	if err != nil {
		return nil, fmt.Errorf("maturities: %w", err)
	}
	defer rows.Close()
	var out []model.Maturity
	for rows.Next() {
		var m model.Maturity
		if err := rows.Scan(&m.RecordDate, &m.MaturityDate, &m.Class, &m.AmountMn); err != nil {
			return nil, fmt.Errorf("maturities scan: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
