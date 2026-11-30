package export

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/model"
	"macro-collector/internal/sources/cboe"
	"macro-collector/internal/sources/cftc"
	"macro-collector/internal/sources/ecbtexts"
	"macro-collector/internal/sources/fedtexts"
	"macro-collector/internal/sources/finanzagentur"
	"macro-collector/internal/sources/nasdaq"
	"macro-collector/internal/sources/treasury"
	"macro-collector/internal/transform"
)

// The master files of a region (§12.5, DATA_MAP USA MASTER, examples/usa_master_*.md).

// market loads a market row: a Yahoo symbol (with FRED fallback) or a
// series of another source.
func (w *week) market(ctx context.Context, id string) (view, error) {
	return w.resolve(ctx, id)
}

// changeQty is Δ1w/Δ4w of a market row in its unit.
func changeQty(v view, code string) Quantity {
	if v.Source != "fred" && v.Relative || v.Source == "fred" && v.Kind != kindRate && slices.Contains(v.Flags, flagFallback) {
		return pctQty(v, code)
	}
	return qty(v.get(code), v.Kind.changeUnit())
}

// marketChange writes a change of a market row; rates state their unit.
func marketChange(k kind, q Quantity) string {
	if s, ok := q.blank(); ok {
		return s
	}
	switch {
	case q.Unit == unitPercent:
		return signedPct1(q.val())
	case k == kindRate:
		return k.change(q.val(), true)
	}
	return k.change(q.val(), false)
}

// MarketRow is one row of markets_usa.md.
type MarketRow struct {
	Metric
	Level     Quantity `json:"level"`
	Change1W  Quantity `json:"change_1w"`
	Change4W  Quantity `json:"change_4w"`
	FromMA50  Quantity `json:"from_ma50"`
	FromMA200 Quantity `json:"from_ma200"`
	// MA50, MA200 are the levels of the averages (A9): close / (1 + from_ma).
	MA50  Quantity `json:"ma50"`
	MA200 Quantity `json:"ma200"`
	Z     Quantity `json:"z"`
}

// marketRow is a row of the market table.
func marketRow(v view) MarketRow {
	return MarketRow{Metric: metricOf(v), Level: levelQty(v), Change1W: changeQty(v, transform.D1W), Change4W: changeQty(v, transform.D4W),
		FromMA50: pctQty(v, transform.MA50), FromMA200: pctQty(v, transform.MA200),
		MA50: maLevel(v, transform.MA50, 50), MA200: maLevel(v, transform.MA200, 200), Z: zQty(v)}
}

// MegacapsSection is the table of the index's largest stocks (B11): the
// market columns, and the best and the worst of the week by Δ1w.
type MegacapsSection struct {
	Rows  []MarketRow `json:"rows"`
	Best  string      `json:"best"`  // label of the best Δ1w, "" if none
	Worst string      `json:"worst"` // of the worst
}

// bestWorst are the labels of the rows with the highest and the lowest
// weekly change.
func bestWorst(rows []MarketRow) (best, worst string) {
	var hi, lo float64
	for _, r := range rows {
		v := r.Change1W.val()
		if !v.OK {
			continue
		}
		if best == "" || v.V > hi {
			best, hi = r.Label, v.V
		}
		if worst == "" || v.V < lo {
			worst, lo = r.Label, v.V
		}
	}
	return best, worst
}

// maLevel is the level of the n-day moving average of v, when its distance
// to it is configured.
func maLevel(v view, code string, n int) Quantity {
	q := qty(transform.Value{}, v.Kind.levelUnit())
	if v.has(code) {
		q = qty(transform.MovingAverage(transform.Input{Obs: v.Obs, Freq: v.Freq}, n), v.Kind.levelUnit())
	}
	return q
}

// maCell is "+3.2% (24 812)": the distance to the average and its level.
func maCell(k kind, dist, level Quantity) string {
	s := signedPct1(dist.val())
	if l := level.val(); l.OK && dist.val().OK {
		s += " (" + k.level(l) + ")"
	}
	return s
}

// MarketsReport is markets_<region>.md. COT are the CFTC contracts tagged
// with the agent's series tags (EU Master: Euro FX), none for USA.
type MarketsReport struct {
	Header Header      `json:"header"`
	Rows   []MarketRow `json:"rows"`
	// DailyCloses: the closes by day of the week (B5), nil without the
	// daily_closes table.
	DailyCloses *DailyClosesSection `json:"daily_closes,omitempty"`
	// Megacaps: the largest stocks of the region's index (B11), the same
	// columns as Rows; nil without the megacaps table.
	Megacaps *MegacapsSection `json:"megacaps,omitempty"`
	COT      []COTRow         `json:"cot,omitempty"`
	Missing  MissingSection   `json:"missing"`
}

