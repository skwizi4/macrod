package export

import (
	"context"
	"math"
	"strings"
	"time"

	"macro-collector/internal/derived"
	"macro-collector/internal/model"
	"macro-collector/internal/sources/ecbtexts"
	"macro-collector/internal/transform"
)

// ECBPathReport is the table «Ожидания по ставке ЕЦБ» of EU Monetary
// (batch B7): the CME three-month €STR futures (derived.ComputeEstrPath)
// and, separately, the AAA curve's instantaneous forwards (rows of the
// table fed). Empty Rows: the futures are not configured for the region.
type ECBPathReport struct {
	PriceDate Day          `json:"price_date"`
	ESTR      Quantity     `json:"estr"`
	DFR       Quantity     `json:"dfr"`
	SpreadBP  Quantity     `json:"spread_bp"` // (€STR − DFR) × 100
	Rows      []ECBPathRow `json:"rows"`
}

// ECBPathRow is one contract.
type ECBPathRow struct {
	Symbol      string   `json:"symbol"`
	Start       Day      `json:"start"`
	End         Day      `json:"end"` // excluded
	Meetings    []Day    `json:"meetings"`
	Price       Quantity `json:"price"`
	ImpliedEstr Quantity `json:"implied_estr"`
	ImpliedDFR  Quantity `json:"implied_dfr"`
	DeltaBP     Quantity `json:"delta_bp"`
	Steps       Quantity `json:"steps"` // positive = hikes of 25 b.p.
}

// ecbPath computes the ECB path as of the period end; an empty report when
// the €STR futures are not the region's.
func (w *week) ecbPath(ctx context.Context) (ECBPathReport, error) {
	none := transform.Value{}
	rep := ECBPathReport{Rows: []ECBPathRow{}, ESTR: qty(none, unitPercent), DFR: qty(none, unitPercent), SpreadBP: qty(none, unitBP)}
	y := &w.cfg.Yahoo
	if !y.EstrFuturesIn(w.region.ID) {
		return rep, nil
	}
	contracts := y.EstrFutures.Contracts(w.asOf)
	evs, err := w.st.Releases(ctx, w.asOf.AddDate(0, 0, -7), w.asOf.AddDate(0, 0, 31*(3*len(contracts)+4)))
	if err != nil {
		return rep, err
	}
	var meetings []time.Time
	for _, e := range evs {
		if e.Source == ecbtexts.SourceMeeting && e.Name == ecbtexts.NameDecision && e.Status != model.StatusRescheduled {
			meetings = append(meetings, e.ScheduledAt.In(w.loc))
		}
	}
	since := w.asOf.AddDate(0, 0, -30)
	in := derived.EstrPathInput{AsOf: w.asOf, Contracts: contracts, Meetings: meetings, Prices: map[string][]model.Observation{}}
	for _, c := range contracts {
		if in.Prices[c.Symbol], err = w.observations(ctx, "yahoo", c.Symbol, since); err != nil {
			return rep, err
		}
	}
	if in.ESTR, err = w.observations(ctx, "ecb", "ESTR", since); err != nil {
		return rep, err
	}
	if in.DFR, err = w.observations(ctx, "ecb", "ECB_DFR", since); err != nil {
		return rep, err
	}
	p := derived.ComputeEstrPath(in)
	rep.PriceDate = Day{p.PriceDate}
	rep.ESTR, rep.DFR, rep.SpreadBP = qty(p.ESTR, unitPercent), qty(p.DFR, unitPercent), qty(p.SpreadBP, unitBP)
	for _, r := range p.Rows {
		row := ECBPathRow{Symbol: r.Contract.Symbol, Start: Day{r.Contract.Start}, End: Day{r.Contract.End}, Meetings: []Day{},
			Price: qty(r.Price, unitIndex), ImpliedEstr: qty(r.ImpliedEstr, unitPercent), ImpliedDFR: qty(r.ImpliedDFR, unitPercent),
			DeltaBP: qty(r.DeltaBP, unitBP), Steps: qty(r.Steps, unitMoves)}
		for _, m := range r.Meetings {
			row.Meetings = append(row.Meetings, Day{m})
		}
		rep.Rows = append(rep.Rows, row)
	}
	return rep, nil
}

// ecbMeetingsCell lists the decision days of a period: "17.12, 04.02".
func ecbMeetingsCell(ds []Day) string {
	if len(ds) == 0 {
		return dash
	}
	parts := make([]string, len(ds))
	for i, d := range ds {
		parts[i] = d.Format("02.01")
	}
	return strings.Join(parts, ", ")
}

// ecbSteps words the number of 25 b.p. moves priced: "+1.0 (повышение)".
func ecbSteps(v transform.Value) string {
	if !v.OK {
		return dash
	}
	s := num(math.Abs(v.V), 1, false)
	switch {
	case math.Abs(v.V) < 0.05:
		return "0"
	case v.V > 0:
		return "+" + s + " (повышения)"
	}
	return "−" + s + " (снижения)"
}
