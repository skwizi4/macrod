package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/robfig/cron/v3"

	"macro-collector/internal/transform"
)

// Consensus is the section of the consensus forecasts (batch B0, D31): the
// Forex Factory weekly feed is the consensus of record, polled through the
// week (the last snapshot before a release is kept); Nasdaq's economic
// calendar is the fallback, the history and the actual value of releases
// we have no series for (PMI).
type Consensus struct {
	Enabled    bool   `yaml:"enabled"`
	FFURL      string `yaml:"ff_url"`
	FFCron     string `yaml:"ff_cron"` // config timezone
	NasdaqURL  string `yaml:"nasdaq_url"`
	NasdaqCron string `yaml:"nasdaq_cron"`
	NasdaqDays int    `yaml:"nasdaq_days"` // days back read by each Nasdaq run
	// Currencies map the feed's currencies to regions, Countries the
	// Nasdaq countries; events of others are not stored.
	Currencies map[string]string `yaml:"currencies"`
	Countries  map[string]string `yaml:"countries"`
	// HolidayImportance of the bank holidays of the feed in the calendar.
	HolidayImportance string           `yaml:"holiday_importance"`
	Events            []ConsensusAlias `yaml:"events"`
	// Actuals: Nasdaq's actual value completes a monthly series of ours
	// while its source has not got the month of the release yet (batch B3,
	// D33): UMich on FRED a month late, a ZEW file not updated.
	Actuals []ConsensusActual `yaml:"actuals"`
}

// ConsensusActual ties a Nasdaq release to a monthly series of ours: its
// actual value is stored as source SourceNasdaq, the series' id, dated the
// first day of the release's month.
type ConsensusActual struct {
	Nasdaq  string `yaml:"nasdaq"`  // title at Nasdaq
	Country string `yaml:"country"` // at Nasdaq
	Series  string `yaml:"series"`  // id of our series
}

// SourceNasdaq is the source of the actual values from Nasdaq's calendar
// (observations.source).
const SourceNasdaq = "nasdaq"

// ActualFor is the actuals entry of a Nasdaq event, if any.
func (c *Consensus) ActualFor(country, title string) (ConsensusActual, bool) {
	for _, a := range c.Actuals {
		if a.Country == country && a.Nasdaq == title {
			return a, true
		}
	}
	return ConsensusActual{}, false
}

// ConsensusAlias ties a calendar event to our data: a series and the
// transform its forecast is in, or, for a release we have no series for,
// a calendar row of its own.
type ConsensusAlias struct {
	FF       string `yaml:"ff"`       // title in the feed
	Currency string `yaml:"currency"` // of the feed
	Nasdaq   string `yaml:"nasdaq"`   // title at Nasdaq; "" — none
	Country  string `yaml:"country"`  // at Nasdaq
	Name     string `yaml:"name"`     // in the reports
	// Series and Transform: the forecast is of this transform of the
	// series; Scale converts the forecast to the series' units.
	Series    string  `yaml:"series"`
	Transform string  `yaml:"transform"`
	Scale     float64 `yaml:"scale"`
	// Calendar: a row of its own in the calendar (no series of ours).
	Calendar   bool   `yaml:"calendar"`
	Importance string `yaml:"importance"`
	// Actual "nasdaq": the actual value is Nasdaq's (no source of ours).
	Actual string `yaml:"actual"`
}

// Key identifies the alias: the feed's currency and title.
func (a ConsensusAlias) Key() string { return a.Currency + "|" + a.FF }

// ConsensusTransforms are the transforms a forecast can be read in.
var ConsensusTransforms = []string{transform.Level, transform.Diff, transform.MoM, transform.YoY, transform.QoQA, transform.QoQ}

// Region of the alias: of its currency.
func (c *Consensus) Region(a ConsensusAlias) string { return c.Currencies[a.Currency] }

// ByKey finds an alias by the feed's currency and title.
func (c *Consensus) ByKey(currency, title string) (ConsensusAlias, bool) {
	i := slices.IndexFunc(c.Events, func(a ConsensusAlias) bool { return a.Currency == currency && a.FF == title })
	if i < 0 {
		return ConsensusAlias{}, false
	}
	return c.Events[i], true
}

// CurrencyList and CountryList are the areas stored, sorted.
func (c *Consensus) CurrencyList() []string { return sortedKeys(c.Currencies) }

// CountryList: see CurrencyList.
func (c *Consensus) CountryList() []string { return sortedKeys(c.Countries) }

