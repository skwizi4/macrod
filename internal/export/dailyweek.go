package export

import (
	"context"
	"fmt"
	"time"

	"macro-collector/internal/masters"
	"macro-collector/internal/period"
	"macro-collector/internal/transform"
)

// DailyWeekCtx is section 0 of the brief, «Неделя на сегодня» (approved
// by the user 2026-11-22): the latest report of each master, the moves since
// the close before this week and the events of the week before yesterday
// with the market's reaction.
type DailyWeekCtx struct {
	Started bool   // a close of this week exists (false on Monday)
	Base    string // the close the moves start from: "2026-11-20 (Пт)"
	Masters []DailyMaster
	Moves   []DailyWeekMove
	Events  []DailyReaction // Monday up to the day before yesterday's closes
}

// DailyMaster is the latest published report of a region's master.
type DailyMaster struct {
	Region, Path, Week string
	Note               string   // missing or not the latest week
	Forecasts          []string // "NASDAQ up, слом 24 800; …"
}

// DailyWeekMove is the change of a series since the base close.
type DailyWeekMove struct {
	Label, Base, Date, Level, Change string
}

// mondayOf is the Monday of t's week (00:00 in t's location).
func mondayOf(t time.Time) time.Time {
	back := (int(t.Weekday()) + 6) % 7
	return time.Date(t.Year(), t.Month(), t.Day()-back, 0, 0, 0, 0, t.Location())
}

func (b *dailyBuild) weekContext(ctx context.Context) (DailyWeekCtx, error) {
	monday := mondayOf(b.today)
	base := PrevTradingDay(monday)
	c := DailyWeekCtx{Started: !b.prev.Before(monday), Base: base.Format(time.DateOnly) + " (" + ruWeekdays[base.Weekday()] + ")"}
	var err error
	if c.Masters, err = b.masters(ctx); err != nil {
		return c, err
	}
	if !c.Started {
		return c, nil
	}
	baseUTC := time.Date(base.Year(), base.Month(), base.Day(), 0, 0, 0, 0, time.UTC)
	w := b.ws[0]
	for _, name := range b.cfg.Daily.Indices {
		v, err := w.resolve(ctx, name)
		if err != nil {
			return c, err
		}
		c.Moves = append(c.Moves, sinceBase(v.Label, v, baseUTC))
	}
	for _, bond := range b.cfg.Daily.Bonds {
		vs := map[string]view{}
		for _, t := range []string{"2Y", "10Y"} {
			name, ok := bond.Tenors[t]
			if !ok {
				continue
			}
			v, err := w.resolve(ctx, name)
			if err != nil {
				return c, err
			}
			vs[t] = v
			c.Moves = append(c.Moves, sinceBase(bond.Country+" "+t, v, baseUTC))
		}
		if ten, ok := vs["10Y"]; ok {
			if two, ok := vs["2Y"]; ok {
				c.Moves = append(c.Moves, spreadSinceBase(bond.Country+" 10Y−2Y", ten, two, baseUTC))
			}
		}
	}
	if c.Events, err = b.reactionsBetween(ctx, monday, b.prev); err != nil {
		return c, err
	}
	return c, nil
}

// sinceBase is the move of v from its last value on or before base to its
// last value: b.p. for rates and spreads, % otherwise.
func sinceBase(label string, v view, base time.Time) DailyWeekMove {
	m := DailyWeekMove{Label: label, Base: dash, Date: dash, Level: dash, Change: dash}
	if v.Last.IsZero() || len(v.Obs) == 0 {
		return m
	}
	at, ok := valueOn(v, base)
	last := v.Obs[len(v.Obs)-1]
	m.Date, m.Level = obsDate(v.Last, v.Freq), v.Kind.level(v.level())
	if !ok || !last.Date.After(base) {
		return m
	}
	m.Base = v.Kind.level(transform.Value{V: at, OK: true})
	cur, old := last.Value*v.Factor, at
	switch v.Kind {
	case kindRate:
		m.Change = num((cur-old)*100, 0, true)
	case kindBP:
		m.Change = num(cur-old, 0, true)
	default:
		if old != 0 {
			m.Change = signedPct1(some((cur/old - 1) * 100))
		}
	}
	return m
}

