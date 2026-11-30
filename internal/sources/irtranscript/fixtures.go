package irtranscript

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// FixtureNames are the files a recording of fiscal quarter q of fy writes
// for ticker: the event page and, for a company with an IR feed, the feed
// of the year (testdata/ir).
func FixtureNames(ticker string, fy, q int) (page, feed string) {
	t := strings.ToLower(ticker)
	return fmt.Sprintf("%s_fy%d_q%d.html", t, fy, q), fmt.Sprintf("%s_feed_%d.json", t, fy)
}

// RecordFixtures saves the transcript page of fiscal quarter q of fy (and
// the feed that links it, if feed is set) into dir, for tests without
// network, and returns the files written. A page or feed entry not
// published yet is an error: there is nothing to record.
func (c *Client) RecordFixtures(ctx context.Context, dir, ticker, page, feed string, fy, q int) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("transcript record mkdir %s: %w", dir, err)
	}
	pageName, feedName := FixtureNames(ticker, fy, q)
	var written []string
	save := func(name string, b []byte) error {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			return fmt.Errorf("transcript record %s: %w", name, err)
		}
		written = append(written, name)
		return nil
	}
	url := PageURL(page, fy, q)
	if feed != "" {
		u := PageURL(feed, fy, q)
		body, found, err := c.get(ctx, u)
		if err != nil {
			return written, err
		}
		if !found {
			return written, fmt.Errorf("transcript record %s: feed %s not found", ticker, u)
		}
		if err := save(feedName, body); err != nil {
			return written, err
		}
		if url, found, err = EventPage(body, fy, q); err != nil {
			return written, err
		} else if !found {
			return written, fmt.Errorf("transcript record %s: no FY%d Q%d transcript in the feed", ticker, fy, q)
		}
	}
	if url == "" {
		return written, fmt.Errorf("transcript record %s: no page or feed", ticker)
	}
	body, found, err := c.get(ctx, url)
	if err != nil {
		return written, err
	}
	if !found {
		return written, fmt.Errorf("transcript record %s: page %s not found", ticker, url)
	}
	c.log.Info("fixture recorded", "ticker", ticker, "url", url, "bytes", len(body))
	return written, save(pageName, body)
}
