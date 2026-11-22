package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/robfig/cron/v3"
)

// Daily is the morning brief: one compact file written on weekdays before
// the European open for a scheduled Claude task (beyond the spec, approved
// by the user 2026-11-20). It reads only stored data: the close of the
// previous trading day, the calendar of today and the week, yesterday's
// events with the market's reaction, and the posts of the last hours.
type Daily struct {
	Enabled bool   `yaml:"enabled"`
	Cron    string `yaml:"cron"` // config timezone; default weekdays 08:00
	Dir     string `yaml:"dir"`  // under export.exchange_dir; default "daily"
	File    string `yaml:"file"` // default "morning.md"; archive: <dir>/archive/<date>.md
	// MaxChars bounds the file (~4 characters a token); over it posts are
	// cut first, then the week ahead. Default 24000.
	MaxChars int `yaml:"max_chars"`
	// PostHours is how far back posts and official texts are read; on
	// Monday the weekend is added. Default 24.
	PostHours   int `yaml:"post_hours"`
	PostsPerTag int `yaml:"posts_per_tag"` // default 3
	PostChars   int `yaml:"post_chars"`    // text of one post; default 280

	Indices    []string      `yaml:"indices"`    // series (source/id): closes, changes, MA50/MA200
	Background []string      `yaml:"background"` // series shown in one short table
	Stocks     []DailyStocks `yaml:"stocks"`
	Bonds      []DailyBonds  `yaml:"bonds"`
	Spreads    []string      `yaml:"spreads"` // series of spreads in b.p. (BTP-Bund)
	// Regions whose calendars, reactions and texts are read; default all.
	Regions []string `yaml:"regions"`
}

// DailyStocks is one table of stocks.
type DailyStocks struct {
	Name    string   `yaml:"name"`    // "Германия"
	Symbols []string `yaml:"symbols"` // configured Yahoo symbols
	// Earnings: "nasdaq" asks Nasdaq for the next report date of the
	// symbols without one in the calendar (the earnings calendar covers
	// only the EDGAR companies); empty: the issuers' dates only.
	Earnings string `yaml:"earnings"`
}

// DailyBonds is one country's curve: series by tenor.
type DailyBonds struct {
	Country string            `yaml:"country"`
	Note    string            `yaml:"note"`   // shown under the table: source, lag
	Tenors  map[string]string `yaml:"tenors"` // DailyTenors key → series
}

// DailyTenors are the curve columns, in order.
var DailyTenors = []string{"1Y", "2Y", "5Y", "10Y", "30Y"}

// DailyEarningsNasdaq is the value of stocks[].earnings for Nasdaq dates.
const DailyEarningsNasdaq = "nasdaq"

// DailyNasdaqPeriod is the period of the next report date asked of Nasdaq
// for the brief (issuer_report_dates.period; one row per ticker, a moved
// date replaces it). The row's title says the time and whether the date
// is an estimate.
const DailyNasdaqPeriod = "Nasdaq"

// DailyTicker is the exchange ticker of a Yahoo symbol: SAP.DE → SAP.
func DailyTicker(symbol string) string {
	t, _, _ := strings.Cut(symbol, ".")
	return t
}

// DailyNasdaqTickers are the US tickers whose report dates are asked of Nasdaq
// for the brief: those of earnings: nasdaq tables without an EDGAR
// company (the earnings calendar has those).
func (c *Config) DailyNasdaqTickers() []string {
	if !c.Daily.Enabled || !c.Earnings.Enabled {
		return nil
	}
	var out []string
	for _, g := range c.Daily.Stocks {
		if g.Earnings != DailyEarningsNasdaq {
			continue
		}
		for _, s := range g.Symbols {
			t := DailyTicker(s)
			if slices.ContainsFunc(c.EDGAR.Companies, func(co Company) bool { return co.Ticker == t }) || slices.Contains(out, t) {
				continue
			}
			out = append(out, t)
		}
	}
	return out
}

