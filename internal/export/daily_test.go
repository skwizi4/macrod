package export

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/model"
	"macro-collector/internal/store"
)

// dailyConfig is the us-equities preset with a brief: NDX, four stocks and
// the US curve (1Y without data).
func dailyConfig(t *testing.T) *config.Config {
	t.Helper()
	cfg := testConfig(t)
	for _, s := range []string{"NVDA", "AMD", "AAPL", "MSFT"} {
		cfg.Yahoo.Symbols = append(cfg.Yahoo.Symbols, config.YahooSymbol{Symbol: s, Agent: "usa_micro", Label: s, Transforms: []string{"level", "d1w", "d4w"}})
	}
	cfg.Daily = config.Daily{Enabled: true, Cron: "0 8 * * 1-5", Dir: "daily", File: "morning.md", MaxChars: 24000,
		PostHours: 24, PostsPerTag: 3, PostChars: 280,
		Indices: []string{"yahoo/^NDX"},
		Stocks:  []config.DailyStocks{{Name: "США", Symbols: []string{"NVDA", "AMD", "AAPL", "MSFT"}}},
		Bonds: []config.DailyBonds{{Country: "США", Note: "Treasury", Tenors: map[string]string{
			"1Y": "ust_curve/UST_1Y", "2Y": "ust_curve/UST_2Y", "10Y": "ust_curve/UST_10Y"}}},
	}
	return cfg
}

// weekdaysObs are values on the weekdays from → to, the last ones given.
func weekdaysObs(from, to string, base float64, last ...float64) []model.Observation {
	var out []model.Observation
	for d := day(from); !d.After(day(to)); d = d.AddDate(0, 0, 1) {
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			continue
		}
		out = append(out, model.Observation{Date: d, Value: base})
	}
	for i, v := range last {
		out[len(out)-len(last)+i].Value = v
	}
	return out
}

func seedDaily(t *testing.T, st *store.Store) {
	s := seeder{t, st}
	at := ts("2026-11-21T06:00:00Z")
	ndx := weekdaysObs("2025-11-03", "2026-11-20", 20000, 20500, 21000)
	ndx = append(ndx, model.Observation{Date: day("2026-11-23"), Value: 99999}) // a bar of today: left out
	s.series("yahoo", "^NDX", "NASDAQ 100", "usa_master", "D", "Index", ndx, at)
	for id, last := range map[string][2]float64{"NVDA": {100, 101}, "AMD": {100, 92}, "AAPL": {100, 103}, "MSFT": {100, 99.5}} {
		s.series("yahoo", id, id, "usa_micro", "D", "Index", weekdaysObs("2026-10-01", "2026-11-20", 100, last[0], last[1]), at)
	}
	s.series("ust_curve", "UST_2Y", "UST 2Y", "usa_fiscal", "D", config.UnitsRate, []model.Observation{
		{Date: day("2026-11-13"), Value: 4.80}, {Date: day("2026-11-19"), Value: 4.78}, {Date: day("2026-11-20"), Value: 4.76}}, at)
	s.series("ust_curve", "UST_10Y", "UST 10Y", "usa_fiscal", "D", config.UnitsRate, []model.Observation{
		{Date: day("2026-11-13"), Value: 5.10}, {Date: day("2026-11-19"), Value: 5.07}, {Date: day("2026-11-20"), Value: 5.04}}, at)
	s.events(
		model.ReleaseEvent{Source: "fred_release", Name: "Job Openings and Labor Turnover Survey", ScheduledAt: ts("2026-11-20T15:00:00Z"), Region: "usa", Importance: "medium", Status: model.StatusDone},
		model.ReleaseEvent{Source: "fred_release", Name: "Consumer Price Index", ScheduledAt: ts("2026-11-23T13:30:00Z"), Region: "usa", Importance: "high"},
		model.ReleaseEvent{Source: "fred_release", Name: "H.15 Selected Interest Rates", ScheduledAt: ts("2026-11-23T21:15:00Z"), Region: "usa", Importance: "low"},
		model.ReleaseEvent{Source: "fred_release", Name: "Gross Domestic Product", ScheduledAt: ts("2026-11-25T13:30:00Z"), Region: "usa", Importance: "high"},
		model.ReleaseEvent{Source: "fred_release", Name: "Personal Income and Outlays", ScheduledAt: ts("2026-12-03T13:30:00Z"), Region: "usa", Importance: "high"},
	)
	seedPosts(t, st, []testPost{
		{source: "telegram:macro", id: "1", at: "2026-11-22T10:00:00Z", tags: "usa_monetary:0.9", views: 900,
			body: "Тиждень CPI\nCPI (October): прогнозують +0,3% m/m"},
		{source: "telegram:macro", id: "2", at: "2026-11-22T11:00:00Z", tags: "junk", body: "реклама"},
		{source: "telegram:macro", id: "3", at: "2026-11-19T11:00:00Z", tags: "usa_fiscal:0.9", body: "Старый пост про аукцион"},
		{source: "telegram:macro", id: "4", at: "2026-11-22T12:00:00Z", tags: "usa_fiscal:0.8", views: 300, body: "Treasury: аукцион 2Y | спрос выше среднего"},
	})
}

