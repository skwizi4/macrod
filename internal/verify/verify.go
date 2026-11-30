// Package verify checks the figures of an agent's report against the files
// of its week (batch B20, spec 01 of ideas_for_next_fitches; decisions of
// 2026-11-30). A figure next to a row ID the agent cites — "Core CPI 0.3%
// m/m [CPILFESL]" — must be in that row of the data (VERIFIED, else
// MISMATCH; an ID no row has is UNKNOWN_ID); a figure without an ID is only
// looked for anywhere in the week's files (in_files / not_found). Dates,
// years, weeks, quarters, section numbers and list numbers are not
// figures. Nothing is blocked: the result is a scorecard.
package verify

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Statuses of a figure.
const (
	Verified  = "VERIFIED"
	Mismatch  = "MISMATCH"
	UnknownID = "UNKNOWN_ID"
	InFiles   = "in_files"
	NotFound  = "not_found"
)

// window is how far before a cited ID its figures are looked for.
const window = 200

// Row is a table row of the week's files: its IDs (the "[ID]" before the
// name, and key-like cells: series IDs, tickers, ISINs) and its figures.
type Row struct {
	File    string
	IDs     []string
	Numbers []float64
	Text    string
}

// Week is what the agent had: the rows of its files and every figure in
// them, tables and texts.
type Week struct {
	Rows []Row
	byID map[string][]int
	pool []float64
}

// LoadWeek reads the .md files of dirs (the agent's folder of the week's
// archive; all of the region's for a master), instructions.md and
// previous_report.md left out: they are not the week's data.
func LoadWeek(dirs ...string) (*Week, error) {
	w := &Week{byID: map[string][]int{}}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := d.Name()
			if d.IsDir() || filepath.Ext(name) != ".md" || name == "instructions.md" || name == "previous_report.md" {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			w.add(filepath.Base(filepath.Dir(path))+"/"+name, string(b))
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("verify: week files %s: %w", dir, err)
		}
	}
	if len(w.Rows) == 0 && len(w.pool) == 0 {
		return nil, fmt.Errorf("verify: no data files in %s", strings.Join(dirs, ", "))
	}
	return w, nil
}

var (
	rowIDRe   = regexp.MustCompile(`^\[([^\]\s]+)\]`)
	keyCellRe = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_.^=\-]{1,24}$`)
	separator = regexp.MustCompile(`^\|[-| :]+\|\s*$`)
)

func (w *Week) add(file, text string) {
	for _, n := range figures(text) {
		w.pool = append(w.pool, n.value)
	}
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "|") || separator.MatchString(line) {
			continue
		}
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		r := Row{File: file, Text: strings.TrimSpace(line)}
		for _, c := range cells {
			c = strings.TrimSpace(c)
			if m := rowIDRe.FindStringSubmatch(c); m != nil { // "[DFF] Fed Funds"; key_metrics has "#" first
				r.IDs = append(r.IDs, m[1])
				continue
			}
			c = strings.Trim(c, "*`")
			if keyCellRe.MatchString(c) && strings.IndexFunc(c, isLetter) >= 0 && !slices.Contains(r.IDs, c) {
				r.IDs = append(r.IDs, c)
			}
		}
		if len(r.IDs) == 0 {
			continue
		}
		for _, n := range figures(line) {
			r.Numbers = append(r.Numbers, n.value)
		}
		for _, id := range r.IDs {
			w.byID[id] = append(w.byID[id], len(w.Rows))
		}
		w.Rows = append(w.Rows, r)
	}
}

func isLetter(r rune) bool { return r >= 'A' && r <= 'Z' }

