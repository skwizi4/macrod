// Package boc reads series of the Bank of Canada Valet API
// (bankofcanada.ca/valet; no key; LOOKUP B6-CA, 2026-11-23): benchmark
// bond yields (BD.CDN.2YR.DQ.YLD, BD.CDN.10YR.DQ.YLD) and the target for
// the overnight rate (V39079). Terms (bankofcanada.ca/terms): free reuse
// with the Bank of Canada named as the source; do not get around the
// limits on the number or frequency of requests (not published).
//
// A response lists observations as {"d": "2026-11-20", "<id>": {"v":
// "3.19"}}: the date and the series sit side by side in one object, and on
// a holiday the series key is missing (or its value null).
package boc

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"

	"macro-collector/internal/model"
	"macro-collector/internal/sources/httpx"
)

// Source is the source name (observations.source, fetch_state prefix).
const Source = "boc"

// Client reads Valet observations.
type Client struct {
	http     *httpx.Client
	endpoint string // …/valet
	log      *slog.Logger
}

// New returns a client of the Valet API at endpoint.
func New(endpoint string, h *httpx.Client, log *slog.Logger) *Client {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Client{http: h, endpoint: strings.TrimRight(endpoint, "/"), log: log}
}

// Name implements sources.NumericSource.
func (c *Client) Name() string { return Source }

// URL is the observations of key from since on (the whole history when
// since is zero).
func (c *Client) URL(key string, since time.Time) string {
	u := c.endpoint + "/observations/" + url.PathEscape(key) + "/json"
	if !since.IsZero() {
		u += "?start_date=" + since.Format(time.DateOnly)
	}
	return u
}

// FetchSeries implements sources.NumericSource.
func (c *Client) FetchSeries(ctx context.Context, key string, since time.Time) ([]model.Observation, error) {
	if since.IsZero() {
		since = time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC) // Valet without start_date returns the latest value only
	}
	body, err := c.http.Get(ctx, c.URL(key, since))
	if err != nil {
		return nil, fmt.Errorf("boc fetch %s: %w", key, err)
	}
	obs, err := Parse(body, key)
	if err != nil {
		return nil, fmt.Errorf("boc fetch %s: %w", key, err)
	}
	return obs, nil
}

// Parse decodes a Valet observations response for series key. Days without
// a value of the series are skipped.
func Parse(body []byte, key string) ([]model.Observation, error) {
	var raw struct {
		SeriesDetail map[string]json.RawMessage   `json:"seriesDetail"`
		Observations []map[string]json.RawMessage `json:"observations"`
		Message      string                       `json:"message"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	if _, ok := raw.SeriesDetail[key]; !ok {
		if raw.Message != "" {
			return nil, fmt.Errorf("series %s: %s", key, raw.Message)
		}
		return nil, fmt.Errorf("series %s not in the response", key)
	}
	out := make([]model.Observation, 0, len(raw.Observations))
	for _, row := range raw.Observations {
		var day string
		if err := json.Unmarshal(row["d"], &day); err != nil {
			return nil, fmt.Errorf("observation date: %w", err)
		}
		d, err := time.Parse(time.DateOnly, day)
		if err != nil {
			return nil, fmt.Errorf("observation date %q: %w", day, err)
		}
		cell, ok := row[key]
		if !ok || string(cell) == "null" {
			continue // a holiday
		}
		var v struct {
			V *string `json:"v"`
		}
		if err := json.Unmarshal(cell, &v); err != nil {
			return nil, fmt.Errorf("%s %s: %w", key, day, err)
		}
		if v.V == nil || strings.TrimSpace(*v.V) == "" {
			continue
		}
		x, err := strconv.ParseFloat(strings.TrimSpace(*v.V), 64)
		if err != nil {
			return nil, fmt.Errorf("%s %s: value %q", key, day, *v.V)
		}
		if n := len(out); n > 0 && !d.After(out[n-1].Date) {
			return nil, fmt.Errorf("%s: day %s is not after %s", key, day, out[n-1].Date.Format(time.DateOnly))
		}
		out = append(out, model.Observation{Date: d, Value: x})
	}
	return out, nil
}
