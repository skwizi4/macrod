package transform

import (
	"fmt"
	"math"
	"time"

	"macro-collector/internal/model"
)

// History markers (batch B20, decision of 2026-11-30): how unusual the last
// value is, computed here so that an agent does not judge it — "max с
// 2007-07", "min за всю историю (с 2000-01)", "рост 4-й мес. подряд".
const (
	// ExtremeMonths is the shortest look-back of a max/min marker: a value
	// that is the highest of less than a year is not marked.
	ExtremeMonths = 12
	// StreakMin is the shortest run of rises or falls marked (monthly and
	// quarterly series).
	StreakMin = 3
	// tie: values this close are equal (a computed YoY repeats with noise
	// in the last digits).
	tie = 1e-9
)

// Extremes are the markers of the last observation of obs (oldest first).
// With yoy the measure is the year-on-year % change (a trending level:
// price indexes, nominal amounts, debt), for monthly and quarterly series
// only; otherwise the level itself (rates, spreads, prices, balances).
// Values are compared as the file shows them: rounded to dec decimals (no
// rounding when dec < 0), so that a "rise" is never a 0.0 change.
func Extremes(obs []model.Observation, freq string, yoy bool, dec int) []string {
	periodic := freq == "m" || freq == "q"
	s := obs
	prefix := ""
	if yoy {
		if !periodic {
			return nil
		}
		s, prefix = yoySeries(obs), "YoY "
	}
	if dec >= 0 {
		p := math.Pow(10, float64(dec))
		r := make([]model.Observation, len(s))
		for i, o := range s {
			r[i] = model.Observation{Date: o.Date, Value: math.Round(o.Value*p) / p}
		}
		s = r
	}
	n := len(s)
	if n < 2 {
		return nil
	}
	var out []string
	last := s[n-1]
	cutoff := model.Day(last.Date).AddDate(0, -ExtremeMonths, 0)
	if m, ok := extreme(s, cutoff, func(a, b float64) bool { return a >= b-tie }); ok {
		out = append(out, prefix+"max "+m)
	} else if m, ok := extreme(s, cutoff, func(a, b float64) bool { return a <= b+tie }); ok {
		out = append(out, prefix+"min "+m)
	}
	if periodic {
		if f := streak(s, freq); f != "" {
			out = append(out, prefix+f)
		}
	}
	return out
}

// extreme says how far back the last value is unmatched: "с 2007-07" — the
// month of the latest earlier observation at least as extreme (atLeast) —,
// or "за всю историю (с 2000-01)"; ok is false when that is less than
// ExtremeMonths back.
func extreme(s []model.Observation, cutoff time.Time, atLeast func(a, b float64) bool) (string, bool) {
	n := len(s)
	x := s[n-1].Value
	for j := n - 2; j >= 0; j-- {
		if atLeast(s[j].Value, x) {
			d := model.Day(s[j].Date)
			if d.After(cutoff) {
				return "", false
			}
			return "с " + d.Format("2006-01"), true
		}
	}
	first := model.Day(s[0].Date)
	if first.After(cutoff) {
		return "", false
	}
	return "за всю историю (с " + first.Format("2006-01") + ")", true
}

// streak is "рост 4-й мес. подряд" / "снижение 3-й кв. подряд" when the
// last StreakMin or more changes have the same sign; a repeat ends a run.
func streak(s []model.Observation, freq string) string {
	k, dir := 0, 0
	for i := len(s) - 1; i > 0; i-- {
		d := 0
		switch {
		case s[i].Value > s[i-1].Value+tie:
			d = 1
		case s[i].Value < s[i-1].Value-tie:
			d = -1
		}
		if d == 0 || dir != 0 && d != dir {
			break
		}
		dir, k = d, k+1
	}
	if k < StreakMin {
		return ""
	}
	unit := "мес."
	if freq == "q" {
		unit = "кв."
	}
	word := "рост"
	if dir < 0 {
		word = "снижение"
	}
	return fmt.Sprintf("%s %d-й %s подряд", word, k, unit)
}

// yoySeries is the year-on-year % change of each observation that has the
// one a year earlier (same day of the calendar).
func yoySeries(obs []model.Observation) []model.Observation {
	at := make(map[time.Time]float64, len(obs))
	for _, o := range obs {
		at[model.Day(o.Date)] = o.Value
	}
	var out []model.Observation
	for _, o := range obs {
		base, ok := at[model.Day(o.Date).AddDate(-1, 0, 0)]
		if !ok || base == 0 {
			continue
		}
		out = append(out, model.Observation{Date: o.Date, Value: (o.Value/base - 1) * 100})
	}
	return out
}
