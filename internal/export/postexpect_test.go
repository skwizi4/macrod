package export

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/model"
	"macro-collector/internal/store"
	"macro-collector/internal/transform"
)

// Section 1 takes a post's expectation where the consensus gives none
// (batch B17): marked "(пост)", with the surprise against our value and
// the post named under the table; a consensus forecast stays, a post far
// from the release is not used.
func TestPostExpectations(t *testing.T) {
	t.Parallel()
	cfg := testConfig(t)
	ctx := context.Background()
	st, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := seeder{t, st}
	var claims []model.Observation
	for i := range 10 {
		claims = append(claims, model.Observation{Date: day("2026-08-15").AddDate(0, 0, 7*i), Value: 210000 + 1000*float64(i)})
	}
	s.series("fred", "ICSA", "Initial Claims", "usa_monetary", "W", "Number", claims, ts("2026-10-01T12:00:00Z"))
	s.write(func(tx *sql.Tx) error {
		_, err := store.UpsertObservations(tx, "fred", "ICSA", []model.Observation{{Date: day("2026-10-24"), Value: 191500}}, ts("2026-10-22T12:35:00Z"))
		return err
	})
	var pce []model.Observation
	for i := range 12 {
		pce = append(pce, model.Observation{Date: day("2025-09-01").AddDate(0, i, 0), Value: 121.6 + (125.0-121.6)*float64(i)/11})
	}
	s.series("fred", "PCEPILFE", "Core PCE", "usa_monetary", "M", "Index 2017=100", pce, ts("2026-10-01T12:00:00Z"))
	s.write(func(tx *sql.Tx) error {
		_, err := store.UpsertObservations(tx, "fred", "PCEPILFE", []model.Observation{{Date: day("2026-09-01"), Value: 125.4125}}, ts("2026-10-23T12:35:00Z"))
		return err
	})
	seedPosts(t, st, []testPost{
		{source: "telegram:marketnews_ua", id: "296", at: "2026-10-23T07:00:00Z", tags: "usa_monetary:0.95",
			body: "Очікування щодо сьогоднішнього PCE\n\n• Зростання Core: прогнозують +0,34% m/m (3,1% y/y)."},
		{source: "telegram:marketnews_ua", id: "110", at: "2026-10-22T12:31:00Z", tags: "usa_monetary:0.95",
			body: "🇺🇸Показники:\n\n▫️IJC 194 тис. (очік. 198 тис.🔽)"},
		// A later post on the same release: the earliest wins.
		{source: "telegram:rates_example", id: "5", at: "2026-10-22T13:00:00Z", body: "IJC 194 тис. (очік. 197 тис.)", tags: "usa_monetary:0.9"},
	})
	end, _ := PeriodEndOfWeek("2026-W43", cfg.Location)
	x := &Weekly{Store: st, Config: cfg, Now: func() time.Time { return ts("2026-10-25T15:00:04Z") }}
	w, err := x.newWeek(ctx, end)
	if err != nil {
		t.Fatal(err)
	}
	w.useReport(config.ReportMonetary)
	rows := []ReleaseRow{
		{At: ts("2026-10-22T12:30:00Z"), SeriesID: "ICSA", Fact: []FactValue{{Code: transform.Level}}},
		// m/m has the consensus: it stays; y/y takes the post's.
		{At: ts("2026-10-23T12:30:00Z"), SeriesID: "PCEPILFE", Fact: []FactValue{{Code: transform.MoM, Forecast: "0.3%", Surprise: "0.0 п.п."}, {Code: transform.YoY}}},
	}
	if err := w.postExpectations(ctx, rows); err != nil {
		t.Fatal(err)
	}
	if f := rows[0].Fact[0]; f.Forecast != "198 тис. (пост)" || f.Surprise != "−6 тис." || f.ForecastPost == nil || f.ForecastPost.URL != "https://t.me/marketnews_ua/110" {
		t.Errorf("ICSA: %+v", f)
	}
	if f := rows[1].Fact[0]; f.Forecast != "0.3%" || f.ForecastPost != nil {
		t.Errorf("the consensus is replaced: %+v", f)
	}
	if f := rows[1].Fact[1]; f.Forecast != "3,1% (пост)" || f.Surprise != "0" {
		t.Errorf("PCE y/y: %+v", f)
	}
	note := postExpectSources(rows)
	for _, want := range []string{"не проверено", "ICSA — @marketnews_ua 22.10, https://t.me/marketnews_ua/110", "PCEPILFE YoY — @marketnews_ua 23.10, https://t.me/marketnews_ua/296"} {
		if !strings.Contains(note, want) {
			t.Errorf("note without %q: %s", want, note)
		}
	}

	// A release more than 36 hours before the post is not its subject.
	far := []ReleaseRow{{At: ts("2026-10-20T12:30:00Z"), SeriesID: "ICSA", Fact: []FactValue{{Code: transform.Level}}}}
	if err := w.postExpectations(ctx, far); err != nil {
		t.Fatal(err)
	}
	if f := far[0].Fact[0]; f.Forecast != "" {
		t.Errorf("a post 2 days after the release used: %+v", f)
	}
	if postExpectSources(far) != "" {
		t.Error("a note without post forecasts")
	}
}
