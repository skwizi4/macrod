package lint

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"macro-collector/internal/sources/yahoo"
)

// document is a markdown file split into what the checks look at.
type document struct {
	lines    []string
	headings []heading
	tables   []table
}

type heading struct {
	line  int // 1-based
	level int
	text  string
}

// table is a markdown table: its header line, its rows and the line after
// it; section is the heading above it.
type table struct {
	line     int
	header   []string
	rows     [][]string
	rowLines []int
	end      int // 0-based index of the first line after the table
	section  string
}

var separatorRe = regexp.MustCompile(`^\|[-| :]+\|\s*$`)

func parse(s string) document {
	d := document{lines: strings.Split(s, "\n")}
	section := ""
	for i := 0; i < len(d.lines); i++ {
		l := d.lines[i]
		if lvl := headingLevel(l); lvl > 0 {
			section = strings.TrimSpace(l[lvl:])
			d.headings = append(d.headings, heading{line: i + 1, level: lvl, text: section})
			continue
		}
		if !strings.HasPrefix(l, "|") || i+1 >= len(d.lines) || !separatorRe.MatchString(d.lines[i+1]) {
			continue
		}
		t := table{line: i + 1, header: cells(l), section: section}
		j := i + 2
		for ; j < len(d.lines) && strings.HasPrefix(d.lines[j], "|"); j++ {
			t.rows = append(t.rows, cells(d.lines[j]))
			t.rowLines = append(t.rowLines, j+1)
		}
		t.end = j
		d.tables = append(d.tables, t)
		i = j - 1
	}
	return d
}

func headingLevel(l string) int {
	n := 0
	for n < len(l) && l[n] == '#' {
		n++
	}
	if n == 0 || n >= len(l) || l[n] != ' ' {
		return 0
	}
	return n
}

// cells splits a table row; an escaped "\|" stays in its cell.
func cells(l string) []string {
	l = strings.TrimSpace(l)
	l = strings.TrimPrefix(strings.TrimSuffix(l, "|"), "|")
	l = strings.ReplaceAll(l, `\|`, "\x00")
	parts := strings.Split(l, "|")
	for i, p := range parts {
		parts[i] = strings.TrimSpace(strings.ReplaceAll(p, "\x00", "|"))
	}
	return parts
}

var digitsRe = regexp.MustCompile(`\d+`)

// sections are the "## " headings with numbers masked (weeks, dates), and
// the headings as written by masked text.
func (d document) sections() ([]string, map[string]heading) {
	var out []string
	by := map[string]heading{}
	for _, h := range d.headings {
		if h.level == 2 {
			m := digitsRe.ReplaceAllString(h.text, "0")
			out = append(out, m)
			if _, ok := by[m]; !ok {
				by[m] = h
			}
		}
	}
	return out, by
}

// checkHeadings (C10): the sections and their order as in the reference
// file, else as last week.
func checkHeadings(d document, ref, prev *document, add func(int, string, string)) {
	against, what := ref, "в эталоне examples/"
	if against == nil {
		against, what = prev, "на прошлой неделе"
	}
	if against == nil {
		return
	}
	got, gotBy := d.sections()
	want, wantBy := against.sections()
	if slices.Equal(got, want) {
		return
	}
	for _, s := range want {
		if !slices.Contains(got, s) {
			add(0, "C10", fmt.Sprintf("нет раздела «%s» (есть %s)", wantBy[s].text, what))
		}
	}
	for _, s := range got {
		if !slices.Contains(want, s) {
			add(gotBy[s].line, "C10", fmt.Sprintf("раздел «%s» не как %s", gotBy[s].text, what))
		}
	}
	common := func(a, b []string) []string {
		return slices.DeleteFunc(slices.Clone(a), func(s string) bool { return !slices.Contains(b, s) })
	}
	if !slices.Equal(common(got, want), common(want, got)) {
		add(0, "C10", "порядок разделов не как "+what)
	}
}

const dash = "—"

// checkDashes (C7): a "—" cell without a footnote mark ("—¹" has one) in
// a table with no legend of «—» under it.
func checkDashes(d document, add func(int, string, string)) {
	for _, t := range d.tables {
		n := 0
		var cols []string
		for _, r := range t.rows {
			for j, c := range r {
				if c != dash {
					continue
				}
				n++
				if j < len(t.header) && !slices.Contains(cols, t.header[j]) {
					cols = append(cols, t.header[j])
				}
			}
		}
		if n == 0 || hasLegend(d, t) {
			continue
		}
		add(t.line, "C7", fmt.Sprintf("«—» без сноски: %d яч. (столбцы: %s; раздел «%s»)", n, strings.Join(cols, ", "), t.section))
	}
}

// hasLegend: a line between the table and the next heading or table
// explains «—».
func hasLegend(d document, t table) bool {
	for i := t.end; i < len(d.lines); i++ {
		l := d.lines[i]
		if headingLevel(l) > 0 || strings.HasPrefix(l, "|") {
			return false
		}
		if strings.Contains(l, "«—»") || strings.Contains(l, "`—`") {
			return true
		}
	}
	return false
}

var cutEndRe = regexp.MustCompile(`(\[…\]|\.\.\.)\s*$`)

// checkCut (C8): a text line ending in "[…]" or "...": a text cut by
// characters (export's excerpt marks its cut so). Quotes are not judged by
// their last character: guidance bullets end without a full stop.
func checkCut(d document, add func(int, string, string)) {
	for i, l := range d.lines {
		if !strings.HasPrefix(l, "|") && cutEndRe.MatchString(l) {
			add(i+1, "C8", "текст обрезан: «"+tail(l)+"»")
		}
	}
}

