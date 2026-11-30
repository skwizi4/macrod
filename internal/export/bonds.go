package export

import (
	"context"
	"fmt"
	"slices"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/model"
	"macro-collector/internal/sources/finanzagentur"
	"macro-collector/internal/transform"
)

// BondAuction is an auction of government bonds of the period (Bund:
// Finanzagentur). BTCDev and YieldDev are against the mean of the previous
// AuctionWindow auctions of the same security and tenor.
type BondAuction struct {
	Date      Day      `json:"date"`
	Security  string   `json:"security"`
	Term      string   `json:"term"`
	ISIN      string   `json:"isin"`
	Reopening bool     `json:"reopening"`
	MultiISIN bool     `json:"multi_isin"`
	Coupon    Quantity `json:"coupon"`
	Offered   Quantity `json:"offered"`
	Bids      Quantity `json:"bids"`
	Allotted  Quantity `json:"allotted"`
	Retention Quantity `json:"retention"`
	Yield     Quantity `json:"yield"`
	YieldDev  Quantity `json:"yield_dev"`
	BTC       Quantity `json:"btc"`
	BTCDev    Quantity `json:"btc_dev"`
	Previous  int      `json:"previous"` // auctions behind the deviations
	// Undersubscribed: the bids fell short of the amount offered (EA9).
	Undersubscribed bool `json:"undersubscribed"`
}

// BondNext is a planned auction of the next week, its time in the region's
// zone.
type BondNext struct {
	At   time.Time `json:"at"`
	Name string    `json:"name"`
	ISIN string    `json:"isin"`
}

// BondsReport is <region>/fiscal_bonds/current_week.md: the curve, the
// spreads, the monthly yields, debt and deficit, the auctions.
type BondsReport struct {
	Header        Header        `json:"header"`
	Released      []ReleaseRow  `json:"released"`
	Curve         []ChangesRow  `json:"curve"`
	Spreads       []ChangesRow  `json:"spreads"`
	Monthly       []ChangesRow  `json:"monthly"`
	Debt          []ChangesRow  `json:"debt"`
	Formulas      []FormulaNote `json:"formulas"`
	AuctionWindow int           `json:"auction_window"`
	Auctions      []BondAuction `json:"auctions"`
	Next          []BondNext    `json:"next"`
	// Supply is section 2.6 (batch B18): the quarter's auction plan against
	// the auctions held, the year's borrowing and the Federal debt; nil
	// for a region without the Finance Agency's data.
	Supply  *BundSupply    `json:"supply,omitempty"`
	Missing MissingSection `json:"missing"`
}

// BundSupply is the supply of German Federal securities: the plan of the
// quarter (the issuance outlook) and the volume of the auctions held in it
// so far, by market; the sums since the start of the year and the debt by
// maturity and instrument (the debt statistics).
type BundSupply struct {
	Quarter     string        `json:"quarter"` // "Q4 2026"; "" without a plan of the current quarter
	Plan        Quantity      `json:"plan"`    // capital market: Schatz, Bobl, Bund
	Held        Quantity      `json:"held"`
	Left        Quantity      `json:"left"`
	PlanBubill  Quantity      `json:"plan_bubill"`
	HeldBubill  Quantity      `json:"held_bubill"`
	LeftBubill  Quantity      `json:"left_bubill"`
	HeldThrough Day           `json:"held_through"` // the last day counted
	Flows       []BundFlowRow `json:"flows"`
	Debt        []BundDebtRow `json:"debt"`
}

// BundFlowRow is a sum since the start of the year: its level, the month's
// own amount and the change on the same months of last year.
type BundFlowRow struct {
	Metric
	YTD   Quantity `json:"ytd"`
	Month Quantity `json:"month"`
	YoY   Quantity `json:"yoy"`
}

// BundDebtRow is a stock of the debt: level, change on the month, YoY.
type BundDebtRow struct {
	Metric
	Level Quantity `json:"level"`
	Diff  Quantity `json:"diff"`
	YoY   Quantity `json:"yoy"`
}

// bondsAuctions reports whether the region's bond auctions are loaded here.
func (w *week) bondsAuctions() bool {
	f := w.cfg.Finanzagentur
	return f.Enabled && w.cfg.RegionOfTag(f.Agent) == w.region.ID
}

