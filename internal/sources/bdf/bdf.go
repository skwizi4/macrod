// Package bdf reads series of the Banque de France Webstat API (batch B18,
// LOOKUP 2026-11-29: webstat.banque-france.fr, "Webstat API Guide"): the
// constant maturity yields of French government bonds (TEC, dataset FM,
// FM.D.FR.EUR.FR2.BB.FRMOYTEC<n>.HSTA, daily, percent, source Euronext).
//
// The API needs a personal key (WEBSTAT_API_KEY), sent in the header
// "Authorization: Apikey <key>"; a missing or unknown key gets a
// NotFoundResource error. Terms (legal notices): reuse is free with the
// source and the date of the last update stated, for data whose source is
// the Banque de France alone; TEC's source is Euronext, so the series go to
// the agents only, never to the site (D21).
package bdf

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
const Source = "bdf"

// EnvAPIKey holds the personal Webstat API key.
const EnvAPIKey = "WEBSTAT_API_KEY"

// AuthHeader is the request header of the key: "Apikey <key>".
const AuthHeader = "Authorization"

// Client reads Webstat observations.
type Client struct {
	http     *httpx.Client
	endpoint string // https://webstat.banque-france.fr/api/explore/v2.1
	log      *slog.Logger
}

// New returns a client of the API at endpoint; h must send the key
// (httpx.WithHeader(AuthHeader, "Apikey "+key)).
func New(endpoint string, h *httpx.Client, log *slog.Logger) *Client {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Client{http: h, endpoint: strings.TrimRight(endpoint, "/"), log: log}
}

// Name implements sources.NumericSource.
func (c *Client) Name() string { return Source }

// URL is the observations of key from since on, oldest first (all of them
// when since is zero).
func (c *Client) URL(key string, since time.Time) string {
	q := url.Values{}
	q.Set("refine", `series_key:"`+key+`"`)
	q.Set("order_by", "time_period_start")
	if !since.IsZero() {
		q.Set("where", "time_period_start>=date'"+since.Format(time.DateOnly)+"'")
	}
	return c.endpoint + "/catalog/datasets/observations/exports/json?" + q.Encode()
}

// FetchSeries implements sources.NumericSource.
func (c *Client) FetchSeries(ctx context.Context, key string, since time.Time) ([]model.Observation, error) {
	body, err := c.http.Get(ctx, c.URL(key, since))
	if err != nil {
		return nil, fmt.Errorf("bdf fetch %s: %w", key, err)
	}
	obs, err := Parse(body, key)
	if err != nil {
		return nil, fmt.Errorf("bdf fetch %s: %w", key, err)
	}
	return obs, nil
}

// FixtureName is the recorded response of key.
func FixtureName(key string) string { return key + ".json" }

// RecordFixtures saves the last year of each key as served (record-fixtures;
// needs the key).
func (c *Client) RecordFixtures(ctx context.Context, dir string, keys []string, now time.Time) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var out []string
	for _, k := range keys {
		body, err := c.http.Get(ctx, c.URL(k, now.AddDate(-1, 0, 0)))
		if err != nil {
			return out, fmt.Errorf("bdf record %s: %w", k, err)
		}
		if _, err := Parse(body, k); err != nil {
			return out, fmt.Errorf("bdf record %s: %w", k, err)
		}
		name := FixtureName(k)
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
			return out, err
		}
		out = append(out, name)
	}
	return out, nil
}

// Parse decodes an observations export of series key: an array of
// {series_key, time_period_start, obs_value}, or an error object (no or a
// wrong key). Days without a value are
// skipped; the days must rise.
func Parse(body []byte, key string) ([]model.Observation, error) {
	trimmed := strings.TrimSpace(string(body))
	if strings.HasPrefix(trimmed, "{") {
		// The guide documents {error_code, message} for an unknown key; an
		// empty one gets {"error": "API key is empty"} (2026-11-29).
		var e struct {
			Code    string `json:"error_code"`
			Message string `json:"message"`
			Error   string `json:"error"`
		}
		if err := json.Unmarshal(body, &e); err == nil && (e.Code != "" || e.Error != "") {
			return nil, fmt.Errorf("webstat %s%s%s (API key missing or wrong?)", e.Code, e.Message, e.Error)
		}
		return nil, fmt.Errorf("webstat: not an array of observations")
	}
	var rows []struct {
		SeriesKey string   `json:"series_key"`
		Start     string   `json:"time_period_start"`
		Value     *float64 `json:"obs_value"`
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	out := make([]model.Observation, 0, len(rows))
	for _, r := range rows {
		if r.SeriesKey != key {
			return nil, fmt.Errorf("series %q in the response of %s", r.SeriesKey, key)
		}
		if r.Value == nil {
			continue
		}
		d, err := time.Parse(time.DateOnly, r.Start)
		if err != nil {
			return nil, fmt.Errorf("%s: date %q: %w", key, r.Start, err)
		}
		if n := len(out); n > 0 && !d.After(out[n-1].Date) {
			return nil, fmt.Errorf("%s: day %s is not after %s", key, r.Start, out[n-1].Date.Format(time.DateOnly))
		}
		out = append(out, model.Observation{Date: d, Value: *r.Value})
	}
	return out, nil
}