func (w *week) markets(ctx context.Context) (string, error) {
	var vs []view
	for _, id := range w.table("rows") {
		v, err := w.market(ctx, id)
		if err != nil {
			return "", err
		}
		vs = append(vs, v)
	}
	sources := []string{"yahoo", "fred"}
	for _, v := range vs {
		if !slices.Contains(sources, v.Source) {
			sources = append(sources, v.Source) // rows of the other numeric sources
		}
	}
	contracts := w.cfg.CFTC.ContractsOfTags(w.agent.SeriesTags)
	if len(contracts) > 0 {
		sources = append(sources, cftc.Source)
	}
	m := MarketsReport{Header: w.newHeader("markets", w.title(), sources, staleIDs(vs), w.from, w.to)}
	for _, k := range contracts {
		row, err := w.cot(ctx, k.Code, k.Name)
		if err != nil {
			return "", err
		}
		m.COT = append(m.COT, row)
	}
	for _, v := range vs {
		m.Rows = append(m.Rows, marketRow(v))
	}
	if ids := w.table("megacaps"); len(ids) > 0 {
		mc := &MegacapsSection{Rows: []MarketRow{}}
		for _, id := range ids {
			v, err := w.market(ctx, id)
			if err != nil {
				return "", err
			}
			vs = append(vs, v)
			mc.Rows = append(mc.Rows, marketRow(v))
		}
		mc.Best, mc.Worst = bestWorst(mc.Rows)
		m.Megacaps = mc
	}
	var err error
	if m.DailyCloses, err = w.dailyCloses(ctx); err != nil {
		return "", err
	}
	if m.Missing, err = w.missingSection(ctx, vs, sources); err != nil {
		return "", err
	}
	return w.report(w.path(), config.ReportMarkets, &m)
}

var stars = map[string]string{"high": "★★★", "medium": "★★", "low": "★"}

// CalendarPrevious is the "Прошлое значение" of an event, by Form:
// "series" (Name: Value of transform Code, on Date), "auction" (Value is
// the rate, BTC the bid-to-cover, on Date), "dff" (Value of DFF).
type CalendarPrevious struct {
	Form  string   `json:"form"`
	Name  string   `json:"name"`
	Code  string   `json:"code"`
	Kind  kind     `json:"kind"`
	Value Quantity `json:"value"`
	BTC   Quantity `json:"btc"`
	Date  Day      `json:"date"`
	Freq  string   `json:"freq"`
}

// CalendarRow is an event of the next week, Local and ET the same moment.
type CalendarRow struct {
	Local      time.Time         `json:"local"`
	ET         time.Time         `json:"et"`
	Title      string            `json:"title"`
	Highlight  bool              `json:"highlight"`
	Importance string            `json:"importance"`
	Previous   *CalendarPrevious `json:"previous"`
	// Forecast is the consensus (batch B0, D31); PreviousText the previous
	// value as the calendar writes it, for a row from the consensus feed
	// (Consensus), which has no series of ours.
	Forecast     string `json:"forecast,omitempty"`
	PreviousText string `json:"previous_text,omitempty"`
	Consensus    bool   `json:"consensus,omitempty"`
	// AllDay: an exchange closed the whole day (B5); Local is the day.
	AllDay bool `json:"all_day,omitempty"`
}

// CalendarDaily is a daily release, named once outside the table.
type CalendarDaily struct {
	Name  string    `json:"name"`
	Local time.Time `json:"local"`
	ET    time.Time `json:"et"`
}

// Expiration is the monthly expiry, the third Friday.
type Expiration struct {
	Date     Day  `json:"date"`
	ThisWeek bool `json:"this_week"`
}

// CalendarMissed is an event of the past week that never came.
type CalendarMissed struct {
	Name string    `json:"name"`
	At   time.Time `json:"at"`
}

// CalendarReport is calendar_<region>.md. HourDiffs are the differences
// between the local time and the region's zone (ET, CET/CEST: TZLabel)
// during the week, in hours; UsualHourDiff is the difference outside the
// weeks the two zones change clocks on different days.
type CalendarReport struct {
	Header        Header        `json:"header"`
	TZLabel       string        `json:"tz_label"`
	UsualHourDiff int           `json:"usual_hour_diff"`
	HourDiffs     []int         `json:"hour_diffs"`
	Rows          []CalendarRow `json:"rows"`
	// Forecasts: the table has the consensus column (consensus enabled).
	Forecasts  bool             `json:"forecasts"`
	Daily      []CalendarDaily  `json:"daily"`
	Expiration Expiration       `json:"expiration"`
	Missed     []CalendarMissed `json:"missed"`
}

