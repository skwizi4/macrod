package export

import (
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"

	"macro-collector/internal/transform"
)

// Number formatting of §17.8: a space between thousands, a decimal point,
// "+" on positive changes and "−" (U+2212) on negatives, "—" for missing.
const (
	dash  = "—"
	minus = "−"
)

// num formats v with dec decimals and thousand separators; signed adds "+".
func num(v float64, dec int, signed bool) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return dash
	}
	r := math.Pow(10, float64(dec))
	v = math.Round(v*r) / r
	if v == 0 {
		v = 0 // no "−0"
	}
	s := strconv.FormatFloat(math.Abs(v), 'f', dec, 64)
	intPart, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(c)
	}
	out := b.String()
	if frac != "" {
		out += "." + frac
	}
	switch {
	case v < 0:
		return minus + out
	case signed && v > 0:
		return "+" + out
	}
	return out
}

// val formats an optional value.
func val(v transform.Value, dec int, signed bool) string {
	if !v.OK {
		return dash
	}
	return num(v.V, dec, signed)
}

// pct1 is a percentage with one decimal: "2.9%".
func pct1(v transform.Value) string {
	if !v.OK {
		return dash
	}
	return num(v.V, 1, false) + "%"
}

// signedPct1 is a signed percentage change: "+2.1%".
func signedPct1(v transform.Value) string {
	if !v.OK {
		return dash
	}
	return num(v.V, 1, true) + "%"
}

// rate2 is a rate or yield with two decimals: "3.52%".
func rate2(v transform.Value) string {
	if !v.OK {
		return dash
	}
	return num(v.V, 2, false) + "%"
}

// bp is a signed change in whole basis points: "+6", "0".
func bp(v transform.Value) string { return val(v, 0, true) }

// pp is a signed change in percentage points with one decimal.
func pp(v transform.Value) string { return val(v, 1, true) }

// billions is an amount in billions of dollars: whole billions from 100 on,
// one decimal below ("4.5 млрд $"), three below 1 so that millions stay
// visible ("0.011 млрд $": SRF take-up must not read as 0.0 next to `gt`).
func billions(v transform.Value, signed bool) string {
	if !v.OK {
		return dash
	}
	return billionsNum(v, signed) + " млрд $"
}

// billionsNum is billions without the unit (columns that state it).
func billionsNum(v transform.Value, signed bool) string {
	if !v.OK {
		return dash
	}
	dec := 0
	switch a := math.Abs(v.V); {
	case a < 0.0005: // under half a million: "0.0", not "0.000" (B18, a debt stock unchanged)
		dec = 1
	case a < 1:
		dec = 3
	case a < 100:
		dec = 1
	}
	return num(v.V, dec, signed)
}

func some(v float64) transform.Value { return transform.Value{V: v, OK: true} }

// obsDate formats an observation date by frequency: "2026-Q2", "2026-08",
// "2026-10-23".
func obsDate(t time.Time, freq string) string {
	if t.IsZero() {
		return dash
	}
	switch freq {
	case "q":
		return t.Format("2006") + "-Q" + strconv.Itoa((int(t.Month())-1)/3+1)
	case "m":
		return t.Format("2006-01")
	}
	return t.Format(time.DateOnly)
}

var ruWeekdays = [...]string{"Вс", "Пн", "Вт", "Ср", "Чт", "Пт", "Сб"}

var ruMonthsShort = [...]string{"Янв", "Фев", "Мар", "Апр", "Май", "Июн", "Июл", "Авг", "Сен", "Окт", "Ноя", "Дек"}

// ruMonthsGen are lower-case abbreviations after «к»: «к окт. 2027».
var ruMonthsGen = [...]string{"янв.", "фев.", "мар.", "апр.", "мая", "июн.", "июл.", "авг.", "сен.", "окт.", "ноя.", "дек."}

// contractMonth is "Ноя 2026".
func contractMonth(t time.Time) string { return ruMonthsShort[t.Month()-1] + " " + t.Format("2006") }

// byMonth is "окт. 2027".
func byMonth(t time.Time) string { return ruMonthsGen[t.Month()-1] + " " + t.Format("2006") }

// flags joins flags with ", ".
func flags(fs []string) string { return strings.Join(fs, ", ") }

// list renders a YAML flow list: [a, b].
func list(items []string) string { return "[" + strings.Join(items, ", ") + "]" }

// Reasons of an empty cell (Missing.Reason). The first two come from
// transform and go to a footnote of the table; the others are written in
// the cell itself.
const (
	reasonNoBase     = transform.GapNoBase    // the base observation is missing inside the series
	reasonNoHistory  = transform.GapNoHistory // the series starts after the base
	reasonNotEntered = "not_entered"          // a manual series has no value typed in
	reasonAwaiting   = "awaiting_release"     // the value comes with a release on Release
	reasonNoShares   = "no_shares"            // no share count: no market-cap change
)

// Missing is why a value is null. Text is what the file says: the
// footnote of the table for a missing base, the cell itself otherwise.
type Missing struct {
	Reason    string `json:"reason"`
	Transform string `json:"transform,omitempty"`
	Period    string `json:"period,omitempty"` // the missing observation, or the first one
	Release   Day    `json:"release,omitzero"` // awaiting_release
	Text      string `json:"text"`
	mark      int    // footnote number in its table, 0 if not numbered
}

// gapNames name the transforms in the footnotes.
var gapNames = map[string]string{
	transform.MoM: "MoM", transform.YoY: "YoY", transform.A3M: "3mA", transform.A6M: "6mA",
	transform.QoQA: "QoQa", transform.QoQ: "кв/кв", transform.Avg3: "3m ср.",
	transform.Sum12M: "сумма 12 мес.", transform.Sum12MYoY: "YoY суммы 12 мес.",
}

