package treasury

import (
	"context"
	"math"
	"strings"
	"testing"
)

func TestFetchMaturities(t *testing.T) {
	c, _ := newClient(t, map[string]string{"fiscal:" + endpointMSPD: "mspd_2026_10.json"})
	ms, err := c.FetchMaturities(context.Background(), day("2026-10-31"))
	if err != nil {
		t.Fatal(err)
	}
	byClass := map[string]float64{}
	var bill float64
	for _, m := range ms {
		if !m.RecordDate.Equal(day("2026-10-31")) {
			t.Fatalf("record date %v", m.RecordDate)
		}
		if !m.MaturityDate.After(m.RecordDate) {
			t.Errorf("matured security %+v", m)
		}
		byClass[m.Class] += m.AmountMn
		// 912797UZ8 (2026-11-19): three issues, the CUSIP total on one row.
		if m.Class == "bills" && m.MaturityDate.Equal(day("2026-11-19")) {
			bill = m.AmountMn
		}
	}
	// The subtotal rows of the statement ("Total Unmatured Treasury ...").
	want := map[string]float64{"bills": 7381670.2815, "notes": 16169413.9575, "bonds": 5562512.6488,
		"tips": 2157395.908, "frn": 621473.3481}
	for cl, w := range want {
		if math.Abs(byClass[cl]-w) > 1 {
			t.Errorf("%s = %.1f, want %.1f", cl, byClass[cl], w)
		}
	}
	if bill < 282515 || bill > 282516 {
		t.Errorf("bills 2026-11-19 = %.1f, want 282515.4", bill)
	}
}

func TestParseMaturitiesSubtotalMismatch(t *testing.T) {
	rows := []row{
		{"record_date": "2026-10-31", "security_class1_desc": "Notes", "security_class2_desc": "91282CJK8", "maturity_date": "2026-11-15", "outstanding_amt": "100"},
		{"record_date": "2026-10-31", "security_class1_desc": "Notes", "security_class2_desc": "Total Unmatured Treasury Notes", "maturity_date": "null", "outstanding_amt": "200"},
	}
	if _, err := parseMaturities(rows); err == nil || !strings.Contains(err.Error(), "subtotal") {
		t.Errorf("err = %v, want a subtotal mismatch", err)
	}
	// Without matured FRNs the class total is the unmatured total.
	frn := []row{
		{"record_date": "2025-03-31", "security_class1_desc": "Floating Rate Notes", "security_class2_desc": "91282CMS7", "maturity_date": "2027-01-31", "outstanding_amt": "50"},
		{"record_date": "2025-03-31", "security_class1_desc": "Floating Rate Notes", "security_class2_desc": "Total Treasury Floating Rate Notes", "maturity_date": "null", "outstanding_amt": "50"},
	}
	if ms, err := parseMaturities(frn); err != nil || len(ms) != 1 {
		t.Errorf("frn class total: %+v, %v", ms, err)
	}
	if _, err := parseMaturities(rows[:1]); err == nil || !strings.Contains(err.Error(), "no subtotal") {
		t.Errorf("err = %v, want no subtotal", err)
	}
	// A CUSIP of $40 bn missing from $16 tn of notes (0.25%) is caught.
	missing := []row{
		{"record_date": "2026-10-31", "security_class1_desc": "Notes", "security_class2_desc": "91282CJK8", "maturity_date": "2026-11-15", "outstanding_amt": "16129413.9575"},
		{"record_date": "2026-10-31", "security_class1_desc": "Notes", "security_class2_desc": "Total Unmatured Treasury Notes", "maturity_date": "null", "outstanding_amt": "16169413.9575"},
	}
	if _, err := parseMaturities(missing); err == nil || !strings.Contains(err.Error(), "subtotal") {
		t.Errorf("err = %v, want a subtotal mismatch for a missing CUSIP", err)
	}
	// A class with its subtotal but no CUSIPs (cut off the response).
	cut := append([]row{}, frn...)
	cut = append(cut, row{"record_date": "2025-03-31", "security_class1_desc": "Notes", "security_class2_desc": "Total Unmatured Treasury Notes", "maturity_date": "null", "outstanding_amt": "200"})
	if _, err := parseMaturities(cut); err == nil || !strings.Contains(err.Error(), "no CUSIPs") {
		t.Errorf("err = %v, want no CUSIPs", err)
	}
}