func (w *week) calendar(ctx context.Context) (string, error) {
	from, to := w.to, w.to.AddDate(0, 0, 7)
	evs, err := w.releasesBetween(ctx, from, to)
	if err != nil {
		return "", err
	}
	freqs, err := w.st.SeriesFrequencies(ctx, "fred")
	if err != nil {
		return "", err
	}
	daily := func(e model.ReleaseEvent) bool {
		if e.Source == treasury.Source && e.Name == treasury.NameDTS {
			return true
		}
		if e.Source != "fred_release" || len(e.Related.Series) == 0 {
			return false
		}
		for _, id := range e.Related.Series {
			if freqs[id] != "d" {
				return false
			}
		}
		return true
	}
	cons, err := w.consensusAround(ctx, from, to)
	if err != nil {
		return "", err
	}
	first := w.to.In(w.loc).AddDate(0, 0, 1)
	m := CalendarReport{Forecasts: cons != nil,
		Header: w.newHeader("calendar", fmt.Sprintf(w.rep.Title+" — следующая неделя (%s → %s)",
			first.Format(time.DateOnly), first.AddDate(0, 0, 4).Format(time.DateOnly)),
			w.calendarSources(), nil, from, to),
		TZLabel: w.region.TimezoneLabel, UsualHourDiff: usualHourDiff(w.loc, w.et, from),
		HourDiffs: []int{}, Rows: []CalendarRow{}, Daily: []CalendarDaily{}, Missed: []CalendarMissed{},
	}
	diffs := map[int]bool{}
	for _, e := range evs {
		if e.Status == model.StatusRescheduled {
			continue
		}
		local, et := e.ScheduledAt.In(w.loc), e.ScheduledAt.In(w.et)
		_, lo := local.Zone()
		_, eo := et.Zone()
		diffs[(lo-eo)/3600] = true
		if daily(e) {
			if !slices.ContainsFunc(m.Daily, func(d CalendarDaily) bool { return d.Name == e.Name }) {
				m.Daily = append(m.Daily, CalendarDaily{Name: e.Name, Local: local, ET: et})
			}
			continue
		}
		title, highlight := eventTitle(e)
		row := CalendarRow{Local: local, ET: et, Title: title, Highlight: highlight, Importance: e.Importance}
		if e.Source == model.SourceConsensus {
			// A Forex Factory event (B10): forecast and previous as the feed writes them.
			row.Consensus = true
			row.Forecast, row.PreviousText = cons.forEvent(e.Related.Consensus, e.ScheduledAt)
		} else {
			if row.Previous, err = w.previousFor(ctx, e); err != nil {
				return "", err
			}
			row.Forecast = cons.calendarForecast(e.Related.Series, e.ScheduledAt)
		}
		m.Rows = append(m.Rows, row)
	}
	m.Rows = append(m.Rows, holidayRows(w.cfg.MarketHolidaysOf(w.region.ID), from, to, w.loc, w.et)...)
	sort.SliceStable(m.Rows, func(i, j int) bool { return m.Rows[i].Local.Before(m.Rows[j].Local) })
	for d := range diffs {
		m.HourDiffs = append(m.HourDiffs, d)
	}
	sort.Ints(m.HourDiffs)
	m.Expiration = expiration(from.In(w.loc), to.In(w.loc))
	past, err := w.releasesBetween(ctx, w.from, w.to)
	if err != nil {
		return "", err
	}
	for _, e := range past {
		if e.Status == model.StatusTimeout && e.Importance != "low" {
			m.Missed = append(m.Missed, CalendarMissed{Name: e.Name, At: e.ScheduledAt.In(w.et)})
		}
	}
	return w.report(w.path(), config.ReportCalendar, &m)
}

// calendarSources are the calendars whose events reach the region: the
// fetch_state keys of the header. A calendar of another region's agent is
// left out.
func (w *week) calendarSources() []string {
	cfg, id := w.cfg, w.region.ID
	var out []string
	if slices.ContainsFunc(cfg.FRED.Series, func(s config.Series) bool { return cfg.RegionOfTag(s.Agent) == id }) {
		out = append(out, "calendar:fred")
	}
	if cfg.FedTexts.Agent != "" && cfg.RegionOfTag(cfg.FedTexts.Agent) == id {
		out = append(out, "calendar:fed")
	}
	if cfg.TreasuryRegion() == id {
		out = append(out, "calendar:"+treasury.Source)
	}
	if cfg.Earnings.Enabled && slices.ContainsFunc(cfg.EDGAR.Companies, func(c config.Company) bool {
		r, _, _ := cfg.RegionOfCompany(c.Ticker)
		return r == id
	}) {
		out = append(out, "calendar:"+nasdaq.Source)
	}
	if cfg.ECBTexts.Enabled && cfg.RegionOfTag(cfg.ECBTexts.Agent) == id {
		out = append(out, "calendar:"+ecbtexts.CalendarName)
	}
	for _, c := range cfg.ReleaseCalendars {
		if cfg.RegionOfTag(c.Agent) == id {
			out = append(out, "calendar:"+c.Source())
		}
	}
	if cfg.Finanzagentur.Enabled && cfg.RegionOfTag(cfg.Finanzagentur.Agent) == id {
		out = append(out, "calendar:"+finanzagentur.SourceAuction)
	}
	return out
}