func (c *Config) validateConsensus() error {
	s := &c.Consensus
	if !s.Enabled {
		return nil
	}
	var errs []error
	for k, u := range map[string]string{"ff_url": s.FFURL, "nasdaq_url": s.NasdaqURL} {
		if !strings.HasPrefix(u, "https://") {
			errs = append(errs, fmt.Errorf("consensus.%s %q: want an https URL", k, u))
		}
	}
	if !strings.Contains(s.NasdaqURL, "{date}") {
		errs = append(errs, fmt.Errorf("consensus.nasdaq_url %q: no {date}", s.NasdaqURL))
	}
	for k, spec := range map[string]string{"ff_cron": s.FFCron, "nasdaq_cron": s.NasdaqCron} {
		if _, err := cron.ParseStandard(spec); err != nil {
			errs = append(errs, fmt.Errorf("consensus.%s %q: %w", k, spec, err))
		}
	}
	if s.NasdaqDays < 1 || s.NasdaqDays > 31 {
		errs = append(errs, fmt.Errorf("consensus.nasdaq_days %d: want 1..31", s.NasdaqDays))
	}
	regions := map[string]bool{}
	for _, r := range c.Regions {
		regions[r.ID] = true
	}
	for kind, m := range map[string]map[string]string{"currencies": s.Currencies, "countries": s.Countries} {
		if len(m) == 0 {
			errs = append(errs, fmt.Errorf("consensus.%s is empty", kind))
		}
		for k, r := range m {
			if !regions[r] {
				errs = append(errs, fmt.Errorf("consensus.%s %s: unknown region %q", kind, k, r))
			}
		}
	}
	if !validImportance(s.HolidayImportance) {
		errs = append(errs, fmt.Errorf("consensus.holiday_importance %q: want high, medium or low", s.HolidayImportance))
	}
	known := c.knownSeries()
	seen := map[string]bool{}
	for i, a := range s.Events {
		at := fmt.Sprintf("consensus.events[%d] %q", i, a.FF)
		if a.FF == "" {
			errs = append(errs, fmt.Errorf("%s: ff is empty", at))
		}
		if _, ok := s.Currencies[a.Currency]; !ok {
			errs = append(errs, fmt.Errorf("%s: currency %q not in consensus.currencies", at, a.Currency))
		}
		if seen[a.Key()] {
			errs = append(errs, fmt.Errorf("%s: listed twice for %s", at, a.Currency))
		}
		seen[a.Key()] = true
		if a.Nasdaq != "" {
			if _, ok := s.Countries[a.Country]; !ok {
				errs = append(errs, fmt.Errorf("%s: country %q not in consensus.countries", at, a.Country))
			}
		}
		switch {
		case a.Series != "" && a.Calendar:
			errs = append(errs, fmt.Errorf("%s: series and calendar exclude each other", at))
		case a.Series != "":
			if !known[a.Series] {
				errs = append(errs, fmt.Errorf("%s: unknown series %q", at, a.Series))
			}
			if !slices.Contains(ConsensusTransforms, a.Transform) {
				errs = append(errs, fmt.Errorf("%s: transform %q: want one of %v", at, a.Transform, ConsensusTransforms))
			}
		case a.Calendar:
			if a.Name == "" || !validImportance(a.Importance) {
				errs = append(errs, fmt.Errorf("%s: a calendar row needs a name and an importance (high, medium, low)", at))
			}
		default:
			errs = append(errs, fmt.Errorf("%s: want series or calendar", at))
		}
		if a.Importance != "" && !validImportance(a.Importance) {
			errs = append(errs, fmt.Errorf("%s: importance %q: want high, medium or low", at, a.Importance))
		}
		if a.Scale < 0 {
			errs = append(errs, fmt.Errorf("%s: negative scale", at))
		}
		if a.Actual != "" && (a.Actual != "nasdaq" || a.Nasdaq == "" || a.Series != "") {
			errs = append(errs, fmt.Errorf("%s: actual %q: only \"nasdaq\", with a nasdaq title and no series", at, a.Actual))
		}
	}
	seenActual := map[string]bool{}
	for i, a := range s.Actuals {
		at := fmt.Sprintf("consensus.actuals[%d] %q", i, a.Nasdaq)
		if a.Nasdaq == "" || a.Series == "" {
			errs = append(errs, fmt.Errorf("%s: want nasdaq and series", at))
		}
		if _, ok := s.Countries[a.Country]; !ok {
			errs = append(errs, fmt.Errorf("%s: country %q not in consensus.countries", at, a.Country))
		}
		if !known[a.Series] {
			errs = append(errs, fmt.Errorf("%s: unknown series %q", at, a.Series))
		}
		if seenActual[a.Series] {
			errs = append(errs, fmt.Errorf("%s: series %s listed twice", at, a.Series))
		}
		seenActual[a.Series] = true
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	for i := range s.Events {
		if s.Events[i].Scale == 0 {
			s.Events[i].Scale = 1
		}
	}
	return nil
}

func validImportance(s string) bool { return s == "high" || s == "medium" || s == "low" }
