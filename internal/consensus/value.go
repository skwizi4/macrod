// Package consensus holds the consensus forecasts of macro releases (D31):
// parsing the values of the calendars, matching their events to our series
// and calendar events, and the surprise of a release.
package consensus

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Value is a parsed calendar value: "0.3%" is {0.3, "%", 1}, "201K" is
// {201, "K", 0}.
type Value struct {
	V        float64
	Unit     string // "", "%", "K", "M", "B", "T"
	Decimals int
}

// valueRe is a calendar value: an optional sign, a number with optional
// thousands separators, an optional unit.
var valueRe = regexp.MustCompile(`^([-+−]?)(\d{1,3}(?:,\d{3})+|\d+)(?:\.(\d+))?\s*(%|[KMBT])?$`)

// Parse reads a calendar value. Empty strings, "&nbsp;" and text fail. Of
// an auction's "3.37|1.1" (yield|bid-to-cover) the first part is read.
func Parse(s string) (Value, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, "&nbsp;", ""))
	if i := strings.IndexByte(s, '|'); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	m := valueRe.FindStringSubmatch(s)
	if m == nil {
		return Value{}, false
	}
	num := strings.ReplaceAll(m[2], ",", "")
	if m[3] != "" {
		num += "." + m[3]
	}
	x, err := strconv.ParseFloat(num, 64)
	if err != nil {
		return Value{}, false
	}
	if m[1] == "-" || m[1] == "−" {
		x = -x
	}
	return Value{V: x, Unit: m[4], Decimals: len(m[3])}, true
}

// Format writes v with its decimals and unit: "0.3%", "-134.4B".
func (v Value) Format() string {
	x := v.V
	if math.Abs(x) < math.Pow(10, -float64(v.Decimals))/2 {
		x = 0 // no "-0.0"
	}
	return strconv.FormatFloat(x, 'f', v.Decimals, 64) + v.Unit
}

// Surprise is actual − forecast in the forecast's unit and decimals, with
// a sign: "+0.2", "−15K", "0". Percent values differ in percentage points.
func Surprise(actual float64, forecast Value) string {
	d := actual - forecast.V
	if math.Abs(d) < math.Pow(10, -float64(forecast.Decimals))/2 {
		return "0"
	}
	sign := "+"
	if d < 0 {
		sign = "−"
	}
	s := sign + strconv.FormatFloat(math.Abs(d), 'f', forecast.Decimals, 64)
	switch forecast.Unit {
	case "%":
		return s + " п.п."
	case "":
		return s
	}
	return s + forecast.Unit
}