func isLatin(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

// startsWord: the number runs into a Latin word that is not a unit ("529ffba"
// yes; "2.5x", "50bp", "3%" no).
func startsWord(after string) bool {
	if !isLatin(after) {
		return false
	}
	w := after
	if i := strings.IndexFunc(after, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') }); i >= 0 {
		w = after[:i]
	}
	return !slices.Contains([]string{"x", "bp", "pp", "bn", "mn", "k", "m", "b", "K", "M", "B"}, w)
}

// figure is a number of a text: its value (absolute), the decimals it is
// written with, and where.
type figure struct {
	value    float64
	decimals int
	start    int
	end      int
	raw      string
}

var (
	numberRe = regexp.MustCompile(`[-+−]?\d{1,3}(?:[  \x{202f}]\d{3})+(?:[.,]\d+)?|[-+−]?\d+(?:[.,]\d+)?`)
	// noise are spans whose digits are not figures: dates, times, weeks,
	// quarters, fiscal years, sections, IDs, links, ordinals.
	noise = []*regexp.Regexp{
		regexp.MustCompile(`https?://\S+`),
		regexp.MustCompile(`\[[^\]\s]+\]`),
		regexp.MustCompile("`[^`]*`"),
		regexp.MustCompile(`§\s*\d+(?:\.\d+)*[a-z]?`),
		regexp.MustCompile(`\b(?:19|20)\d\d-\d\d(?:-\d\d)?\b`),
		regexp.MustCompile(`\b\d{2}-\d{2}\b`),
		regexp.MustCompile(`\b\d{1,2}:\d{2}\b`),
		regexp.MustCompile(`\b(?:19|20)\d\d-W\d\d\b|\bW\d\d\b`),
		regexp.MustCompile(`\b[FQH][1-4]\b|\bF?Q[1-4]\s?(?:FY)?\d{0,4}\b|\bFY\s?\d{2,4}\b`),
		regexp.MustCompile(`\d+-(?:й|я|е|го|му|ю|х|м)`), // ordinals: 4-й (\b is ASCII-only in RE2)
		regexp.MustCompile(`(?:[Пп]ромпт|[Pp]rompt|[Вв]ерсия|[Vv]ersion)\s*:?\s*\d+|\bv\d+\b`),
		regexp.MustCompile(`(?m)^\s*\d+[.)]\s`),
	}
	dateRe = regexp.MustCompile(`^\d{2}\.\d{2}$`)
	yearRe = regexp.MustCompile(`^(?:19|20)\d\d$`)
	unitRe = regexp.MustCompile(`^\s?(?:%|п\.\s?п|б\.\s?п|bp|млрд|млн|трлн|тыс|\$|€|x|раз)`)
)

// figures are the numbers of text that are figures.
func figures(text string) []figure {
	masked := []byte(text)
	for _, re := range noise {
		for _, m := range re.FindAllIndex(masked, -1) {
			for i := m[0]; i < m[1]; i++ {
				if masked[i] >= '0' && masked[i] <= '9' {
					masked[i] = 'x'
				}
			}
		}
	}
	var out []figure
	s := string(masked)
	for _, m := range numberRe.FindAllStringIndex(s, -1) {
		raw := text[m[0]:m[1]]
		after := text[m[1]:min(len(text), m[1]+12)]
		before := ""
		if m[0] > 0 {
			r, _ := utf8.DecodeLastRuneInString(text[:m[0]])
			before = string(r)
		}
		if isLatin(before) || startsWord(after) {
			continue // part of a token: a commit hash (c206006), a code (MIT10)
		}
		clean := strings.NewReplacer("−", "-", " ", "", " ", "", " ", "", "+", "").Replace(raw)
		if dateRe.MatchString(clean) && !unitRe.MatchString(after) && before != "$" {
			if d, _ := strconv.Atoi(clean[:2]); d >= 1 && d <= 31 {
				if mo, _ := strconv.Atoi(clean[3:]); mo >= 1 && mo <= 12 {
					continue // 18.11 — a date
				}
			}
		}
		if yearRe.MatchString(clean) && !unitRe.MatchString(after) {
			continue
		}
		if strings.Count(clean, ",") == 1 && !strings.Contains(clean, ".") {
			clean = strings.Replace(clean, ",", ".", 1) // 3,3% as Russian writes it
		}
		v, err := strconv.ParseFloat(clean, 64)
		if err != nil {
			continue
		}
		dec := 0
		if i := strings.IndexAny(clean, "."); i >= 0 {
			dec = len(clean) - i - 1
		}
		out = append(out, figure{value: math.Abs(v), decimals: dec, start: m[0], end: m[1], raw: raw})
	}
	return out
}

// matches reports whether a figure written with dec decimals is x: x
// rounded to dec decimals (3.27 is "3.3", not "3.2"); a thousand-fold
// scale (тыс./млн/млрд written apart) is the same figure.
func matches(v float64, dec int, x float64) bool {
	x = math.Abs(x)
	p := math.Pow(10, float64(dec))
	for _, f := range []float64{1, 1000, 0.001} {
		y := x * f
		if math.Abs(y-v) < 1e-9 || math.Abs(math.Round(y*p)/p-v) < 1e-9 {
			return true
		}
	}
	return false
}

func anyMatch(v float64, dec int, xs []float64) bool {
	return slices.ContainsFunc(xs, func(x float64) bool { return matches(v, dec, x) })
}

// Claim is one figure of the report and what it is.
type Claim struct {
	Raw     string
	ID      string // the row ID it is cited with, "" without one
	Status  string
	Context string   // the text around it
	Row     []string // the figures of the cited row(s), for a MISMATCH
}

// Result is the scorecard of a report.
type Result struct {
	Claims []Claim
}

// Count is the number of claims with status s.
func (r Result) Count(s string) int {
	n := 0
	for _, c := range r.Claims {
		if c.Status == s {
			n++
		}
	}
	return n
}

var (
	citeRe     = regexp.MustCompile(`\[([A-Z0-9][A-Z0-9_.^=\-]{1,24})\]`)
	sentenceRe = regexp.MustCompile(`[.!?;]\s|\n`)
)

// Check verifies the figures of report against the week.
func Check(report string, w *Week) Result {
	var res Result
	all := figures(report)
	used := make([]bool, len(all))
	prevEnd := 0
	for _, m := range citeRe.FindAllStringSubmatchIndex(report, -1) {
		id := report[m[2]:m[3]]
		if strings.IndexFunc(id, isLetter) < 0 {
			continue
		}
		from := max(prevEnd, m[0]-window)
		if ends := sentenceRe.FindAllStringIndex(report[from:m[0]], -1); len(ends) > 0 {
			from += ends[len(ends)-1][1]
		}
		prevEnd = m[1]
		rows, known := w.byID[id]
		var rowNums []float64
		var rowText []string
		for _, i := range rows {
			rowNums = append(rowNums, w.Rows[i].Numbers...)
			rowText = append(rowText, w.Rows[i].Text)
		}
		found := false
		for k, f := range all {
			if used[k] || f.start < from || f.end > m[0] {
				continue
			}
			used[k], found = true, true
			c := Claim{Raw: f.raw, ID: id, Context: context(report, f.start, m[1])}
			switch {
			case !known:
				c.Status = UnknownID
			case anyMatch(f.value, f.decimals, rowNums):
				c.Status = Verified
			default:
				c.Status, c.Row = Mismatch, rowText
			}
			res.Claims = append(res.Claims, c)
		}
		if !found && !known {
			res.Claims = append(res.Claims, Claim{ID: id, Status: UnknownID, Context: context(report, m[0], m[1])})
		}
	}
	for k, f := range all {
		if used[k] {
			continue
		}
		c := Claim{Raw: f.raw, Context: context(report, f.start, f.end), Status: NotFound}
		if anyMatch(f.value, f.decimals, w.pool) {
			c.Status = InFiles
		}
		res.Claims = append(res.Claims, c)
	}
	return res
}

// context is the report around [from, to), 40 characters each side, on one
// line.
func context(s string, from, to int) string {
	a, b := from, to
	for n := 0; a > 0 && n < 40; n++ {
		_, size := utf8.DecodeLastRuneInString(s[:a])
		a -= size
	}
	for n := 0; b < len(s) && n < 40; n++ {
		_, size := utf8.DecodeRuneInString(s[b:])
		b += size
	}
	return strings.Join(strings.Fields(s[a:b]), " ")
}

// Summary is the one line of the Telegram message: "сверка: ссылок [ID] —
// 18: ✓ 17, расхождений 1; без ссылки 120, не найдено в файлах недели 3".
func (r Result) Summary() string {
	cited := r.Count(Verified) + r.Count(Mismatch) + r.Count(UnknownID)
	s := fmt.Sprintf("сверка: чисел со ссылкой [ID] — %d: ✓ %d", cited, r.Count(Verified))
	if n := r.Count(Mismatch); n > 0 {
		s += fmt.Sprintf(", расхождений %d", n)
	}
	if n := r.Count(UnknownID); n > 0 {
		s += fmt.Sprintf(", несуществующих ID %d", n)
	}
	s += fmt.Sprintf("; без ссылки — %d, не найдено в файлах недели %d", r.Count(InFiles)+r.Count(NotFound), r.Count(NotFound))
	return s
}

// Markdown is the scorecard: the summary, then the mismatches, the unknown
// IDs and the figures found nowhere, each with its context.
func (r Result) Markdown(title string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Сверка отчёта: %s\n\n%s.\n", title, strings.TrimPrefix(r.Summary(), "сверка: "))
	section := func(head, status string, rowFigures bool) {
		var items []Claim
		for _, c := range r.Claims {
			if c.Status == status {
				items = append(items, c)
			}
		}
		if len(items) == 0 {
			return
		}
		fmt.Fprintf(&b, "\n## %s (%d)\n\n", head, len(items))
		for _, c := range items {
			fmt.Fprintf(&b, "- «%s»", c.Context)
			if c.ID != "" {
				fmt.Fprintf(&b, " — [%s]", c.ID)
			}
			if c.Raw != "" {
				fmt.Fprintf(&b, ": %s", strings.TrimSpace(c.Raw))
			}
			if rowFigures && len(c.Row) > 0 {
				fmt.Fprintf(&b, "; в строке: `%s`", strings.Join(c.Row, "` · `"))
			}
			b.WriteString("\n")
		}
	}
	section("Расхождения: числа нет в строке, на которую ссылка", Mismatch, true)
	section("Ссылки на строки, которых нет в файлах недели", UnknownID, false)
	section("Числа без ссылки, которых нет в файлах недели", NotFound, false)
	return b.String()
}