func (w *week) bonds(ctx context.Context) (string, error) {
	tables := map[string][]view{}
	var ids []string
	for _, t := range []string{"curve", "spreads", "monthly", "debt"} {
		vs, err := w.seriesList(ctx, w.table(t))
		if err != nil {
			return "", err
		}
		tables[t] = vs
		ids = append(ids, w.table(t)...)
	}
	sources := w.seriesSources(ids)
	if w.bondsAuctions() {
		sources = append(sources, finanzagentur.Source)
	}
	sources = w.sourcesWithTexts(sources...)
	all := concat(tables["curve"], tables["spreads"], tables["monthly"], tables["debt"])
	m := BondsReport{Header: w.newHeader("", w.title(), sources, staleIDs(all), w.from, w.to),
		Curve: changesRows(tables["curve"]), Spreads: changesRows(tables["spreads"]), Monthly: changesRows(tables["monthly"]), Debt: changesRows(tables["debt"]),
		Formulas: w.formulaNotes(tables["curve"], tables["spreads"], tables["monthly"], tables["debt"]), AuctionWindow: transform.AuctionWindow, Auctions: []BondAuction{}, Next: []BondNext{}}
	var err error
	if m.Released, err = w.releasedRows(ctx, all); err != nil {
		return "", err
	}
	if w.bondsAuctions() {
		if m.Auctions, err = w.bondAuctions(ctx); err != nil {
			return "", err
		}
		if m.Next, err = w.bondNext(ctx); err != nil {
			return "", err
		}
		if m.Supply, err = w.bundSupply(ctx); err != nil {
			return "", err
		}
		if m.Supply != nil {
			all = concat(all, w.supplyViews)
		}
	}
	if m.Missing, err = w.missingSection(ctx, all, sources); err != nil {
		return "", err
	}
	return w.report(w.path(), config.ReportBonds, &m)
}

// bondAuctions are the auctions with results held in the period (days in
// the region's zone).
func (w *week) bondAuctions(ctx context.Context) ([]BondAuction, error) {
	f, t := w.from.In(w.et), w.to.In(w.et)
	first := time.Date(f.Year(), f.Month(), f.Day(), 0, 0, 0, 0, time.UTC)
	last := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	as, err := w.st.AuctionsOf(ctx, finanzagentur.Source, first, last)
	if err != nil {
		return nil, err
	}
	out := []BondAuction{}
	for _, a := range as {
		if !a.HasResults() {
			continue
		}
		prev, err := w.st.AuctionsBeforeOf(ctx, finanzagentur.Source, a.Tenor, a.Kind, a.AuctionDate, transform.AuctionWindow)
		if err != nil {
			return nil, err
		}
		bn := func(n model.Num) Quantity { return qty(transform.Value{V: n.V / 1e9, OK: n.OK}, unitEURBn) }
		r := BondAuction{Date: Day{a.AuctionDate}, Security: a.Kind, Term: a.Term, ISIN: a.CUSIP, Reopening: a.Reopening,
			MultiISIN: a.Process == finanzagentur.ProcessMultiISIN, Coupon: numQty(a.Coupon, unitPercent),
			Offered: bn(a.OfferingAmt), Bids: bn(a.BidsAmt), Allotted: bn(a.TotalAccepted), Retention: bn(a.Retention),
			Yield: numQty(a.AvgYield, unitPercent), BTC: numQty(a.BidToCover, unitRatio),
			YieldDev: qty(transform.Value{}, unitBP), BTCDev: qty(transform.Value{}, unitRatio), Previous: len(prev),
			Undersubscribed: a.BidsAmt.OK && a.OfferingAmt.OK && a.BidsAmt.V < a.OfferingAmt.V}
		var btc, yld float64
		var nb, ny int
		for _, p := range prev {
			if p.BidToCover.OK {
				btc, nb = btc+p.BidToCover.V, nb+1
			}
			if p.AvgYield.OK {
				yld, ny = yld+p.AvgYield.V, ny+1
			}
		}
		if nb > 0 && a.BidToCover.OK {
			r.BTCDev = qty(some(a.BidToCover.V-btc/float64(nb)), unitRatio)
		}
		if ny > 0 && a.AvgYield.OK {
			r.YieldDev = qty(some((a.AvgYield.V-yld/float64(ny))*100), unitBP)
		}
		out = append(out, r)
	}
	return out, nil
}

// bondNext are the planned auctions of the next seven days.
func (w *week) bondNext(ctx context.Context) ([]BondNext, error) {
	evs, err := w.releasesBetween(ctx, w.to, w.to.AddDate(0, 0, 7))
	if err != nil {
		return nil, err
	}
	out := []BondNext{}
	for _, e := range evs {
		if e.Source == finanzagentur.SourceAuction && e.Status != model.StatusRescheduled {
			out = append(out, BondNext{At: e.ScheduledAt.In(w.et), Name: e.Name, ISIN: e.Related.CUSIP})
		}
	}
	slices.SortStableFunc(out, func(a, b BondNext) int { return a.At.Compare(b.At) })
	return out, nil
}

