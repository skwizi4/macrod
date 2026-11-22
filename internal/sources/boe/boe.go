// Package boe reads the Bank of England's daily nominal gilt spot curve
// (bankofengland.co.uk/statistics/yield-curves; LOOKUP 2026-11-20). No API
// key. Terms (bankofengland.co.uk/legal): download and display for
// personal, non-commercial use; the data stays out of the demo site.
//
// Two zip archives of workbooks are read, sheet "4. spot curve" of the
// nominal file in each: latest-yield-curve-data.zip ("GLC Nominal daily
// data current month.xlsx", ~360 KB, updated each business day) and, for
// history, glcnominalddata.zip ("GLC Nominal daily data_2025 to
// present.xlsx", the archive is ~39 MB and updated monthly). The sheet has
// a row "years:" with the maturities (0.5 … 40) and below it one row per
// business day: an Excel date in column A, spot yields in percent. The
// Bank publishes a day by noon (London) of the next business day, so in the
// European morning the last curve is two business days old.
//
// A series key is the maturity in years as written in the sheet: "1", "2",
// "5", "10", "30".
package boe

import (
	"archive/zip"
	"bytes"
	"context"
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
	"macro-collector/internal/xlsx"
)

// Source is the source name (observations.source, fetch_state prefix).
const Source = "boe"

const (
	// LatestFile and ArchiveFile are the archives under the endpoint.
	LatestFile  = "latest-yield-curve-data.zip"
	ArchiveFile = "glcnominalddata.zip"
	// Sheet is the spot curve in every nominal workbook.
	Sheet = "4. spot curve"

	latestMember  = "GLC Nominal daily data current month.xlsx"
	archiveSuffix = "to present.xlsx" // "GLC Nominal daily data_2025 to present.xlsx"
	archivePrefix = "GLC Nominal daily data_"

	maxMemberBytes = 50 << 20
	// cacheTTL keeps the latest archive for the other maturities of a run.
	cacheTTL = 10 * time.Minute
	// archiveTTL: the history archive (~39 MB) changes once a month, but
	// the loader asks for a year back on every poll (its revision window);
	// its parsed curve is kept for a week.
	archiveTTL = 7 * 24 * time.Hour
)

// Client reads the archives.
type Client struct {
	http     *httpx.Client
	endpoint string // …/statistics/yield-curves
	log      *slog.Logger
	now      func() time.Time

	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	curve Curve
	at    time.Time
}

// Curve is a spot curve sheet: rates in percent by date and maturity key.
type Curve struct {
	Days  []time.Time
	Rates map[string][]float64 // maturity → value per day, NaN when empty
}

// New returns a client of the archives under endpoint.
func New(endpoint string, h *httpx.Client, log *slog.Logger) *Client {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Client{http: h, endpoint: strings.TrimRight(endpoint, "/"), log: log, now: time.Now, cache: map[string]cached{}}
}

// Name implements sources.NumericSource.
func (c *Client) Name() string { return Source }

// URL is the address of one archive.
func (c *Client) URL(file string) string { return c.endpoint + "/" + file }

// FetchSeries implements sources.NumericSource: the spot yield of one
// maturity from since on. The current month comes from the latest archive;
// a since before its first day adds the history archive (from 2025).
func (c *Client) FetchSeries(ctx context.Context, key string, since time.Time) ([]model.Observation, error) {
	latest, err := c.curve(ctx, LatestFile)
	if err != nil {
		return nil, fmt.Errorf("boe fetch %s: %w", key, err)
	}
	if _, ok := latest.Rates[key]; !ok {
		return nil, fmt.Errorf("boe fetch %s: no maturity %q in the sheet", key, key)
	}
	curves := []Curve{latest}
	if len(latest.Days) == 0 || since.IsZero() || since.Before(latest.Days[0]) {
		hist, err := c.curve(ctx, ArchiveFile)
		if err != nil {
			return nil, fmt.Errorf("boe fetch %s: %w", key, err)
		}
		curves = []Curve{hist, latest}
	}
	var out []model.Observation
	for _, cv := range curves {
		vals := cv.Rates[key]
		for i, d := range cv.Days {
			v := vals[i]
			if math.IsNaN(v) || (!since.IsZero() && d.Before(since)) {
				continue
			}
			if n := len(out); n > 0 && !d.After(out[n-1].Date) {
				if d.Equal(out[n-1].Date) { // the archives overlap: the later file wins
					out[n-1].Value = v
				}
				continue
			}
			out = append(out, model.Observation{Date: d, Value: v})
		}
	}
	return out, nil
}

