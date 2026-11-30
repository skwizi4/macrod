package export

import (
	"fmt"
	"slices"
	"strings"

	"macro-collector/internal/config"
)

// PriceDate is the latest observation of the daily (or weekly) series of
// one source in a file: a file mixing Yahoo closes of Friday with FRED
// yields of Thursday says so in its header (C1).
type PriceDate struct {
	Source string `json:"source"`
	Freq   string `json:"freq"` // d or w
	Date   Day    `json:"date"`
}

// priceSourceNames are the header names of the sources; others go by id.
var priceSourceNames = map[string]string{
	"yahoo": "Yahoo", "fred": "FRED", "bundesbank": "Бундесбанк", "ecb": "ЕЦБ", "stoxx": "STOXX",
	"cboe": "Cboe", "kalshi": "Kalshi", "polymarket": "Polymarket", "treasury": "Treasury",
	"aaii": "AAII",
}

// priceDated is a report whose header lists the dates of its prices.
type priceDated interface{ priceHeader() *Header }

func (m *MonetaryReport) priceHeader() *Header   { return &m.Header }
func (m *FiscalReport) priceHeader() *Header     { return &m.Header }
func (m *BondsReport) priceHeader() *Header      { return &m.Header }
func (m *KeyMetricsReport) priceHeader() *Header { return &m.Header }
func (m *MarketsReport) priceHeader() *Header    { return &m.Header }
func (m *SentimentReport) priceHeader() *Header  { return &m.Header }

// priceDates are the latest dates of the daily and weekly series loaded for
// the report being built, one per source and frequency, latest first.
// Derived series are left out: their dates are those of their legs.
func priceDates(vs []view) []PriceDate {
	out := []PriceDate{}
	for _, v := range vs {
		if v.Last.IsZero() || v.Freq != "d" && v.Freq != "w" || v.Source == config.SourceDerived {
			continue
		}
		i := slices.IndexFunc(out, func(p PriceDate) bool { return p.Source == v.Source && p.Freq == v.Freq })
		switch {
		case i < 0:
			out = append(out, PriceDate{Source: v.Source, Freq: v.Freq, Date: Day{v.Last}})
		case v.Last.After(out[i].Date.Time):
			out[i].Date = Day{v.Last}
		}
	}
	slices.SortStableFunc(out, func(a, b PriceDate) int {
		if a.Freq != b.Freq {
			return strings.Compare(a.Freq, b.Freq) // daily first
		}
		return b.Date.Compare(a.Date.Time)
	})
	return out
}

// priceDatesLine is the header line "Yahoo 2026-11-13; FRED 2026-11-12
// (лаг 1 д.); FRED weekly 2026-11-06 (недельный)"; empty when every daily
// series of the file is of one day and there is no weekly one.
func priceDatesLine(ps []PriceDate) string {
	if len(ps) == 0 {
		return ""
	}
	var latest Day
	days := map[string]bool{}
	weekly := false
	for _, p := range ps {
		if p.Freq == "d" {
			days[p.Date.Format("2006-01-02")] = true
			if p.Date.After(latest.Time) {
				latest = p.Date
			}
		} else {
			weekly = true
		}
	}
	if len(days) <= 1 && !weekly {
		return ""
	}
	parts := make([]string, len(ps))
	for i, p := range ps {
		name := priceSourceNames[p.Source]
		if name == "" {
			name = p.Source
		}
		s := name + " " + p.Date.Format("2006-01-02")
		switch {
		case p.Freq == "w":
			s += " (недельный)"
		case p.Date.Before(latest.Time):
			s += fmt.Sprintf(" (лаг %d д.)", int(latest.Sub(p.Date.Time).Hours()/24))
		}
		parts[i] = s
	}
	return strings.Join(parts, "; ")
}
