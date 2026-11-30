package export

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"macro-collector/internal/config"
	"macro-collector/internal/model"
	"macro-collector/internal/sources/ecbtexts"
	"macro-collector/internal/sources/fedtexts"
	"macro-collector/internal/sources/nasdaq"
	"macro-collector/internal/store"
	"macro-collector/internal/textsel"
	"macro-collector/internal/transform"
)

// The morning brief (config daily; beyond the spec, approved by the user
// 2026-11-20): one compact file for a scheduled Claude task on weekdays.
// It reads only the store: the closes of the previous trading day, the
// events of yesterday with the market's reaction, today's calendar and the
// week's important events, new official texts and the posts of the last
// hours. Times are in the config timezone (Europe/Bratislava).

// KindDaily is the export kind of the brief.
const KindDaily = "daily"

// dailyForecastHours: posts this far back are searched for the
// expectations of today's events.
const dailyForecastHours = 72

// dailyWeekDays is how far the "week ahead" list reaches after today.
const dailyWeekDays = 5

// Daily writes the morning brief.
type Daily struct {
	Store  *store.Store
	Config *config.Config
	Sink   EventSink        // nil: none
	Log    *slog.Logger     // nil: discard
	Now    func() time.Time // nil: time.Now
}

// DailyResult is what Run wrote.
type DailyResult struct {
	Date  string   // YYYY-MM-DD of the brief
	Files []string // absolute paths: the file and its archive copy
	Body  string
	Chars int
	Cut   []string // what the size limit removed
}

// DailyReport is the model of templates/daily.tmpl. Cells are written
// in Go; the template lays them out.
type DailyReport struct {
	Date       string
	Weekday    string
	WeekCtx    DailyWeekCtx // section 0
	Built      string       // "2026-11-23 08:00"
	TZ         string
	PrevDay    string // the trading day of the closes
	Stale      []string
	Indices    []DailyRow
	Background []DailyRow
	Stocks     []DailyStockTable
	Tenors     []string
	Bonds      []DailyBondRow
	BondNotes  []string
	Spreads    []DailyRow
	Reactions  []DailyReaction
	Yesterday  []DailyEvent
	Today      []DailyEvent
	Week       []DailyEvent
	Texts      []DailyText
	Posts      []DailyTag
	PostHours  int
	Cut        []string
}

// DailyRow is an index, a price or a spread.
type DailyRow struct {
	Label, Date, Level, Day, DayPct, Week, Month, MA50, MA200, Flags string
}

// DailyStockTable is a table of stocks.
type DailyStockTable struct {
	Name string
	Rows []DailyStockRow
}

// DailyStockRow is one stock; Bold marks the biggest moves of the day.
type DailyStockRow struct {
	Ticker, Name, Date, Price, Day, DayPct, Week, Month, Events string
	Bold                                                        bool
}

// DailyBondRow is one country's curve: levels and changes by tenor.
type DailyBondRow struct {
	Country                       string
	Date                          string
	Levels, Day, Week             []string
	Spread, SpreadDay, SpreadWeek string // 10Y − 2Y, b.p.
}

// DailyReaction is the reaction table of one region.
type DailyReaction struct {
	Region  string
	Symbols []string
	Window  int
	Rows    []DailyReactionRow
	NoBars  bool
}

// DailyReactionRow is the events of one moment and the moves after them.
type DailyReactionRow struct {
	When, Events, Surprises string
	Moves                   []string // "first / full" per symbol
}

// DailyEvent is a calendar line.
type DailyEvent struct {
	When, Region, Title, Stars, Previous, Expected, Status string
}

// DailyText is a new official text.
type DailyText struct {
	When, Source, Title, URL, Lead string
}

// DailyTag is the posts of one tag.
type DailyTag struct {
	Tag   string
	Posts []DailyPost
	More  int // posts of the tag left out
}

// DailyPost is one post.
type DailyPost struct {
	When, Channel, Text, URL, Resonance string
}

func (x *Daily) log() *slog.Logger {
	if x.Log != nil {
		return x.Log
	}
	return slog.New(slog.DiscardHandler)
}

func (x *Daily) now() time.Time {
	if x.Now != nil {
		return x.Now()
	}
	return time.Now()
}

// PrevTradingDay is the weekday before day (Friday for a Monday); holidays
// are not known and show as an older close date.
func PrevTradingDay(day time.Time) time.Time {
	d := day.AddDate(0, 0, -1)
	for d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
		d = d.AddDate(0, 0, -1)
	}
	return d
}

