package export

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"macro-collector/internal/config"
)

// Every consensus alias on a series of ours must find its transform among
// the codes section 1 writes for that series (factOf): else the forecast
// never reaches the release row. B8: DE_ORDERS with "level" in its
// transforms wrote only the index level, ECIALLCIV with "qoqa" only QoQa.
func TestConsensusAliasesHaveFact(t *testing.T) {
	files := []string{"config.example.yaml", filepath.Join("presets", "eu-equities.yaml"), "config.yaml"}
	for _, name := range files {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(repoRoot, name)
			if _, err := os.Stat(path); name == "config.yaml" && os.IsNotExist(err) {
				t.Skip("no personal config.yaml")
			}
			t.Setenv(config.EnvDataDir, t.TempDir())
			cfg, err := config.LoadAt(path, repoRoot)
			if err != nil {
				t.Fatal(err)
			}
			views := aliasViews(cfg)
			for _, a := range cfg.Consensus.Events {
				if a.Series == "" {
					continue
				}
				v, ok := views[a.Series]
				if !ok {
					t.Errorf("%s|%s: no frequency and units for %s (add it to fredMeta in weekly_test.go)", a.Currency, a.FF, a.Series)
					continue
				}
				var codes []string
				for _, c := range factOf(v).codes() {
					codes = append(codes, c.code)
				}
				if !slices.Contains(codes, a.Transform) {
					t.Errorf("%s|%s: %s writes %v in section 1, the alias wants %s", a.Currency, a.FF, a.Series, codes, a.Transform)
				}
			}
		})
	}
}

// aliasViews are the views of the series as the export sees their kind and
// frequency: FRED's from fredMeta (weekly_test.go: series_meta of the
// FRED series), the others' from the config.
func aliasViews(cfg *config.Config) map[string]view {
	out := map[string]view{}
	for _, s := range cfg.FRED.Series {
		if m, ok := fredMeta[s.ID]; ok {
			out[s.ID] = view{ref: ref{Source: config.SourceFRED, ID: s.ID}, Freq: m[0], Kind: kindOfUnits(s.ID, m[1]), Codes: s.Transforms}
		}
	}
	add := func(source string, ss []config.SourceSeries) {
		for _, s := range ss {
			out[s.ID] = view{ref: ref{Source: source, ID: s.ID}, Freq: strings.ToLower(s.Frequency), Kind: kindOfUnits(s.ID, s.Units), Codes: s.Transforms}
		}
	}
	for _, src := range cfg.NumericSources() {
		if src.Enabled {
			add(src.Name, src.Series)
		}
	}
	add(config.SourceManual, cfg.Manual.Series)
	return out
}
