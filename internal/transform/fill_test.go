package transform

import (
	"testing"
	"time"

	"macro-collector/internal/model"
)

func TestFillAfter(t *testing.T) {
	d := func(s string) time.Time { x, _ := time.Parse(time.DateOnly, s); return x }
	at := func(o model.Observation) time.Time { return o.Date }
	fred := []model.Observation{{Date: d("2026-11-18"), Value: 5.0}, {Date: d("2026-11-19"), Value: 5.04}}
	ust := []model.Observation{{Date: d("2026-11-19"), Value: 9}, {Date: d("2026-11-20"), Value: 4.92}}
	got := FillAfter(fred, ust, at)
	if len(got) != 3 || got[1].Value != 5.04 || got[2].Value != 4.92 || !got[2].Date.Equal(d("2026-11-20")) {
		t.Fatalf("filled = %v", got)
	}
	if len(fred) != 2 || cap(fred) < 2 {
		t.Errorf("primary changed: %v", fred)
	}
	if got := FillAfter(nil, ust, at); len(got) != 2 {
		t.Errorf("empty primary = %v", got)
	}
	if got := FillAfter(fred, ust[:1], at); len(got) != 2 {
		t.Errorf("nothing newer = %v", got)
	}
}
