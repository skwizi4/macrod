// Package aaii reads the AAII Investor Sentiment Survey (batch B22, LOOKUP
// 2026-11-30): sentiment.xls, an old binary Excel file (BIFF) whose sheet
// SENTIMENT has one row per weekly survey since 1987 — the shares of
// bullish, neutral and bearish individual investors. Published on
// Thursdays. AAII's terms forbid copying its content: the series go to the
// agents for personal analysis only, never to the site or the demo.
//
// The file is checked as a whole before any of it is used: the columns are
// found by their headers, each share is between 0 and 1 and the three add
// up to 1, the weeks follow each other. A file that fails gives an error
// and no observations.
package aaii

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/extrame/xls"

	"macro-collector/internal/model"
	"macro-collector/internal/sources/httpx"
)

// Source is the source name (observations.source, fetch_state prefix).
const Source = "aaii"

// Keys of the series: the column headers.
const (
	Bullish = "Bullish"
	Neutral = "Neutral"
	Bearish = "Bearish"
)

const (
	sheetName = "SENTIMENT"
	// sumTolerance: the three shares of a week add up to 1 within rounding.
	sumTolerance = 0.02
	// maxGap is the longest pause between surveys (a skipped week of a
	// holiday); the early years were not weekly, so only the recent weeks
	// are held to it.
	maxGap      = 15 * 24 * time.Hour
	recentWeeks = 104
	memoFor     = 10 * time.Minute
)

// Client reads the workbook.
type Client struct {
	http *httpx.Client
	url  string
	log  *slog.Logger

	mu     sync.Mutex
	memo   map[string][]model.Observation
	memoAt time.Time
}

// New returns a client of the workbook at url.
func New(url string, h *httpx.Client, log *slog.Logger) *Client {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Client{http: h, url: url, log: log}
}

// Name implements sources.NumericSource.
func (c *Client) Name() string { return Source }

// FetchSeries implements sources.NumericSource: the weekly shares of the
// column key (Bullish, Neutral, Bearish), in percent, since since.
func (c *Client) FetchSeries(ctx context.Context, key string, since time.Time) ([]model.Observation, error) {
	cols, err := c.columns(ctx)
	if err != nil {
		return nil, fmt.Errorf("aaii fetch: %w", err)
	}
	obs, ok := cols[key]
	if !ok {
		return nil, fmt.Errorf("aaii fetch: no column %q (want %s, %s or %s)", key, Bullish, Neutral, Bearish)
	}
	for len(obs) > 0 && obs[0].Date.Before(since) {
		obs = obs[1:]
	}
	return obs, nil
}

func (c *Client) columns(ctx context.Context) (map[string][]model.Observation, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.memo != nil && time.Since(c.memoAt) < memoFor {
		return c.memo, nil
	}
	body, err := c.http.Get(ctx, c.url)
	if err != nil {
		return nil, err
	}
	cols, err := Parse(body)
	if err != nil {
		return nil, err
	}
	c.memo, c.memoAt = cols, time.Now()
	return cols, nil
}

// FixtureFile is the workbook recorded in testdata/aaii.
const FixtureFile = "sentiment.xls"

