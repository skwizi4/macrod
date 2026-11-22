package cftc

import (
	"testing"
	"time"
)

func TestNextRelease(t *testing.T) {
	d := func(s string) time.Time { x, _ := time.Parse(time.DateOnly, s); return x }
	delayed := []time.Time{d("2026-11-30"), d("2026-11-16")}
	for _, c := range []struct {
		report, want string
		moved        bool
	}{
		{"2026-10-27", "2026-11-06", false}, // a plain Friday
		{"2026-11-03", "2026-11-16", true},  // Veterans Day week: Monday
		{"2026-11-10", "2026-11-20", false},
		{"2026-11-17", "2026-11-30", true}, // Thanksgiving
	} {
		got, moved := NextRelease(d(c.report), delayed)
		if !got.Equal(d(c.want)) || moved != c.moved {
			t.Errorf("after %s: %s %v, want %s %v", c.report, got.Format(time.DateOnly), moved, c.want, c.moved)
		}
	}
	if got, moved := NextRelease(d("2026-11-03"), nil); !got.Equal(d("2026-11-13")) || moved {
		t.Errorf("without a schedule: %v %v", got, moved)
	}
	if at := ReleaseAt(d("2026-11-16")); at.UTC().Format(time.RFC3339) != "2026-11-16T20:30:00Z" {
		t.Errorf("release at %v", at.UTC())
	}
}
