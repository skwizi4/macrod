package export

import (
	"context"
	"sort"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/model"
	"macro-collector/internal/transform"
)

// Maturity wall of marketable Treasury debt (batch B22): the latest MSPD
// month end before the period end, what of it matures within 1/3/6/12
// months of the period end, and the heaviest weeks of the next 13.
const (
	maturityPeakWeeks = 13
	maturityPeaks     = 5
)

var maturityHorizons = []int{1, 3, 6, 12} // months

// maturityClasses are the columns, in order (store classes).
var maturityClasses = []string{"bills", "notes", "bonds", "tips", "frn"}

// MaturityBucket is what matures within Months of the period end.
type MaturityBucket struct {
	Months     int        `json:"months"`
	ByClass    []Quantity `json:"by_class"` // maturityClasses order, billions $
	Total      Quantity   `json:"total"`
	BillsShare Quantity   `json:"bills_share"` // %
}

// MaturityWeek is one of the heaviest weeks (Monday to Sunday).
type MaturityWeek struct {
	Monday  Day      `json:"monday"`
	Total   Quantity `json:"total"`
	Coupons Quantity `json:"coupons"` // all but bills
}

// MaturityWall is the subsection "Стена погашений" of §2.5.
type MaturityWall struct {
	RecordDate  Day              `json:"record_date"` // zero: no MSPD stored
	From        Day              `json:"from"`        // maturities after this day (the period end)
	Classes     []string         `json:"classes"`
	Outstanding Quantity         `json:"outstanding"` // marketable, unmatured at the record date
	Buckets     []MaturityBucket `json:"buckets"`
	Peaks       []MaturityWeek   `json:"peaks"`
}

// maturityWall is nil when the mspd dataset is not collected.
func (w *week) maturityWall(ctx context.Context) (*MaturityWall, error) {
	if _, ok := w.cfg.Treasury.Dataset(config.DatasetMSPD); !ok {
		return nil, nil
	}
	ms, err := w.st.Maturities(ctx, w.asOf)
	if err != nil {
		return nil, err
	}
	return buildMaturityWall(ms, w.asOf), nil
}

// buildMaturityWall computes the wall of one snapshot as of the day asOf:
// securities maturing on or before it are gone.
func buildMaturityWall(ms []model.Maturity, asOf time.Time) *MaturityWall {
	out := &MaturityWall{From: Day{asOf}, Classes: maturityClasses, Outstanding: qty(transform.Value{}, unitUSDBn),
		Buckets: []MaturityBucket{}, Peaks: []MaturityWeek{}}
	if len(ms) == 0 {
		return out
	}
	out.RecordDate = Day{ms[0].RecordDate}
	bn := func(v float64) Quantity { return qty(some(v/1000), unitUSDBn) }
	var all float64
	for _, m := range ms {
		all += m.AmountMn
	}
	out.Outstanding = bn(all)
	for _, h := range maturityHorizons {
		end := asOf.AddDate(0, h, 0)
		byClass := map[string]float64{}
		var total float64
		for _, m := range ms {
			if m.MaturityDate.After(asOf) && !m.MaturityDate.After(end) {
				byClass[m.Class] += m.AmountMn
				total += m.AmountMn
			}
		}
		b := MaturityBucket{Months: h, Total: bn(total)}
		for _, c := range maturityClasses {
			b.ByClass = append(b.ByClass, bn(byClass[c]))
		}
		if total > 0 {
			b.BillsShare = qty(some(byClass["bills"]/total*100), unitPercent)
		} else {
			b.BillsShare = qty(transform.Value{}, unitPercent)
		}
		out.Buckets = append(out.Buckets, b)
	}
	// Weeks Monday to Sunday, from the week after asOf's.
	start := asOf.AddDate(0, 0, 1)
	for start.Weekday() != time.Monday {
		start = start.AddDate(0, 0, 1)
	}
	type agg struct {
		monday         time.Time
		total, coupons float64
	}
	weeks := make([]agg, maturityPeakWeeks)
	for i := range weeks {
		weeks[i].monday = start.AddDate(0, 0, 7*i)
	}
	for _, m := range ms {
		if m.MaturityDate.Before(start) {
			continue
		}
		i := int(m.MaturityDate.Sub(start).Hours() / 24 / 7)
		if i >= maturityPeakWeeks {
			continue
		}
		weeks[i].total += m.AmountMn
		if m.Class != "bills" {
			weeks[i].coupons += m.AmountMn
		}
	}
	sort.SliceStable(weeks, func(i, j int) bool { return weeks[i].total > weeks[j].total })
	weeks = weeks[:maturityPeaks]
	sort.Slice(weeks, func(i, j int) bool { return weeks[i].monday.Before(weeks[j].monday) })
	for _, x := range weeks {
		if x.total == 0 {
			continue
		}
		out.Peaks = append(out.Peaks, MaturityWeek{Monday: Day{x.monday}, Total: bn(x.total), Coupons: bn(x.coupons)})
	}
	return out
}
