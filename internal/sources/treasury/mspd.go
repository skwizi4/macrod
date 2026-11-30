package treasury

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"macro-collector/internal/model"
)

// MSPD table 3 (marketable): one row per issue of a security at each month
// end — a bill or a reopened note has several rows under its CUSIP, and the
// amount outstanding of the CUSIP is on one of them (LOOKUP 2026-11-30,
// fiscaldata.treasury.gov "Monthly Statement of the Public Debt"). Each
// class ends with subtotal rows ("Total Unmatured Treasury Notes"), and the
// parse checks the sum of the CUSIPs against them.
const endpointMSPD = "v1/debt/mspd/mspd_table_3_market"

const mspdFields = "record_date,security_class1_desc,security_class2_desc,maturity_date,outstanding_amt"

// mspdClasses maps security_class1_desc to the class stored and the
// subtotal rows of its unmatured securities, preferred first: a month with
// no matured securities of a class has only the class total ("Total
// Treasury Floating Rate Notes" in 2025-03), TIPS never have the split.
var mspdClasses = map[string]struct {
	class  string
	totals []string
}{
	"Bills Maturity Value":           {"bills", []string{"Total Unmatured Treasury Bills", "Total Treasury Bills"}},
	"Notes":                          {"notes", []string{"Total Unmatured Treasury Notes", "Total Treasury Notes"}},
	"Bonds":                          {"bonds", []string{"Total Unmatured Treasury Bonds", "Total Treasury Bonds"}},
	"Inflation-Protected Securities": {"tips", []string{"Total Treasury TIPS"}},
	"Floating Rate Notes":            {"frn", []string{"Total Unmatured Treasury Floating Rate Notes", "Total Treasury Floating Rate Notes"}},
}

// mspdTolerance is the largest gap, in millions of dollars, between the
// CUSIPs of a class and its subtotal row. The statement adds up exactly
// (24 month ends checked 2026-11-30: the largest gap was rounding, under
// $0.01 mn), and the smallest CUSIP is billions: a relative tolerance of
// 0.5% would let a whole note of $40 bn go missing.
const mspdTolerance = 1.0

var cusipRe = regexp.MustCompile(`^[0-9A-Z]{9}$`)

// FetchMaturities returns the maturity wall of every MSPD month end from
// since on, oldest first.
func (c *Client) FetchMaturities(ctx context.Context, since time.Time) ([]model.Maturity, error) {
	rows, err := c.fiscal(ctx, endpointMSPD, url.Values{
		"fields": {mspdFields},
		"filter": {"record_date:gte:" + since.Format(time.DateOnly)},
		"sort":   {"record_date"},
	})
	if err != nil {
		return nil, fmt.Errorf("treasury mspd: %w", err)
	}
	out, err := parseMaturities(rows)
	if err != nil {
		return nil, fmt.Errorf("treasury mspd: %w", err)
	}
	return out, nil
}

// parseMaturities sums the rows of each record date by maturity day and
// class. FFB and the grand total are skipped; a class whose CUSIPs miss its
// subtotal by more than mspdTolerance, or a known class with no subtotal,
// is an error, and so is a subtotal with no CUSIPs under it (a class cut
// off the response).
func parseMaturities(rows []row) ([]model.Maturity, error) {
	type key struct {
		rec, mat time.Time
		class    string
	}
	type recClass struct {
		rec   time.Time
		class string
	}
	sums := map[key]float64{}
	byClass := map[recClass]float64{}
	type subtotal struct {
		rank int // index in totals: lower is preferred
		v    float64
	}
	totals := map[recClass]subtotal{}
	for _, r := range rows {
		cl, ok := mspdClasses[r["security_class1_desc"]]
		if !ok {
			continue // Federal Financing Bank, Total Marketable
		}
		rec, err := date(r["record_date"])
		if err != nil {
			return nil, err
		}
		id := r["security_class2_desc"]
		rc := recClass{rec, cl.class}
		if rank := slices.Index(cl.totals, id); rank >= 0 {
			v, ok, err := number(r["outstanding_amt"])
			if err != nil || !ok {
				return nil, fmt.Errorf("%s %s: subtotal %q", rec.Format(time.DateOnly), id, r["outstanding_amt"])
			}
			if t, seen := totals[rc]; !seen || rank < t.rank {
				totals[rc] = subtotal{rank, v}
			}
			continue
		}
		if !cusipRe.MatchString(id) {
			continue // the other subtotal rows
		}
		v, ok, err := number(r["outstanding_amt"])
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", rec.Format(time.DateOnly), id, err)
		}
		if !ok {
			continue // a reopening: the CUSIP's amount is on another row
		}
		mat, err := date(r["maturity_date"])
		if err != nil || mat.IsZero() {
			return nil, fmt.Errorf("%s %s: maturity %q", rec.Format(time.DateOnly), id, r["maturity_date"])
		}
		sums[key{rec, mat, cl.class}] += v
		byClass[rc] += v
	}
	for rc, sum := range byClass {
		t, ok := totals[rc]
		total := t.v
		if !ok {
			return nil, fmt.Errorf("%s %s: no subtotal row", rc.rec.Format(time.DateOnly), rc.class)
		}
		if math.Abs(sum-total) > mspdTolerance {
			return nil, fmt.Errorf("%s %s: CUSIPs sum to %.2f, subtotal %.2f", rc.rec.Format(time.DateOnly), rc.class, sum, total)
		}
	}
	for rc, t := range totals {
		if _, ok := byClass[rc]; !ok && t.v > mspdTolerance {
			return nil, fmt.Errorf("%s %s: subtotal %.2f, no CUSIPs", rc.rec.Format(time.DateOnly), rc.class, t.v)
		}
	}
	out := make([]model.Maturity, 0, len(sums))
	for k, v := range sums {
		out = append(out, model.Maturity{RecordDate: k.rec, MaturityDate: k.mat, Class: k.class, AmountMn: v})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if !a.RecordDate.Equal(b.RecordDate) {
			return a.RecordDate.Before(b.RecordDate)
		}
		if !a.MaturityDate.Equal(b.MaturityDate) {
			return a.MaturityDate.Before(b.MaturityDate)
		}
		return strings.Compare(a.Class, b.Class) < 0
	})
	return out, nil
}