// Run builds the brief as of now; dry renders without writing.
func (x *Daily) Run(ctx context.Context, dry bool) (DailyResult, error) {
	cfg := x.Config
	if !cfg.Daily.Enabled {
		return DailyResult{}, fmt.Errorf("export daily: daily.enabled is off")
	}
	loc := cfg.Location
	now := x.now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	prev := PrevTradingDay(today)
	b := &dailyBuild{x: x, cfg: cfg, loc: loc, now: now, today: today, prev: prev,
		asOf: time.Date(prev.Year(), prev.Month(), prev.Day(), 0, 0, 0, 0, time.UTC)}
	if err := b.weeks(ctx); err != nil {
		return DailyResult{}, err
	}
	m, err := b.report(ctx)
	if err != nil {
		return DailyResult{}, err
	}
	body, err := b.fit(m)
	if err != nil {
		return DailyResult{}, err
	}
	res := DailyResult{Date: today.Format(time.DateOnly), Body: body, Chars: utf8.RuneCountInString(body), Cut: m.Cut}
	if dry {
		return res, nil
	}
	dir := filepath.Join(cfg.Export.ExchangeDir, cfg.Daily.Dir)
	paths := []string{filepath.Join(dir, cfg.Daily.File), filepath.Join(dir, "archive", res.Date+".md")}
	for _, p := range paths {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return res, fmt.Errorf("export daily: %w", err)
		}
		if err := writeAtomic(p, body); err != nil {
			return res, fmt.Errorf("export daily: %w", err)
		}
	}
	res.Files = paths
	x.log().Info("daily brief written", "date", res.Date, "chars", res.Chars, "cut", strings.Join(res.Cut, "; "))
	if x.Sink != nil {
		if err := x.Sink.Exported(ctx, Exported{Kind: KindDaily, Region: cfg.Daily.Dir, ISOWeek: res.Date, Files: paths}); err != nil {
			x.log().Error("daily brief delivery failed", "err", err)
		}
	}
	return res, nil
}

// dailyBuild holds one run.
type dailyBuild struct {
	x                *Daily
	cfg              *config.Config
	loc              *time.Location
	now, today, prev time.Time
	asOf             time.Time
	regions          []*config.Region
	ws               []*week // by region; ws[0] loads the series
	tmpl             *Templates
}

// weeks makes a week per region: the period is the previous trading day
// up to now, values are cut at the previous trading day.
func (b *dailyBuild) weeks(ctx context.Context) error {
	states, err := b.x.Store.FetchStates(ctx)
	if err != nil {
		return err
	}
	if b.tmpl, err = LoadTemplates(b.cfg); err != nil {
		return err
	}
	b.regions = b.cfg.DailyRegions()
	if len(b.regions) == 0 {
		return fmt.Errorf("export daily: no regions")
	}
	for _, r := range b.regions {
		et := r.Location
		if et == nil {
			et = b.cfg.Calendar.ReleaseLocation
		}
		b.ws = append(b.ws, &week{
			st: b.x.Store, cfg: b.cfg, loc: b.loc, et: et,
			from: b.prev, to: b.now, asOf: b.asOf, iso: b.today.Format(time.DateOnly), now: b.now,
			states: states, cache: map[ref]view{}, log: b.x.log(), tmpl: b.tmpl, region: r,
		})
	}
	return nil
}

// as points w at the report of kind, for the helpers that read its
// configuration; ok is false when the region has none.
func (w *week) as(kind string) bool {
	o, ok := w.region.Owner(kind)
	if ok {
		w.agent, w.rep = o.Agent, o.Report
	}
	return ok
}

func (b *dailyBuild) report(ctx context.Context) (*DailyReport, error) {
	d := b.cfg.Daily
	m := &DailyReport{
		Date: b.today.Format(time.DateOnly), Weekday: ruWeekdays[b.today.Weekday()], Built: b.now.Format("2006-01-02 15:04"),
		TZ: b.loc.String(), PrevDay: b.prev.Format(time.DateOnly) + " (" + ruWeekdays[b.prev.Weekday()] + ")",
		Tenors: config.DailyTenors, PostHours: b.postHours(),
	}
	w := b.ws[0]
	var err error
	if m.WeekCtx, err = b.weekContext(ctx); err != nil {
		return nil, err
	}
	if m.Indices, err = b.rows(ctx, w, d.Indices, true, m); err != nil {
		return nil, err
	}
	if m.Background, err = b.rows(ctx, w, d.Background, false, m); err != nil {
		return nil, err
	}
	if m.Spreads, err = b.rows(ctx, w, d.Spreads, false, m); err != nil {
		return nil, err
	}
	if m.Stocks, err = b.stocks(ctx, m); err != nil {
		return nil, err
	}
	if m.Bonds, m.BondNotes, err = b.bonds(ctx, m); err != nil {
		return nil, err
	}
	if m.Reactions, err = b.reactions(ctx); err != nil {
		return nil, err
	}
	if m.Yesterday, m.Today, m.Week, err = b.calendar(ctx, m.Reactions); err != nil {
		return nil, err
	}
	if m.Texts, err = b.texts(ctx); err != nil {
		return nil, err
	}
	if m.Posts, err = b.posts(ctx); err != nil {
		return nil, err
	}
	return m, nil
}

