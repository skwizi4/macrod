// Package ofr reads series of the Office of Financial Research's Short-term
// Funding Monitor API (batch B22, LOOKUP 2026-11-30:
// data.financialresearch.gov/v1, no key): the money market fund monitor —
// total investments of all money market funds, retail and institutional,
// and their split (Treasuries, repo, repo with the Federal Reserve). It
// replaces the ICI weekly release, which refuses programs (403). Monthly,
// about a month late, values in dollars at the month end.
//
// A response is [["2026-10-31", 8473378242355.38], …], oldest first.
package ofr

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"macro-collector/internal/model"
	"macro-collector/internal/sources/httpx"
)

// Source is the source name (observations.source, fetch_state prefix).
const Source = "ofr"

// Client reads OFR time series.
type Client struct {
	http     *httpx.Client
	endpoint string // https://data.financialresearch.gov/v1
	keys     []string
	log      *slog.Logger
}

// New returns a client of the API at endpoint; keys are the mnemonics of
// the configured series (for record-fixtures).
func New(endpoint string, keys []string, h *httpx.Client, log *slog.Logger) *Client {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Client{http: h, endpoint: strings.TrimRight(endpoint, "/"), keys: keys, log: log}
}

// Name implements sources.NumericSource.
func (c *Client) Name() string { return Source }

// URL is the time series of mnemonic.
func (c *Client) URL(mnemonic string) string {
	return c.endpoint + "/series/timeseries?mnemonic=" + url.QueryEscape(mnemonic)
}

// FetchSeries implements sources.NumericSource: the months since since, in
// millions of dollars, each dated the first day of its month.
func (c *Client) FetchSeries(ctx context.Context, key string, since time.Time) ([]model.Observation, error) {
	body, err := c.http.Get(ctx, c.URL(key))
	if err != nil {
		return nil, fmt.Errorf("ofr fetch %s: %w", key, err)
	}
	obs, err := Parse(body)
	if err != nil {
		return nil, fmt.Errorf("ofr fetch %s: %w", key, err)
	}
	for len(obs) > 0 && obs[0].Date.Before(since) {
		obs = obs[1:]
	}
	return obs, nil
}

// Parse decodes a time series: [date, dollars] pairs (a null value is
// skipped), as millions of dollars at the first day of the month. An empty
// series or a day out of order is an error.
func Parse(body []byte) ([]model.Observation, error) {
	var raw [][2]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("empty series")
	}
	out := make([]model.Observation, 0, len(raw))
	for _, r := range raw {
		day, ok := r[0].(string)
		if !ok {
			return nil, fmt.Errorf("date %v", r[0])
		}
		d, err := time.Parse(time.DateOnly, day)
		if err != nil {
			return nil, fmt.Errorf("date %q: %w", day, err)
		}
		v, ok := r[1].(float64)
		if !ok {
			continue // null
		}
		m := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
		if n := len(out); n > 0 && !m.After(out[n-1].Date) {
			return nil, fmt.Errorf("month %s is not after %s", m.Format("2006-01"), out[n-1].Date.Format("2006-01"))
		}
		out = append(out, model.Observation{Date: m, Value: v / 1e6})
	}
	return out, nil
}

// FixtureName is the recorded series of mnemonic in testdata/ofr.
func FixtureName(mnemonic string) string { return mnemonic + ".json" }

// RecordFixtures saves each configured series as served (record-fixtures).
func (c *Client) RecordFixtures(ctx context.Context, dir string) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var out []string
	for _, k := range c.keys {
		body, err := c.http.Get(ctx, c.URL(k))
		if err != nil {
			return out, fmt.Errorf("ofr record %s: %w", k, err)
		}
		if _, err := Parse(body); err != nil {
			return out, fmt.Errorf("ofr record %s: %w", k, err)
		}
		name := FixtureName(k)
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
			return out, err
		}
		out = append(out, name)
	}
	return out, nil
}