// usualHourDiff is the difference in hours between local and zone in
// mid-January of the week's year: both on winter time.
func usualHourDiff(local, zone *time.Location, at time.Time) int {
	jan := time.Date(at.Year(), 1, 15, 12, 0, 0, 0, time.UTC)
	_, lo := jan.In(local).Zone()
	_, zo := jan.In(zone).Zone()
	return (lo - zo) / 3600
}

// calendarHourNote is the note on the time difference, if it is unusual.
func calendarHourNote(ds []int, usual int) string {
	if len(ds) == 1 && ds[0] != usual {
		return fmt.Sprintf(" Разница на этой неделе %d ч (переход на летнее/зимнее время в Европе и США в разные дни).", ds[0])
	} else if len(ds) > 1 {
		return fmt.Sprintf(" Разница на этой неделе %d–%d ч (переход на летнее/зимнее время).", ds[0], ds[len(ds)-1])
	}
	return ""
}

// calendarDailyList is "Name 14:30 (08:30), …".
func calendarDailyList(ds []CalendarDaily) string {
	parts := make([]string, 0, len(ds))
	for _, d := range ds {
		parts = append(parts, d.Name+" "+d.Local.Format("15:04")+" ("+d.ET.Format("15:04")+")")
	}
	return strings.Join(parts, ", ")
}

// calendarPrevious writes the "Прошлое значение" of an event.
func calendarPrevious(p *CalendarPrevious) string {
	if p == nil {
		return dash
	}
	switch p.Form {
	case "series":
		var s string
		switch p.Code {
		case transform.Level:
			s = p.Kind.level(p.Value.val())
		case transform.Diff:
			s = p.Kind.change(p.Value.val(), true)
		default:
			s = pct1(p.Value.val())
		}
		return p.Name + ": " + s + " (" + obsDate(p.Date.Time, p.Freq) + ")"
	case "auction":
		s := "BTC " + num(p.BTC.val().V, 2, false)
		if v := p.Value.val(); v.OK { // FRNs have a discount margin, not a yield
			s = num(v.V, 3, false) + "%, " + s
		}
		return s + " (" + p.Date.Format(time.DateOnly) + ")"
	}
	return "DFF " + p.Kind.level(p.Value.val())
}

// eventTitle names an event of the calendar; highlight: it is written in bold.
func eventTitle(e model.ReleaseEvent) (title string, highlight bool) {
	switch {
	case e.Source == treasury.SourceAuction:
		return "Аукцион " + e.Name, false
	case e.Source == fedtexts.SourceFOMC && e.Name == fedtexts.NameDecision:
		return "FOMC: решение по ставке", true
	case e.Source == nasdaq.Source:
		return earningsTitle(e.Related), false
	case e.Source == finanzagentur.SourceAuction:
		return "Аукцион " + e.Name, false
	case e.Source == model.SourceConsensus && e.Related.Holiday:
		return e.Name, true
	}
	return e.Name, false
}

// earningsTitle is "Отчёт MSFT (после закрытия)"; the time column of an
// unstated time shows earnings_calendar.unknown_time, so the title says so.
func earningsTitle(r model.Related) string {
	when := "время не объявлено"
	switch r.ReportTime {
	case nasdaq.TimeAfterClose:
		when = "после закрытия"
	case nasdaq.TimeBeforeOpen:
		when = "до открытия"
	}
	if r.Estimated {
		when = "дата — оценка Nasdaq, " + when
	}
	return "Отчёт " + r.Ticker + " (" + when + ")"
}

// expiration is the monthly expiry (third Friday) at or after from.
func expiration(from, to time.Time) Expiration {
	third := func(y int, m time.Month) time.Time {
		d := time.Date(y, m, 1, 0, 0, 0, 0, from.Location())
		for d.Weekday() != time.Friday {
			d = d.AddDate(0, 0, 1)
		}
		return d.AddDate(0, 0, 14)
	}
	t := third(from.Year(), from.Month())
	if t.Before(time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, from.Location())) {
		n := from.AddDate(0, 1, 0)
		t = third(n.Year(), n.Month())
	}
	return Expiration{Date: Day{t}, ThisWeek: t.Before(to)}
}

