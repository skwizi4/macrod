package export

import (
	"context"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/consensus"
	"macro-collector/internal/store"
)

// Consensus forecasts in the reports (batch B0, D31): the Forex Factory
// snapshot taken before the release is the consensus of record; Nasdaq's
// consensus is the fallback, marked; Nasdaq's actual value stands in for a
// release we have no series for (PMI). The numbers are not stored as
// observations and enter no metric.

// consensusNote is the note under a table with forecasts.
const consensusNote = "Прогноз — консенсус Forex Factory (последний снимок до релиза); «(Nasdaq)» — консенсус Nasdaq, когда у Forex Factory его нет. Сюрприз — факт − прогноз в единицах прогноза (у процентов — п.п.)."

// calendarConsensusNote is the note under the calendar with forecasts.
const calendarConsensusNote = "Прогноз — консенсус Forex Factory на момент экспорта (до релиза может измениться); «(Nasdaq)» — консенсус Nasdaq, когда у Forex Factory его нет. Строки без нашего ряда (PMI, Ifo, GfK, праздники) — из календаря Forex Factory."

// consensusIndex holds the stored consensus events around a window.
type consensusIndex struct {
	cfg  *config.Consensus
	rows []store.ConsensusRow
	used map[int]bool // rows shown on a row of our calendar
}

// consensusAround loads the events of [from, to) and a day around it; nil
// when consensus is disabled.
func (w *week) consensusAround(ctx context.Context, from, to time.Time) (*consensusIndex, error) {
	if !w.cfg.Consensus.Enabled {
		return nil, nil
	}
	rows, err := w.st.Consensus(ctx, from.Add(-36*time.Hour), to.Add(36*time.Hour))
	if err != nil {
		return nil, err
	}
	return &consensusIndex{cfg: &w.cfg.Consensus, rows: rows, used: map[int]bool{}}, nil
}

// find is the row of the alias at about at (within window), the nearest;
// source is store.ConsensusFF or store.ConsensusNasdaq.
func (x *consensusIndex) find(a config.ConsensusAlias, source string, at time.Time, window time.Duration) (int, bool) {
	area, title := a.Currency, a.FF
	if source == store.ConsensusNasdaq {
		if a.Nasdaq == "" {
			return -1, false
		}
		area, title = a.Country, a.Nasdaq
	}
	best, bestD := -1, window+1
	for i, r := range x.rows {
		if r.Source != source || r.Area != area || r.Title != title {
			continue
		}
		if d := absDur(r.ScheduledAt.Sub(at)); d <= window && d < bestD {
			best, bestD = i, d
		}
	}
	return best, best >= 0
}

// forecastOf is the forecast of alias a at about at: Forex Factory's, else
// Nasdaq's (nasdaq true). ff is the Forex Factory row, -1 if none.
func (x *consensusIndex) forecastOf(a config.ConsensusAlias, at time.Time, window time.Duration) (v consensus.Value, nasdaqSrc bool, ffRow int, ok bool) {
	ffRow = -1
	if i, found := x.find(a, store.ConsensusFF, at, window); found {
		ffRow = i
		if f := x.rows[i].ForecastValue; f != nil {
			return *f, false, i, true
		}
	}
	if i, found := x.find(a, store.ConsensusNasdaq, at, window); found {
		if f := x.rows[i].ForecastValue; f != nil {
			return *f, true, ffRow, true
		}
	}
	return consensus.Value{}, false, ffRow, false
}

// aliasesOf are the aliases of series id.
func (x *consensusIndex) aliasesOf(id string) []config.ConsensusAlias {
	var out []config.ConsensusAlias
	for _, a := range x.cfg.Events {
		if a.Series == id {
			out = append(out, a)
		}
	}
	return out
}

// regionOf is the region of a Forex Factory row: of its currency.
func (x *consensusIndex) regionOf(r store.ConsensusRow) string { return x.cfg.Currencies[r.Area] }

// forecastText writes a forecast: "0.3%", "54.1 (Nasdaq)".
func forecastText(v consensus.Value, nasdaqSrc bool) string {
	s := v.Format()
	if nasdaqSrc {
		s += " (Nasdaq)"
	}
	return s
}

// surpriseOf is actual (in the series' units) − forecast, in the
// forecast's units: the actual is first rounded as the forecast is written.
func surpriseOf(actual float64, scale float64, f consensus.Value) string {
	if scale == 0 {
		scale = 1
	}
	p := math.Pow(10, float64(f.Decimals))
	return consensus.Surprise(math.Round(actual/scale*p)/p, f)
}

// forecastLabel names the forecast of an alias in a calendar cell: its
// name, else the feed's title ("Core PCE Price Index m/m"): a release
// carries several series and transforms.
func forecastLabel(a config.ConsensusAlias) string {
	if a.Name != "" {
		return a.Name
	}
	return a.FF
}

// releaseForecasts fills the forecast and the surprise of each transform of
// the rows of section 1 that have an alias.
func (x *consensusIndex) releaseForecasts(rows []ReleaseRow) {
	if x == nil {
		return
	}
	for i := range rows {
		r := &rows[i]
		for _, a := range x.aliasesOf(r.SeriesID) {
			for j := range r.Fact {
				fv := &r.Fact[j]
				if fv.Code != a.Transform {
					continue
				}
				f, nq, _, ok := x.forecastOf(a, r.At, 36*time.Hour)
				if !ok {
					continue
				}
				fv.Forecast = forecastText(f, nq)
				if cur := fv.Current.val(); cur.OK {
					fv.Surprise = surpriseOf(cur.V, a.Scale, f)
				}
			}
		}
	}
}

