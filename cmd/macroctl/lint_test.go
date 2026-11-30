package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The week before is the previous ISO week, across the new year too.
func TestPreviousWeek(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Bratislava")
	if err != nil {
		t.Fatal(err)
	}
	for week, want := range map[string]string{"2026-W47": "2026-W46", "2027-W01": "2026-W53", "2026-W01": "2025-W52"} {
		if got, err := previousWeek(week, loc); err != nil || got != want {
			t.Errorf("%s: %s %v, want %s", week, got, err, want)
		}
	}
}

func TestCurrentWeek(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "usa", "master", "markets_usa.md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("---\nregion: usa\niso_week: 2026-W47\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := currentWeek(dir, []string{"eu", "usa"}); got != "2026-W47" {
		t.Errorf("current week %q", got)
	}
}
