package ustcurve

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Fixture is one recorded month in testdata/ust_curve; `macroctl
// record-fixtures --source ust_curve` refreshes them.
type Fixture struct {
	Month string // YYYY-MM
}

// File is the fixture's file name.
func (f Fixture) File() string { return f.Month + ".xml" }

// Fixtures cover a recent month and one without the 30-year (2002-02 to
// 2006-02 it was not issued).
var Fixtures = []Fixture{{"2026-11"}, {"2004-03"}}

// RecordFixtures fetches every fixture into dir.
func (c *Client) RecordFixtures(ctx context.Context, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("ust_curve record mkdir %s: %w", dir, err)
	}
	for _, f := range Fixtures {
		m, err := time.Parse("2006-01", f.Month)
		if err != nil {
			return err
		}
		body, err := c.http.Get(ctx, c.MonthURL(m))
		if err != nil {
			return fmt.Errorf("ust_curve record %s: %w", f.Month, err)
		}
		path := filepath.Join(dir, f.File())
		if err := os.WriteFile(path, body, 0o644); err != nil {
			return fmt.Errorf("ust_curve record %s: %w", f.Month, err)
		}
		c.log.Info("fixture recorded", "file", path, "bytes", len(body))
	}
	return nil
}