// previousFor is the "Прошлое значение" of an event, nil without one.
func (w *week) previousFor(ctx context.Context, e model.ReleaseEvent) (*CalendarPrevious, error) {
	switch {
	case e.Source == "fred_release":
		cs, ok := w.rep.Previous[e.Related.ReleaseID]
		if !ok {
			return nil, nil
		}
		v, err := w.fred(ctx, cs.Series, cs.Code)
		if err != nil {
			return nil, nil // series not configured: nothing to show
		}
		return &CalendarPrevious{Form: "series", Name: cs.Name, Code: cs.Code, Kind: v.Kind, Value: qty(v.V[cs.Code], factUnit(v, cs.Code)),
			BTC: qty(transform.Value{}, unitRatio), Date: Day{v.Last}, Freq: v.Freq}, nil
	case e.Source == treasury.SourceAuction:
		day := time.Date(e.ScheduledAt.In(w.et).Year(), e.ScheduledAt.In(w.et).Month(), e.ScheduledAt.In(w.et).Day(), 0, 0, 0, 0, time.UTC)
		tenor, kind := auctionOf(e.Name)
		prev, err := w.st.AuctionsBefore(ctx, tenor, kind, day, 1)
		if err != nil || len(prev) == 0 {
			return nil, err
		}
		p := prev[0]
		rate := p.HighYield
		if isBill(p) {
			rate = p.HighRate
		}
		return &CalendarPrevious{Form: "auction", Kind: kindPct, Value: qty(transform.Value{V: rate.V, OK: rate.OK}, unitPercent),
			BTC: qty(some(p.BidToCover.V), unitRatio), Date: Day{p.AuctionDate}, Freq: "d"}, nil
	case e.Source == finanzagentur.SourceAuction:
		if e.Related.Tenor == "" {
			return nil, nil // a range of terms: no one previous auction
		}
		day := time.Date(e.ScheduledAt.In(w.et).Year(), e.ScheduledAt.In(w.et).Month(), e.ScheduledAt.In(w.et).Day(), 0, 0, 0, 0, time.UTC)
		prev, err := w.st.AuctionsBeforeOf(ctx, finanzagentur.Source, e.Related.Tenor, e.Related.Security, day, 1)
		if err != nil || len(prev) == 0 {
			return nil, err
		}
		p := prev[0]
		return &CalendarPrevious{Form: "auction", Kind: kindPct, Value: qty(transform.Value{V: p.AvgYield.V, OK: p.AvgYield.OK}, unitPercent),
			BTC: qty(some(p.BidToCover.V), unitRatio), Date: Day{p.AuctionDate}, Freq: "d"}, nil
	case strings.HasPrefix(e.Source, config.SourcePrefix):
		p := w.cfg.ReleasePreviousOf(e.Source, e.Name)
		if p == nil {
			return nil, nil
		}
		v, err := w.resolve(ctx, p.Series, p.Code)
		if err != nil || v.Last.IsZero() {
			return nil, nil // not configured or not loaded yet: nothing to show
		}
		return &CalendarPrevious{Form: "series", Name: p.Name, Code: p.Code, Kind: v.Kind, Value: qty(v.V[p.Code], factUnit(v, p.Code)),
			BTC: qty(transform.Value{}, unitRatio), Date: Day{v.Last}, Freq: v.Freq}, nil
	case e.Source == fedtexts.SourceFOMC && e.Name == fedtexts.NameDecision:
		v, err := w.fred(ctx, "DFF")
		if err != nil {
			return nil, nil
		}
		return &CalendarPrevious{Form: "dff", Name: "DFF", Code: transform.Level, Kind: v.Kind, Value: levelQty(v), BTC: qty(transform.Value{}, unitRatio), Date: Day{v.Last}, Freq: v.Freq}, nil
	}
	return nil, nil
}

// auctionOf splits an auction event name ("10-Year Note") into tenor and kind.
func auctionOf(name string) (tenor, kind string) {
	i := strings.LastIndex(name, " ")
	if i < 0 {
		return name, ""
	}
	return name[:i], name[i+1:]
}

// Forms of a row of key_metrics_usa.md.
const (
	keyFormSeries    = "series"    // a level with its changes
	keyFormTransform = "transform" // a transform with its previous value
	keyFormFedPath   = "fed_path"  // moves priced to Horizon, Change1W is a week ago
	keyFormRatio     = "ratio"     // a ratio, changes in its units
	keyFormBreadth   = "breadth"   // a ratio of ETF prices, changes in %
)

