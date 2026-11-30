package store

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"macro-collector/internal/model"
)

func TestMaturities(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	write := func(ms []model.Maturity) {
		t.Helper()
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := ReplaceMaturities(tx, ms, time.Now())
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok, err := s.LastMaturityRecord(ctx); ok || err != nil {
		t.Fatalf("empty: ok=%v err=%v", ok, err)
	}
	sep := d("2026-09-30")
	oct := d("2026-10-31")
	write([]model.Maturity{
		{RecordDate: sep, MaturityDate: d("2026-11-15"), Class: "notes", AmountMn: 1},
		{RecordDate: oct, MaturityDate: d("2026-11-15"), Class: "notes", AmountMn: 5},
		{RecordDate: oct, MaturityDate: d("2026-11-19"), Class: "bills", AmountMn: 7},
	})
	// A re-run of October replaces it whole.
	write([]model.Maturity{
		{RecordDate: oct, MaturityDate: d("2026-11-15"), Class: "notes", AmountMn: 6},
	})
	last, ok, err := s.LastMaturityRecord(ctx)
	if err != nil || !ok || !last.Equal(oct) {
		t.Errorf("last = %v %v %v", last, ok, err)
	}
	ms, err := s.Maturities(ctx, d("2026-11-27"))
	if err != nil || len(ms) != 1 || ms[0].AmountMn != 6 || !ms[0].RecordDate.Equal(oct) {
		t.Errorf("maturities = %+v, %v", ms, err)
	}
	ms, err = s.Maturities(ctx, d("2026-10-15"))
	if err != nil || len(ms) != 1 || ms[0].AmountMn != 1 {
		t.Errorf("as of mid-October = %+v, %v", ms, err)
	}
	if ms, err := s.Maturities(ctx, d("2026-01-01")); err != nil || ms != nil {
		t.Errorf("before any = %+v, %v", ms, err)
	}
}