// valueOn is the shown value of v's last observation on or before day.
func valueOn(v view, day time.Time) (float64, bool) {
	for i := len(v.Obs) - 1; i >= 0; i-- {
		if !v.Obs[i].Date.After(day) {
			return v.Obs[i].Value * v.Factor, true
		}
	}
	return 0, false
}

// spreadSinceBase is the 10Y − 2Y move in b.p. from the last common day on
// or before base to the last common day.
func spreadSinceBase(label string, ten, two view, base time.Time) DailyWeekMove {
	m := DailyWeekMove{Label: label, Base: dash, Date: dash, Level: dash, Change: dash}
	twoAt := map[time.Time]float64{}
	for _, o := range two.Obs {
		twoAt[o.Date] = o.Value
	}
	var lastD time.Time
	var lastV, baseV float64
	haveBase := false
	for _, o := range ten.Obs {
		x, ok := twoAt[o.Date]
		if !ok {
			continue
		}
		s := (o.Value - x) * 100
		if !o.Date.After(base) {
			baseV, haveBase = s, true
		}
		lastD, lastV = o.Date, s
	}
	if lastD.IsZero() {
		return m
	}
	m.Date, m.Level = lastD.Format(time.DateOnly), num(lastV, 0, true)
	if haveBase && lastD.After(base) {
		m.Base, m.Change = num(baseV, 0, true), num(lastV-baseV, 0, true)
	}
	return m
}

// masters are the latest published reports of the brief's regions with the
// distance of the last close to each forecast's invalidation level.
func (b *dailyBuild) masters(ctx context.Context) ([]DailyMaster, error) {
	// The master writes on the week just exported: the latest finished
	// one. A file of a later week cannot be a finished report.
	expected := period.ISOWeek(period.LastEnd(b.now, b.loc).Add(-time.Minute), b.loc)
	var out []DailyMaster
	for _, r := range b.regions {
		if r.AgentByID(b.cfg.Forecast.Agent) == nil {
			continue
		}
		dm := DailyMaster{Region: b.cfg.RegionTitle(r.ID)}
		rep, ok, err := masters.Latest(b.cfg, r.ID, expected)
		if err != nil {
			return nil, err
		}
		if !ok {
			dm.Note = "отчёта мастера в `" + masters.Dir + "/" + r.ID + "/` нет"
			out = append(out, dm)
			continue
		}
		dm.Path, dm.Week = rep.Path, rep.Week
		if rep.Week < expected {
			dm.Note = fmt.Sprintf("свежего отчёта за %s нет — последний за %s", expected, rep.Week)
		}
		if rep.ForecastErr != nil {
			dm.Forecasts = append(dm.Forecasts, "блок forecast не разобран: "+rep.ForecastErr.Error())
		}
		for _, f := range rep.Forecast {
			line := fmt.Sprintf("%s %s, слом %s", f.Instrument, f.Direction, num(f.Invalidation, 0, false))
			if inst, ok := b.cfg.ForecastInstrument(f.Instrument); ok && inst.Price != "" {
				v, err := b.ws[0].resolve(ctx, inst.Price)
				if err != nil {
					return nil, err
				}
				if l := v.level(); l.OK && l.V != 0 {
					line += fmt.Sprintf("; закрытие %s %s — до слома %s", obsDate(v.Last, v.Freq), v.Kind.level(l), signedPct1(some((f.Invalidation/l.V-1)*100)))
				}
			}
			dm.Forecasts = append(dm.Forecasts, line)
		}
		out = append(out, dm)
	}
	return out, nil
}
