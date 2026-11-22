// Package ustcurve reads the U.S. Treasury Daily Par Yield Curve Rates from
// the Treasury's interest rate XML feed (home.treasury.gov, "Daily Treasury
// Par Yield Curve Rates"; LOOKUP 2026-11-20). No API key; the data is a work
// of the U.S. government.
//
// The feed is an Atom document: one entry per business day, its
// m:properties holding NEW_DATE and one element per maturity (BC_1MONTH …
// BC_30YEAR). A maturity that was not quoted on a day (the 20-year before
// 1993-10, the 30-year 2002-02 to 2006-02) is missing or m:null. The feed
// is published in the evening (ET) of the day it covers, so in the
// European morning the last value is the previous business day's.
//
// A series key is the element name: BC_1YEAR, BC_2YEAR, BC_10YEAR. One
// request covers every maturity, so the parsed responses are kept for
// cacheTTL and the series of one run share them.
package ustcurve

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"macro-collector/internal/model"
	"macro-collector/internal/sources/httpx"
)

// Source is the source name (observations.source, fetch_state prefix).
const Source = "ust_curve"

const (
	// dataKey is the feed of the par yield curve.
	dataKey = "daily_treasury_yield_curve"
	// monthWindow: a range starting at most this far back is read month by
	// month (≈20 KB each) instead of by year (≈340 KB, ~18 s).
	monthWindow = 62 * 24 * time.Hour
	// cacheTTL keeps a response for the other maturities of one run.
	cacheTTL = 10 * time.Minute
	// pastTTL keeps a past year: the loader asks for a year back on every
	// poll (its revision window), and a closed year does not change.
	pastTTL = 7 * 24 * time.Hour
)

// Client reads the feed.
type Client struct {
	http     *httpx.Client
	endpoint string // …/interest-rates/pages/xml
	log      *slog.Logger
	now      func() time.Time

	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	days []Day
	at   time.Time
}

// Day is the curve of one business day: rates in percent by element name.
type Day struct {
	Date  time.Time
	Rates map[string]float64
}

// New returns a client of the feed at endpoint.
func New(endpoint string, h *httpx.Client, log *slog.Logger) *Client {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Client{http: h, endpoint: strings.TrimRight(endpoint, "/"), log: log, now: time.Now, cache: map[string]cached{}}
}

// Name implements sources.NumericSource.
func (c *Client) Name() string { return Source }

// YearURL is the request for one calendar year.
func (c *Client) YearURL(year int) string {
	q := url.Values{"data": {dataKey}, "field_tdr_date_value": {strconv.Itoa(year)}}
	return c.endpoint + "?" + q.Encode()
}

// MonthURL is the request for the calendar month of t.
func (c *Client) MonthURL(t time.Time) string {
	q := url.Values{"data": {dataKey}, "field_tdr_date_value_month": {t.Format("200601")}}
	return c.endpoint + "?" + q.Encode()
}