// postHours is the window of posts and texts: daily.post_hours, with the
// weekend on Monday.
func (b *dailyBuild) postHours() int {
	h := b.cfg.Daily.PostHours
	if b.today.Weekday() == time.Monday {
		h += 48
	}
	return h
}

// staleCheck notes a row whose last value is older than the previous
// trading day (lag: business days the source is known to trail by).
func (b *dailyBuild) staleCheck(m *DailyReport, label string, v view, lag int) {
	if v.Last.IsZero() {
		m.Stale = append(m.Stale, label+": нет данных")
		return
	}
	want := b.asOf
	for range lag {
		want = PrevTradingDay(want)
	}
	if v.Last.Before(want) {
		m.Stale = append(m.Stale, fmt.Sprintf("%s: последнее значение %s", label, v.Last.Format(time.DateOnly)))
	}
}

// sourceLag is how many business days a source is known to trail the
// previous trading day in the morning: the Bank of England publishes a
// day by noon of the next, the Ministry of Finance Japan about two days
// later (LOOKUP B6-JP).
func sourceLag(source string) int {
	switch source {
	case config.SourceBoE:
		return 1
	case config.SourceMoF:
		return 2
	}
	return 0
}

// dayChange is the change on the last observation: b.p. for a rate or a
// spread, otherwise the difference and the % change.
func dayChange(v view) (abs, pct transform.Value) {
	n := len(v.Obs)
	if n < 2 || !v.Obs[n-1].Date.Equal(v.Last) {
		return transform.Value{}, transform.Value{}
	}
	cur, prev := v.Obs[n-1].Value*v.Factor, v.Obs[n-2].Value*v.Factor
	switch v.Kind {
	case kindRate:
		return some((cur - prev) * 100), transform.Value{}
	case kindBP:
		return some(cur - prev), transform.Value{}
	}
	if prev != 0 {
		pct = some((cur/prev - 1) * 100)
	}
	return some(cur - prev), pct
}

// changeCell is a weekly or monthly change: % for prices, b.p. for rates.
func changeCell(v view, code string) string {
	val := v.V[code]
	if v.Relative {
		return signedPct1(val)
	}
	if v.Kind == kindRate || v.Kind == kindBP {
		return bp(val)
	}
	return v.Kind.change(val, false)
}

func (b *dailyBuild) row(v view, withMA bool) DailyRow {
	abs, pct := dayChange(v)
	r := DailyRow{Label: v.Label, Date: obsDate(v.Last, v.Freq), Level: v.Kind.level(v.level()),
		Week: changeCell(v, transform.D1W), Month: changeCell(v, transform.D4W), Flags: flags(v.Flags)}
	switch v.Kind {
	case kindRate, kindBP:
		r.Day = bp(abs)
	case kindPx:
		dec := 2
		if l := v.level(); l.OK && math.Abs(l.V) >= 1000 {
			dec = 0 // an index of 25 464: −272, not −272.43
		}
		r.Day, r.DayPct = val(abs, dec, true), signedPct1(pct)
	default:
		r.Day, r.DayPct = v.Kind.change(abs, false), signedPct1(pct)
	}
	if withMA {
		r.MA50 = maCell(v.Kind, pctQty(view{V: v.V, Codes: []string{transform.MA50}}, transform.MA50), qty(transform.MovingAverage(transform.Input{Obs: v.Obs, Freq: v.Freq}, 50), v.Kind.levelUnit()))
		r.MA200 = maCell(v.Kind, pctQty(view{V: v.V, Codes: []string{transform.MA200}}, transform.MA200), qty(transform.MovingAverage(transform.Input{Obs: v.Obs, Freq: v.Freq}, 200), v.Kind.levelUnit()))
	}
	return r
}

