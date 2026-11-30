package export

import (
	"bytes"
	"context"
	"database/sql"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"macro-collector/internal/collect"
	"macro-collector/internal/config"
	"macro-collector/internal/derived"
	"macro-collector/internal/model"
	"macro-collector/internal/sources/finanzagentur"
	"macro-collector/internal/store"
)

// EU Fiscal & Bonds of W45 from the recorded Finanzagentur results (the
// auctions of 2026-11-02 … 11-06 against the six before them), the planned
// auctions of the next week and a few curve and spread series.
func TestEuropeBondsGolden(t *testing.T) {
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
	read := func(parts ...string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(append([]string{repoRoot, "testdata"}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	results, err := finanzagentur.ParseResults(read("finanzagentur", "emissionsergebnisse_aktuell_en.xlsx"), time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	plan, err := finanzagentur.ParseOutlook(read("finanzagentur", "Issuance_outlook_2026_Update_Q4_en.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	next := collect.BundAuctionEvents(cfg, plan, time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC))
	fetched := time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC)
	if err := st.Write(ctx, func(tx *sql.Tx) error {
		if _, err := store.UpsertAuctions(tx, results, fetched); err != nil {
			return err
		}
		for _, e := range next {
			if _, err := store.SyncReleases(tx, e.Source, e.Name, e.ScheduledAt, e.ScheduledAt.Add(time.Second), []model.ReleaseEvent{e}); err != nil {
				return err
			}
		}
		for _, s := range []struct {
			source, id, freq, units string
			obs                     []model.Observation
		}{
			{"bundesbank", "BUND_10Y", "d", config.UnitsRate, weekdays("2026-11-06", 40, 3.28)},
			{"bundesbank", "BUND_2Y", "d", config.UnitsRate, weekdays("2026-11-06", 40, 2.99)},
			{"ecb", "IRS_DE_10Y", "m", config.UnitsRate, []model.Observation{{Date: day("2026-09-01"), Value: 3.473}, {Date: day("2026-10-01"), Value: 3.42}}},
			{"eurostat", "DE_DEBT_GDP", "q", "Percent of GDP", []model.Observation{{Date: day("2026-01-01"), Value: 63.4}, {Date: day("2026-04-01"), Value: 63.1}}},
			// Batch B18: the debt statistics of 2025-09 … 2026-10 (bn € of the
			// recorded workbook, stored in millions).
			{config.SourceDebtDE, "DE_BORROW_YTD", "m", config.UnitsMillionsEUR, monthsOf("2025-09-01", 1000, 326.1, 371.8, 403.2, 428.8, 43.0, 92.4, 127.1, 170.1, 213.7, 255.1, 298.5, 347.3, 387.9, 436.8)},
			{config.SourceDebtDE, "DE_REDEEM_YTD", "m", config.UnitsMillionsEUR, monthsOf("2025-09-01", 1000, -249.4, -290.9, -301.2, -326.0, -25.9, -71.1, -99.1, -153.4, -164.4, -194.4, -207.7, -252.9, -283.2, -319.2)},
			{config.SourceDebtDE, "DE_FED_DEBT", "m", config.UnitsMillionsEUR, monthsOf("2026-08-01", 1000, 1888.3, 1898.5, 1911.4)},
			{config.SourceDebtDE, "DE_DEBT_UP1Y", "m", config.UnitsMillionsEUR, monthsOf("2026-08-01", 1000, 284.8, 285.1, 300.2)},
		} {
			if err := store.UpsertSeriesMeta(tx, store.SeriesMeta{Source: s.source, SeriesID: s.id, Frequency: s.freq, Units: s.units}); err != nil {
				return err
			}
			if _, err := store.UpsertObservations(tx, s.source, s.id, s.obs, fetched); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := collect.StoreAuctionPlan(ctx, st, cfg, plan, fetched); err != nil {
		t.Fatal(err)
	}
	comp := &derived.Computer{Store: st, Config: cfg, Defs: cfg.Derived, Log: slog.New(slog.DiscardHandler), Now: func() time.Time { return fetched }}
	comp.Run(ctx) // BUND_2S10S; the others lack their inputs here

	x := &Weekly{Store: st, Config: cfg, Region: &cfg.Regions[0], Now: func() time.Time { return time.Date(2026, 11, 8, 15, 0, 4, 0, time.UTC) }}
	end, err := PeriodEndOfWeek("2026-W45", cfg.Location)
	if err != nil {
		t.Fatal(err)
	}
	files, _, err := x.Render(ctx, end)
	if err != nil {
		t.Fatal(err)
	}
	var md string
	for _, f := range files {
		if strings.HasSuffix(f.Path, "eu/fiscal_bonds/current_week.md") {
			md = f.Body
		}
	}
	for _, want := range []string{
		"| 2026-11-03 | Bobl 5 Y | DE000BU25075 | доразм. | 2.90% | 5.0 млрд € | 5.3 млрд € | 3.8 млрд € | 1.2 млрд € | 3.140% |",
		"2026-11-11 11:30 Bund 30 years (DE000BU2D012)",
		"| [BUND_2S10S] 2s10s Bund | 2026-11-06 | 29 б.п. |",
		// bids short of the plan are flagged (EA9), others are not
		"| 3.0 млрд € | 2.1 млрд € · недоподписан |",
		"| 1.0 млрд € | 1.8 млрд € | 0.800 млрд € |",
		// Section 2.6 (B18): the Q4 plan against the auctions held to 11-08.
		"**План аукционов Q4 2026** (Issuance outlook) — рынок капитала (Schatz, Bobl, Bund): 59.0 млрд €",
		"| [DE_BORROW_YTD] Валовые заимствования с начала года | 2026-10 | 437 млрд € | +48.9 млрд € | 17.5% |",
		"| [DE_NET_BORROW_YTD] Чистые заимствования с начала года | 2026-10 | 118 млрд € | +12.9 млрд € |",
		"| [DE_FED_DEBT] Долг федерации (бюджет и спецфонды) | 2026-10 | 1 911 млрд € | +12.9 млрд € |", "проведено по 2026-11-08 — 35.0 млрд €, осталось — 24.0 млрд €",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("fiscal_bonds has no %q", want)
		}
	}
	golden := filepath.Join(repoRoot, "testdata", "export", "eu_fiscal_bonds_current_week.md")
	if *update {
		if err := os.WriteFile(golden, []byte(md), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil || !bytes.Equal(want, []byte(md)) {
		t.Errorf("current_week.md differs from %s (%v; -update):\n%s", golden, err, md)
	}
}

// monthsOf are monthly observations from start, each value times scale.
func monthsOf(start string, scale float64, values ...float64) []model.Observation {
	d := day(start)
	out := make([]model.Observation, len(values))
	for i, v := range values {
		out[i] = model.Observation{Date: d.AddDate(0, i, 0), Value: v * scale}
	}
	return out
}
