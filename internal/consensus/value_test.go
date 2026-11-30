package consensus

import "testing"

func TestParse(t *testing.T) {
	for _, c := range []struct {
		in   string
		want Value
		ok   bool
	}{
		{"0.3%", Value{0.3, "%", 1}, true},
		{"-0.1%", Value{-0.1, "%", 1}, true},
		{"201K", Value{201, "K", 0}, true},
		{"1,763K", Value{1763, "K", 0}, true},
		{"-134.4B", Value{-134.4, "B", 1}, true},
		{"3.4M", Value{3.4, "M", 1}, true},
		{"90.6", Value{90.6, "", 1}, true},
		{"-3", Value{-3, "", 0}, true},
		{"3.37|1.1", Value{3.37, "", 2}, true},
		{" 4.155% ", Value{4.155, "%", 3}, true},
		{"", Value{}, false},
		{" ", Value{}, false},
		{"&nbsp;", Value{}, false},
		{"n/a", Value{}, false},
		{"1,76K", Value{}, false},
	} {
		got, ok := Parse(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("Parse(%q) = %+v, %v; want %+v, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestSurprise(t *testing.T) {
	for _, c := range []struct {
		actual float64
		f      Value
		want   string
	}{
		{55.0, Value{54.1, "", 1}, "+0.9"},
		{51.2, Value{51.8, "", 1}, "−0.6"},
		{0.3, Value{0.3, "%", 1}, "0"},
		{0.5, Value{0.3, "%", 1}, "+0.2 п.п."},
		{186, Value{201, "K", 0}, "−15K"},
	} {
		if got := Surprise(c.actual, c.f); got != c.want {
			t.Errorf("Surprise(%v, %+v) = %q, want %q", c.actual, c.f, got, c.want)
		}
	}
	if got := (Value{-0.04, "%", 1}).Format(); got != "0.0%" {
		t.Errorf("Format = %q", got)
	}
}