func (b *dailyBuild) rows(ctx context.Context, w *week, names []string, withMA bool, m *DailyReport) ([]DailyRow, error) {
	var out []DailyRow
	for _, name := range names {
		v, err := w.resolve(ctx, name)
		if err != nil {
			return nil, err
		}
		b.staleCheck(m, v.Label, v, sourceLag(v.Source))
		out = append(out, b.row(v, withMA))
	}
	return out, nil
}

// stocks are the stock tables; the three biggest absolute day moves of a
// table are bold.
func (b *dailyBuild) stocks(ctx context.Context, m *DailyReport) ([]DailyStockTable, error) {
	w := b.ws[0]
	events, err := b.stockEvents(ctx)
	if err != nil {
		return nil, err
	}
	var out []DailyStockTable
	for _, g := range b.cfg.Daily.Stocks {
		t := DailyStockTable{Name: g.Name}
		var moves []float64
		for _, s := range g.Symbols {
			v, err := w.resolve(ctx, s)
			if err != nil {
				return nil, err
			}
			b.staleCheck(m, v.Label, v, 0)
			r := b.row(v, false)
			ticker := config.DailyTicker(s)
			name := v.Label
			if name == ticker || name == s {
				name = ""
			}
			t.Rows = append(t.Rows, DailyStockRow{Ticker: ticker, Name: name, Date: r.Date, Price: r.Level, Day: r.Day, DayPct: r.DayPct,
				Week: r.Week, Month: r.Month, Events: strings.Join(events[ticker], "; ")})
			_, pct := dayChange(v)
			mv := -1.0
			if pct.OK {
				mv = math.Abs(pct.V)
			}
			moves = append(moves, mv)
		}
		idx := make([]int, len(moves))
		for i := range idx {
			idx[i] = i
		}
		slices.SortStableFunc(idx, func(a, c int) int { return cmp.Compare(moves[c], moves[a]) })
		for k, i := range idx {
			if k < 3 && moves[i] >= 0 {
				t.Rows[i].Bold = true
			}
		}
		out = append(out, t)
	}
	return out, nil
}

// stockEvents are the notes of the stock rows by ticker: the next report
// within 14 days (earnings calendar, issuers' dates, Nasdaq dates of the
// brief) and an earnings 8-K filed since the previous trading day.
func (b *dailyBuild) stockEvents(ctx context.Context) (map[string][]string, error) {
	out := map[string][]string{}
	horizon := b.today.AddDate(0, 0, 15)
	seen := map[string]bool{}
	add := func(ticker, note string) {
		if !seen[ticker] {
			seen[ticker] = true
			out[ticker] = append(out[ticker], note)
		}
	}
	evs, err := b.x.Store.Releases(ctx, b.today, horizon)
	if err != nil {
		return nil, err
	}
	for _, e := range evs {
		if e.Source == nasdaq.Source && e.Related.Ticker != "" && e.Status != model.StatusRescheduled {
			add(e.Related.Ticker, "отчёт "+dayLabel(e.ScheduledAt.In(b.loc), b.today)+" ("+reportWhen(e.Related)+")")
		}
	}
	for _, g := range b.cfg.Daily.Stocks {
		for _, s := range g.Symbols {
			ticker := config.DailyTicker(s)
			if seen[ticker] {
				continue
			}
			var dates []config.IssuerDate
			name := ticker
			if is, ok := b.issuer(s); ok {
				dates, name = is.Reports, is.Name
			}
			cal, err := b.x.Store.IssuerReportDates(ctx, ticker)
			if err != nil {
				return nil, err
			}
			titles := map[string]string{}
			for _, c := range cal {
				if c.Period == config.DailyNasdaqPeriod {
					titles[c.Date.Format(time.DateOnly)] = c.Title
				}
			}
			for _, d := range MergeReportDates(name, dates, cal) {
				day := time.Date(d.Day.Year(), d.Day.Month(), d.Day.Day(), 0, 0, 0, 0, b.loc)
				if !day.Before(b.today) && day.Before(horizon) {
					note := "отчёт " + dayLabel(day, b.today)
					switch {
					case d.Period == config.DailyNasdaqPeriod:
						note += " (" + titles[d.Date] + ")"
					case d.Period != "":
						note += " (" + d.Period + ")"
					}
					if d.Estimate {
						note += ", оценка"
					}
					add(ticker, note)
					break
				}
			}
		}
	}
	for _, g := range b.cfg.Daily.Stocks {
		for _, s := range g.Symbols {
			ticker := config.DailyTicker(s)
			reps, err := b.x.Store.CompanyReportsOf(ctx, ticker)
			if err != nil {
				return nil, err
			}
			for _, r := range reps {
				if r.AcceptedAt.After(b.prev.Add(-12*time.Hour)) && r.AcceptedAt.Before(b.now) {
					out[ticker] = append(out[ticker], "8-K с отчётом "+r.AcceptedAt.In(b.loc).Format("01-02 15:04"))
					break
				}
			}
		}
	}
	return out, nil
}

