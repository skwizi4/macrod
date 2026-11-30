package transform

import (
	"slices"
	"testing"
	"time"

	"macro-collector/internal/model"
)

func monthly(start string, values ...float64) []model.Observation {
	return monthsFrom(start, values...)
}

func TestExtremesMax(t *testing.T) {
	// 2005-01 was 5.0; then lower for years; the last 4.9 is the highest
	// since 2005-01? No: 5.0 ≥ 4.9, so "max с 2005-01".
	vals := []float64{5.0}
	for range 30 {
		vals = append(vals, 3.0)
	}
	vals = append(vals, 4.9)
	got := Extremes(monthly("2005-01-01", vals...), "m", false, -1)
	if !slices.Contains(got, "max с 2005-01") {
		t.Errorf("got %v", got)
	}
	// Higher than everything: the whole history.
	vals[len(vals)-1] = 5.5
	if got := Extremes(monthly("2005-01-01", vals...), "m", false, -1); !slices.Contains(got, "max за всю историю (с 2005-01)") {
		t.Errorf("got %v", got)
	}
}

// A high of less than a year is no marker; a low is.
func TestExtremesThreshold(t *testing.T) {
	vals := []float64{1, 1, 1, 1, 1, 4, 2, 2, 2, 2, 2, 2, 2, 2, 3}
	if got := Extremes(monthly("2025-01-01", vals...), "m", false, -1); len(got) != 0 {
		t.Errorf("4 in 2025-06 is higher, 9 months back: %v", got)
	}
	vals = []float64{0.5, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 1}
	if got := Extremes(monthly("2025-01-01", vals...), "m", false, -1); !slices.Contains(got, "min с 2025-01") {
		t.Errorf("got %v", got)
	}
}

// A price index is measured by its YoY: the level is always at its high.
func TestExtremesYoY(t *testing.T) {
	var vals []float64
	x := 100.0
	for i := range 40 {
		g := 0.2
		if i >= 37 {
			g = 0.6 // the last three months accelerate
		}
		x *= 1 + g/100
		vals = append(vals, x)
	}
	got := Extremes(monthly("2023-01-01", vals...), "m", true, -1)
	if !slices.Equal(got, []string{"YoY max за всю историю (с 2024-01)", "YoY рост 3-й мес. подряд"}) {
		t.Errorf("got %v", got)
	}
	if got := Extremes(monthly("2023-01-01", vals...), "d", true, -1); got != nil {
		t.Errorf("daily with yoy: %v", got)
	}
}

func TestExtremesStreak(t *testing.T) {
	got := Extremes(monthly("2026-01-01", 4.0, 4.1, 4.2, 4.3, 4.4), "q", false, -1)
	if !slices.Contains(got, "рост 4-й кв. подряд") {
		t.Errorf("got %v", got)
	}
	// A repeat ends the run.
	if got := Extremes(monthly("2026-01-01", 4.0, 4.1, 4.1, 4.2, 4.3), "m", false, -1); slices.ContainsFunc(got, func(s string) bool { return len(s) > 4 && s[:4] == "рост" }) {
		t.Errorf("run through a repeat: %v", got)
	}
	if got := Extremes(monthly("2026-01-01", 5, 4, 3, 2), "m", false, -1); !slices.Contains(got, "снижение 3-й мес. подряд") {
		t.Errorf("got %v", got)
	}
}

// Daily closes with gaps: the date of the earlier high is its month.
func TestExtremesDaily(t *testing.T) {
	var obs []model.Observation
	d := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	obs = append(obs, model.Observation{Date: d, Value: 30})
	for i := 1; i < 600; i++ {
		day := d.AddDate(0, 0, i)
		if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
			continue
		}
		obs = append(obs, model.Observation{Date: day, Value: 20})
	}
	obs = append(obs, model.Observation{Date: d.AddDate(0, 0, 601), Value: 29})
	if got := Extremes(obs, "d", false, -1); !slices.Equal(got, []string{"max с 2024-03"}) {
		t.Errorf("got %v", got)
	}
}

// A rise that the file rounds away is no rise: 5.38 → 5.40 → 5.41 → 5.42
// shown with one decimal is 5.4 four times.
func TestExtremesRounded(t *testing.T) {
	obs := monthly("2026-01-01", 5.38, 5.40, 5.41, 5.42)
	if got := Extremes(obs, "m", false, 1); slices.ContainsFunc(got, func(s string) bool { return len(s) > 4 && s[:4] == "рост" }) {
		t.Errorf("rounded: %v", got)
	}
	if got := Extremes(obs, "m", false, -1); !slices.Contains(got, "рост 3-й мес. подряд") {
		t.Errorf("raw: %v", got)
	}
}
