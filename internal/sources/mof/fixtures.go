package mof

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Rows of the history file kept in the fixture: the first days (rates of
// long maturities still "-") and the last ones, as a small copy.
const (
	fixtureHeadDays = 3
	fixtureTailDays = 25
)

// RecordFixtures saves the current file and a trimmed history file
// (testdata/mof: jgbcme.csv, jgbcme_all.csv) into dir, for tests without
// network, and returns the files written.
func (c *Client) RecordFixtures(ctx context.Context, dir string) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("mof record mkdir %s: %w", dir, err)
	}
	var written []string
	for _, file := range []string{CurrentFile, HistoryFile} {
		body, err := c.http.Get(ctx, c.URL(file))
		if err != nil {
			return written, fmt.Errorf("mof record %s: %w", file, err)
		}
		if file == HistoryFile {
			body = TrimHistory(body, fixtureHeadDays, fixtureTailDays)
		}
		if _, err := Parse(body); err != nil {
			return written, fmt.Errorf("mof record %s: %w", file, err)
		}
		name := path.Base(file)
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
			return written, fmt.Errorf("mof record %s: %w", name, err)
		}
		c.log.Info("fixture recorded", "file", name, "bytes", len(body))
		written = append(written, name)
	}
	return written, nil
}

// TrimHistory keeps the lines before the first day (title, header), the
// first head days and the last tail days of a file; other lines (blank,
// notes) between days are dropped. Line endings are kept.
func TrimHistory(body []byte, head, tail int) []byte {
	lines := bytes.SplitAfter(body, []byte("\n"))
	var pre, days [][]byte
	for _, l := range lines {
		cell, _, _ := strings.Cut(strings.TrimPrefix(string(l), bom), ",")
		if _, err := time.Parse(dateLayout, strings.TrimSpace(cell)); err == nil {
			days = append(days, l)
		} else if len(days) == 0 {
			pre = append(pre, l)
		}
	}
	if len(days) > head+tail {
		days = append(days[:head:head], days[len(days)-tail:]...)
	}
	return bytes.Join(append(pre, days...), nil)
}
