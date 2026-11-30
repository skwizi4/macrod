package collect

import (
	"database/sql"
	"fmt"
	"slices"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/model"
	"macro-collector/internal/sources/ff"
	"macro-collector/internal/store"
)

// ConsensusSource is releases.source of the Forex Factory events that go to
// the common calendar (batch B10): the morning brief, the dashboard and
// calendar_*.md read them from releases like every other event.
const ConsensusSource = model.SourceConsensus

// ConsensusReleases are the calendar events of a read of the feed:
//   - aliases with calendar: true (PMI, GfK, Conference Board);
//   - aliases of our series whose release no calendar of ours carries
//     that day (Ifo: its dates are not in the calendars);
//   - unaliased High/Medium events, under the feed's title and currency;
//   - bank holidays, unless the region lists its exchanges' closures
//     (market_holidays, B5).
//
// own are the stored events of the other sources around the week.
func ConsensusReleases(cfg *config.Config, evs []model.ConsensusEvent, own []model.ReleaseEvent) []model.ReleaseEvent {
	c := &cfg.Consensus
	var out []model.ReleaseEvent
	for _, e := range evs {
		region, ok := c.Currencies[e.Area]
		if !ok {
			continue
		}
		r := model.ReleaseEvent{Source: ConsensusSource, ScheduledAt: e.ScheduledAt.UTC().Truncate(time.Second), Region: region,
			Status: model.StatusScheduled, Related: model.Related{Consensus: e.Area + "|" + e.Title}}
		a, aliased := c.ByKey(e.Area, e.Title)
		switch {
		case e.Impact == ff.ImpactHoliday:
			if len(cfg.MarketHolidaysOf(region)) > 0 {
				continue
			}
			r.Name, r.Importance, r.Related.Holiday = "Банковский выходной ("+e.Area+"): рынки закрыты или короткая сессия", c.HolidayImportance, true
		case aliased && a.Series != "":
			if carried(own, region, a.Series, e.ScheduledAt) {
				continue
			}
			r.Name, r.Importance = aliasName(a), a.Importance
			if r.Importance == "" {
				r.Importance = impactImportance(e.Impact)
			}
			r.Related.Series = []string{a.Series}
		case aliased:
			r.Name, r.Importance = aliasName(a), a.Importance
		case e.Impact == "High" || e.Impact == "Medium":
			// The currency keeps names unique: "Flash Manufacturing PMI" is
			// listed for several currencies, at times that may coincide.
			r.Name, r.Importance = e.Title+" ("+e.Area+")", impactImportance(e.Impact)
		default:
			continue
		}
		out = append(out, r)
	}
	return out
}

func aliasName(a config.ConsensusAlias) string {
	if a.Name != "" {
		return a.Name
	}
	return a.FF
}

// carried reports a calendar event of ours of region that publishes series
// within 12 hours of at.
func carried(own []model.ReleaseEvent, region, series string, at time.Time) bool {
	return slices.ContainsFunc(own, func(e model.ReleaseEvent) bool {
		d := e.ScheduledAt.Sub(at)
		return e.Source != ConsensusSource && e.Region == region && e.Status != model.StatusRescheduled &&
			d > -12*time.Hour && d < 12*time.Hour && slices.Contains(e.Related.Series, series)
	})
}

// impactImportance maps the feed's impact to our importance.
func impactImportance(impact string) string {
	switch impact {
	case "High":
		return "high"
	case "Medium":
		return "medium"
	}
	return "low"
}

// syncConsensusReleases stores the events of the week [from, to]: each name
// synced over the window, a name stored before but no longer listed synced
// empty (its event becomes rescheduled), as calendar.Source does for
// dynamic names.
func syncConsensusReleases(tx *sql.Tx, evs []model.ReleaseEvent, stored []model.ReleaseEvent, from, to time.Time) (store.SyncResult, error) {
	var res store.SyncResult
	byName := map[string][]model.ReleaseEvent{}
	for _, e := range evs {
		byName[e.Name] = append(byName[e.Name], e)
	}
	for _, e := range stored {
		if e.Source == ConsensusSource {
			if _, ok := byName[e.Name]; !ok {
				byName[e.Name] = nil
			}
		}
	}
	names := make([]string, 0, len(byName))
	for n := range byName {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		r, err := store.SyncReleases(tx, ConsensusSource, n, from, to.Add(time.Second), byName[n])
		if err != nil {
			return res, fmt.Errorf("consensus releases %s: %w", n, err)
		}
		res.Inserted += r.Inserted
		res.Updated += r.Updated
		res.Rescheduled += r.Rescheduled
	}
	return res, nil
}
