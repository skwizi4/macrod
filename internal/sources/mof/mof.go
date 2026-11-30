// Package mof reads the JGB yield curve of the Ministry of Finance Japan
// (mof.go.jp/english/policy/jgbs/reference/interest_rate; no key; LOOKUP
// B6-JP, 2026-11-23). Terms (mof.go.jp/english/about_mof/notice): Public
// Data License 1.0, the source to be named.
//
// Two CSV files: CurrentFile, the current month, and HistoryFile, every day
// since 1974-09-24 (~1.2 MB). Each starts with a title row ("Interest Rate
// (November 2026)"), then the header "Date,1Y,2Y,…,40Y", then one row per
// business day ("2026/11/2", percent, "-" for no value); the current file
// ends with notes that are not UTF-8. The Ministry publishes with a delay
// of about two business days.
//
// A series key is the maturity as in the header: "2Y", "10Y".
package mof

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"macro-collector/internal/model"
	"macro-collector/internal/sources/httpx"
)

// Source is the source name (observations.source, fetch_state prefix).
const Source = "mof"

// Files under the endpoint.
const (
	CurrentFile = "jgbcme.csv"
	HistoryFile = "historical/jgbcme_all.csv"
)

const (
	cacheTTL   = 10 * time.Minute   // the current file, for the other maturities of a run
	historyTTL = 7 * 24 * time.Hour // the history file: asked for on a backfill
	dateLayout = "2006/1/2"         // days and months are not zero-padded
	bom        = "\xef\xbb\xbf"
)

// Curve is a parsed file: rates in percent by day and maturity.
type Curve struct {
	Days  []time.Time
	Rates map[string][]float64 // maturity → value per day, NaN when "-"
}

// Client reads the files.
type Client struct {
	http     *httpx.Client
	endpoint string
	log      *slog.Logger
	now      func() time.Time

	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	curve Curve
	at    time.Time
}

// New returns a client of the files under endpoint.
func New(endpoint string, h *httpx.Client, log *slog.Logger) *Client {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Client{http: h, endpoint: strings.TrimRight(endpoint, "/"), log: log, now: time.Now, cache: map[string]cached{}}
}

// Name implements sources.NumericSource.
func (c *Client) Name() string { return Source }

// URL is the address of a file.
func (c *Client) URL(file string) string { return c.endpoint + "/" + file }

// FetchSeries implements sources.NumericSource: the yield of one maturity
// from since on. The history file is read only when since is before the
// first day of the current file.
func (c *Client) FetchSeries(ctx context.Context, key string, since time.Time) ([]model.Observation, error) {
	cur, err := c.curve(ctx, CurrentFile)
	if err != nil {
		return nil, fmt.Errorf("mof fetch %s: %w", key, err)
	}
	if _, ok := cur.Rates[key]; !ok {
		return nil, fmt.Errorf("mof fetch %s: no maturity %q in the header", key, key)
	}
	curves := []Curve{cur}
	if len(cur.Days) == 0 || since.IsZero() || since.Before(cur.Days[0]) {
		hist, err := c.curve(ctx, HistoryFile)
		if err != nil {
			return nil, fmt.Errorf("mof fetch %s: %w", key, err)
		}
		curves = []Curve{hist, cur}
	}
	var out []model.Observation
	for _, cv := range curves {
		for i, d := range cv.Days {
			v := cv.Rates[key][i]
			if math.IsNaN(v) || (!since.IsZero() && d.Before(since)) {
				continue
			}
			if n := len(out); n > 0 && !d.After(out[n-1].Date) {
				if d.Equal(out[n-1].Date) { // the files overlap: the current one wins
					out[n-1].Value = v
				}
				continue
			}
			out = append(out, model.Observation{Date: d, Value: v})
		}
	}
	return out, nil
}

// curve reads one file, from the cache if it is fresh.
func (c *Client) curve(ctx context.Context, file string) (Curve, error) {
	ttl := cacheTTL
	if file == HistoryFile {
		ttl = historyTTL
	}
	c.mu.Lock()
	if e, ok := c.cache[file]; ok && c.now().Sub(e.at) < ttl {
		c.mu.Unlock()
		return e.curve, nil
	}
	c.mu.Unlock()
	body, err := c.http.Get(ctx, c.URL(file))
	if err != nil {
		return Curve{}, err
	}
	cv, err := Parse(body)
	if err != nil {
		return Curve{}, fmt.Errorf("%s: %w", file, err)
	}
	c.mu.Lock()
	c.cache[file] = cached{curve: cv, at: c.now()}
	c.mu.Unlock()
	return cv, nil
}

// Parse reads a file. Rows before the "Date," header and rows whose first
// cell is not a date (blank rows, notes) are skipped.
func Parse(body []byte) (Curve, error) {
	body = bytes.TrimPrefix(body, []byte(bom))
	r := csv.NewReader(bytes.NewReader(body))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	var cols map[int]string
	cv := Curve{Rates: map[string][]float64{}}
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Curve{}, fmt.Errorf("csv: %w", err)
		}
		if len(rec) == 0 {
			continue
		}
		first := strings.TrimSpace(rec[0])
		if cols == nil {
			if first != "Date" {
				continue // the title row
			}
			cols = map[int]string{}
			for j, h := range rec[1:] {
				if h = strings.TrimSpace(h); h != "" {
					cols[j+1] = h
					cv.Rates[h] = []float64{}
				}
			}
			if len(cols) == 0 {
				return Curve{}, errors.New("header has no maturities")
			}
			continue
		}
		d, err := time.Parse(dateLayout, first)
		if err != nil {
			continue // a blank row or a note
		}
		if n := len(cv.Days); n > 0 && !d.After(cv.Days[n-1]) {
			return Curve{}, fmt.Errorf("day %s is not after %s", d.Format(time.DateOnly), cv.Days[n-1].Format(time.DateOnly))
		}
		cv.Days = append(cv.Days, d)
		for j, key := range cols {
			v := math.NaN()
			if j < len(rec) {
				s := strings.TrimSpace(rec[j])
				if s != "" && s != "-" {
					f, err := strconv.ParseFloat(s, 64)
					if err != nil || math.IsInf(f, 0) {
						return Curve{}, fmt.Errorf("%s, %s: value %q", d.Format(time.DateOnly), key, s)
					}
					v = f
				}
			}
			cv.Rates[key] = append(cv.Rates[key], v)
		}
	}
	if cols == nil {
		return Curve{}, errors.New("no \"Date,\" header")
	}
	return cv, nil
}
