package export

import (
	"context"
	"math"
	"strings"
	"time"

	"macro-collector/internal/transform"
)

// DailyMovesRow is one instrument of section 2: Values by the days of the
// section (null: no close), Best the largest move of the week.
type DailyMovesRow struct {
	Label     string     `json:"label"`
	Values    []Quantity `json:"values"`
	Best      Day        `json:"best"`
	BestValue Quantity   `json:"best_value"`
}

// MovesSection is section 2 of USA Sentiment.
type MovesSection struct {
	Configured bool            `json:"configured"`
	Days       []Day           `json:"days"`
	Rows       []DailyMovesRow `json:"rows"`
}

// sentMoves is G4b: the daily close-to-close moves of the week's trading
// days for NDX, 2Y, DXY and WTI (Europe: GER40, Bund 10Y, EUR/USD, TTF),
// the largest of each instrument in bold; unlike the reaction table it does
// not depend on the calendar. A stored rate series moves in b.p.
func (w *week) sentMoves(ctx context.Context) (MovesSection, []view, error) {
	ms := w.sent().DailyMoves
	out := MovesSection{Configured: len(ms) > 0, Days: []Day{}, Rows: []DailyMovesRow{}}
	if len(ms) == 0 {
		return out, nil, nil
	}
	days := w.weekDays()
	for _, d := range days {
		out.Days = append(out.Days, Day{d})
	}
	if len(days) == 0 {
		return out, nil, nil
	}
	var vs []view
	for _, m := range ms {
		v, err := w.instrument(ctx, m.Symbol, m.Series)
		if err != nil {
			return out, nil, err
		}
		vs = append(vs, v)
		rate := m.Series != "" && v.Kind == kindRate
		unit := unitPercent
		if m.Duration > 0 || rate {
			unit = unitBP
		}
		byDay := map[time.Time]float64{}
		best, bestAbs := time.Time{}, -1.0
		moves := transform.DailyMoves(v.Obs, days[0], days[len(days)-1])
		if rate {
			moves = transform.DailyChanges(v.Obs, days[0], days[len(days)-1], 100)
		}
		for _, mv := range moves {
			x := mv.Pct
			if m.Duration > 0 {
				x = transform.YieldFromPrice(some(mv.Pct), m.Duration).V
			}
			byDay[mv.Date] = x
			if math.Abs(x) > bestAbs {
				best, bestAbs = mv.Date, math.Abs(x)
			}
		}
		row := DailyMovesRow{Label: m.Label, Values: []Quantity{}, Best: Day{best}, BestValue: qty(transform.Value{}, unit)}
		for _, d := range days {
			x, ok := byDay[d]
			row.Values = append(row.Values, qty(transform.Value{V: x, OK: ok}, unit))
		}
		if !best.IsZero() {
			row.BestValue = qty(some(byDay[best]), unit)
		}
		out.Rows = append(out.Rows, row)
	}
	return out, vs, nil
}

// instrument is a Yahoo quote by symbol, or a stored series by name.
func (w *week) instrument(ctx context.Context, symbol, series string) (view, error) {
	if series != "" {
		return w.resolve(ctx, series)
	}
	return w.quote(ctx, symbol)
}

// moveCell is a daily move: "+1.20%", "≈+6" for yields in basis points.
func moveCell(q Quantity) string {
	if q.Unit == unitBP {
		return "≈" + num(q.val().V, 0, true)
	}
	return num(q.val().V, 2, true) + "%"
}

// moveDay is "Пн 10-26".
func moveDay(d Day) string { return ruWeekdays[d.Weekday()] + " " + d.Format("01-02") }

// dailyMovesCells are the day cells of a row, the largest move in bold.
func dailyMovesCells(r DailyMovesRow, days []Day) string {
	var out strings.Builder
	for i, q := range r.Values {
		out.WriteString(" | ")
		switch {
		case q.Value == nil:
			out.WriteString(dash)
		case days[i].Equal(r.Best.Time):
			out.WriteString("**" + moveCell(q) + "**")
		default:
			out.WriteString(moveCell(q))
		}
	}
	return out.String()
}