// DailyRegions are the regions the brief reads.
func (c *Config) DailyRegions() []*Region {
	var out []*Region
	for i := range c.Regions {
		if len(c.Daily.Regions) == 0 || slices.Contains(c.Daily.Regions, c.Regions[i].ID) {
			out = append(out, &c.Regions[i])
		}
	}
	return out
}

func (c *Config) validateDaily() error {
	d := &c.Daily
	if !d.Enabled {
		return nil
	}
	if d.Cron == "" {
		d.Cron = "0 8 * * 1-5"
	}
	if d.Dir == "" {
		d.Dir = "daily"
	}
	if d.File == "" {
		d.File = "morning.md"
	}
	if d.MaxChars == 0 {
		d.MaxChars = 24000
	}
	if d.PostHours == 0 {
		d.PostHours = 24
	}
	if d.PostsPerTag == 0 {
		d.PostsPerTag = 3
	}
	if d.PostChars == 0 {
		d.PostChars = 280
	}
	var errs []error
	if _, err := cron.ParseStandard(d.Cron); err != nil {
		errs = append(errs, fmt.Errorf("daily.cron %q: %w", d.Cron, err))
	}
	if strings.ContainsAny(d.Dir, `/\`) || d.Dir == "." || d.Dir == ".." || slices.ContainsFunc(c.Regions, func(r Region) bool { return r.ID == d.Dir }) {
		errs = append(errs, fmt.Errorf("daily.dir %q: want one folder name other than a region's", d.Dir))
	}
	if !strings.HasSuffix(d.File, ".md") || strings.ContainsAny(d.File, `/\`) {
		errs = append(errs, fmt.Errorf("daily.file %q: want a .md file name", d.File))
	}
	if d.MaxChars < 4000 || d.PostHours < 1 || d.PostHours > 96 || d.PostsPerTag < 0 || d.PostChars < 80 {
		errs = append(errs, errors.New("daily: max_chars ≥ 4000, post_hours 1–96, posts_per_tag ≥ 0, post_chars ≥ 80"))
	}
	series := func(where, name string) {
		if _, ok := c.ResolveSeries(name); !ok {
			errs = append(errs, fmt.Errorf("daily.%s: %q is not a configured series", where, name))
		}
	}
	for _, s := range d.Indices {
		series("indices", s)
	}
	for _, s := range d.Background {
		series("background", s)
	}
	for _, s := range d.Spreads {
		series("spreads", s)
	}
	for i, g := range d.Stocks {
		if g.Name == "" || len(g.Symbols) == 0 {
			errs = append(errs, fmt.Errorf("daily.stocks[%d]: name and symbols are required", i))
		}
		if g.Earnings != "" && g.Earnings != DailyEarningsNasdaq {
			errs = append(errs, fmt.Errorf("daily.stocks[%d].earnings %q: want nasdaq or nothing", i, g.Earnings))
		}
		for _, s := range g.Symbols {
			if _, ok := c.Yahoo.Symbol(s); !ok {
				errs = append(errs, fmt.Errorf("daily.stocks[%d]: %s is not in yahoo.symbols", i, s))
			}
		}
	}
	for i, b := range d.Bonds {
		if b.Country == "" || len(b.Tenors) == 0 {
			errs = append(errs, fmt.Errorf("daily.bonds[%d]: country and tenors are required", i))
		}
		for t, s := range b.Tenors {
			if !slices.Contains(DailyTenors, t) {
				errs = append(errs, fmt.Errorf("daily.bonds[%d] %s: tenor %q: want one of %s", i, b.Country, t, strings.Join(DailyTenors, ", ")))
			}
			series(fmt.Sprintf("bonds[%d].%s", i, t), s)
		}
	}
	for _, id := range d.Regions {
		if !slices.ContainsFunc(c.Regions, func(r Region) bool { return r.ID == id }) {
			errs = append(errs, fmt.Errorf("daily.regions: unknown region %q", id))
		}
	}
	return errors.Join(errs...)
}