// KeyMetricRow is one row of key_metrics_usa.md, written by its Form.
type KeyMetricRow struct {
	N    int    `json:"n"`
	Form string `json:"form"`
	// ID is the series of the row (FED_PATH for the rate path), cited by
	// the agents as [ID] (batch B20); "" for a computed ratio.
	ID       string   `json:"id,omitempty"`
	Label    string   `json:"label"`
	Date     Day      `json:"date"`
	Freq     string   `json:"freq"`
	Kind     kind     `json:"kind"`
	Value    Quantity `json:"value"`
	Change1W Quantity `json:"change_1w"`
	Change4W Quantity `json:"change_4w"`
	Previous Quantity `json:"previous"`
	Z        Quantity `json:"z"`
	Horizon  Day      `json:"horizon"`
	Flags    []string `json:"flags"`
}

// KeyMetricsReport is key_metrics_usa.md.
type KeyMetricsReport struct {
	Header Header         `json:"header"`
	Rows   []KeyMetricRow `json:"rows"`
}

// keyLegend is the units line of key_metrics, from the rows the file has:
// a region without dollar amounts or volatility ratios does not read about
// them (EC1).
func keyLegend(rows []KeyMetricRow) string {
	var rates, pcts, bnUSD, bnEUR, probs, monthly bool
	var ratios, points []string
	short := func(label string) string {
		if i := strings.Index(label, " ("); i > 0 {
			return label[:i]
		}
		return label
	}
	for _, r := range rows {
		switch r.Form {
		case keyFormFedPath:
			continue
		case keyFormRatio:
			ratios = append(ratios, short(r.Label))
			continue
		case keyFormBreadth:
			pcts = true
			continue
		case keyFormTransform:
			monthly = true
			continue
		}
		if r.Freq == "m" || r.Freq == "q" {
			monthly = true
			continue
		}
		if r.Date.IsZero() {
			continue // no data: its kind is not known
		}
		switch {
		case r.Change1W.Unit == unitPercent:
			pcts = true
		case r.Kind == kindRate || r.Kind == kindBP:
			rates = true
		case r.Kind == kindBn:
			bnUSD = true
		case r.Kind == kindBnEUR:
			bnEUR = true
		case r.Kind == kindPct:
			probs = true
		case r.Kind == kindIndex || r.Kind == kindIndex3 || r.Kind == kindPx:
			points = append(points, short(r.Label))
		}
	}
	var parts []string
	if rates {
		parts = append(parts, "ставки, доходности и спреды — в б.п.")
	}
	if pcts {
		parts = append(parts, "цены и индексы — в %")
	}
	if len(points) > 0 {
		parts = append(parts, strings.Join(points, ", ")+" — в пунктах")
	}
	if bnUSD {
		parts = append(parts, "суммы — в млрд $")
	}
	if bnEUR {
		parts = append(parts, "суммы — в млрд €")
	}
	if len(ratios) > 0 {
		parts = append(parts, "отношения ("+strings.Join(ratios, ", ")+") — в единицах отношения")
	}
	if probs {
		parts = append(parts, "вероятности — в п.п.")
	}
	s := "Δ1w / Δ4w: " + strings.Join(parts, "; ")
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	if monthly {
		s += " Для месячных рядов Δ1w = `—`, а в Δ4w — значение прошлого релиза (`пред.: …`)."
	}
	if slices.ContainsFunc(rows, func(r KeyMetricRow) bool { return slices.Contains(r.Flags, flagNew) }) {
		s += " Флаг `new` — значение месячного или квартального ряда вышло на этой неделе."
	}
	if slices.ContainsFunc(rows, func(r KeyMetricRow) bool { return slices.ContainsFunc(r.Flags, isHistoryMarker) }) {
		s += " " + historyMarkersNote
	}
	return s
}

// historyMarkersNote explains the history markers of transform.Extremes
// (batch B20), once per file.
const historyMarkersNote = "Маркеры истории (считает Go): `max/min с ГГГГ-ММ` — значение самое высокое/низкое с этого месяца (не меньше 12 мес.; `за всю историю` — с начала ряда), у трендовых рядов — по YoY; `рост/снижение N-й мес. (кв.) подряд` — серия от 3 периодов."

// isHistoryMarker reports whether a flag is one of transform.Extremes.
func isHistoryMarker(f string) bool {
	f = strings.TrimPrefix(f, "YoY ")
	return strings.HasPrefix(f, "max ") || strings.HasPrefix(f, "min ") || strings.HasSuffix(f, " подряд")
}

// flagNew marks a key_metrics row of a monthly or quarterly series whose
// latest value came out this week (audit C7); daily and weekly series get a
// new value every week, so they never carry it.
const flagNew = "new"

