package export

import (
	"context"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/store"
)

// The merged USA + Europe config of the README migration (step 20) loads
// and exports both regions: shared news, Euro FX in markets_eu, the EU
// Micro issuers, the regions' titles.
func TestMergedConfigExportsBothRegions(t *testing.T) {
	t.Setenv(config.EnvDataDir, t.TempDir())
	cfg, err := config.LoadAt(filepath.Join(repoRoot, "testdata", "config", "us_eu.yaml"), repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	if ids := cfg.RegionIDs(); !slices.Equal(ids, []string{"usa", "eu"}) {
		t.Fatalf("regions %v", ids)
	}
	if cfg.RegionTitle("usa") != "США" || cfg.RegionTitle("eu") != "Европа" {
		t.Errorf("titles %s, %s", cfg.RegionTitle("usa"), cfg.RegionTitle("eu"))
	}
	if r := cfg.RegionOfTag("eu_master"); r != "eu" {
		t.Errorf("eu_master in %q", r)
	}
	for _, c := range cfg.CFTC.Contracts {
		if c.Code == "099741" && c.Agent != "eu_master" {
			t.Errorf("Euro FX agent %s", c.Agent)
		}
	}
	ctx := context.Background()
	st, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	paths := map[string][]string{}
	for i := range cfg.Regions {
		r := &cfg.Regions[i]
		x := &Weekly{Store: st, Config: cfg, Region: r, Now: func() time.Time { return ts(scenarioNow) }}
		end, err := PeriodEndOfWeek("2026-W43", cfg.Location)
		if err != nil {
			t.Fatal(err)
		}
		files, _, err := x.Render(ctx, end)
		if err != nil {
			t.Fatalf("%s: %v", r.ID, err)
		}
		for _, f := range files {
			if strings.HasSuffix(f.Path, ".md") && !f.ArchiveOnly {
				paths[r.ID] = append(paths[r.ID], f.Path)
			}
		}
	}
	for _, want := range []string{"usa/news/current_week.md", "usa/micro/current_week.md", "usa/master/markets_usa.md"} {
		if !slices.Contains(paths["usa"], want) {
			t.Errorf("usa lacks %s: %v", want, paths["usa"])
		}
	}
	for _, want := range []string{"eu/monetary_macro/current_week.md", "eu/fiscal_bonds/current_week.md", "eu/micro/current_week.md",
		"eu/news/current_week.md", "eu/news/sentiment.md", "eu/master/markets_eu.md", "eu/master/calendar_eu.md", "eu/master/key_metrics_eu.md"} {
		if !slices.Contains(paths["eu"], want) {
			t.Errorf("eu lacks %s: %v", want, paths["eu"])
		}
	}
}

// EA4: the Fed rows of EU Monetary are the rows of key_metrics_usa of the
// same week — the same series, the same cells.
func TestEuropeFedCompare(t *testing.T) {
	t.Setenv(config.EnvDataDir, t.TempDir())
	cfg, err := config.LoadAt(filepath.Join(repoRoot, "testdata", "config", "us_eu.yaml"), repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	st, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	seed(t, cfg, st)
	bodies := map[string]string{}
	for i := range cfg.Regions {
		x := &Weekly{Store: st, Config: cfg, Region: &cfg.Regions[i], Now: func() time.Time { return ts(scenarioNow) }}
		end, err := PeriodEndOfWeek("2026-W43", cfg.Location)
		if err != nil {
			t.Fatal(err)
		}
		files, _, err := x.Render(ctx, end)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			bodies[f.Path] = f.Body
		}
	}
	km, eu := bodies["usa/master/key_metrics_usa.md"], bodies["eu/monetary_macro/current_week.md"]
	i := strings.Index(eu, "#### ФРС для сравнения")
	if km == "" || i < 0 {
		t.Fatalf("no key_metrics_usa or no Fed rows in EU Monetary:\n%s", eu)
	}
	sec := eu[i:]
	sec = sec[:strings.Index(sec, "\n\n")]
	// | Метрика | Дата | Значение | Δ1w | Δ4w | z | — the key_metrics row without # and flags
	cells := func(line string) string {
		c := strings.Split(strings.Trim(line, "| "), " | ")
		return strings.Join(c[1:], " | ")
	}
	var n int
	for _, want := range []struct{ eu, usa string }{{"Fed Funds", "Fed Funds"}, {"Траектория ставки ФРС (ZQ)", "Траектория ставки (ZQ)"}, {"UST 2Y", "UST 2Y"}} {
		var e, u string
		for _, l := range strings.Split(sec, "\n") {
			l = rowIDRe.ReplaceAllString(l, "| ") // B20: "| [DFF] Fed Funds" → "| Fed Funds"
			if strings.HasPrefix(l, "| "+want.eu) {
				e = cells(l)
			}
		}
		for _, l := range strings.Split(km, "\n") {
			l = rowIDRe.ReplaceAllString(l, "| ")
			if c := strings.Split(strings.Trim(l, "| "), " | "); len(c) >= 7 && strings.HasPrefix(c[1], want.usa) {
				u = strings.Join(c[2:7], " | ")
			}
		}
		if e == "" || e != u {
			t.Errorf("%s: EU %q, key_metrics_usa %q", want.eu, e, u)
		}
		if strings.Contains(e, "—") && want.eu != "Траектория ставки ФРС (ZQ)" {
			t.Errorf("%s has no value: %q", want.eu, e)
		}
		n++
	}
	if n != 3 {
		t.Errorf("%d rows", n)
	}
}

// rowIDRe is the [ID] before the name in a table row (batch B20).
var rowIDRe = regexp.MustCompile(`\| \[[^\]]+\] `)