// RecordFixtures saves the workbook as served (record-fixtures).
func (c *Client) RecordFixtures(ctx context.Context, dir string) ([]string, error) {
	body, err := c.http.Get(ctx, c.url)
	if err != nil {
		return nil, fmt.Errorf("aaii record: %w", err)
	}
	if _, err := Parse(body); err != nil {
		return nil, fmt.Errorf("aaii record: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, FixtureFile), body, 0o644); err != nil {
		return nil, err
	}
	return []string{FixtureFile}, nil
}

// Parse reads the sheet into the three series, in percent, each week dated
// its survey day.
func Parse(body []byte) (cols map[string][]model.Observation, err error) {
	// The library panics on files it does not understand.
	defer func() {
		if r := recover(); r != nil {
			cols, err = nil, fmt.Errorf("read xls: %v", r)
		}
	}()
	wb, err := xls.OpenReader(bytes.NewReader(body), "utf-8")
	if err != nil {
		return nil, fmt.Errorf("read xls: %w", err)
	}
	var sheet *xls.WorkSheet
	for i := 0; i < wb.NumSheets(); i++ {
		if s := wb.GetSheet(i); s != nil && s.Name == sheetName {
			sheet = s
		}
	}
	if sheet == nil {
		return nil, fmt.Errorf("no sheet %q", sheetName)
	}
	var rows [][]string
	for r := 0; r <= int(sheet.MaxRow); r++ {
		row := sheet.Row(r)
		if row == nil {
			rows = append(rows, nil)
			continue
		}
		cells := make([]string, row.LastCol())
		for i := row.FirstCol(); i < row.LastCol(); i++ {
			cells[i] = strings.TrimSpace(row.Col(i))
		}
		rows = append(rows, cells)
	}
	return parseRows(rows)
}

// parseRows finds the header row ("Date", "Bullish", "Neutral",
// "Bearish") and checks the weeks below it.
func parseRows(rows [][]string) (map[string][]model.Observation, error) {
	head := -1
	idx := map[string]int{}
	for i, r := range rows {
		if len(r) == 0 || r[0] != "Date" {
			continue
		}
		for j, c := range r {
			if (c == Bullish || c == Neutral || c == Bearish) && idx[c] == 0 {
				idx[c] = j
			}
		}
		head = i
		break
	}
	if head < 0 || len(idx) != 3 {
		return nil, errors.New(`no header row "Date | Bullish | Neutral | Bearish"`)
	}
	type week struct {
		day     time.Time
		b, n, s float64
		line    int
		bad     error // a share missing, out of range or not adding up
	}
	var weeks []week
	for i, r := range rows[head+1:] {
		line := head + i + 2
		if len(r) == 0 || r[0] == "" {
			continue
		}
		day, err := parseDay(r[0])
		if err != nil {
			continue // notes under the table
		}
		get := func(name string) (float64, bool) {
			j := idx[name]
			if j >= len(r) || r[j] == "" {
				return 0, false
			}
			v, err := strconv.ParseFloat(r[j], 64)
			return v, err == nil && !math.IsNaN(v)
		}
		b, ok1 := get(Bullish)
		n, ok2 := get(Neutral)
		s, ok3 := get(Bearish)
		if !ok1 && !ok2 && !ok3 {
			continue // a date without a survey yet
		}
		w := week{day: day, b: b, n: n, s: s, line: line}
		switch {
		case !ok1 || !ok2 || !ok3:
			w.bad = errors.New("a share is missing")
		case b < 0 || b > 1 || n < 0 || n > 1 || s < 0 || s > 1:
			w.bad = errors.New("a share is not between 0 and 1")
		case math.Abs(b+n+s-1) > sumTolerance:
			w.bad = fmt.Errorf("shares add up to %.3f", b+n+s)
		}
		if k := len(weeks); k > 0 && !day.After(weeks[k-1].day) {
			return nil, fmt.Errorf("row %d: %s does not follow %s", line, day.Format(time.DateOnly), weeks[k-1].day.Format(time.DateOnly))
		}
		weeks = append(weeks, w)
	}
	if len(weeks) == 0 {
		return nil, errors.New("no weeks")
	}
	// The recent weeks must be whole and weekly; a gap in the early,
	// irregular history is skipped.
	for k := max(0, len(weeks)-recentWeeks); k < len(weeks); k++ {
		w := weeks[k]
		if w.bad != nil {
			return nil, fmt.Errorf("row %d (%s): %w", w.line, w.day.Format(time.DateOnly), w.bad)
		}
		if k > 0 {
			if gap := w.day.Sub(weeks[k-1].day); gap > maxGap {
				return nil, fmt.Errorf("row %d: %s is %d days after the survey before", w.line, w.day.Format(time.DateOnly), int(gap.Hours()/24))
			}
		}
	}
	good := weeks[:0]
	for _, w := range weeks {
		if w.bad == nil {
			good = append(good, w)
		}
	}
	weeks = good
	out := map[string][]model.Observation{}
	for _, w := range weeks {
		out[Bullish] = append(out[Bullish], model.Observation{Date: w.day, Value: w.b * 100})
		out[Neutral] = append(out[Neutral], model.Observation{Date: w.day, Value: w.n * 100})
		out[Bearish] = append(out[Bearish], model.Observation{Date: w.day, Value: w.s * 100})
	}
	return out, nil
}

// parseDay reads the date cell as the library formats it
// ("2026-11-19T00:00:00Z"), or the Excel day number behind it.
func parseDay(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
	}
	if days, err := strconv.ParseFloat(s, 64); err == nil && days > 20000 && days < 80000 {
		return time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(days)), nil
	}
	return time.Time{}, fmt.Errorf("date %q", s)
}
