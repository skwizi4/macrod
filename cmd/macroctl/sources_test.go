package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"macro-collector/internal/config"
)

// configs are config.example.yaml and the presets, loaded from the repo.
func configs(t *testing.T) map[string]*config.Config {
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

// The usage of backfill, fetch and record-fixtures lists exactly the
// sources the command takes: its table and the numeric sources.
func TestSourceUsage(t *testing.T) {
	for cmd, names := range map[string][]string{
		"backfill":        sourceNames(backfillers),
		"fetch":           sourceNames(fetchers),
		"record-fixtures": sourceNames(recorders),
	} {
		usage := commands[cmd].usage
		for _, n := range names {
			if !strings.Contains(usage, "|"+n+"|") && !strings.Contains(usage, " "+n+"|") && !strings.Contains(usage, "|"+n+" ") && !strings.Contains(usage, "|"+n+"]") {
				t.Errorf("%s usage has no %q: %s", cmd, n, usage)
			}
		}
	}
	if !strings.Contains(unknownSource(backfillers, "x").Error(), "boc, mof") {
		t.Errorf("error of an unknown source lists no numeric sources")
	}
	for _, n := range []string{"fed", "ecb_texts", "issuers", "views", "all"} {
		if !slices.Contains(sourceNames(fetchers), n) {
			t.Errorf("fetch takes no %s", n)
		}
	}
	for _, n := range []string{"fed", "transcript", "ecb_texts", "boc", "mof"} {
		if !slices.Contains(sourceNames(recorders), n) {
			t.Errorf("record-fixtures takes no %s", n)
		}
	}
}

// A table key named like a numeric source would never run: the numeric
// branch comes first.
func TestSourceTablesApartFromNumeric(t *testing.T) {
	for _, n := range allNumericSources() {
		_, b := backfillers[n]
		_, f := fetchers[n]
		_, r := recorders[n]
		if b || f || r {
			t.Errorf("%s is both numeric and in a table", n)
		}
	}
}

// Every numeric source records its fixtures in a config that enables it.
func TestNumericSourcesRecordFixtures(t *testing.T) {
	cfgs := configs(t)
	for _, n := range allNumericSources() {
		enabled := false
		for name, c := range cfgs {
			if _, ok := c.NumericSourceByName(n); !ok {
				continue
			}
			enabled = true
			if !recordsFixtures(c, n) {
				t.Errorf("%s (%s) records no fixtures", n, name)
			}
		}
		if !enabled {
			t.Errorf("%s is enabled in no config", n)
		}
	}
}

func TestFixtureDir(t *testing.T) {
	for src, want := range map[string]string{
		"fred": "testdata/fred", "gemini": "testdata/classify", "transcript": "testdata/ir", "edgar-instances": "testdata/edgar", "boc": "testdata/boc",
	} {
		if got := filepath.ToSlash(fixtureDir(src)); got != want {
			t.Errorf("%s: %s, want %s", src, got, want)
		}
	}
}
