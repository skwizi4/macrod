package config

import (
	"errors"
	"fmt"
	"time"
)

// MarketHoliday is a day an exchange is closed or closes early (batch B5):
// a static list from the exchanges' calendars (NYSE, Deutsche Börse),
// shown in the region's calendar instead of the feed's vague bank holiday.
type MarketHoliday struct {
	Region   string `yaml:"region"`
	Exchange string `yaml:"exchange"` // NYSE, Xetra
	Date     string `yaml:"date"`     // YYYY-MM-DD
	Name     string `yaml:"name"`
	// Close "13:00" in TZ: an early close; Early without Close: an early
	// close whose hours the exchange has not announced yet; neither: closed.
	Close string `yaml:"close"`
	TZ    string `yaml:"tz"`
	Early bool   `yaml:"early"`

	Day      time.Time      `yaml:"-"` // Date, UTC midnight
	CloseAt  ClockTime      `yaml:"-"`
	Location *time.Location `yaml:"-"`
}

// Closed reports a full-day closure.
func (h MarketHoliday) Closed() bool { return h.Close == "" && !h.Early }

// MarketHolidaysOf are the entries of region.
func (c *Config) MarketHolidaysOf(region string) []MarketHoliday {
	var out []MarketHoliday
	for _, h := range c.MarketHolidays {
		if h.Region == region {
			out = append(out, h)
		}
	}
	return out
}

// LastMarketHolidays is the last date listed per exchange.
func (c *Config) LastMarketHolidays() map[string]time.Time {
	out := map[string]time.Time{}
	for _, h := range c.MarketHolidays {
		if h.Day.After(out[h.Exchange]) {
			out[h.Exchange] = h.Day
		}
	}
	return out
}

func (c *Config) validateMarketHolidays() error {
	regions := map[string]bool{}
	for _, r := range c.Regions {
		regions[r.ID] = true
	}
	var errs []error
	seen := map[string]bool{}
	for i := range c.MarketHolidays {
		h := &c.MarketHolidays[i]
		at := fmt.Sprintf("market_holidays[%d] %s %s", i, h.Exchange, h.Date)
		if !regions[h.Region] {
			errs = append(errs, fmt.Errorf("%s: unknown region %q", at, h.Region))
		}
		if h.Exchange == "" || h.Name == "" {
			errs = append(errs, fmt.Errorf("%s: want exchange and name", at))
		}
		d, err := time.Parse(time.DateOnly, h.Date)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: date: want YYYY-MM-DD", at))
		}
		h.Day = d
		if key := h.Exchange + "|" + h.Date; seen[key] {
			errs = append(errs, fmt.Errorf("%s: listed twice", at))
		} else {
			seen[key] = true
		}
		if h.Close != "" {
			if h.CloseAt, err = parseClock(h.Close); err != nil {
				errs = append(errs, fmt.Errorf("%s: close %q: want HH:MM", at, h.Close))
			}
			if h.Location, err = time.LoadLocation(h.TZ); err != nil || h.TZ == "" {
				errs = append(errs, fmt.Errorf("%s: tz %q: want the exchange's time zone", at, h.TZ))
			}
		}
	}
	return errors.Join(errs...)
}
