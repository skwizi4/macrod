package collect

import (
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/derived"
	"macro-collector/internal/ingest"
	"macro-collector/internal/sources/irxlsx"
	"macro-collector/internal/store"
)

// repoConfigs are config.example.yaml and the presets.
func repoConfigs(t *testing.T) map[string]*config.Config {
	t.Helper()
	t.Setenv(config.EnvDataDir, "")
	root := filepath.Join("..", "..")
	out := map[string]*config.Config{}
	for _, p := range []string{"config.example.yaml", "presets/rates-only.yaml", "presets/us-equities.yaml", "presets/eu-equities.yaml"} {
		c, err := config.LoadAt(filepath.Join(root, p), root)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		out[p] = c
	}
	return out
}

// Every enabled numeric section of the shipped configs gets a client and a
// runner with its series and schedule: a new section without a client
// would otherwise drop out silently.
func TestNumericSourcesFromConfigs(t *testing.T) {
	discard := slog.New(slog.DiscardHandler)
	for name, cfg := range repoConfigs(t) {
		var enabled []string
		for _, sec := range cfg.NumericSources() {
			_, ok := NewNumericSource(cfg, sec.Name, discard)
			if ok != sec.Enabled {
				t.Errorf("%s: %s enabled %v, client %v", name, sec.Name, sec.Enabled, ok)
			}
			if sec.Enabled {
				enabled = append(enabled, sec.Name)
			}
		}
		runners := NumericRunners(cfg, nil, discard)
		var got []string
		for _, r := range runners {
			got = append(got, r.Source.Name())
			sec, _ := cfg.NumericSourceByName(r.Source.Name())
			if r.PollCron != sec.PollCron || len(r.Series) != len(sec.Series) {
				t.Errorf("%s: runner %s cron %q series %d", name, r.Source.Name(), r.PollCron, len(r.Series))
			}
		}
		if !slices.Equal(got, enabled) {
			t.Errorf("%s: runners %v, want %v", name, got, enabled)
		}
	}
	if _, ok := NewNumericSource(repoConfigs(t)["config.example.yaml"], "nope", discard); ok {
		t.Error("a client for an unknown section")
	}
}

// The Nasdaq window ends on today in UTC−5 and is nasdaq_days long.
func TestNasdaqWindow(t *testing.T) {
	cfg := &config.Config{}
	cfg.Consensus.NasdaqDays = 3
	for now, want := range map[string][2]string{
		"2026-11-27T04:59:00Z": {"2026-11-24", "2026-11-26"}, // still Thursday in UTC−5
		"2026-11-27T05:00:00Z": {"2026-11-25", "2026-11-27"},
		"2026-11-27T23:30:00Z": {"2026-11-25", "2026-11-27"},
	} {
		n, _ := time.Parse(time.RFC3339, now)
		from, to := NasdaqWindow(cfg, n)
		if got := [2]string{from.Format(time.DateOnly), to.Format(time.DateOnly)}; got != want {
			t.Errorf("at %s: %v, want %v", now, got, want)
		}
	}
}

func TestSummaries(t *testing.T) {
	fail := errors.New("down")
	s := Summary{
		FRED: ingest.Report{Results: []ingest.SeriesResult{
			{ID: "A", Outcome: ingest.OutcomeUpdated, UpsertResult: store.UpsertResult{Inserted: 3, Revised: 1}},
			{ID: "B", Outcome: ingest.OutcomeFailed, Err: fail},
			{ID: "C", Outcome: ingest.OutcomeUpdated, UpsertResult: store.UpsertResult{Inserted: 2}},
		}},
		Derived: []derived.Result{{Name: "X", Outcome: derived.OutcomeFailed}, {Name: "Y"}},
	}
	if s.Failures() != 2 {
		t.Errorf("failures = %d, want 2 (one FRED, one derived)", s.Failures())
	}
	if ins, rev := s.Rows(); ins != 5 || rev != 1 {
		t.Errorf("rows = %d, %d", ins, rev)
	}
	ts := TreasurySummary{Datasets: ingest.TreasuryReport{Results: []ingest.DatasetResult{{Dataset: "mts", Err: fail}, {Dataset: "dts"}}},
		Refunding: ingest.TextResult{Err: fail}}
	if ts.Failures() != 2 {
		t.Errorf("treasury failures = %d, want 2", ts.Failures())
	}
	ps := PostsSummary{Fetch: []ingest.TextResult{{Source: "telegram:a", Err: fail}, {Source: "rss:b"}}, Err: errors.New("classify quota")}
	if ps.New() != 0 || len(ps.Failed()) != 1 {
		t.Errorf("posts: new %d failed %d", ps.New(), len(ps.Failed()))
	}
	if err := ps.Error(); err == nil || !strings.Contains(err.Error(), "telegram:a: down") || !strings.Contains(err.Error(), "classify quota") {
		t.Errorf("posts error = %v", err)
	}
	if (PostsSummary{}).Error() != nil {
		t.Error("an empty pass has an error")
	}
}

// A sent quarterly file finds its issuer: by ticker, else the only one
// whose quarterly source is file; the quarter from the caption, else the
// file name.
func TestFileIssuer(t *testing.T) {
	cfg := repoConfigs(t)["presets/eu-equities.yaml"]
	is, f, err := FileIssuer(cfg, "", "3Q-2026-financial-supplement-allianz.xlsx", "")
	if err != nil || is.Ticker != "ALV" || f.FY != 2026 || f.Q != 3 {
		t.Fatalf("by name: %s FY%d Q%d, %v", is.Ticker, f.FY, f.Q, err)
	}
	if is, f, err = FileIssuer(cfg, "alv", "supplement.xlsx", "Q2 2026"); err != nil || is.Ticker != "ALV" || f.FY != 2026 || f.Q != 2 {
		t.Errorf("by caption: %s FY%d Q%d, %v", is.Ticker, f.FY, f.Q, err)
	}
	for _, c := range []struct{ ticker, name, period, want string }{
		{"", "report.pdf", "", ".xlsx"},
		{"RHM", "x.xlsx", "", "нет секции quarterly"},
		{"ALV", "x.xlsx", "третий квартал", "Q3 2026"},
		{"ALV", "x.xlsx", "", "не виден из имени"},
	} {
		if _, _, err := FileIssuer(cfg, c.ticker, c.name, c.period); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q %q %q: %v, want %q", c.ticker, c.name, c.period, err, c.want)
		}
	}
	lines := QuarterSummary(is, f, map[string]irxlsx.Pair{
		config.QuarterRevenue: {Cur: 49.5e9, Ago: 46.2e9}, config.QuarterNet: {Cur: 2.61e9, Ago: 2.43e9}, config.QuarterEPS: {Cur: 6.75, Ago: 6.21},
	})
	want := []string{
		"Total business volume: 49.50 млрд EUR (год назад 46.20)",
		"чистая прибыль акционерам: 2.61 млрд EUR (год назад 2.43)",
		"EPS базовая: 6.75 EUR (год назад 6.21)",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("summary:\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}
