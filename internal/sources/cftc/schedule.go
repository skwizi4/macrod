package cftc

import (
	"slices"
	"time"
)

// Release schedule of the COT reports (cftc.gov, "Commitments of Traders
// Release Schedule"): a report holds the positions of a Tuesday and is
// released on the Friday after it at 15:30 ET; a federal holiday moves the
// release to a later day, which the config lists (cftc.delayed_releases).
const (
	ReleaseHour   = 15
	ReleaseMinute = 30
)

// NextRelease is the day the report after the one dated reportDate (a
// Tuesday) is expected: the Friday ten days later, or a delayed day of the
// schedule in that release week (up to the Thursday after that Friday).
// delayed tells which it is.
func NextRelease(reportDate time.Time, delayedDays []time.Time) (day time.Time, delayed bool) {
	d := time.Date(reportDate.Year(), reportDate.Month(), reportDate.Day(), 0, 0, 0, 0, time.UTC)
	friday := d.AddDate(0, 0, 10)
	days := slices.SortedFunc(slices.Values(delayedDays), time.Time.Compare)
	for _, x := range days {
		x = time.Date(x.Year(), x.Month(), x.Day(), 0, 0, 0, 0, time.UTC)
		if x.After(friday) && !x.After(friday.AddDate(0, 0, 6)) {
			return x, true
		}
	}
	return friday, false
}

// eastern is the zone of the release time; a fixed EST if the zone
// database is missing.
var eastern = func() *time.Location {
	if loc, err := time.LoadLocation("America/New_York"); err == nil {
		return loc
	}
	return time.FixedZone("EST", -5*3600)
}()

// ReleaseAt is the moment of a release day: 15:30 New York time.
func ReleaseAt(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), ReleaseHour, ReleaseMinute, 0, 0, eastern)
}
