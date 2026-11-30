package export

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"macro-collector/internal/collect"
	"macro-collector/internal/config"
	"macro-collector/internal/consensus"
	"macro-collector/internal/model"
	"macro-collector/internal/sources/ff"
	"macro-collector/internal/store"
)

// Batch B0 (D31): the forecasts of the recorded Forex Factory week (W48) in
// the calendar of W47's export; in section 1 of EU Monetary the forecast and
// the surprise of a series of ours (M3) and, in 1a, a PMI with Nasdaq's
// actual value.
func TestConsensusInReports(t *testing.T) {
	t.Setenv(config.EnvDataDir, t.TempDir())
	cfg, err := presetConfigErr(t, "eu-equities", "eu", "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	st, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	feed, err := os.ReadFile(filepath.Join(repoRoot, "testdata", "ff", "thisweek.json"))
	if err != nil {
		t.Fatal(err)
	}
	week48, err := ff.Parse(feed, cfg.Consensus.CurrencyList())
	if err != nil {
		t.Fatal(err)
	}
	at := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	pmi := at("2026-11-17T08:30:00Z")
	m3 := at("2026-11-19T09:00:00Z")
	past := []model.ConsensusEvent{
		{Source: ff.Source, Area: "EUR", Title: "German Flash Manufacturing PMI", ScheduledAt: pmi, Impact: "Medium", Forecast: "54.1", Previous: "53.0"},
		{Source: store.ConsensusNasdaq, Area: "Germany", Title: "HCOB Germany Manufacturing PMI", ScheduledAt: pmi, Forecast: "54.0", Previous: "53.1", Actual: "55.0"},
		{Source: ff.Source, Area: "EUR", Title: "M3 Money Supply y/y", ScheduledAt: m3, Impact: "Low", Forecast: "3.4%", Previous: "3.3%"},
	}
	monthly := func(first string, vals ...float64) []model.Observation {
		d := day(first)
		out := make([]model.Observation, len(vals))
		for i, v := range vals {
			out[i] = model.Observation{Date: d.AddDate(0, i, 0), Value: v}
		}
		return out
	}
	if err := st.Write(ctx, func(tx *sql.Tx) error {
		if _, err := store.UpsertConsensus(tx, past, pmi.Add(-24*time.Hour)); err != nil {
			return err
		}
		if _, err := store.UpsertConsensus(tx, week48, at("2026-11-21T12:00:00Z")); err != nil {
			return err
		}
		// B10: the feed's events go to the common calendar as the daemon writes them.
		for _, e := range collect.ConsensusReleases(cfg, week48, nil) {
			if _, err := store.SyncReleases(tx, e.Source, e.Name, e.ScheduledAt, e.ScheduledAt.Add(time.Second), []model.ReleaseEvent{e}); err != nil {
				return err
			}
		}
		if err := store.UpsertSeriesMeta(tx, store.SeriesMeta{Source: "ecb", SeriesID: "M3_YOY", Frequency: "m", Units: "Percent"}); err != nil {
			return err
		}
		if _, err := store.UpsertObservations(tx, "ecb", "M3_YOY", monthly("2026-07-01", 3.1, 3.2, 3.3), at("2026-10-01T09:00:00Z")); err != nil {
			return err
		}
		_, err := store.UpsertObservations(tx, "ecb", "M3_YOY", monthly("2026-07-01", 3.1, 3.2, 3.3, 3.5), m3.Add(time.Hour))
		return err
	}); err != nil {
		t.Fatal(err)
	}

	x := &Weekly{Store: st, Config: cfg, Region: &cfg.Regions[0], Now: func() time.Time { return at("2026-11-22T15:00:04Z") }}
	end, err := PeriodEndOfWeek("2026-W47", cfg.Location)
	if err != nil {
		t.Fatal(err)
	}
	files, _, err := x.Render(ctx, end)
	if err != nil {
		t.Fatal(err)
	}
	body := func(suffix string) string {
		for _, f := range files {
			if strings.HasSuffix(f.Path, suffix) {
				return f.Body
			}
		}
		t.Fatalf("no %s", suffix)
		return ""
	}
	cal := body("calendar_eu.md")
	for _, want := range []string{
		"| Событие | Важность | Прогноз | Прошлое значение |",
		"| PMI обраб. промышленности Германии (флеш, HCOB) | ★★★ | 54.1 | 54.2 |",
		"| Ifo: деловой климат | ★★★ | 90.6 | 90.2 |",
		"| Потребительский климат GfK (Германия) | ★★ | -29.4 | -30.8 |",
		"| M3, г/г |", // a series alias without an event of ours: its own row
		calendarConsensusNote,
	} {
		if !strings.Contains(cal, want) {
			t.Errorf("calendar_eu.md: no %q\n%s", want, cal)
		}
	}
	if n := strings.Count(cal, "PMI обраб. промышленности Германии (флеш, HCOB)"); n != 1 { // from releases only (B10)
		t.Errorf("German PMI rows: %d", n)
	}
	if strings.Contains(cal, "Belgian NBB") { // Low and not aliased
		t.Errorf("calendar_eu.md lists a Low event\n%s", cal)
	}
	// A PMI of the week without a snapshot of the feed: from Nasdaq alone.
	eaPMI := at("2026-11-17T09:00:00Z")
	if err := st.Write(ctx, func(tx *sql.Tx) error {
		_, err := store.UpsertConsensus(tx, []model.ConsensusEvent{{Source: store.ConsensusNasdaq, Area: "Euro Zone", Title: "HCOB Eurozone Manufacturing PMI",
			ScheduledAt: eaPMI, Forecast: "52.5", Previous: "52.4", Actual: "52.9"}}, eaPMI.Add(time.Hour))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if files, _, err = x.Render(ctx, end); err != nil {
		t.Fatal(err)
	}
	mon := body("monetary_macro/current_week.md")
	if !strings.Contains(mon, "| PMI обраб. промышленности еврозоны (флеш, HCOB) | 52.5 (Nasdaq) | — | 52.9 | 52.4 | +0.4 |") {
		t.Errorf("monetary: no Nasdaq-only PMI\n%s", mon)
	}
	for _, want := range []string{
		"| Факт | Прогноз | Сюрприз | Пред. |",
		"| M3_YOY | 3.5% | 3.4% | +0.1 п.п. |",
		"### 1a. Опросы без наших рядов (PMI и др.)",
		// FF's previous (the last flash) and Nasdaq's (the month's final) apart (backlog item 10)
		"| Прогноз FF | Пред. FF | Факт Nasdaq | Пред. Nasdaq | Сюрприз |",
		"| PMI обраб. промышленности Германии (флеш, HCOB) | 54.1 | 53.0 | 55.0 | 53.1 | +0.9 |",
		consensusNote,
	} {
		if !strings.Contains(mon, want) {
			t.Errorf("monetary: no %q\n%s", want, mon)
		}
	}
}

// The index on its own: a forecast of each transform of an event of ours,
// Nasdaq's as the fallback, the post's expectation replaced only by Forex
// Factory's.
func TestConsensusIndex(t *testing.T) {
	cpi := time.Date(2026, 11, 12, 13, 30, 0, 0, time.UTC)
	val := func(s string) *consensusValue { v := mustParse(t, s); return &v }
	x := &consensusIndex{cfg: &config.Consensus{
		Currencies: map[string]string{"USD": "usa"},
		Events: []config.ConsensusAlias{
			{FF: "CPI m/m", Currency: "USD", Series: "CPIAUCSL", Transform: "mom", Scale: 1},
			{FF: "CPI y/y", Currency: "USD", Nasdaq: "CPI YoY", Country: "United States", Series: "CPIAUCSL", Transform: "yoy", Scale: 1},
		}}, used: map[int]bool{}}
	x.rows = []store.ConsensusRow{
		{ConsensusEvent: model.ConsensusEvent{Source: store.ConsensusFF, Area: "USD", Title: "CPI m/m", ScheduledAt: cpi, Forecast: "0.3%"}, ForecastValue: val("0.3%")},
		{ConsensusEvent: model.ConsensusEvent{Source: store.ConsensusNasdaq, Area: "United States", Title: "CPI YoY", ScheduledAt: cpi, Forecast: "2.9%"}, ForecastValue: val("2.9%")},
	}
	if got := x.calendarForecast([]string{"CPIAUCSL"}, cpi); got != "CPI m/m 0.3%; CPI y/y 2.9% (Nasdaq)" {
		t.Errorf("calendar cell %q", got)
	}
	if !x.used[0] {
		t.Error("the FF row is not marked used")
	}
	if got, ok := x.surpriseExpectation("CPIAUCSL", "mom", cpi.Add(2*time.Hour)); !ok || got != "0.3%" {
		t.Errorf("expectation %q %v", got, ok)
	}
	if _, ok := x.surpriseExpectation("CPIAUCSL", "yoy", cpi); ok {
		t.Error("Nasdaq's forecast replaced a post's expectation")
	}
	rows := []ReleaseRow{{SeriesID: "CPIAUCSL", At: cpi, Fact: []FactValue{
		{Code: "mom", Current: qtyOf(0.26)}, {Code: "yoy", Current: qtyOf(3.04)}}}}
	x.releaseForecasts(rows)
	if f := rows[0].Fact; f[0].Forecast != "0.3%" || f[0].Surprise != "0" || f[1].Forecast != "2.9% (Nasdaq)" || f[1].Surprise != "+0.1 п.п." {
		t.Errorf("release row %+v", f)
	}
	if got := factForecastCell(rows[0]); got != "MoM 0.3% · YoY 2.9% (Nasdaq)" {
		t.Errorf("forecast cell %q", got)
	}
}

type consensusValue = consensus.Value

func mustParse(t *testing.T, s string) consensus.Value {
	t.Helper()
	v, ok := consensus.Parse(s)
	if !ok {
		t.Fatalf("parse %q", s)
	}
	return v
}

func qtyOf(v float64) Quantity { return Quantity{Value: &v, Unit: unitPercent} }

// B5: the week of Thanksgiving in calendar_usa.md — NYSE closed all day on
// 26.11 and closing early on 27.11 from market_holidays; the feed's vague
// USD bank holiday is not shown.
func TestCalendarMarketHolidays(t *testing.T) {
	t.Setenv(config.EnvDataDir, t.TempDir())
	cfg, err := presetConfigErr(t, "us-equities", "usa", "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	st, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	feed, err := os.ReadFile(filepath.Join(repoRoot, "testdata", "ff", "thisweek.json"))
	if err != nil {
		t.Fatal(err)
	}
	week48, err := ff.Parse(feed, cfg.Consensus.CurrencyList())
	if err != nil {
		t.Fatal(err)
	}
	at := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	if err := st.Write(ctx, func(tx *sql.Tx) error {
		_, err := store.UpsertConsensus(tx, week48, at("2026-11-21T12:00:00Z"))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	x := &Weekly{Store: st, Config: cfg, Region: &cfg.Regions[0], Now: func() time.Time { return at("2026-11-22T15:00:04Z") }}
	end, err := PeriodEndOfWeek("2026-W47", cfg.Location)
	if err != nil {
		t.Fatal(err)
	}
	files, _, err := x.Render(ctx, end)
	if err != nil {
		t.Fatal(err)
	}
	var cal string
	for _, f := range files {
		if strings.HasSuffix(f.Path, "calendar_usa.md") {
			cal = f.Body
		}
	}
	for _, want := range []string{
		"| Чт 2026-11-26 | весь день | **NYSE закрыта: День благодарения** | ★★★ |",
		"| Пт 2026-11-27 | 19:00 (13:00) | **NYSE: короткая сессия, закрытие 13:00 EST (после Дня благодарения)** | ★★★ |",
	} {
		if !strings.Contains(cal, want) {
			t.Errorf("calendar has no %q:\n%s", want, cal)
		}
	}
	if strings.Contains(cal, "Банковский выходной") {
		t.Error("the feed's bank holiday is shown next to market_holidays")
	}
}

// B8: a series without a release calendar (Bundesbank's DE_CPI) has its
// row at the fetch that brought the month: the poll the day after the flash
// (13:30 CET, ~29 h after the feed's time) is still within the window.
func TestConsensusReleaseWithoutCalendar(t *testing.T) {
	flash := time.Date(2026, 11, 30, 7, 29, 0, 0, time.UTC)
	val := func(s string) *consensusValue { v := mustParse(t, s); return &v }
	x := &consensusIndex{cfg: &config.Consensus{
		Currencies: map[string]string{"EUR": "eu"},
		Events: []config.ConsensusAlias{
			{FF: "German Prelim CPI m/m", Currency: "EUR", Series: "DE_CPI", Transform: "mom", Scale: 1, Name: "CPI Германии (флеш), м/м"},
			{FF: "German Final CPI m/m", Currency: "EUR", Series: "DE_CPI", Transform: "mom", Scale: 1, Name: "CPI Германии (итог), м/м"},
		}}, used: map[int]bool{}}
	x.rows = []store.ConsensusRow{
		{ConsensusEvent: model.ConsensusEvent{Source: store.ConsensusFF, Area: "EUR", Title: "German Prelim CPI m/m", ScheduledAt: flash, Forecast: "-0.2%"}, ForecastValue: val("-0.2%")},
		{ConsensusEvent: model.ConsensusEvent{Source: store.ConsensusFF, Area: "EUR", Title: "German Final CPI m/m", ScheduledAt: flash.AddDate(0, 0, 12), Forecast: "-0.3%"}, ForecastValue: val("-0.3%")},
	}
	fetched := time.Date(2026, 12, 1, 12, 30, 0, 0, time.UTC)
	rows := []ReleaseRow{{SeriesID: "DE_CPI", At: fetched, Fact: []FactValue{
		{Code: "mom", Current: qtyOf(-0.08)}, {Code: "yoy", Current: qtyOf(2.85)}}}}
	x.releaseForecasts(rows)
	if f := rows[0].Fact; f[0].Forecast != "-0.2%" || f[0].Surprise != "+0.1 п.п." || f[1].Forecast != "" {
		t.Errorf("release row %+v", f)
	}
}