// surpriseExpectation is the Forex Factory forecast of series in transform
// about at (a post on the release): "0.3%". Nasdaq's is not used here, the
// post's expectation stays then.
func (x *consensusIndex) surpriseExpectation(series, code string, at time.Time) (string, bool) {
	if x == nil {
		return "", false
	}
	for _, a := range x.aliasesOf(series) {
		if a.Transform != code {
			continue
		}
		if i, ok := x.find(a, store.ConsensusFF, at, 36*time.Hour); ok && x.rows[i].ForecastValue != nil {
			return x.rows[i].ForecastValue.Format(), true
		}
	}
	return "", false
}

// calendarForecast is the forecast cell of a calendar event of ours: the
// forecasts of its series on the same day ("MoM 0.3%; YoY 2.9%"). The rows
// used are marked, so they do not come again as rows of their own.
func (x *consensusIndex) calendarForecast(series []string, at time.Time) string {
	if x == nil {
		return ""
	}
	var parts []string
	for _, id := range series {
		for _, a := range x.aliasesOf(id) {
			f, nq, ffRow, ok := x.forecastOf(a, at, 12*time.Hour)
			if ffRow >= 0 {
				x.used[ffRow] = true
			}
			if !ok {
				continue
			}
			s := forecastLabel(a) + " " + forecastText(f, nq)
			if !slices.Contains(parts, s) {
				parts = append(parts, s)
			}
		}
	}
	return strings.Join(parts, "; ")
}

// forEvent is the forecast and the previous value of a Forex Factory event
// of the common calendar (key "currency|title", B10): the feed's snapshot,
// Nasdaq's consensus when the feed has none. Its row counts as shown.
func (x *consensusIndex) forEvent(key string, at time.Time) (forecast, previous string) {
	if x == nil {
		return "", ""
	}
	cur, title, ok := strings.Cut(key, "|")
	if !ok {
		return "", ""
	}
	a, aliased := x.cfg.ByKey(cur, title)
	if !aliased {
		a = config.ConsensusAlias{FF: title, Currency: cur}
	}
	if i, found := x.find(a, store.ConsensusFF, at, time.Hour); found {
		x.used[i] = true
		previous = x.rows[i].Previous
	}
	if f, nq, _, ok := x.forecastOf(a, at, time.Hour); ok {
		forecast = forecastText(f, nq)
	}
	return forecast, previous
}

// SurveyRow is a release we have no series for, with the actual value from
// Nasdaq (PMI): section 1a of Monetary.
type SurveyRow struct {
	At       time.Time `json:"at"` // ET
	Name     string    `json:"name"`
	Actual   string    `json:"actual"`
	Forecast string    `json:"forecast"`
	// Previous is Nasdaq's previous value, else the feed's (as before the
	// two were shown apart); PreviousFF and PreviousNasdaq are each
	// source's own: Forex Factory's the previous flash for a flash PMI,
	// Nasdaq's the month's final, revised with the release.
	Previous       string `json:"previous"`
	PreviousFF     string `json:"previous_ff"`
	PreviousNasdaq string `json:"previous_nasdaq"`
	Surprise       string `json:"surprise"`
}

// surveyRows are the calendar aliases of the region released in
// [from, to): the actual value from Nasdaq, the forecast as elsewhere. An
// event the feed was not read for (the feed has only the current week)
// comes from Nasdaq alone.
func (x *consensusIndex) surveyRows(region string, from, to time.Time, et *time.Location) []SurveyRow {
	if x == nil {
		return nil
	}
	type event struct {
		a  config.ConsensusAlias
		at time.Time
		pr string // the feed's previous value
	}
	var evs []event
	for _, r := range x.rows {
		if r.ScheduledAt.Before(from) || !r.ScheduledAt.Before(to) {
			continue
		}
		switch r.Source {
		case store.ConsensusFF:
			if a, ok := x.cfg.ByKey(r.Area, r.Title); ok && a.Calendar && x.regionOf(r) == region {
				evs = append(evs, event{a, r.ScheduledAt, r.Previous})
			}
		case store.ConsensusNasdaq:
			for _, a := range x.cfg.Events {
				if !a.Calendar || a.Nasdaq != r.Title || a.Country != r.Area || x.cfg.Region(a) != region {
					continue
				}
				if _, fed := x.find(a, store.ConsensusFF, r.ScheduledAt, 2*time.Hour); !fed {
					evs = append(evs, event{a, r.ScheduledAt, ""})
				}
			}
		}
	}
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].at.Before(evs[j].at) })
	var out []SurveyRow
	for _, e := range evs {
		a := e.a
		row := SurveyRow{At: e.at.In(et), Name: a.Name, Actual: dash, Forecast: dash, Previous: e.pr, PreviousFF: e.pr, PreviousNasdaq: dash, Surprise: dash}
		f, nq, _, fok := x.forecastOf(a, e.at, 2*time.Hour)
		if fok {
			row.Forecast = forecastText(f, nq)
		}
		if a.Actual == "nasdaq" {
			if i, found := x.find(a, store.ConsensusNasdaq, e.at, 2*time.Hour); found {
				n := x.rows[i]
				if n.ActualValue != nil {
					row.Actual = n.ActualValue.Format()
					if fok {
						row.Surprise = surpriseOf(n.ActualValue.V, 1, f)
					}
				}
				if n.Previous != "" { // Nasdaq's previous is revised with the release
					row.Previous, row.PreviousNasdaq = n.Previous, n.Previous
				}
			}
		}
		if row.Previous == "" {
			row.Previous = dash
		}
		if row.PreviousFF == "" {
			row.PreviousFF = dash
		}
		out = append(out, row)
	}
	return out
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
