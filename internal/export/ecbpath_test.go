package export

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/model"
	"macro-collector/internal/sources/ecbtexts"
	"macro-collector/internal/store"
)

// Batch B7: the ECB path of EU Monetary from stored €STR futures (prices of
// 2026-11-23, LOOKUP B4), €STR and DFR; the decision of 17.12 lies in Z26.
func TestECBPathInEUMonetary(t *testing.T) {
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
	d := func(s string) time.Time { v, _ := time.Parse(time.DateOnly, s); return v }
	fetched := d("2026-11-21").Add(20 * time.Hour)
	if err := st.Write(ctx, func(tx *sql.Tx) error {
		for _, s := range []struct {
			source, id, units string
			v                 float64
		}{
			{"yahoo", "ESRZ26.CME", "EUR", 97.3125},
			{"yahoo", "ESRH27.CME", "EUR", 97.1225},
			{"ecb", "ESTR", config.UnitsRate, 2.443},
			{"ecb", "ECB_DFR", config.UnitsRate, 2.50},
		} {
			if err := store.UpsertSeriesMeta(tx, store.SeriesMeta{Source: s.source, SeriesID: s.id, Frequency: "d", Units: s.units}); err != nil {
				return err
			}
			if _, err := store.UpsertObservations(tx, s.source, s.id, []model.Observation{{Date: d("2026-11-20"), Value: s.v}}, fetched); err != nil {
				return err
			}
		}
		dec := model.ReleaseEvent{Source: ecbtexts.SourceMeeting, Name: ecbtexts.NameDecision, ScheduledAt: d("2026-12-17").Add(13*time.Hour + 15*time.Minute), Region: "eu", Importance: "high", Status: model.StatusScheduled}
		_, err := store.SyncReleases(tx, dec.Source, dec.Name, dec.ScheduledAt, dec.ScheduledAt.Add(time.Second), []model.ReleaseEvent{dec})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	x := &Weekly{Store: st, Config: cfg, Region: &cfg.Regions[0], Now: func() time.Time { return d("2026-11-22").Add(15 * time.Hour) }}
	end, err := PeriodEndOfWeek("2026-W47", cfg.Location)
	if err != nil {
		t.Fatal(err)
	}
	files, _, err := x.Render(ctx, end)
	if err != nil {
		t.Fatal(err)
	}
	var mon string
	for _, f := range files {
		if strings.HasSuffix(f.Path, "monetary_macro/current_week.md") {
			mon = f.Body
		}
	}
	for _, want := range []string{
		"Цены на 2026-11-20. Сейчас: €STR 2.44%, DFR 2.50%, €STR − DFR −6 б.п.",
		"| ESRU26.CME | 16.09.26–16.12.26 | — | — | — | — | — |",
		"| ESRZ26.CME | 16.12.26–17.03.27 | 17.12 | 2.69% | 2.74% | +24 | +1.0 (повышения) |",
		"| ESRH27.CME | 17.03.27–16.06.27 | — | 2.88% | 2.93% | +43 | +1.7 (повышения) |",
	} {
		if !strings.Contains(mon, want) {
			t.Errorf("no %q\n%s", want, mon)
		}
	}
}