// newThisWeek reports whether the series' latest value became known in the
// period: first fetched or revised in it, not with the initial history.
func (w *week) newThisWeek(v view) bool {
	if v.Freq != "m" && v.Freq != "q" || v.LastInitial || v.LastSeen.IsZero() {
		return false
	}
	return !v.LastSeen.Before(w.from) && v.LastSeen.Before(w.to)
}

func keyValue(r KeyMetricRow) string {
	if s, ok := r.Value.blank(); ok {
		return s
	}
	v := r.Value.val()
	switch r.Form {
	case keyFormFedPath:
		if !v.OK {
			return dash
		}
		return moves(v) + " к " + byMonth(r.Horizon.Time)
	case keyFormTransform:
		return pct1(v)
	case keyFormRatio:
		return val(v, 2, false)
	case keyFormBreadth:
		return val(v, 3, false)
	}
	return r.Kind.level(v)
}

func keyChange(r KeyMetricRow, q Quantity) string {
	switch r.Form {
	case keyFormRatio:
		return val(q.val(), 2, true)
	case keyFormBreadth:
		return signedPct1(q.val())
	}
	if q.Unit == unitPercent {
		return signedPct1(q.val())
	}
	return r.Kind.change(q.val(), false)
}

func keyChange1W(r KeyMetricRow) string {
	switch {
	case r.Form == keyFormFedPath:
		if v := r.Change1W.val(); v.OK {
			return "неделю назад " + moves(v)
		}
		return dash
	case r.Form == keyFormTransform, r.Form == keyFormSeries && r.Freq == "m":
		return dash
	}
	return keyChange(r, r.Change1W)
}

func keyChange4W(r KeyMetricRow) string {
	switch {
	case r.Form == keyFormFedPath:
		return dash
	case r.Form == keyFormTransform:
		return "пред.: " + pct1(r.Previous.val())
	case r.Form == keyFormSeries && r.Freq == "m":
		return "пред.: " + r.Kind.level(r.Previous.val())
	}
	return keyChange(r, r.Change4W)
}

// keyRow is a row of key_metrics (and of the Fed rows of another region's
// monetary file, EA4): id is a series or FED_PATH, code a transform written
// instead of the level; an empty label is the series' own. v is the loaded
// series, nil for FED_PATH.
func (w *week) keyRow(ctx context.Context, n int, label, id, code string) (KeyMetricRow, *view, error) {
	r := KeyMetricRow{N: n, ID: id, Label: label, Flags: []string{}}
	if id == config.KeyRowFedPath {
		path, err := w.fedPath(ctx)
		if err != nil {
			return r, nil, err
		}
		if r.Label == "" {
			r.Label = "Траектория ставки ФРС (ZQ)"
		}
		r.Form, r.Freq = keyFormFedPath, "d"
		r.Value, r.Change1W, r.Change4W = qty(path.Cuts, unitMoves), qty(path.CutsWeekAgo, unitMoves), qty(transform.Value{}, unitMoves)
		r.Previous, r.Z = qty(transform.Value{}, unitMoves), qty(transform.Value{}, unitSigma)
		if path.Cuts.OK {
			r.Date, r.Horizon = Day{path.PriceDate}, Day{path.Horizon}
		}
		return r, nil, nil
	}
	v, err := w.market(ctx, id)
	if err != nil {
		return r, nil, err
	}
	if r.Label == "" {
		r.Label = v.Label
	}
	r.Date, r.Freq, r.Kind, r.Flags = Day{v.Last}, v.Freq, v.Kind, slices.Clone(metricOf(v).Flags)
	if w.newThisWeek(v) {
		r.Flags = append(r.Flags, flagNew)
	}
	if code != "" {
		r.Form = keyFormTransform
		none := qty(transform.Value{}, unitPercent)
		r.Value, r.Change1W, r.Change4W, r.Previous, r.Z = qty(v.V[code], unitPercent), none, none, qty(w.previous(v, code), unitPercent), qty(transform.Value{}, unitSigma)
		return r, &v, nil
	}
	r.Form, r.Value, r.Z = keyFormSeries, levelQty(v), zQty(v)
	cu := v.Kind.changeUnit()
	r.Change1W, r.Change4W = qty(v.V[transform.D1W], cu), qty(v.V[transform.D4W], cu)
	switch {
	case v.ID == "^VIX" || v.ID == "^MOVE":
		r.Change1W, r.Change4W = qty(v.get(transform.D1W), cu), qty(v.get(transform.D4W), cu)
	case v.Source == "yahoo":
		r.Change1W, r.Change4W = pctQty(v, transform.D1W), pctQty(v, transform.D4W)
	case changeQty(v, transform.D1W).Unit == unitPercent:
		// index ratios and FRED stand-ins of prices in %, as markets writes them (EC6)
		r.Change1W, r.Change4W = changeQty(v, transform.D1W), changeQty(v, transform.D4W)
	}
	r.Previous = qty(transform.Value{}, v.Kind.levelUnit())
	if v.Freq == "m" {
		r.Previous = qty(w.previous(v, transform.Level), v.Kind.levelUnit())
	}
	return r, &v, nil
}