// tail is the last 40 characters of a line.
func tail(l string) string {
	r := []rune(strings.TrimSpace(l))
	if len(r) > 40 {
		return "…" + string(r[len(r)-40:])
	}
	return string(r)
}

var periodOnlyRe = regexp.MustCompile(`(?i)^(?:m/m|y/y|q/q|mom|yoy|qoq|м/м|р/р|г/г|к/к)$`)

// checkSurprises (C1): a row of «Сюрпризы» that names only the period.
func checkSurprises(d document, add func(int, string, string)) {
	for _, t := range d.tables {
		if !strings.Contains(t.section, "Сюрпризы") {
			continue
		}
		col := slices.Index(t.header, "Показатель")
		if col < 0 {
			continue
		}
		for k, r := range t.rows {
			if col < len(r) && periodOnlyRe.MatchString(r[col]) {
				add(t.rowLines[k], "C1", "в «Сюрпризах» нет названия показателя: «"+r[col]+"»")
			}
		}
	}
}

// daily7 are daily series observed on every calendar day, and sources
// trading around the clock: a weekend date is theirs. Yahoo crypto pairs
// ("BTC-USD") too, as yahoo.AllWeek says.
var (
	daily7       = []string{"IORB", "ECB_DFR", "ECB_MRO", "ECB_MLF"}
	daily7Source = []string{"kalshi", "polymarket"}
)

func allWeek(r dailyRow) bool {
	return slices.Contains(daily7, r.id) || slices.Contains(daily7Source, r.source) || yahoo.AllWeek(r.id)
}

// dailyRow is a row of the JSON file of a daily series.
type dailyRow struct{ id, source, date string }

// dailyRows are the objects with an id, freq "d" and a date.
func dailyRows(v any) []dailyRow {
	var out []dailyRow
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			id, _ := x["id"].(string)
			date, _ := x["date"].(string)
			if f, _ := x["freq"].(string); f == "d" && id != "" && len(date) >= 10 {
				src, _ := x["source"].(string)
				out = append(out, dailyRow{id: id, source: src, date: date[:10]})
			}
			for _, e := range x {
				walk(e)
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	walk(v)
	return out
}

var weekdays = map[time.Weekday]string{time.Saturday: "суббота", time.Sunday: "воскресенье"}

// checkWeekendDates (C4): a daily series dated on a weekend.
func checkWeekendDates(data any, add func(int, string, string)) {
	seen := map[string]bool{}
	for _, r := range dailyRows(data) {
		day, err := time.Parse(time.DateOnly, r.date)
		if err != nil || seen[r.id+r.date] || allWeek(r) {
			continue
		}
		if wd, ok := weekdays[day.Weekday()]; ok {
			seen[r.id+r.date] = true
			add(0, "C4", fmt.Sprintf("дневной ряд %s (%s) на %s — %s", r.id, r.source, r.date, wd))
		}
	}
}

// checkPriceDates (C4): more than two dates of daily prices in a file
// whose header does not list them (price_dates).
func checkPriceDates(d document, data any, add func(int, string, string)) {
	var dates []string
	for _, r := range dailyRows(data) {
		if !slices.Contains(dates, r.date) {
			dates = append(dates, r.date)
		}
	}
	if len(dates) <= 2 {
		return
	}
	if slices.ContainsFunc(d.lines, func(l string) bool { return strings.HasPrefix(l, "price_dates:") }) {
		return
	}
	slices.Sort(dates)
	add(0, "C4", fmt.Sprintf("%d разных дат дневных рядов (%s), в шапке нет price_dates", len(dates), strings.Join(dates, ", ")))
}

// repeatShare is the share of lines as last week above which a file needs
// a mark that it is unchanged.
const repeatShare = 0.5

// checkRepeated (C5/C9): most lines as last week, no "без изменений".
func checkRepeated(d document, prev *document, add func(int, string, string)) {
	if prev == nil {
		return
	}
	old := map[string]bool{}
	for _, l := range prev.lines {
		old[l] = true
	}
	n, same := 0, 0
	for _, l := range d.lines {
		if strings.TrimSpace(l) == "" || separatorRe.MatchString(l) {
			continue
		}
		n++
		if old[l] {
			same++
		}
	}
	if n == 0 || float64(same)/float64(n) <= repeatShare {
		return
	}
	if slices.ContainsFunc(d.lines, func(l string) bool { return strings.Contains(strings.ToLower(l), "без изменений") }) {
		return
	}
	add(0, "C5", fmt.Sprintf("%d%% строк — как на прошлой неделе, пометки «без изменений» нет", same*100/n))
}

// Tokens estimates the tokens of a text: about three characters each for
// the mix of Russian, numbers and tables of the files.
func Tokens(s string) int { return utf8.RuneCountInString(s) / 3 }

// checkSize (C9): a file above export.max_file_chars.
func checkSize(d document, maxChars int, add func(int, string, string)) {
	if maxChars <= 0 {
		return
	}
	s := strings.Join(d.lines, "\n")
	if n := utf8.RuneCountInString(s); n > maxChars {
		add(0, "C9", fmt.Sprintf("%d символов (≈%d токенов) — больше export.max_file_chars %d", n, Tokens(s), maxChars))
	}
}
