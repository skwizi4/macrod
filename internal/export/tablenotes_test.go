package export

import (
	"testing"
	"time"
)

// B9 (audit B3, C5): §3 keeps only the derived rows no table of §2 shows,
// points to where the others are, and every metric table names its series.
func TestTableNotes(t *testing.T) {
	row := func(source, id, label string) ChangesRow {
		return ChangesRow{Metric: Metric{Source: source, ID: id, Label: label}}
	}
	liq := []ChangesRow{row("fred", "WALCL", "WALCL"), row("derived", "NET_LIQUIDITY", "Net Liquidity")}
	curve := []ChangesRow{row("treasury", "UST_2Y", "UST 2Y"), row("derived", "UST_2S10S", "2s10s")}
	der := []ChangesRow{row("derived", "NET_LIQUIDITY", "Net Liquidity"), row("derived", "UST_2S10S", "2s10s"), row("derived", "X_ONLY", "Только здесь")}

	rest, ok := notInTables(der, liq, curve).([]ChangesRow)
	if !ok || len(rest) != 1 || rest[0].ID != "X_ONLY" {
		t.Errorf("notInTables = %+v, want only X_ONLY", rest)
	}
	if got, want := derivedWhere(der, "2.1", liq, "2.6", curve), "Net Liquidity — §2.1, 2s10s — §2.6"; got != want {
		t.Errorf("derivedWhere = %q, want %q", got, want)
	}
	if got, want := sourceLine(append(curve, row("fred", "DGS10", "UST 10Y"), row("eurostat", "EA_DEBT_GDP", "Госдолг"))),
		"\nИсточник: Treasury UST_2Y; FRED DGS10; Евростат EA_DEBT_GDP; производные UST_2S10S.\n"; got != want {
		t.Errorf("sourceLine = %q, want %q", got, want)
	}
	if got := sourceLine([]ChangesRow{}); got != "" {
		t.Errorf("sourceLine of no rows = %q, want empty", got)
	}
	if got, want := formulaLine([]FormulaNote{{Label: "Net Liquidity", Formula: prettyFormula("WALCL - WDTGAL - RRPONTSYD")}}),
		"Формулы: Net Liquidity = WALCL − WDTGAL − RRPONTSYD.\n\n"; got != want {
		t.Errorf("formulaLine = %q, want %q", got, want)
	}
}

// B9 (audit C7): `new` marks a monthly or quarterly series whose value came
// out in the week, never a daily one or one from the initial history load.
func TestNewThisWeek(t *testing.T) {
	from := time.Date(2026, 11, 15, 7, 0, 0, 0, time.UTC)
	w := &week{from: from, to: from.AddDate(0, 0, 7)}
	in := from.Add(48 * time.Hour)
	for _, c := range []struct {
		name string
		v    view
		want bool
	}{
		{"monthly in the week", view{Freq: "m", LastSeen: in}, true},
		{"quarterly in the week", view{Freq: "q", LastSeen: in}, true},
		{"monthly last week", view{Freq: "m", LastSeen: from.Add(-time.Hour)}, false},
		{"monthly at the period end", view{Freq: "m", LastSeen: w.to}, false},
		{"initial history", view{Freq: "m", LastSeen: in, LastInitial: true}, false},
		{"daily", view{Freq: "d", LastSeen: in}, false},
		{"weekly", view{Freq: "w", LastSeen: in}, false},
	} {
		if got := w.newThisWeek(c.v); got != c.want {
			t.Errorf("%s: newThisWeek = %v, want %v", c.name, got, c.want)
		}
	}
}

// B9 (audit A6): a week without Treasury documents names the latest
// refunding and, with no date in the calendar, the month of the next one.
func TestTreasuryLastLine(t *testing.T) {
	for last, want := range map[string]string{"2026-11-04": "2027-02", "2026-10-31": "2027-02", "2026-08-05": "2026-11", "2026-01-28": "2026-05"} {
		if got := nextRefundingMonth(ts(last + "T12:00:00Z")).Format("2006-01"); got != want {
			t.Errorf("nextRefundingMonth(%s) = %s, want %s", last, got, want)
		}
	}
	tt := TreasuryTexts{Last: []TreasuryLast{{Published: Day{ts("2026-11-04T00:00:00Z")}, Title: "Refunding Statement", URL: "https://x"}},
		NextApprox: Day{ts("2027-02-01T00:00:00Z")}}
	want := "Последний Refunding — 2026-11-04: Refunding Statement — https://x. Следующий — ~" + byMonth(ts("2027-02-01T00:00:00Z")) +
		" (по квартальному графику Treasury: февраль, май, август, ноябрь; даты в календаре пока нет)."
	if got := treasuryLastLine(tt); got != want {
		t.Errorf("treasuryLastLine = %q, want %q", got, want)
	}
	if got := treasuryLastLine(TreasuryTexts{}); got != "" {
		t.Errorf("treasuryLastLine without a release = %q, want empty", got)
	}
}