func (b *dailyBuild) issuer(symbol string) (config.Issuer, bool) {
	for _, is := range b.cfg.Issuers.Companies {
		if is.Symbol == symbol {
			return is, true
		}
	}
	return config.Issuer{}, false
}

// dayLabel is "сегодня", "завтра" or "Пн 11-24".
func dayLabel(t, today time.Time) string {
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, today.Location())
	switch {
	case day.Equal(today):
		return "сегодня"
	case day.Equal(today.AddDate(0, 0, 1)):
		return "завтра"
	}
	return ruWeekdays[t.Weekday()] + " " + t.Format("01-02")
}

func reportWhen(r model.Related) string {
	when := "время не объявлено"
	switch r.ReportTime {
	case nasdaq.TimeAfterClose:
		when = "после закрытия"
	case nasdaq.TimeBeforeOpen:
		when = "до открытия"
	}
	if r.Estimated {
		when += ", дата — оценка"
	}
	return when
}

// bonds are the curves: levels and changes by tenor, 10Y − 2Y.
func (b *dailyBuild) bonds(ctx context.Context, m *DailyReport) ([]DailyBondRow, []string, error) {
	w := b.ws[0]
	var out []DailyBondRow
	var notes []string
	for _, c := range b.cfg.Daily.Bonds {
		r := DailyBondRow{Country: c.Country}
		vs := map[string]view{}
		var dates []string
		for _, t := range config.DailyTenors {
			name, ok := c.Tenors[t]
			if !ok {
				r.Levels, r.Day, r.Week = append(r.Levels, dash), append(r.Day, dash), append(r.Week, dash)
				continue
			}
			v, err := w.resolve(ctx, name)
			if err != nil {
				return nil, nil, err
			}
			vs[t] = v
			b.staleCheck(m, c.Country+" "+t, v, sourceLag(v.Source))
			abs, _ := dayChange(v)
			r.Levels = append(r.Levels, v.Kind.level(v.level()))
			r.Day = append(r.Day, bp(abs))
			r.Week = append(r.Week, bp(v.V[transform.D1W]))
			if d := obsDate(v.Last, v.Freq); !v.Last.IsZero() && !slices.Contains(dates, d) {
				dates = append(dates, d)
			}
		}
		r.Date = strings.Join(dates, ", ")
		r.Spread, r.SpreadDay, r.SpreadWeek = dash, dash, dash
		if ten, ok := vs["10Y"]; ok {
			if two, ok := vs["2Y"]; ok {
				r.Spread, r.SpreadDay, r.SpreadWeek = curveSpread(ten, two)
			}
		}
		out = append(out, r)
		if c.Note != "" {
			notes = append(notes, c.Country+": "+c.Note)
		}
	}
	return out, notes, nil
}

// curveSpread is 10Y − 2Y in b.p. on the last common day, and its change
// over the previous common day and a week (the last common day on or
// before 7 days earlier).
func curveSpread(ten, two view) (level, day, wk string) {
	twoAt := map[time.Time]float64{}
	for _, o := range two.Obs {
		twoAt[o.Date] = o.Value
	}
	type pt struct {
		d time.Time
		v float64
	}
	var common []pt
	for _, o := range ten.Obs {
		if x, ok := twoAt[o.Date]; ok {
			common = append(common, pt{o.Date, (o.Value - x) * 100})
		}
	}
	if len(common) == 0 {
		return dash, dash, dash
	}
	last := common[len(common)-1]
	level, day, wk = num(last.v, 0, true), dash, dash
	if len(common) > 1 {
		day = num(last.v-common[len(common)-2].v, 0, true)
	}
	cut := last.d.AddDate(0, 0, -7)
	for i := len(common) - 1; i >= 0; i-- {
		if !common[i].d.After(cut) {
			wk = num(last.v-common[i].v, 0, true)
			break
		}
	}
	return level, day, wk
}

// reactions are the reaction tables of yesterday's events, per region (the
// sentiment configuration of the region names the events and symbols).
func (b *dailyBuild) reactions(ctx context.Context) ([]DailyReaction, error) {
	return b.reactionsBetween(ctx, b.prev, b.today)
}