// missingOf is the Missing of a transform gap, nil without one.
func missingOf(g *transform.Gap) *Missing {
	if g == nil {
		return nil
	}
	m := &Missing{Reason: g.Code, Transform: g.Transform, Period: obsDate(g.Date, g.Freq)}
	name := gapNames[g.Transform]
	if name == "" {
		name = g.Transform
	}
	switch g.Code {
	case reasonNoBase:
		m.Text = name + ": нет значения ряда за " + m.Period + " — базы для расчёта нет"
	case reasonNoHistory:
		m.Text = name + ": в базе ряд только с " + m.Period + " — базы для расчёта нет"
	default:
		return nil
	}
	return m
}

// footnote reports whether the reason goes under the table.
func (m *Missing) footnote() bool { return m.Reason == reasonNoBase || m.Reason == reasonNoHistory }

// cell is what an empty cell with this reason shows: "—¹" for a numbered
// footnote, the reason itself otherwise.
func (m *Missing) cell() string {
	switch {
	case !m.footnote():
		return m.Text
	case m.mark > 0:
		return dash + superscript(m.mark)
	case m.Reason == reasonNoHistory:
		return dash + " (ряд с " + m.Period + ")"
	}
	return dash + " (нет базы: " + m.Period + ")"
}

// blank is the cell of a null value with a known reason; ok is false when
// q has a value or no reason.
func (q Quantity) blank() (string, bool) {
	if q.Value != nil || q.Missing == nil {
		return "", false
	}
	return q.Missing.cell(), true
}

// gapped wraps a formatter of a value so that an empty cell says why.
func gapped(f func(transform.Value) string) func(Quantity) string {
	return func(q Quantity) string {
		if s, ok := q.blank(); ok {
			return s
		}
		return f(q.val())
	}
}

var superscripts = [...]string{"⁰", "¹", "²", "³", "⁴", "⁵", "⁶", "⁷", "⁸", "⁹"}

func superscript(n int) string {
	var s string
	for _, c := range strconv.Itoa(n) {
		s += superscripts[c-'0']
	}
	return s
}

var (
	missingPtrType = reflect.TypeFor[*Missing]()
	quantityRType  = reflect.TypeFor[Quantity]()
)

// numberGaps numbers the footnotes of a report model before it is
// rendered: every slice of structs outside a row is a table, its reasons are numbered
// from 1 in row order and the same text keeps one number. A Missing met
// again (one value copied into two tables) is copied, so that each table
// has its own number. The model is walked through a copy when it is not
// addressable; the result is what to render.
func numberGaps(model any) any {
	rv := reflect.ValueOf(model)
	if !rv.IsValid() {
		return model
	}
	if rv.Kind() != reflect.Pointer {
		cp := reflect.New(rv.Type())
		cp.Elem().Set(rv)
		walkTables(cp.Elem(), map[*Missing]bool{})
		return cp.Elem().Interface()
	}
	walkTables(rv, map[*Missing]bool{})
	return model
}

// walkTables finds the tables under v and numbers each.
func walkTables(v reflect.Value, seen map[*Missing]bool) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			walkTables(v.Elem(), seen)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				walkTables(v.Field(i), seen)
			}
		}
	case reflect.Slice:
		if !rowsType(v.Type()) {
			return
		}
		notes := map[string]int{}
		for i := range v.Len() {
			eachMissing(v.Index(i), func(f reflect.Value) {
				m := f.Interface().(*Missing)
				if seen[m] && f.CanSet() {
					c := *m
					m = &c
					f.Set(reflect.ValueOf(m))
				}
				seen[m] = true
				m.mark = 0
				if !m.footnote() {
					return
				}
				n, ok := notes[m.Text]
				if !ok {
					n = len(notes) + 1
					notes[m.Text] = n
				}
				m.mark = n
			})
		}
	}
}

// rowsType: a slice of structs or of pointers to them.
func rowsType(t reflect.Type) bool {
	e := t.Elem()
	if e.Kind() == reflect.Pointer {
		e = e.Elem()
	}
	return e.Kind() == reflect.Struct && e != quantityRType
}

// eachMissing calls f with every *Missing field of a row; a slice inside a
// row is part of it (several values in one cell).
func eachMissing(v reflect.Value, f func(reflect.Value)) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if v.Type() == missingPtrType {
			if !v.IsNil() {
				f(v)
			}
			return
		}
		if !v.IsNil() {
			eachMissing(v.Elem(), f)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				eachMissing(v.Field(i), f)
			}
		}
	case reflect.Slice:
		for i := range v.Len() {
			eachMissing(v.Index(i), f)
		}
	}
}

// gapNotes are the footnotes of a table (a slice of rows): "¹ YoY: …",
// after a blank line so that Markdown does not read them as a row; empty
// without footnotes.
func gapNotes(rows any) string {
	v := reflect.ValueOf(rows)
	if !v.IsValid() || v.Kind() != reflect.Slice {
		return ""
	}
	var lines []string
	done := map[int]bool{}
	for i := range v.Len() {
		eachMissing(v.Index(i), func(f reflect.Value) {
			m := f.Interface().(*Missing)
			if m.mark > 0 && !done[m.mark] {
				done[m.mark] = true
				lines = append(lines, superscript(m.mark)+" "+m.Text+".")
			}
		})
	}
	if len(lines) == 0 {
		return ""
	}
	return "\n" + strings.Join(lines, "\n") + "\n"
}