func runDaily(t *testing.T, cfg *config.Config, st *store.Store, now string, sink EventSink, dry bool) DailyResult {
	t.Helper()
	x := &Daily{Store: st, Config: cfg, Sink: sink, Now: func() time.Time { return ts(now) }}
	res, err := x.Run(context.Background(), dry)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestDailyBrief(t *testing.T) {
	t.Parallel()
	cfg := dailyConfig(t)
	st, err := store.Open(context.Background(), cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	seedDaily(t, st)
	var got []Exported
	// Monday 08:00 Bratislava: the closes of Friday.
	res := runDaily(t, cfg, st, "2026-11-23T07:00:00Z", sinkFunc(func(e Exported) { got = append(got, e) }), false)
	body := res.Body
	if testing.Verbose() {
		t.Log(body)
	}
	for _, want := range []string{
		"# Утренняя сводка — 2026-11-23 (Пн)",
		"Собрано 2026-11-23 08:00 (Europe/Bratislava)",
		"только закрытия прошлого торгового дня — 2026-11-20 (Пт)",
		"| NASDAQ 100 | 2026-11-20 | 21 000 | +500 | +2.4% |",
		"| **AMD** | 2026-11-20 | 92.00 | −8.00 | **−8.0%** |",
		"| **AAPL** |", "| **NVDA** |", "| MSFT | 2026-11-20 | 99.50 | −0.50 | −0.5% |",
		"| США | 2026-11-20 | — | 4.76% | — | 5.04% | — | **+28** | **−1** | −2 |",
		"| ↳ Δ день, б.п. | | — | −2 | — | −3 | — |",
		"США 1Y: нет данных",
		"| Пт 16:00 | USA | Job Openings and Labor Turnover Survey | ★★ | вышло |",
		"| 14:30 | USA | Consumer Price Index | ★★★ |",
		"CPI (October) m/m: +0,3% (пост 11-22)",
		"| Ср 11-25 14:30 | USA | Gross Domestic Product |",
		"## 7. Новостной фон за 72 ч",
		"### usa_monetary", "### usa_fiscal",
		"Treasury: аукцион 2Y / спрос выше среднего",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("brief has no %q", want)
		}
	}
	for _, not := range []string{"99 999", "H.15", "Personal Income", "Старый пост", "реклама"} {
		if strings.Contains(body, not) {
			t.Errorf("brief has %q", not)
		}
	}
	if len(res.Cut) != 0 {
		t.Errorf("cut %v under the limit", res.Cut)
	}
	dir := filepath.Join(cfg.Export.ExchangeDir, "daily")
	for _, p := range []string{filepath.Join(dir, "morning.md"), filepath.Join(dir, "archive", "2026-11-23.md")} {
		b, err := os.ReadFile(p)
		if err != nil || string(b) != body {
			t.Errorf("%s: %v", p, err)
		}
	}
	if len(got) != 1 || got[0].Kind != KindDaily || got[0].Region != "daily" || got[0].ISOWeek != "2026-11-23" || len(got[0].Files) != 2 {
		t.Errorf("sink got %+v", got)
	}
}

// Over max_chars the posts go first; a dry run writes nothing.
func TestDailyBriefSizeLimit(t *testing.T) {
	t.Parallel()
	cfg := dailyConfig(t)
	st, err := store.Open(context.Background(), cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	seedDaily(t, st)
	var posts []testPost
	for i := range 12 {
		posts = append(posts, testPost{source: "telegram:long", id: string(rune('a' + i)), at: "2026-11-22T13:00:00Z", tags: "usa_politics:0.9",
			// distinct bodies: a line repeated across a channel's posts is its signature and is cut
			body: strings.Repeat("Длинный пост "+string(rune('a'+i))+" о политике, тарифах и выборах. ", 20)})
	}
	seedPosts(t, st, posts)
	cfg.Daily.MaxChars = 4000
	res := runDaily(t, cfg, st, "2026-11-23T07:00:00Z", nil, true)
	t.Logf("chars %d", res.Chars)
	if testing.Verbose() {
		t.Log(res.Body)
	}
	if len(res.Cut) == 0 || res.Cut[0] != "посты: по 2 на тег" {
		t.Fatalf("cut = %v", res.Cut)
	}
	if !strings.Contains(res.Body, "Сокращено по лимиту размера:") {
		t.Error("the brief does not say what was cut")
	}
	if res.Chars > cfg.Daily.MaxChars && !strings.Contains(strings.Join(res.Cut, ";"), "посты;") {
		t.Errorf("%d chars over %d with cuts %v", res.Chars, cfg.Daily.MaxChars, res.Cut)
	}
	if _, err := os.Stat(filepath.Join(cfg.Export.ExchangeDir, "daily")); !os.IsNotExist(err) {
		t.Errorf("dry run wrote files: %v", err)
	}
}

func TestPrevTradingDay(t *testing.T) {
	for in, want := range map[string]string{"2026-11-23": "2026-11-20", "2026-11-24": "2026-11-23", "2026-11-22": "2026-11-20"} {
		if got := PrevTradingDay(day(in)).Format(time.DateOnly); got != want {
			t.Errorf("PrevTradingDay(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestCurveSpread(t *testing.T) {
	ten := view{Obs: []model.Observation{{Date: day("2026-11-12"), Value: 5.0}, {Date: day("2026-11-19"), Value: 5.1}, {Date: day("2026-11-20"), Value: 5.2}}}
	two := view{Obs: []model.Observation{{Date: day("2026-11-12"), Value: 4.0}, {Date: day("2026-11-20"), Value: 4.5}}}
	// 11-19 has no 2Y: the previous common day is 11-12.
	if l, d, w := curveSpread(ten, two); l != "+70" || d != "−30" || w != "−30" {
		t.Errorf("spread %s %s %s", l, d, w)
	}
	if l, _, _ := curveSpread(ten, view{}); l != dash {
		t.Errorf("no common day: %s", l)
	}
}

// Section 0 on Monday: the master's report, no moves of the week yet.
func TestDailyWeekMonday(t *testing.T) {
	t.Parallel()
	cfg := dailyConfig(t)
	st, err := store.Open(context.Background(), cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	seedDaily(t, st)
	body := runDaily(t, cfg, st, "2026-11-23T07:00:00Z", nil, true).Body
	for _, want := range []string{
		"## 0. Неделя на сегодня",
		"- **США:** ⚠ отчёта мастера в `masters/usa/` нет",
		"Торговая неделя ещё не началась: закрытий этой недели нет (последние — 2026-11-20 (Пт)",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("brief has no %q", want)
		}
	}
}

// Section 0 on Wednesday: the latest master report with the distance to
// its invalidation level, the moves since Friday's close.
func TestDailyWeekContext(t *testing.T) {
	t.Parallel()
	cfg := dailyConfig(t)
	st, err := store.Open(context.Background(), cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := seeder{t, st}
	at := ts("2026-11-25T06:00:00Z")
	s.series("yahoo", "^NDX", "NASDAQ 100", "usa_master", "D", "Index", weekdaysObs("2025-11-03", "2026-11-24", 20000, 21000, 21420, 21630), at)
	s.series("ust_curve", "UST_2Y", "UST 2Y", "usa_fiscal", "D", config.UnitsRate, []model.Observation{
		{Date: day("2026-11-20"), Value: 4.76}, {Date: day("2026-11-24"), Value: 4.70}}, at)
	s.series("ust_curve", "UST_10Y", "UST 10Y", "usa_fiscal", "D", config.UnitsRate, []model.Observation{
		{Date: day("2026-11-20"), Value: 5.04}, {Date: day("2026-11-24"), Value: 5.02}}, at)
	pub := func(name, body string) {
		p := filepath.Join(cfg.Export.ExchangeDir, "masters", "usa", name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pub("2026-W46.md", "Неделя: 2026-W46 | Агент: USA Master\n")
	pub("2026-W47.md", "Неделя: 2026-W47 | Агент: USA Master\n\n```yaml\nforecast:\n  - instrument: NASDAQ\n    direction: down\n    invalidation: 22000\n```\n")
	pub("2026-W48.md", "the current week: not out yet in a real run, never read")

	body := runDaily(t, cfg, st, "2026-11-25T07:00:00Z", nil, true).Body
	if testing.Verbose() {
		t.Log(body)
	}
	for _, want := range []string{
		"- **США:** `masters/usa/2026-W47.md` (2026-W47)",
		"  - прогноз: NASDAQ down, слом 22 000; закрытие 2026-11-24 21 630 — до слома +1.7%",
		"С закрытия 2026-11-20 (Пт) до последнего закрытия",
		"| NASDAQ 100 | 21 000 | 2026-11-24 | 21 630 | +3.0% |",
		"| США 2Y | 4.76% | 2026-11-24 | 4.70% | −6 |",
		"| США 10Y−2Y | +28 | 2026-11-24 | +32 | +4 |",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("brief has no %q", want)
		}
	}
	if strings.Contains(body, "2026-W48") {
		t.Error("a report of the current week is read")
	}

	// the latest report is two weeks old: said so
	if err := os.Remove(filepath.Join(cfg.Export.ExchangeDir, "masters", "usa", "2026-W47.md")); err != nil {
		t.Fatal(err)
	}
	body = runDaily(t, cfg, st, "2026-11-25T07:00:00Z", nil, true).Body
	if !strings.Contains(body, "`masters/usa/2026-W46.md` (2026-W46) — ⚠ свежего отчёта за 2026-W47 нет — последний за 2026-W46") {
		t.Errorf("stale report not said:\n%s", body[:min(len(body), 1500)])
	}
}

// B10: a Forex Factory event of the common calendar is in «Сегодня» with
// its consensus; an event of ours with an alias gets the feed's consensus
// instead of the posts' expectation.
func TestDailyBriefConsensus(t *testing.T) {
	t.Parallel()
	cfg := dailyConfig(t)
	cfg.Consensus = config.Consensus{Enabled: true, Currencies: map[string]string{"USD": "usa"},
		Events: []config.ConsensusAlias{
			{FF: "CPI m/m", Currency: "USD", Series: "CPIAUCSL", Transform: "mom", Scale: 1},
			{FF: "Flash Manufacturing PMI", Currency: "USD", Calendar: true, Name: "PMI обраб. промышленности США (флеш)", Importance: "high"},
		}}
	st, err := store.Open(context.Background(), cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	seedDaily(t, st)
	ctx := context.Background()
	cpi, pmi := ts("2026-11-23T13:30:00Z"), ts("2026-11-23T14:45:00Z")
	if err := st.Write(ctx, func(tx *sql.Tx) error {
		if _, err := store.UpsertConsensus(tx, []model.ConsensusEvent{
			{Source: store.ConsensusFF, Area: "USD", Title: "CPI m/m", ScheduledAt: cpi, Impact: "High", Forecast: "0.2%", Previous: "0.3%"},
			{Source: store.ConsensusFF, Area: "USD", Title: "Flash Manufacturing PMI", ScheduledAt: pmi, Impact: "Medium", Forecast: "54.5", Previous: "56.0"},
		}, ts("2026-11-22T12:00:00Z")); err != nil {
			return err
		}
		e := model.ReleaseEvent{Source: model.SourceConsensus, Name: "PMI обраб. промышленности США (флеш)", ScheduledAt: pmi, Region: "usa", Importance: "high",
			Related: model.Related{Consensus: "USD|Flash Manufacturing PMI"}}
		_, err := store.SyncReleases(tx, e.Source, e.Name, pmi, pmi.Add(time.Second), []model.ReleaseEvent{e})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// The CPI event of the seed publishes CPIAUCSL.
	if err := st.Write(ctx, func(tx *sql.Tx) error {
		e := model.ReleaseEvent{Source: "fred_release", Name: "Consumer Price Index", ScheduledAt: cpi, Region: "usa", Importance: "high",
			Related: model.Related{ReleaseID: 10, Series: []string{"CPIAUCSL"}}}
		_, err := store.SyncReleases(tx, e.Source, e.Name, cpi, cpi.Add(time.Second), []model.ReleaseEvent{e})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	body := runDaily(t, cfg, st, "2026-11-23T07:00:00Z", nil, true).Body
	for _, want := range []string{
		"| 15:45 | USA | PMI обраб. промышленности США (флеш) | ★★★ |",
		"консенсус FF: 54.5",
		"консенсус FF: CPI m/m 0.2%",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("brief has no %q", want)
		}
	}
	if strings.Contains(body, "CPI (October) m/m: +0,3% (пост 11-22)") {
		t.Error("the posts' expectation shown over the consensus")
	}
}