// reactionsBetween are the reaction tables of the events in [from, to).
func (b *dailyBuild) reactionsBetween(ctx context.Context, from, to time.Time) ([]DailyReaction, error) {
	var out []DailyReaction
	if !from.Before(to) {
		return nil, nil
	}
	for _, w := range b.ws {
		if !w.as(config.ReportSentiment) {
			continue
		}
		w.from, w.to = from, to
		sec, _, err := w.sentReaction(ctx)
		w.from, w.to = b.prev, b.now
		if err != nil {
			return nil, err
		}
		if !sec.Configured || len(sec.Rows) == 0 {
			continue
		}
		dr := DailyReaction{Region: b.cfg.RegionTitle(w.region.ID), Symbols: sec.Symbols, Window: sec.WindowMinutes, NoBars: sec.NoBars}
		for _, r := range sec.Rows {
			row := DailyReactionRow{When: r.At.In(b.loc).Format("01-02 15:04"), Events: mdCell(strings.Join(r.Labels, ", ")), Surprises: surpriseCell(r.Surprises)}
			for _, mv := range r.Moves {
				row.Moves = append(row.Moves, reactionCell(mv.First)+" / "+reactionCell(mv.Full))
			}
			dr.Rows = append(dr.Rows, row)
		}
		out = append(out, dr)
	}
	return out, nil
}