// dailyMovesTop is the last column of a row.
func dailyMovesTop(r DailyMovesRow) string {
	if r.Best.IsZero() {
		return dash
	}
	return moveDay(r.Best) + ": " + moveCell(r.BestValue)
}

// dayOf is t's calendar day in loc as a UTC midnight date, like bar dates.
func dayOf(t time.Time, loc *time.Location) time.Time {
	l := t.In(loc)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
}

// weekDays are the weekdays of the period (holidays included: a day
// without a close shows as such).
func (w *week) weekDays() []time.Time {
	var days []time.Time
	for d := dayOf(w.from, w.et).AddDate(0, 0, 1); !d.After(dayOf(w.to, w.et)); d = d.AddDate(0, 0, 1) {
		if wd := d.Weekday(); wd != time.Saturday && wd != time.Sunday {
			days = append(days, d)
		}
	}
	return days
}

// DailyCloseRow is one instrument of the daily closes of markets_*.md
// (B5): the close of each day of the period with its change to the
// previous close, and the highest and lowest close of the week.
type DailyCloseRow struct {
	Label   string     `json:"label"`
	Kind    kind       `json:"kind"`
	Closes  []Quantity `json:"closes"`
	Changes []Quantity `json:"changes"`
	High    Quantity   `json:"high"`
	Low     Quantity   `json:"low"`
}

// DailyClosesSection is the table of daily closes (B5).
type DailyClosesSection struct {
	Days []Day           `json:"days"`
	Rows []DailyCloseRow `json:"rows"`
}

// dailyCloses are the closes of the period's days of the instruments of
// the report's daily_closes table (master: the levels the scenarios break
// at); nil without the table.
func (w *week) dailyCloses(ctx context.Context) (*DailyClosesSection, error) {
	ids := w.table("daily_closes")
	days := w.weekDays()
	if len(ids) == 0 || len(days) == 0 {
		return nil, nil
	}
	out := &DailyClosesSection{Days: []Day{}, Rows: []DailyCloseRow{}}
	for _, d := range days {
		out.Days = append(out.Days, Day{d})
	}
	for _, id := range ids {
		v, err := w.market(ctx, id)
		if err != nil {
			return nil, err
		}
		unit := v.Kind.levelUnit()
		closes := map[time.Time]float64{}
		for _, o := range v.Obs {
			closes[o.Date] = o.Value
		}
		moves := map[time.Time]float64{}
		for _, mv := range transform.DailyMoves(v.Obs, days[0], days[len(days)-1]) {
			moves[mv.Date] = mv.Pct
		}
		row := DailyCloseRow{Label: v.Label, Kind: v.Kind, Closes: []Quantity{}, Changes: []Quantity{}, High: qty(transform.Value{}, unit), Low: qty(transform.Value{}, unit)}
		hi, lo := transform.Value{}, transform.Value{}
		for _, d := range days {
			c, ok := closes[d]
			row.Closes = append(row.Closes, qty(transform.Value{V: c, OK: ok}, unit))
			m, mok := moves[d]
			row.Changes = append(row.Changes, qty(transform.Value{V: m, OK: ok && mok}, unitPercent))
			if !ok {
				continue
			}
			if !hi.OK || c > hi.V {
				hi = some(c)
			}
			if !lo.OK || c < lo.V {
				lo = some(c)
			}
		}
		row.High, row.Low = qty(hi, unit), qty(lo, unit)
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

// closeCell is a daily close with its change: "24 512 (−0.40%)", "—".
func closeCell(k kind, c, chg Quantity) string {
	if !c.val().OK {
		return dash
	}
	s := k.level(c.val())
	if chg.val().OK {
		s += " (" + num(chg.val().V, 2, true) + "%)"
	}
	return s
}
