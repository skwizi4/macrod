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
	Real  bool   // the real par yield curve
}

// File is the fixture's file name.
func (f Fixture) File() string {
	if f.Real {
		return "real-" + f.Month + ".xml"
	}
	return f.Month + ".xml"
}

// Fixtures cover a recent month, one without the 30-year (2002-02 to
// 2006-02 it was not issued) and a recent month of the real curve.
var Fixtures = []Fixture{{Month: "2026-11"}, {Month: "2004-03"}, {Month: "2026-11", Real: true}}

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
		f2 := nominalCurve
		if f.Real {
			f2 = realCurve
		}
		body, err := c.http.Get(ctx, c.monthURL(f2, m))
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
