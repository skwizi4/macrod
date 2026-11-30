package boc

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// FixtureName is the recorded response of key from the month of since
// (testdata/boc): "v39079_2025-12.json".
func FixtureName(key string, since time.Time) string {
	return strings.ToLower(key) + "_" + since.Format("2006-01") + ".json"
}

// RecordFixtures saves the observations of each key from the first day of
// the previous month on into dir, for tests without network, and returns
// the files written. The response to an unknown series (unknown.json) is
// a 404 whose body the HTTP client drops: it stays as recorded by hand.
func (c *Client) RecordFixtures(ctx context.Context, dir string, keys []string, now time.Time) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("boc record mkdir %s: %w", dir, err)
	}
	y, m, _ := now.Date()
	since := time.Date(y, m-1, 1, 0, 0, 0, 0, time.UTC)
	var written []string
	for _, key := range keys {
		body, err := c.http.Get(ctx, c.URL(key, since))
		if err != nil {
			return written, fmt.Errorf("boc record %s: %w", key, err)
		}
		if _, err := Parse(body, key); err != nil {
			return written, fmt.Errorf("boc record %s: %w", key, err)
		}
		name := FixtureName(key, since)
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
			return written, fmt.Errorf("boc record %s: %w", name, err)
		}
		c.log.Info("fixture recorded", "file", name, "bytes", len(body))
		written = append(written, name)
	}
	return written, nil
}
