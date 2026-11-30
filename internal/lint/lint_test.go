package lint

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// write puts files under dir by relative path.
func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, s := range files {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func rules(fs []Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Rule)
	}
	return out
}

const header = "---\nregion: usa\niso_week: 2026-W47\n---\n"

// Each rule finds its violation and keeps quiet on the clean variant.
func TestRules(t *testing.T) {
	cases := []struct {
		name      string
		md        string
		json      string
		prev      string
		maxChars  int
		wantRules []string
	}{
		{name: "dash without a note", md: header + "## 1. Рынки\n\n| Показатель | Δ4w |\n|---|---|\n| NDX | — |\n", wantRules: []string{"C7"}},
		{name: "dash with a footnote mark", md: header + "## 1. Рынки\n\n| Показатель | Δ4w |\n|---|---|\n| NDX | —¹ |\n\n¹ нет истории за 4 недели.\n"},
		{name: "dash with a legend", md: header + "## 1. Рынки\n\n| Показатель | Δ4w |\n|---|---|\n| NDX | — |\n\n«—» — нет данных за период.\n"},
		{name: "cut text", md: header + "## 4. Тексты\n\nThree-month job finding rate […]\n", wantRules: []string{"C8"}},
		{name: "whole text", md: header + "## 4. Тексты\n\nThe rate rose. […] is a link label inside, not at the end of the line here.\n"},
		{name: "surprise without indicator", md: header + "## 1. Сюрпризы недели\n\n| Дата | Показатель | Ожидание |\n|---|---|---|\n| 2026-11-20 | m/m | 0.2% |\n| 2026-11-20 | Core CPI m/m | 0.3% |\n", wantRules: []string{"C1"}},
		{name: "weekend daily date", md: header + "## 1. Рынки\n\nprice_dates: Yahoo 2026-11-20\n",
			json:      `{"rows":[{"id":"CNY=X","source":"yahoo","freq":"d","date":"2026-11-21"},{"id":"IORB","source":"fred","freq":"d","date":"2026-11-22"},{"id":"P","source":"kalshi","freq":"d","date":"2026-11-21"}]}`,
			wantRules: []string{"C4"}},
		{name: "price dates not listed", md: header + "## 1. Рынки\n",
			json:      `{"rows":[{"id":"A","freq":"d","date":"2026-11-18"},{"id":"B","freq":"d","date":"2026-11-19"},{"id":"C","freq":"d","date":"2026-11-20"}]}`,
			wantRules: []string{"C4"}},
		{name: "price dates listed", md: header + "price_dates: FRED 2026-11-18; Yahoo 2026-11-20\n## 1. Рынки\n",
			json: `{"rows":[{"id":"A","freq":"d","date":"2026-11-18"},{"id":"B","freq":"d","date":"2026-11-19"},{"id":"C","freq":"d","date":"2026-11-20"}]}`},
		{name: "same as last week", md: header + "## 1. A\nline one\nline two\nline three\n", prev: "---\nregion: usa\niso_week: 2026-W46\n---\n## 1. A\nline one\nline two\nline three\n", wantRules: []string{"C5"}},
		{name: "same as last week, marked", md: header + "## 1. A\nline one\nline two\nБез изменений с W46.\n", prev: "---\nregion: usa\niso_week: 2026-W46\n---\n## 1. A\nline one\nline two\n"},
		{name: "section missing against last week", md: header + "## 1. A\nx\n", prev: "---\niso_week: 2026-W46\n---\n## 1. A\ny\n## 2. B\nz\n", wantRules: []string{"C10"}},
		{name: "too long", md: header + "## 1. A\n" + strings.Repeat("слово ", 50), maxChars: 100, wantRules: []string{"C9"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir, prev := t.TempDir(), t.TempDir()
			rel := "eu/monetary_macro/current_week.md" // no reference file: against last week
			files := map[string]string{rel: c.md}
			if c.json != "" {
				files["json/eu/monetary_macro/current_week.json"] = c.json
			}
			write(t, dir, files)
			o := Options{Dir: dir, Regions: []string{"eu"}, MaxChars: c.maxChars}
			if c.prev != "" {
				write(t, prev, map[string]string{rel: c.prev})
				o.PrevDir = prev
			}
			got, err := Run(o)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(rules(got), c.wantRules) {
				t.Errorf("rules %v, want %v: %v", rules(got), c.wantRules, got)
			}
		})
	}
}

// The prompts and the previous report in an agent's folder are not data;
// a region without files is no error.
func TestRunSkipsAgentFiles(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"usa/monetary/instructions.md":  "x...",
		"usa/master/previous_report.md": "y […]",
		"usa/monetary/current_week.md":  header + "## 1. Что вышло за неделю\n",
	})
	got, err := Run(Options{Dir: dir, Regions: []string{"usa", "eu"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("findings %v", got)
	}
}

// Every exported USA file has its reference file, and a file whose
// sections are those of its reference passes C10; a renamed section is
// found against the reference.
func TestExamples(t *testing.T) {
	exported := []string{
		"usa/monetary/current_week.md", "usa/fiscal_liquidity/current_week.md", "usa/micro/current_week.md",
		"usa/news/current_week.md", "usa/news/sentiment.md", "usa/master/markets_usa.md",
		"usa/master/key_metrics_usa.md", "usa/master/calendar_usa.md",
	}
	examples := filepath.Join("..", "..", "examples")
	for _, rel := range exported {
		b, err := os.ReadFile(filepath.Join(examples, exampleName(rel)))
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			continue
		}
		dir := t.TempDir()
		write(t, dir, map[string]string{rel: string(b)})
		got, err := Run(Options{Dir: dir, Examples: examples, Regions: []string{"usa"}})
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(rules(got), "C10") {
			t.Errorf("%s: the reference file fails C10: %v", rel, got)
		}
	}
	b, _ := os.ReadFile(filepath.Join(examples, "usa_master_markets.md"))
	dir := t.TempDir()
	write(t, dir, map[string]string{"usa/master/markets_usa.md": strings.Replace(string(b), "\n## ", "\n## Другое ", 1)})
	got, err := Run(Options{Dir: dir, Examples: examples, Regions: []string{"usa"}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(rules(got), "C10") {
		t.Errorf("a renamed section passes: %v", got)
	}
}