// URLs are the requests that cover since up to now: months for a recent
// start, years otherwise. A zero since starts in 1990, the first year of the
// feed.
func (c *Client) URLs(since, now time.Time) []string {
	if since.IsZero() {
		since = time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	var out []string
	if now.Sub(since) <= monthWindow {
		for m := time.Date(since.Year(), since.Month(), 1, 0, 0, 0, 0, time.UTC); !m.After(now); m = m.AddDate(0, 1, 0) {
			out = append(out, c.MonthURL(m))
		}
		return out
	}
	for y := since.Year(); y <= now.Year(); y++ {
		out = append(out, c.YearURL(y))
	}
	return out
}

// FetchSeries implements sources.NumericSource: the rates of one maturity
// (key: BC_10YEAR …) from since on.
func (c *Client) FetchSeries(ctx context.Context, key string, since time.Time) ([]model.Observation, error) {
	if !strings.HasPrefix(key, "BC_") {
		return nil, fmt.Errorf("ust_curve fetch %s: key must be a BC_ element", key)
	}
	var out []model.Observation
	now := c.now().UTC()
	for _, u := range c.URLs(since, now) {
		ttl := cacheTTL
		if !strings.HasSuffix(u, "="+strconv.Itoa(now.Year())) && strings.Contains(u, "field_tdr_date_value=") {
			ttl = pastTTL
		}
		days, err := c.get(ctx, u, ttl)
		if err != nil {
			return nil, fmt.Errorf("ust_curve fetch %s: %w", key, err)
		}
		for _, d := range days {
			v, ok := d.Rates[key]
			if !ok || (!since.IsZero() && d.Date.Before(since)) {
				continue
			}
			if n := len(out); n > 0 && !d.Date.After(out[n-1].Date) {
				return nil, fmt.Errorf("ust_curve fetch %s: %s is not after %s", key,
					d.Date.Format(time.DateOnly), out[n-1].Date.Format(time.DateOnly))
			}
			out = append(out, model.Observation{Date: d.Date, Value: v})
		}
	}
	return out, nil
}

// get reads one request, from the cache if it is younger than ttl.
func (c *Client) get(ctx context.Context, u string, ttl time.Duration) ([]Day, error) {
	c.mu.Lock()
	if e, ok := c.cache[u]; ok && c.now().Sub(e.at) < ttl {
		c.mu.Unlock()
		return e.days, nil
	}
	c.mu.Unlock()
	body, err := c.http.Get(ctx, u)
	if err != nil {
		if errors.Is(err, httpx.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	days, err := Parse(body)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.cache[u] = cached{days: days, at: c.now()}
	c.mu.Unlock()
	return days, nil
}

// Parse reads a feed document: the days in date order. A feed without
// entries (a month not started) is not an error; a document that is not the
// feed is.
func Parse(body []byte) ([]Day, error) {
	dec := xml.NewDecoder(bytes.NewReader(body))
	var (
		out     []Day
		feed    bool
		inProps bool
		cur     *Day
		elem    string
		null    bool
		text    strings.Builder
	)
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("feed xml: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch {
			case t.Name.Local == "feed":
				feed = true
			case t.Name.Local == "properties":
				inProps, cur = true, &Day{Rates: map[string]float64{}}
			case inProps:
				elem, null = t.Name.Local, false
				for _, a := range t.Attr {
					if a.Name.Local == "null" && a.Value == "true" {
						null = true
					}
				}
				text.Reset()
			}
		case xml.CharData:
			if elem != "" {
				text.Write(t)
			}
		case xml.EndElement:
			switch {
			case t.Name.Local == "properties" && inProps:
				if cur.Date.IsZero() {
					return nil, errors.New("feed entry without NEW_DATE")
				}
				if len(cur.Rates) > 0 {
					out = append(out, *cur)
				}
				inProps, cur = false, nil
			case inProps && t.Name.Local == elem:
				if err := cur.set(elem, strings.TrimSpace(text.String()), null); err != nil {
					return nil, err
				}
				elem = ""
			}
		}
	}
	if !feed {
		return nil, errors.New("not a feed document")
	}
	for i := 1; i < len(out); i++ {
		if !out[i].Date.After(out[i-1].Date) {
			return nil, fmt.Errorf("feed day %s is not after %s", out[i].Date.Format(time.DateOnly), out[i-1].Date.Format(time.DateOnly))
		}
	}
	return out, nil
}

// set stores one element of an entry: the date or a rate. Other elements
// (Id, BC_30YEARDISPLAY) are skipped.
func (d *Day) set(name, raw string, null bool) error {
	switch {
	case name == "NEW_DATE":
		t, err := time.Parse("2006-01-02T15:04:05", raw)
		if err != nil {
			return fmt.Errorf("feed NEW_DATE %q: %w", raw, err)
		}
		d.Date = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	case strings.HasPrefix(name, "BC_") && !strings.HasSuffix(name, "DISPLAY"):
		if null || raw == "" {
			return nil
		}
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("feed %s %q: not a number", name, raw)
		}
		d.Rates[name] = v
	}
	return nil
}
