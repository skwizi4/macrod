package export

import (
	"context"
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
