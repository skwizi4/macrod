package verify

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"macro-collector/internal/config"
)

// week is the golden USA Monetary file (with the [ID] of each row) as the
// agent's folder of a week.
func week(t *testing.T) *Week {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "export", "weekly_usa_monetary_current_week.md"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "monetary")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"current_week.md": string(b), "instructions.md": "Example: CPI 9.9% [CPILFESL]"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w, err := LoadWeek(dir)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func statuses(r Result) map[string][]string {
	out := map[string][]string{}
	for _, c := range r.Claims {
		out[c.Status] = append(out[c.Status], strings.TrimSpace(c.Raw))
	}
	return out
}

// A figure next to its row ID is checked against that row, rounding as
// written: Core CPI 3.4% YoY and 2.6% 3mA are in the row, 0.4% m/m (the
// row has 0.1%) is not; Fed Funds 4.0% is 3.99% rounded; an ID no row has
// is reported; the example of instructions.md is not data.
func TestCheckCited(t *testing.T) {
	report := "Базовая инфляция 3.4% г/г, 3mA 2.6% [CPILFESL]. Но м/м 0.4% [CPILFESL]. Ставка ~4.0% [DFF]; " +
		"доходность 2Y 3.58% [DGS2]. Пример 9.9% [CPILFESL]. Выдуманный ряд 1.5% [NOSUCH]."
	r := Check(report, week(t))
	st := statuses(r)
	if !slices.Equal(st[Verified], []string{"3.4", "2.6", "4.0", "3.58"}) {
		t.Errorf("verified %v", st[Verified])
	}
	if !slices.Equal(st[Mismatch], []string{"0.4", "9.9"}) {
		t.Errorf("mismatch %v", st[Mismatch])
	}
	if !slices.Equal(st[UnknownID], []string{"1.5"}) {
		t.Errorf("unknown %v", st[UnknownID])
	}
	md := r.Markdown("usa/monetary 2026-W43")
	for _, want := range []string{"## Расхождения", "[CPILFESL]: 0.4", "в строке: `| [CPILFESL] Core CPI | 2026-09 | 3.4%", "[NOSUCH]: 1.5"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
	if s := r.Summary(); !strings.Contains(s, "чисел со ссылкой [ID] — 7: ✓ 4, расхождений 2, несуществующих ID 1") {
		t.Errorf("summary %q", s)
	}
}

// Dates, years, weeks, quarters, sections, times, ordinals, list numbers,
// commit hashes and IDs are not figures; percentages, p.p., b.p., billions
// and negatives are.
func TestFigures(t *testing.T) {
	text := "Неделя: 2026-W47 | Промпт: 2 (c206006)\n1. Отчёт 18.11, после закрытия 16:20 (11-18), " +
		"Q3 FY27, §2.4, 2026-10, в 2027 году, 4-й мес. подряд, [CPILFESL], https://x.com/a/2026/1. " +
		"Значения: 3.4%, +0.2 п.п., −12 б.п., 1 911 млрд €, 3,3%, 2.5x, 0.94."
	var got []string
	for _, f := range figures(text) {
		got = append(got, strings.TrimSpace(f.raw))
	}
	want := []string{"3.4", "+0.2", "−12", "1 911", "3,3", "2.5", "0.94"}
	if !slices.Equal(got, want) {
		t.Errorf("figures %q, want %q", got, want)
	}
}

// A figure without an ID is looked for in the whole week.
func TestCheckUncited(t *testing.T) {
	r := Check("Безработица 5.4%, а придуманные 77.7% нигде не встречаются.", week(t))
	st := statuses(r)
	if !slices.Equal(st[InFiles], []string{"5.4"}) || !slices.Equal(st[NotFound], []string{"77.7"}) {
		t.Errorf("statuses %v", st)
	}
}

func TestMatches(t *testing.T) {
	for _, c := range []struct {
		v    float64
		dec  int
		x    float64
		want bool
	}{{3.3, 1, 3.27, true}, {3.2, 1, 3.27, false}, {437, 0, 436.8, true}, {1.9, 1, 1911, true}, {0.3, 1, -0.3, true}, {12, 0, 12.6, false}} {
		if got := matches(c.v, c.dec, c.x); got != c.want {
			t.Errorf("matches(%v, %d, %v) = %v", c.v, c.dec, c.x, got)
		}
	}
}

// The USA Monetary report of 2026-W47 (before row IDs) against the files of
// its week: every figure it states is in them — the parser takes no date,
// version or hash for a figure.
func TestRealReportW47(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "verify", "2026-W47")
	w, err := LoadWeek(filepath.Join(dir, "monetary"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "report_monetary.md"))
	if err != nil {
		t.Fatal(err)
	}
	r := Check(string(b), w)
	if r.Count(NotFound) != 0 || r.Count(InFiles) < 90 {
		t.Errorf("%s\n%s", r.Summary(), r.Markdown("W47"))
	}
}

// Run reads the agent's folder of the archived week (the master: the whole
// region and the analysts' reports) and writes the scorecard next to the
// report.
func TestRun(t *testing.T) {
	root := t.TempDir()
	cfg := &config.Config{
		Export:   config.Export{ExchangeDir: filepath.Join(root, "exchange"), ReportsDir: filepath.Join(root, "reports")},
		Regions:  []config.Region{{ID: "usa", Agents: []config.Agent{{ID: "monetary", Folder: "monetary"}, {ID: "master", Folder: "master"}}}},
		Forecast: config.Forecast{Agent: "master"},
	}
	put := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	arch := filepath.Join(cfg.Export.ExchangeDir, "archive", "2026-W48", "usa")
	put(filepath.Join(arch, "monetary", "current_week.md"), "| Показатель | Уровень |\n|---|---|\n| [UNRATE] Unemployment | 4.1% |\n")
	put(filepath.Join(arch, "master", "key_metrics_usa.md"), "| # | Метрика | Значение |\n|---|---|---|\n| 1 | [DFF] Fed Funds | 3.88% |\n")
	put(ReportPath(cfg, "usa", "2026-W48", "monetary"), "Безработица 4.1% [UNRATE], ставка 3.88% [DFF].")
	put(ReportPath(cfg, "usa", "2026-W48", "master"), "Безработица 4.1% [UNRATE], ставка 3.9% [DFF].")

	r, err := Run(cfg, "usa", "2026-W48", "monetary")
	if err != nil {
		t.Fatal(err)
	}
	if r.Count(Verified) != 1 || r.Count(UnknownID) != 1 { // DFF is not in the monetary folder
		t.Errorf("monetary: %s", r.Summary())
	}
	if b, err := os.ReadFile(ScorecardPath(cfg, "usa", "2026-W48", "monetary")); err != nil || !strings.Contains(string(b), "[DFF]") {
		t.Errorf("scorecard %q %v", b, err)
	}
	m, err := Run(cfg, "usa", "2026-W48", "master")
	if err != nil {
		t.Fatal(err)
	}
	if m.Count(Verified) != 2 {
		t.Errorf("master: %s\n%s", m.Summary(), m.Markdown("m"))
	}
}
