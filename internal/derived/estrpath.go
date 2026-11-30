package derived

import (
	"math"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/model"
	"macro-collector/internal/transform"
)

// The ECB rate path from the CME three-month €STR futures (batch B7, LOOKUP
// B4): one row per quarterly contract, read at the latest price of any of
// them. A contract prices €STR compounded over its reference period, so
//
//	implied €STR = 100 − price
//	implied DFR  = implied €STR − (€STR − DFR now)
//	Δ, b.p.      = (implied DFR − DFR now) × 100 = (implied €STR − €STR now) × 100
//	steps        = Δ / 25
//
// The €STR − DFR spread is taken out once, in the implied DFR only.
// Contracts without a price (far quarters, days without trades) have no
// values; the CME contract is thin (the market is Eurex), so the path is a
// rough guide.

// EstrPathInput is what ComputeEstrPath reads.
type EstrPathInput struct {
	AsOf      time.Time // calendar day of the data (UTC midnight)
	Contracts []config.EstrContract
	Meetings  []time.Time                    // ECB decision days
	Prices    map[string][]model.Observation // by symbol, ascending
	ESTR, DFR []model.Observation
}

// EstrPathRow is one contract.
type EstrPathRow struct {
	Contract    config.EstrContract
	Meetings    []time.Time     // ECB decisions within the reference period
	Price       transform.Value // at PriceDate
	ImpliedEstr transform.Value // %
	ImpliedDFR  transform.Value // %
	DeltaBP     transform.Value // implied DFR − DFR now, b.p.
	Steps       transform.Value // DeltaBP / 25: positive = hikes
}

// EstrPath is the ECB path as of a day.
type EstrPath struct {
	AsOf      time.Time
	PriceDate time.Time // the latest price of any contract; zero if none
	ESTR, DFR transform.Value
	SpreadBP  transform.Value // (€STR − DFR) × 100 now
	Rows      []EstrPathRow
}

// ComputeEstrPath builds the path as of in.AsOf.
func ComputeEstrPath(in EstrPathInput) EstrPath {
	asOf := model.Day(in.AsOf)
	p := EstrPath{AsOf: asOf}
	for _, c := range in.Contracts {
		if obs := in.Prices[c.Symbol]; len(obs) > 0 {
			if _, d := valueDateAt(obs, asOf); d.After(p.PriceDate) {
				p.PriceDate = d
			}
		}
	}
	// €STR and DFR of the prices' day: one day for the whole table (€STR is
	// published the next business day, valueAt takes the last one known).
	day := asOf
	if !p.PriceDate.IsZero() {
		day = p.PriceDate
	}
	p.ESTR, p.DFR = valueAt(in.ESTR, day), valueAt(in.DFR, day)
	if p.ESTR.OK && p.DFR.OK {
		p.SpreadBP = transform.Value{V: (p.ESTR.V - p.DFR.V) * 100, OK: true}
	}
	for _, c := range in.Contracts {
		r := EstrPathRow{Contract: c}
		for _, m := range in.Meetings {
			if d := model.Day(m); !d.Before(c.Start) && d.Before(c.End) {
				r.Meetings = append(r.Meetings, d)
			}
		}
		if !p.PriceDate.IsZero() {
			// The price of PriceDate only: rows read on one day.
			if v, d := valueDateAt(in.Prices[c.Symbol], p.PriceDate); v.OK && d.Equal(p.PriceDate) && v.V > 0 && !math.IsNaN(v.V) {
				r.Price = v
				r.ImpliedEstr = transform.Value{V: 100 - v.V, OK: true}
				if p.SpreadBP.OK && p.DFR.OK {
					r.ImpliedDFR = transform.Value{V: r.ImpliedEstr.V - p.SpreadBP.V/100, OK: true}
					r.DeltaBP = transform.Value{V: (r.ImpliedDFR.V - p.DFR.V) * 100, OK: true}
					r.Steps = transform.Value{V: r.DeltaBP.V / cutBP, OK: true}
				}
			}
		}
		p.Rows = append(p.Rows, r)
	}
	return p
}
