package export

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A table with plain dashes gets one legend line under it, by column; a
// footnoted dash or a table with its legend is left as it is (C7).
func TestDashLegends(t *testing.T) {
	md := "## 1. Рынки\n\n| Показатель | Δ4w | Ревизия пред. |\n|---|---|---|\n| NDX | — | — |\n| SPX | +1% | 1 → 2 |\n\n## 2. Б\n"
	want := "## 1. Рынки\n\n| Показатель | Δ4w | Ревизия пред. |\n|---|---|---|\n| NDX | — | — |\n| SPX | +1% | 1 → 2 |\n\n" +
		"«—» в столбцах: «Δ4w» — " + metricDash + "; «Ревизия пред.» — прошлое значение не пересматривалось.\n\n## 2. Б\n"
	if got := dashLegends(md); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	for _, same := range []string{
		"| A | B |\n|---|---|\n| x | —¹ |\n\n¹ YoY: нет базы.\n",
		"| A | B |\n|---|---|\n| x | — |\n\nСноска: «—» — нет котировки.\n",
		"| A | B |\n|---|---|\n| x | 1 |\n",
	} {
		if got := dashLegends(same); got != same {
			t.Errorf("changed:\n%s\n→\n%s", same, got)
		}
	}
	// Section-specific meaning: the segments of Micro.
	if got := dashLegend("6.4 Сегменты", []string{"Выручка"}); !strings.Contains(got, "не раскрывает") {
		t.Errorf("segments: %s", got)
	}
}

// Every exported file of the goldens explains its plain dashes: the legend
// pass changes none of them.
func TestGoldensExplainDashes(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "testdata", "export", "*.md"))
	if err != nil || len(files) == 0 {
		t.Fatal(err, files)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if got := dashLegends(string(b)); got != string(b) {
			t.Errorf("%s: a table with plain dashes has no legend", filepath.Base(f))
		}
	}
}
