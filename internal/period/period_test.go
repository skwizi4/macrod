package period

import (
	"testing"
	"time"
)

func TestEndOfWeekAndNext(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Bratislava")
	if err != nil {
		t.Fatal(err)
	}
	end, err := EndOfWeek("2026-W46", loc)
	if err != nil || !end.Equal(time.Date(2026, 11, 15, 16, 0, 0, 0, loc)) {
		t.Fatalf("end = %v, %v", end, err)
	}
	if got := ISOWeek(end.Add(-time.Minute), loc); got != "2026-W46" {
		t.Errorf("iso week before the end = %s", got)
	}
	if got := ISOWeek(end, loc); got != "2026-W47" {
		t.Errorf("iso week at the end = %s", got)
	}
	for in, want := range map[string]string{"2026-W46": "2026-W47", "2026-W53": "2027-W01", "2026-W52": "2026-W53", "bad": ""} {
		if got := Next(in, loc); got != want {
			t.Errorf("Next(%s) = %q, want %q", in, got, want)
		}
	}
	if _, err := EndOfWeek("2025-W53", loc); err == nil {
		t.Error("2025-W53 does not exist")
	}
	if got := LastEnd(time.Date(2026, 11, 15, 15, 59, 0, 0, loc), loc); !got.Equal(time.Date(2026, 11, 8, 16, 0, 0, 0, loc)) {
		t.Errorf("last end = %v", got)
	}
}

// The boundary follows export.weekly_cron: Sunday 08:00 closes the week
// at 08:00, so an export fired then writes the week just ended.
func TestSetEnd(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Bratislava")
	if err != nil {
		t.Fatal(err)
	}
	SetEnd(time.Sunday, 8, 0)
	defer SetEnd(time.Sunday, 16, 0)
	at8 := time.Date(2026, 11, 22, 8, 0, 0, 0, loc)
	if got := LastEnd(at8, loc); !got.Equal(at8) {
		t.Errorf("last end at Sunday 08:00 = %v", got)
	}
	if got := ISOWeek(at8.Add(-time.Minute), loc); got != "2026-W47" {
		t.Errorf("iso week before 08:00 = %s", got)
	}
	if end, err := EndOfWeek("2026-W47", loc); err != nil || !end.Equal(at8) {
		t.Errorf("end of W47 = %v, %v", end, err)
	}
	SetEnd(time.Monday, 7, 30)
	if end, err := EndOfWeek("2026-W48", loc); err != nil || !end.Equal(time.Date(2026, 11, 23, 7, 30, 0, 0, loc)) {
		t.Errorf("Monday boundary: end of W48 = %v, %v", end, err)
	}
}