// eurBillions is an amount in billions of euros, as billions writes dollars.
func eurBillions(v transform.Value) string {
	if !v.OK {
		return dash
	}
	return billionsNum(v, false) + " млрд €"
}

// bondKind words how an auction was placed: "новый", "доразм.", and
// "несколько ISIN" for a multi-ISIN auction.
func bondKind(a BondAuction) string {
	s := "новый"
	if a.Reopening {
		s = "доразм."
	}
	if a.MultiISIN {
		s += ", несколько ISIN"
	}
	return s
}

// auctionBids is the bids cell, flagged when they fell short of the plan.
func auctionBids(a BondAuction) string {
	s := eurBillions(a.Bids.val())
	if a.Undersubscribed {
		s += " · недоподписан"
	}
	return s
}

// bundSupply is section 2.6, nil when the region's config has neither the
// flows nor the debt table and no plan is stored.
func (w *week) bundSupply(ctx context.Context) (*BundSupply, error) {
	flows, err := w.seriesList(ctx, w.table("bund_flows"))
	if err != nil {
		return nil, err
	}
	debt, err := w.seriesList(ctx, w.table("bund_debt"))
	if err != nil {
		return nil, err
	}
	w.supplyViews = concat(flows, debt)
	s := &BundSupply{Flows: []BundFlowRow{}, Debt: []BundDebtRow{}}
	for _, v := range flows {
		s.Flows = append(s.Flows, BundFlowRow{Metric: metricOf(v), YTD: levelQty(v), Month: qty(v.get(transform.YTDFlow), v.Kind.changeUnit()), YoY: pctQty(v, transform.YoY)})
	}
	for _, v := range debt {
		s.Debt = append(s.Debt, BundDebtRow{Metric: metricOf(v), Level: levelQty(v), Diff: qty(v.get(transform.Diff), v.Kind.changeUnit()), YoY: pctQty(v, transform.YoY)})
	}
	if err := w.auctionPlan(ctx, s); err != nil {
		return nil, err
	}
	if s.Quarter == "" && len(flows) == 0 && len(debt) == 0 {
		return nil, nil
	}
	return s, nil
}

// auctionPlan fills the plan of the quarter of the period's end and the
// auctions held in it up to that day (their volume, retention included,
// as the plan states it).
func (w *week) auctionPlan(ctx context.Context, s *BundSupply) error {
	end := w.to.In(w.et)
	q := time.Date(end.Year(), time.Month((int(end.Month())-1)/3*3+1), 1, 0, 0, 0, 0, time.UTC)
	plan := func(id string) (float64, bool, error) {
		obs, err := w.st.Observations(ctx, finanzagentur.Source, id, q)
		if err != nil || len(obs) == 0 || !obs[0].Date.Equal(q) {
			return 0, false, err
		}
		return obs[0].Value / 1000, true, nil // millions → billions
	}
	capital, ok, err := plan(finanzagentur.SeriesAuctionPlanQ)
	if err != nil || !ok {
		return err
	}
	bubill, okB, err := plan(finanzagentur.SeriesAuctionPlanQBubill)
	if err != nil {
		return err
	}
	last := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC)
	as, err := w.st.AuctionsOf(ctx, finanzagentur.Source, q, last)
	if err != nil {
		return err
	}
	var held, heldB float64
	for _, a := range as {
		if !a.OfferingAmt.OK {
			continue
		}
		switch a.Kind {
		case "Bubill":
			heldB += a.OfferingAmt.V / 1e9
		case "Green":
		default:
			held += a.OfferingAmt.V / 1e9
		}
	}
	bn := func(v float64) Quantity { return qty(some(v), unitEURBn) }
	s.Quarter = fmt.Sprintf("Q%d %d", (int(q.Month())-1)/3+1, q.Year())
	s.Plan, s.Held, s.Left = bn(capital), bn(held), bn(capital-held)
	s.HeldThrough = Day{last}
	if okB {
		s.PlanBubill, s.HeldBubill, s.LeftBubill = bn(bubill), bn(heldB), bn(bubill-heldB)
	} else {
		s.PlanBubill, s.HeldBubill, s.LeftBubill = qty(transform.Value{}, unitEURBn), qty(transform.Value{}, unitEURBn), qty(transform.Value{}, unitEURBn)
	}
	return nil
}
