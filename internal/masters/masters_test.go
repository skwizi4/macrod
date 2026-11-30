package masters

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/store"
)

const upBlock = "```yaml\nforecast:\n  - instrument: NASDAQ\n    direction: up\n    invalidation: 24800\n```\n"

func setup(t *testing.T) (*config.Config, *store.Store) {
	t.Helper()
	cfg, err := config.LoadAtWithDataDir(filepath.Join("..", "..", "presets", "us-equities.yaml"), filepath.Join("..", ".."), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg.Forecast.Enabled = true
	st, err := store.Open(context.Background(), cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return cfg, st
}

func publish(t *testing.T, cfg *config.Config, region, name, body string) {
	t.Helper()
	p := filepath.Join(cfg.Export.ExchangeDir, Dir, region, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestImport(t *testing.T) {
	ctx := context.Background()
	cfg, st := setup(t)
	now := time.Date(2026, 11, 22, 20, 0, 0, 0, time.UTC)
	if reps, err := Import(ctx, cfg, st, now); err != nil || len(reps) != 0 {
		t.Fatalf("nothing published: %v, %v", reps, err)
	}
	publish(t, cfg, "usa", "2026-W46.md", "Неделя: 2026-W46 | Агент: USA Master\n\nБез прогноза.\n")
	publish(t, cfg, "usa", "2026-W47.md", "Неделя: 2026-W47 | Агент: USA Master\n\n"+upBlock)
	publish(t, cfg, "usa", "notes.md", "not a week")
	publish(t, cfg, "mars", "2026-W47.md", "unknown region")

	reps, err := Import(ctx, cfg, st, now)
	if err != nil || len(reps) != 2 {
		t.Fatalf("import: %d reports, %v", len(reps), err)
	}
	if reps[0].Week != "2026-W46" || reps[0].ForecastErr == nil || reps[1].Week != "2026-W47" || reps[1].ForecastErr != nil {
		t.Errorf("reports %+v", reps)
	}
	b, err := os.ReadFile(filepath.Join(cfg.Export.ReportsDir, "usa", "2026-W47", "master.md"))
	if err != nil || !strings.HasPrefix(string(b), "Неделя: 2026-W47") {
		t.Fatalf("copied report: %v", err)
	}
	rows, err := st.Forecasts(ctx, "usa")
	if err != nil || len(rows) != 1 {
		t.Fatalf("forecast rows %d, %v", len(rows), err)
	}
	if m := Message(cfg, reps[1]); !strings.Contains(m, "2026-W47") || !strings.Contains(m, "прогноз: NASDAQ up, слом 24800") {
		t.Errorf("message %q", m)
	}
	if m := Message(cfg, reps[0]); !strings.Contains(m, "прогноз не засчитан") {
		t.Errorf("message %q", m)
	}

	// unchanged: nothing taken; republished week: taken again
	if reps, err := Import(ctx, cfg, st, now); err != nil || len(reps) != 0 {
		t.Errorf("second import: %d, %v", len(reps), err)
	}
	publish(t, cfg, "usa", "2026-W47.md", "Неделя: 2026-W47 | Агент: USA Master\n\nИсправлено.\n"+upBlock)
	if reps, err := Import(ctx, cfg, st, now); err != nil || len(reps) != 1 {
		t.Errorf("republished: %d, %v", len(reps), err)
	}

	if rep, ok, err := Latest(cfg, "usa", "2026-W48"); err != nil || !ok || rep.Week != "2026-W47" {
		t.Errorf("latest up to W48: %v %v %v", rep.Week, ok, err)
	}
	if rep, ok, _ := Latest(cfg, "usa", "2026-W46"); !ok || rep.Week != "2026-W46" {
		t.Errorf("latest up to W46: %v", rep.Week)
	}
	if _, ok, _ := Latest(cfg, "usa", "2026-W45"); ok {
		t.Error("nothing up to W45")
	}
	if _, ok, _ := Latest(cfg, "eu", "2026-W48"); ok {
		t.Error("eu has no reports")
	}
}

// The analysts' reports in reports/<region>/<week>/<agent>.md are taken too;
// unknown agents and a master's file there are left alone.
func TestImportAgents(t *testing.T) {
	ctx := context.Background()
	cfg, st := setup(t)
	now := time.Date(2026, 11, 22, 20, 0, 0, 0, time.UTC)
	put := func(rel, body string) {
		p := filepath.Join(cfg.Export.ExchangeDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("reports/usa/2026-W47/monetary.md", "Неделя: 2026-W47 | Агент: USA Monetary\nБезработица 4.1% [UNRATE], а 9.9% [UNRATE] — нет.\n")
	// The archived week of the monetary agent (B20): its report is checked
	// against it; the news agent's week is missing — no check, a note.
	put("archive/2026-W47/usa/monetary/current_week.md", "| Показатель | Уровень |\n|---|---|\n| [UNRATE] Unemployment | 4.1% |\n")
	put("reports/usa/2026-W47/news.md", "Неделя: 2026-W47 | Агент: USA News\n")
	put("reports/usa/2026-W47/stranger.md", "unknown agent")
	put("reports/usa/2026-W47/master.md", "the master publishes to masters/")
	put("reports/usa/notes/monetary.md", "not a week")

	reps, err := Import(ctx, cfg, st, now)
	if err != nil || len(reps) != 2 {
		t.Fatalf("import: %+v, %v", reps, err)
	}
	for _, id := range []string{"monetary", "news"} {
		if _, err := os.Stat(filepath.Join(cfg.Export.ReportsDir, "usa", "2026-W47", id+".md")); err != nil {
			t.Error(err)
		}
	}
	if _, err := os.Stat(filepath.Join(cfg.Export.ReportsDir, "usa", "2026-W47", "master.md")); !os.IsNotExist(err) {
		t.Errorf("master's file from reports/ taken: %v", err)
	}
	if m := Message(cfg, reps[0]); !strings.Contains(m, "📥 Отчёт США monetary, 2026-W47 принят демоном (reports/usa/2026-W47/monetary.md)") ||
		!strings.Contains(m, "⚠ сверка: чисел со ссылкой [ID] — 2: ✓ 1, расхождений 1") {
		t.Errorf("message %q", m)
	}
	if b, err := os.ReadFile(filepath.Join(cfg.Export.ReportsDir, "usa", "2026-W47", "monetary.verify.md")); err != nil || !strings.Contains(string(b), "[UNRATE]: 9.9") {
		t.Errorf("scorecard %q, %v", b, err)
	}
	if m := Message(cfg, reps[1]); !strings.Contains(m, "⚠ сверка не выполнена") {
		t.Errorf("news without its week: %q", m)
	}
	if rows, _ := st.Forecasts(ctx, "usa"); len(rows) != 0 {
		t.Errorf("forecasts from analysts: %d", len(rows))
	}
	if reps, err := Import(ctx, cfg, st, now); err != nil || len(reps) != 0 {
		t.Errorf("second import: %d, %v", len(reps), err)
	}
}
