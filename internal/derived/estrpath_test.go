package derived

import (
	"math"
	"testing"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/model"
)

// Prices of 2026-11-23 (LOOKUP B4): €STR 2.443, DFR 2.50 (spread −5.7
// b.p.). U26 has no quote, Z26 97.3125 → €STR 2.6875 → DFR 2.7445 →
// +24.45 b.p. ≈ one hike; the spread is taken out once.
func TestComputeEstrPath(t *testing.T) {
	f := config.EstrFutures{SymbolFormat: "ESR{month}{yy}.CME", QuartersAhead: 4}
	asOf := dt("2026-11-23")
	cs := f.Contracts(asOf)
	obs := func(v float64) []model.Observation { return []model.Observation{{Date: asOf, Value: v}} }
	in := EstrPathInput{
		AsOf: asOf, Contracts: cs,
		Meetings: []time.Time{dt("2026-12-17"), dt("2027-02-04"), dt("2027-03-18")},
		Prices: map[string][]model.Observation{
			"ESRZ26.CME": obs(97.3125),
			"ESRH27.CME": obs(97.1225),
			"ESRM27.CME": {{Date: asOf.AddDate(0, 0, -3), Value: 97.0}}, // an older quote: not this day's
		},
		ESTR: obs(2.443), DFR: obs(2.50),
	}
	p := ComputeEstrPath(in)
	if !p.PriceDate.Equal(asOf) || math.Abs(p.SpreadBP.V+5.7) > 1e-9 {
		t.Fatalf("price date %v spread %v", p.PriceDate, p.SpreadBP)
	}
	if len(p.Rows) != 4 || p.Rows[0].Contract.Symbol != "ESRU26.CME" || p.Rows[0].Price.OK {
		t.Fatalf("rows %+v", p.Rows)
	}
	z := p.Rows[1]
	if z.Contract.Symbol != "ESRZ26.CME" || math.Abs(z.ImpliedEstr.V-2.6875) > 1e-9 || math.Abs(z.ImpliedDFR.V-2.7445) > 1e-9 ||
		math.Abs(z.DeltaBP.V-24.45) > 1e-9 || math.Abs(z.Steps.V-0.978) > 1e-9 {
		t.Errorf("Z26 %+v", z)
	}
	// Δ vs DFR equals Δ vs €STR: the spread is not counted twice.
	if d := (z.ImpliedEstr.V - 2.443) * 100; math.Abs(d-z.DeltaBP.V) > 1e-9 {
		t.Errorf("Δ %v vs %v", z.DeltaBP.V, d)
	}
	// Z26 runs 16.12.26 – 17.03.27 (out): the 18.03 meeting is in H27.
	if len(z.Meetings) != 2 || !z.Meetings[0].Equal(dt("2026-12-17")) || !z.Meetings[1].Equal(dt("2027-02-04")) {
		t.Errorf("Z26 meetings %v", z.Meetings)
	}
	if p.Rows[3].Price.OK {
		t.Errorf("M27 with an older quote has a price: %+v", p.Rows[3])
	}
	// No prices at all: rows without values, no panic.
	in.Prices = nil
	if q := ComputeEstrPath(in); !q.PriceDate.IsZero() || len(q.Rows) != 4 || q.Rows[1].DeltaBP.OK {
		t.Errorf("no prices: %+v", q)
	}
	// No €STR: implied €STR still, no DFR or Δ.
	in.Prices = map[string][]model.Observation{"ESRZ26.CME": obs(97.3125)}
	in.ESTR = nil
	if q := ComputeEstrPath(in); !q.Rows[1].ImpliedEstr.OK || q.Rows[1].ImpliedDFR.OK || q.Rows[1].Steps.OK {
		t.Errorf("no €STR: %+v", q.Rows[1])
	}
}