func (w *week) keyMetrics(ctx context.Context) (string, error) {
	rows := []KeyMetricRow{}
	var loaded []view
	for i, km := range w.rep.Rows {
		r, v, err := w.keyRow(ctx, i+1, km.Label, km.ID, km.Code)
		if err != nil {
			return "", err
		}
		if v != nil {
			loaded = append(loaded, *v)
		}
		rows = append(rows, r)
	}
	var ids []string
	for _, km := range w.rep.Rows {
		if km.ID != config.KeyRowFedPath {
			ids = append(ids, km.ID)
		}
	}
	sources := w.seriesSources(ids)
	if w.rep.SentimentRows {
		sent, vs, err := w.sentimentKeyRows(ctx, len(rows)+1)
		if err != nil {
			return "", err
		}
		rows, loaded = append(rows, sent...), append(loaded, vs...)
		for _, s := range []string{config.SourceYahoo, cboe.Source, kalshiSource} {
			if !slices.Contains(sources, s) {
				sources = append(sources, s)
			}
		}
	}
	return w.report(w.path(), config.ReportKeyMetrics, &KeyMetricsReport{
		Header: w.newHeader("key_metrics", w.title(), sources, staleIDs(loaded), w.from, w.to),
		Rows:   rows,
	})
}

// previous is a transform of v as of its previous observation.
func (w *week) previous(v view, code string) transform.Value {
	if len(v.Obs) < 2 {
		return transform.Value{}
	}
	scale := 1.0
	if v.Kind == kindRate {
		scale = 100
	}
	res, err := transform.Compute(transform.Input{Obs: v.Obs[:len(v.Obs)-1], Freq: v.Freq, AsOf: w.asOf, ChangeScale: scale,
		ZWindowDailyWeekly: w.cfg.Metrics.ZDailyWeekly, ZWindowMonthlyQuarterly: w.cfg.Metrics.ZMonthlyQuarterly}, []string{code})
	if err != nil {
		return transform.Value{}
	}
	return res.Values[code]
}

// kalshiSource is the fetch_state key of the Kalshi markets (P(recession)).
const kalshiSource = "kalshi"

// holidayRows are the closures and early closes of the region's exchanges
// on the days of [from, to) (B5): a closure as an all-day row, an early
// close at its closing time.
func holidayRows(hs []config.MarketHoliday, from, to time.Time, loc, et *time.Location) []CalendarRow {
	var out []CalendarRow
	for _, h := range hs {
		day := time.Date(h.Day.Year(), h.Day.Month(), h.Day.Day(), 0, 0, 0, 0, loc)
		if day.Before(dayStart(from, loc)) || !day.Before(to) {
			continue
		}
		row := CalendarRow{Importance: "high", Highlight: true}
		switch {
		case h.Closed():
			row.Local, row.ET, row.AllDay = day, day, true
			row.Title = h.Exchange + " закрыта: " + h.Name
		case h.Close == "":
			row.Local, row.ET, row.AllDay = day, day, true
			row.Title = h.Exchange + ": короткая сессия (" + h.Name + "), часы объявит биржа"
		default:
			at := time.Date(h.Day.Year(), h.Day.Month(), h.Day.Day(), h.CloseAt.Hour, h.CloseAt.Minute, 0, 0, h.Location)
			row.Local, row.ET = at.In(loc), at.In(et)
			zone, _ := at.Zone()
			row.Title = fmt.Sprintf("%s: короткая сессия, закрытие %s %s (%s)", h.Exchange, at.Format("15:04"), zone, h.Name)
		}
		out = append(out, row)
	}
	return out
}

// dayStart is the start of t's calendar day in loc.
func dayStart(t time.Time, loc *time.Location) time.Time {
	l := t.In(loc)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, loc)
}

// calendarTime is the time cell of a calendar row: "15:45 (09:45)", or
// "весь день" for an exchange closure.
func calendarTime(r CalendarRow) string {
	if r.AllDay {
		return "весь день"
	}
	return r.Local.Format("15:04") + " (" + r.ET.Format("15:04") + ")"
}

// historyNote is historyMarkersNote under a table whose rows carry a
// history marker, with a line break; empty otherwise.
func historyNote(rows any) string {
	for _, m := range rowMetrics(rows) {
		if slices.ContainsFunc(m.Flags, isHistoryMarker) {
			return historyMarkersNote + "\n"
		}
	}
	return ""
}