// curve reads one archive, from the cache if it is fresh.
func (c *Client) curve(ctx context.Context, file string) (Curve, error) {
	c.mu.Lock()
	ttl := cacheTTL
	if file == ArchiveFile {
		ttl = archiveTTL
	}
	if e, ok := c.cache[file]; ok && c.now().Sub(e.at) < ttl {
		c.mu.Unlock()
		return e.curve, nil
	}
	c.mu.Unlock()
	body, err := c.http.Get(ctx, c.URL(file))
	if err != nil {
		return Curve{}, err
	}
	cv, err := ParseArchive(body, file == ArchiveFile)
	if err != nil {
		return Curve{}, fmt.Errorf("%s: %w", file, err)
	}
	c.mu.Lock()
	c.cache[file] = cached{curve: cv, at: c.now()}
	c.mu.Unlock()
	return cv, nil
}

// ParseArchive finds the nominal workbook in a zip archive (the current
// month, or with history the "… to present" one) and reads its spot curve.
func ParseArchive(body []byte, history bool) (Curve, error) {
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return Curve{}, fmt.Errorf("zip: %w", err)
	}
	for _, f := range zr.File {
		match := f.Name == latestMember
		if history {
			match = strings.HasPrefix(f.Name, archivePrefix) && strings.HasSuffix(f.Name, archiveSuffix)
		}
		if !match {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return Curve{}, fmt.Errorf("zip %s: %w", f.Name, err)
		}
		data, err := io.ReadAll(io.LimitReader(rc, maxMemberBytes+1))
		_ = rc.Close()
		if err != nil {
			return Curve{}, fmt.Errorf("zip %s: %w", f.Name, err)
		}
		if len(data) > maxMemberBytes {
			return Curve{}, fmt.Errorf("zip %s: larger than %d bytes", f.Name, maxMemberBytes)
		}
		return ParseWorkbook(data)
	}
	return Curve{}, errors.New("no nominal daily workbook in the archive")
}

// ParseWorkbook reads the spot curve sheet of a nominal workbook.
func ParseWorkbook(data []byte) (Curve, error) {
	wb, err := xlsx.Open(data)
	if err != nil {
		return Curve{}, err
	}
	rows, err := wb.Rows(Sheet)
	if err != nil {
		return Curve{}, err
	}
	return parseRows(rows)
}

// parseRows reads the "years:" row and the dated rows after it. A row whose
// first cell is not an Excel date (titles, "#VALUE!", empty) is skipped.
func parseRows(rows [][]string) (Curve, error) {
	head := -1
	for i, r := range rows {
		if len(r) > 0 && strings.TrimSpace(strings.ToLower(r[0])) == "years:" {
			head = i
			break
		}
	}
	if head < 0 {
		return Curve{}, errors.New("sheet has no \"years:\" row")
	}
	cols := map[int]string{}
	for j, cell := range rows[head][1:] {
		if strings.TrimSpace(cell) == "" {
			continue
		}
		y, err := strconv.ParseFloat(strings.TrimSpace(cell), 64)
		if err != nil || y <= 0 {
			return Curve{}, fmt.Errorf("maturity %q in column %d: not a number of years", cell, j+2)
		}
		cols[j+1] = strconv.FormatFloat(y, 'f', -1, 64)
	}
	if len(cols) == 0 {
		return Curve{}, errors.New("sheet has no maturities")
	}
	cv := Curve{Rates: map[string][]float64{}}
	for _, key := range cols {
		cv.Rates[key] = []float64{} // a month not started yet has no days
	}
	for _, r := range rows[head+1:] {
		if len(r) == 0 {
			continue
		}
		serial, err := strconv.ParseFloat(strings.TrimSpace(r[0]), 64)
		if err != nil || serial < 20000 { // before 1954: not a curve date
			continue
		}
		d, err := xlsx.Serial(r[0])
		if err != nil {
			continue
		}
		if n := len(cv.Days); n > 0 && !d.After(cv.Days[n-1]) {
			return Curve{}, fmt.Errorf("day %s is not after %s", d.Format(time.DateOnly), cv.Days[n-1].Format(time.DateOnly))
		}
		cv.Days = append(cv.Days, d)
		for j, key := range cols {
			v := math.NaN()
			if j < len(r) && strings.TrimSpace(r[j]) != "" {
				f, err := strconv.ParseFloat(strings.TrimSpace(r[j]), 64)
				if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
					return Curve{}, fmt.Errorf("%s, %s years: value %q", d.Format(time.DateOnly), key, r[j])
				}
				v = f
			}
			cv.Rates[key] = append(cv.Rates[key], v)
		}
	}
	return cv, nil
}
