// Package ff reads the Forex Factory weekly calendar feed
// (nfs.faireconomy.media/ff_calendar_thisweek.json; no key, the current
// week only, no actual values; LOOKUP CN1, 2026-11-23). Its forecast is the
// consensus of record (D31).
package ff

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"macro-collector/internal/model"
	"macro-collector/internal/sources/httpx"
)

// Source is consensus.source of the feed's events.
const Source = "ff"

// ImpactHoliday marks a bank holiday in the feed.
const ImpactHoliday = "Holiday"

// Client fetches the feed.
type Client struct {
	http *httpx.Client
	url  string
}

// New returns a client.
func New(url string, h *httpx.Client) *Client { return &Client{http: h, url: url} }

// Week returns the events of the feed's week in currencies (all if empty).
func (c *Client) Week(ctx context.Context, currencies []string) ([]model.ConsensusEvent, error) {
	body, err := c.http.Get(ctx, c.url)
	if err != nil {
		return nil, fmt.Errorf("ff week: %w", err)
	}
	evs, err := Parse(body, currencies)
	if err != nil {
		return nil, fmt.Errorf("ff week: %w", err)
	}
	return evs, nil
}

// Parse decodes the feed, keeping the events of currencies (all if empty).
func Parse(body []byte, currencies []string) ([]model.ConsensusEvent, error) {
	var raw []struct {
		Title    string `json:"title"`
		Country  string `json:"country"`
		Date     string `json:"date"`
		Impact   string `json:"impact"`
		Forecast string `json:"forecast"`
		Previous string `json:"previous"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	out := make([]model.ConsensusEvent, 0, len(raw))
	for _, r := range raw {
		if len(currencies) > 0 && !slices.Contains(currencies, r.Country) {
			continue
		}
		at, err := time.Parse(time.RFC3339, r.Date)
		if err != nil {
			return nil, fmt.Errorf("event %q date %q: %w", r.Title, r.Date, err)
		}
		out = append(out, model.ConsensusEvent{Source: Source, Area: r.Country, Title: r.Title, ScheduledAt: at.UTC(),
			Impact: r.Impact, Forecast: r.Forecast, Previous: r.Previous})
	}
	return out, nil
}