// calendar is yesterday's other events, today's events with the previous
// value and the expectation from posts, and the important events of the
// days after today.
func (b *dailyBuild) calendar(ctx context.Context, reacted []DailyReaction) (yesterday, today, wk []DailyEvent, err error) {
	posts, err := b.x.Store.PostsBetween(ctx, b.now.Add(-dailyForecastHours*time.Hour), b.now)
	if err != nil {
		return nil, nil, nil, err
	}
	var forecasts []postSurprise
	for _, p := range posts {
		if p.DupOf != 0 || p.IsJunk {
			continue
		}
		for _, s := range extractForecasts(p.Body) {
			forecasts = append(forecasts, postSurprise{at: p.PublishedAt, surprise: s})
		}
	}
	shown := map[string]bool{}
	for _, r := range reacted {
		for _, row := range r.Rows {
			shown[row.When] = true
		}
	}
	tomorrow := b.today.AddDate(0, 0, 1)
	for _, w := range b.ws {
		hasCal := w.as(config.ReportCalendar)
		evs, err := w.releasesBetween(ctx, b.prev, b.today.AddDate(0, 0, 1+dailyWeekDays))
		if err != nil {
			return nil, nil, nil, err
		}
		cons, err := w.consensusAround(ctx, b.today, tomorrow)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, e := range evs {
			if e.Status == model.StatusRescheduled || dailyNoise(e) {
				continue
			}
			at := e.ScheduledAt.In(b.loc)
			title, _ := eventTitle(e)
			ev := DailyEvent{When: at.Format("15:04"), Region: strings.ToUpper(w.region.ID), Title: mdCell(title), Stars: stars[e.Importance]}
			switch {
			case at.Before(b.today):
				if shown[at.Format("01-02 15:04")] && e.Importance == "high" {
					continue // in the reaction table
				}
				ev.When = ruWeekdays[at.Weekday()] + " " + ev.When
				ev.Status = eventStatus(e)
				yesterday = append(yesterday, ev)
			case at.Before(tomorrow):
				if hasCal {
					if p, err := w.previousFor(ctx, e); err == nil && p != nil {
						ev.Previous = calendarPrevious(p)
					}
				}
				// The consensus of record (D31, B10) first, else the posts.
				if f := consensusExpected(cons, e); f != "" {
					ev.Expected = f
				} else {
					ev.Expected = b.expected(w, e, forecasts)
				}
				today = append(today, ev)
			case e.Importance == "high":
				ev.When = ruWeekdays[at.Weekday()] + " " + at.Format("01-02 15:04")
				wk = append(wk, ev)
			}
		}
	}
	extra, err := b.todayReports(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	today = append(today, extra...)
	byWhen := func(a, c DailyEvent) int { return cmp.Compare(a.When, c.When) }
	slices.SortStableFunc(yesterday, byWhen)
	slices.SortStableFunc(today, byWhen)
	slices.SortStableFunc(wk, byWhen) // "Пн 11-24 …" sorts by weekday name: re-sort by date below
	slices.SortStableFunc(wk, func(a, c DailyEvent) int { return cmp.Compare(a.When[len(a.When)-11:], c.When[len(c.When)-11:]) })
	return yesterday, today, wk, nil
}

// dailyNoise are the routine daily releases (H.15, SOFR, DTS) that only
// fill the list.
func dailyNoise(e model.ReleaseEvent) bool {
	return e.Importance == "low" && e.Source != nasdaq.Source
}

func eventStatus(e model.ReleaseEvent) string {
	switch e.Status {
	case model.StatusDone:
		return "вышло"
	case model.StatusTimeout:
		return "данных нет"
	}
	return ""
}

// expected is the expectation of an event from the posts of the last days
// (lines "<indicator>: прогнозують …", D11: as written), for events the
// reaction configuration names with aliases.
func (b *dailyBuild) expected(w *week, e model.ReleaseEvent, forecasts []postSurprise) string {
	if !w.as(config.ReportSentiment) {
		return ""
	}
	_, aliases, ok := w.sent().Reaction.Match(e)
	w.as(config.ReportCalendar)
	if !ok {
		return ""
	}
	var parts []string
	seen := map[string]bool{}
	for i := len(forecasts) - 1; i >= 0 && len(parts) < 2; i-- {
		f := forecasts[i]
		if !namesEvent(f.label, aliases) || seen[f.label] {
			continue
		}
		seen[f.label] = true
		parts = append(parts, mdCell(f.label)+": "+f.expected+" (пост "+f.at.In(b.loc).Format("01-02")+")")
	}
	return strings.Join(parts, "; ")
}

// consensusExpected is the Forex Factory consensus of a calendar event:
// of a feed event its own, of an event of ours the forecasts of its series.
func consensusExpected(cons *consensusIndex, e model.ReleaseEvent) string {
	var f string
	if e.Source == model.SourceConsensus {
		f, _ = cons.forEvent(e.Related.Consensus, e.ScheduledAt)
	} else {
		f = cons.calendarForecast(e.Related.Series, e.ScheduledAt)
	}
	if f == "" {
		return ""
	}
	return "консенсус FF: " + mdCell(f)
}

// todayReports are today's reports of the brief's stocks that the earnings
// calendar does not carry: issuers' dates and Nasdaq dates.
func (b *dailyBuild) todayReports(ctx context.Context) ([]DailyEvent, error) {
	var out []DailyEvent
	evs, err := b.x.Store.Releases(ctx, b.today, b.today.AddDate(0, 0, 1))
	if err != nil {
		return nil, err
	}
	for _, g := range b.cfg.Daily.Stocks {
		for _, s := range g.Symbols {
			ticker := config.DailyTicker(s)
			if slices.ContainsFunc(evs, func(e model.ReleaseEvent) bool { return e.Related.Ticker == ticker }) {
				continue
			}
			cal, err := b.x.Store.IssuerReportDates(ctx, ticker)
			if err != nil {
				return nil, err
			}
			var dates []config.IssuerDate
			name := ticker
			if is, ok := b.issuer(s); ok {
				dates, name = is.Reports, is.Name
			}
			for _, d := range MergeReportDates(name, dates, cal) {
				if d.Day.Format(time.DateOnly) == b.today.Format(time.DateOnly) {
					title := "Отчёт " + ticker
					if d.Period != "" && d.Period != config.DailyNasdaqPeriod {
						title += " (" + d.Period + ")"
					}
					out = append(out, DailyEvent{When: dash, Title: title, Stars: stars["medium"]})
					break
				}
			}
		}
	}
	return out, nil
}

// texts are the official texts (Fed, ECB) published in the window: title,
// link and the opening.
func (b *dailyBuild) texts(ctx context.Context) ([]DailyText, error) {
	from := b.now.Add(-time.Duration(b.postHours()) * time.Hour)
	var out []DailyText
	for _, src := range []struct{ source, name string }{{fedtexts.Source, "ФРС"}, {ecbtexts.Source, "ЕЦБ"}} {
		docs, err := b.x.Store.DocumentsBetween(ctx, src.source, from, b.now)
		if err != nil {
			return nil, err
		}
		for _, d := range docs {
			lead := strings.Join(textsel.Lead(d.Body, 400).Paragraphs, " ")
			out = append(out, DailyText{When: d.PublishedAt.In(b.loc).Format("01-02 15:04"), Source: src.name,
				Title: mdCell(strings.TrimSpace(d.Title)), URL: d.URL, Lead: shorten(flatText(lead), 400)})
		}
	}
	slices.SortStableFunc(out, func(a, c DailyText) int { return cmp.Compare(a.When, c.When) })
	return out, nil
}

// posts are the posts of the window by primary tag, loudest first.
func (b *dailyBuild) posts(ctx context.Context) ([]DailyTag, error) {
	d := b.cfg.Daily
	from := b.now.Add(-time.Duration(b.postHours()) * time.Hour)
	posts, err := b.x.Store.PostsBetween(ctx, from, b.now)
	if err != nil {
		return nil, err
	}
	history, err := b.x.Store.PostsBetween(ctx, b.now.AddDate(0, 0, -7*resonanceWeeks), b.now)
	if err != nil {
		return nil, err
	}
	views := map[string][]int64{}
	for _, p := range history {
		if p.DupOf == 0 {
			views[p.Source] = append(views[p.Source], p.Views)
		}
	}
	w := b.ws[0]
	cl := newNewsCleaner(b.cfg.News, w.newsConfig(), b.cfg.Classify.Rules, posts)
	type entry struct {
		p    store.WeekPost
		text string
		res  transform.Value
	}
	byTag := map[string][]entry{}
	for _, p := range posts {
		if p.DupOf != 0 || p.IsJunk || !p.Classified || len(p.Tags) == 0 {
			continue
		}
		body := cl.clean(p)
		if _, drop := cl.drop(p, body, cl.topic(p, body)); drop {
			continue
		}
		text := strings.TrimSpace(p.Title + "\n" + body)
		byTag[p.Tags[0].Tag] = append(byTag[p.Tags[0].Tag], entry{p: p, text: text, res: transform.Resonance(p.Views, views[p.Source])})
	}
	var out []DailyTag
	order := slices.Clone(b.cfg.Classify.Tags)
	for tag := range byTag {
		if !slices.Contains(order, tag) {
			order = append(order, tag)
		}
	}
	for _, tag := range order {
		es := byTag[tag]
		if len(es) == 0 {
			continue
		}
		slices.SortStableFunc(es, func(a, c entry) int {
			switch {
			case a.res.OK && c.res.OK:
				return cmp.Compare(c.res.V, a.res.V)
			case a.res.OK != c.res.OK:
				if a.res.OK {
					return -1
				}
				return 1
			}
			return cmp.Compare(c.p.Views, a.p.Views)
		})
		t := DailyTag{Tag: tag}
		for i, e := range es {
			if i >= d.PostsPerTag {
				t.More = len(es) - i
				break
			}
			_, ch, _ := strings.Cut(e.p.Source, ":")
			res := ""
			if e.res.OK {
				res = "×" + num(e.res.V, 1, false)
			}
			t.Posts = append(t.Posts, DailyPost{When: e.p.PublishedAt.In(b.loc).Format("01-02 15:04"), Channel: ch,
				Text: shorten(flatText(e.text), d.PostChars), URL: e.p.URL, Resonance: res})
		}
		out = append(out, t)
	}
	return out, nil
}

// flatText joins the lines of a text into a table-safe line.
func flatText(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "|", "/")), " ")
}

