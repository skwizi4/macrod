package finanzagentur

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"macro-collector/internal/model"
	"macro-collector/internal/sources/httpx"
	"macro-collector/internal/xlsx"
)

// The Federal debt statistics of the Finance Agency (batch B18, LOOKUP
// 2026-11-29: "Debt statistics" pages, one workbook schuldenbericht_en.xlsx
// for all of them). Each sheet (rpgDebt, rpgBorrowing, rpgRedemptions,
// rpgInterest, rpgOutstanding, …) has a "Date" row of month ends since
// 1995 and below it one row per item: its label, then a value in euros per
// month. Debt and outstanding volumes are stocks; borrowing, redemptions and
// interest are sums since the start of the year (redemptions and interest
// negative, as published).

// SourceDebt is the source name of the debt statistics (observations.source,
// fetch_state prefix; the config section).
const SourceDebt = "finanzagentur_debt"

// DebtFixture is the recorded workbook in testdata/finanzagentur_debt.
const DebtFixture = "schuldenbericht_en.xlsx"

// debtMemoFor: the series of one run share one download.
const debtMemoFor = 10 * time.Minute

// DebtClient reads the debt statistics workbook.
type DebtClient struct {
	http *httpx.Client
	url  string
	log  *slog.Logger

	mu     sync.Mutex
	memo   map[string][]model.Observation
	memoAt time.Time
}

// NewDebt returns a client of the workbook at url.
func NewDebt(url string, h *httpx.Client, log *slog.Logger) *DebtClient {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &DebtClient{http: h, url: url, log: log}
}

// Name implements sources.NumericSource.
func (c *DebtClient) Name() string { return SourceDebt }

// FetchSeries implements sources.NumericSource: key is "<sheet>|<row
// label>" ("rpgDebt|Federal securities"); the months since since, in
// millions of euros.
func (c *DebtClient) FetchSeries(ctx context.Context, key string, since time.Time) ([]model.Observation, error) {
	rows, err := c.rows(ctx)
	if err != nil {
		return nil, fmt.Errorf("finanzagentur debt fetch: %w", err)
	}
	obs, ok := rows[key]
	if !ok {
		return nil, fmt.Errorf("finanzagentur debt fetch: no row %q in %s", key, c.url)
	}
	i, _ := slices.BinarySearchFunc(obs, since, func(o model.Observation, t time.Time) int { return o.Date.Compare(t) })
	return obs[i:], nil
}

func (c *DebtClient) rows(ctx context.Context) (map[string][]model.Observation, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.memo != nil && time.Since(c.memoAt) < debtMemoFor {
		return c.memo, nil
	}
	body, err := c.http.Get(ctx, c.url)
	if err != nil {
		return nil, err
	}
	rows, err := ParseDebt(body)
	if err != nil {
		return nil, err
	}
	c.memo, c.memoAt = rows, time.Now()
	return rows, nil
}

// RecordFixtures saves the workbook as served (record-fixtures).
func (c *DebtClient) RecordFixtures(ctx context.Context, dir string) ([]string, error) {
	body, err := c.http.Get(ctx, c.url)
	if err != nil {
		return nil, fmt.Errorf("finanzagentur debt record: %w", err)
	}
	if _, err := ParseDebt(body); err != nil {
		return nil, fmt.Errorf("finanzagentur debt record: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, DebtFixture), body, 0o644); err != nil {
		return nil, err
	}
	return []string{DebtFixture}, nil
}

// ParseDebt reads every sheet with a "Date" row: the rows under it by
// "<sheet>|<label>", a month dated its first day, in millions of euros. A
// label met twice on a sheet keeps its first row. No sheet with dates is an
// error: the layout changed.
func ParseDebt(body []byte) (map[string][]model.Observation, error) {
	wb, err := xlsx.Open(body)
	if err != nil {
		return nil, fmt.Errorf("debt statistics: %w", err)
	}
	out := map[string][]model.Observation{}
	for _, sheet := range wb.Sheets() {
		rows, err := wb.Rows(sheet)
		if err != nil {
			return nil, fmt.Errorf("debt statistics %s: %w", sheet, err)
		}
		months, at := dateRow(rows)
		if at < 0 {
			continue
		}
		for _, r := range rows[at+1:] {
			if len(r) < 2 {
				continue
			}
			label := strings.Join(strings.Fields(r[0]), " ")
			key := sheet + "|" + label
			if label == "" || out[key] != nil {
				continue
			}
			var obs []model.Observation
			for j, m := range months {
				if m.IsZero() || j+1 >= len(r) {
					continue
				}
				v, err := strconv.ParseFloat(strings.TrimSpace(r[j+1]), 64)
				if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
					continue
				}
				obs = append(obs, model.Observation{Date: m, Value: v / 1e6})
			}
			if len(obs) > 0 {
				out[key] = obs
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("debt statistics: no sheet with a %q row of months (layout changed?)", "Date")
	}
	return out, nil
}

// dateRow finds the row whose first cell is "Date": its month ends as the
// first days of the months, by column after the label (zero where a cell is
// not a date); at is -1 without one or with fewer than 12 months.
func dateRow(rows [][]string) (months []time.Time, at int) {
	for i, r := range rows {
		if len(r) == 0 || strings.TrimSpace(r[0]) != "Date" {
			continue
		}
		n := 0
		for _, cell := range r[1:] {
			d, err := time.Parse(time.DateOnly, strings.TrimSpace(cell))
			if err != nil {
				months = append(months, time.Time{})
				continue
			}
			months = append(months, time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC))
			n++
		}
		if n < 12 {
			return nil, -1
		}
		return months, i
	}
	return nil, -1
}