// shorten cuts s at max runes on a word boundary, with "…".
func shorten(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	cut := string(r[:max])
	if i := strings.LastIndexByte(cut, ' '); i > max/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,.;:—-") + "…"
}

// fit renders the brief within daily.max_chars: posts per tag are cut to
// one, then the posts and the week ahead go, then the text openings.
func (b *dailyBuild) fit(m *DailyReport) (string, error) {
	limit := b.cfg.Daily.MaxChars
	render := func() (string, error) { return b.tmpl.render(KindDaily, "daily", m) }
	body, err := render()
	if err != nil {
		return "", err
	}
	steps := []struct {
		note string
		do   func() bool
	}{
		{"посты: по 2 на тег", func() bool { return trimPosts(m, 2) }},
		{"посты: по 1 на тег", func() bool { return trimPosts(m, 1) }},
		{"важное на неделю", func() bool { ok := len(m.Week) > 0; m.Week = nil; return ok }},
		{"посты", func() bool { ok := len(m.Posts) > 0; m.Posts = nil; return ok }},
		{"начала официальных текстов", func() bool {
			ok := false
			for i := range m.Texts {
				ok = ok || m.Texts[i].Lead != ""
				m.Texts[i].Lead = ""
			}
			return ok
		}},
	}
	for _, s := range steps {
		if utf8.RuneCountInString(body) <= limit {
			break
		}
		if !s.do() {
			continue
		}
		m.Cut = append(m.Cut, s.note)
		if body, err = render(); err != nil {
			return "", err
		}
	}
	return body, nil
}

func trimPosts(m *DailyReport, n int) bool {
	ok := false
	for i := range m.Posts {
		if len(m.Posts[i].Posts) > n {
			m.Posts[i].More += len(m.Posts[i].Posts) - n
			m.Posts[i].Posts = m.Posts[i].Posts[:n]
			ok = true
		}
	}
	return ok
}
