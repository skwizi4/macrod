// Package textsel picks the paragraphs of an official text shown to the
// agents: by meaning (sections on monetary policy), never by cutting inside
// a paragraph. It counts what it leaves out so the file can say so.
package textsel

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// QuestionLabel and AnswerLabel start the paragraphs of a Q&A or interview
// whose page marks the questions (ecbtexts writes them).
const (
	QuestionLabel = "Вопрос: "
	AnswerLabel   = "Ответ: "
)

// Rules bound a selection by sections.
type Rules struct {
	Keywords      *regexp.Regexp // policy keywords; nil matches nothing
	MaxSections   int            // sections of a text with headings
	MaxParagraphs int            // paragraphs (or Q&A pairs) of a text without headings
	MaxChars      int            // backstop for the whole selection, at paragraph boundaries; 0: none
}

// Result is the picked paragraphs, in text order, and what was left out.
type Result struct {
	Paragraphs []string
	Total      int // distinct text paragraphs (charts and repeats left out)
	Dups       int // repeated paragraphs dropped
	// OmittedSections are the headings of the sections left out.
	OmittedSections []string
	// NoMatch: Select found no section on policy; Paragraphs is empty.
	NoMatch bool
	// Skipped are paragraphs Pick matched but left out for the budget.
	Skipped int
}

// Omitted is the number of distinct paragraphs left out.
func (r Result) Omitted() int { return r.Total - len(r.Paragraphs) }

// Text joins the paragraphs.
func (r Result) Text() string { return strings.Join(r.Paragraphs, "\n\n") }

// headingRunes bounds a heading line.
const headingRunes = 120

var (
	chartStart = regexp.MustCompile(`^(Chart|Table|Figure|Slide|Graph|Box) \d+[a-z]?$`)
	chartNote  = regexp.MustCompile(`^(Sources?|Notes?)\b`)
	// chartLine is a caption line: "(basis points)", "a) … | b) …".
	chartLine = regexp.MustCompile(`^(\(|[a-z]\) )| \| `)
	// sourceNote is a source or note line under a chart, of any length.
	sourceNote = regexp.MustCompile(`^(Sources?|Notes?):`)
)

// paragraphs splits a body at blank lines, drops exact repeats and the
// chart blocks of ECB speeches ("Chart 1", caption lines, "|", "Source:").
func paragraphs(body string) (out, dups []string) {
	seen := map[string]bool{}
	inChart := false
	for _, p := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n\n") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if chartStart.MatchString(p) {
			inChart = true
			continue
		}
		if inChart && (p == "|" || chartNote.MatchString(p) || chartLine.MatchString(p) ||
			(utf8.RuneCountInString(p) <= headingRunes && !sentenceEnd(p))) {
			continue
		}
		inChart = false
		if p == "|" || sourceNote.MatchString(p) || (chartNote.MatchString(p) && utf8.RuneCountInString(p) <= headingRunes) {
			continue
		}
		if seen[p] {
			dups = append(dups, p)
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out, dups
}

func sentenceEnd(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(s)
	return strings.ContainsRune(".!?:;,…\"”’)»", r)
}

// headingOf is the heading a paragraph starts, or "": its first line when
// more lines follow (federalreserve.gov), or the whole paragraph when it is
// one short line without a sentence end (ecb.europa.eu).
func headingOf(p string) string {
	first, rest, multi := strings.Cut(p, "\n")
	first = strings.TrimSpace(first)
	if first == "" || utf8.RuneCountInString(first) > headingRunes {
		return ""
	}
	r, _ := utf8.DecodeRuneInString(first)
	if !unicode.IsUpper(r) && !unicode.IsDigit(r) {
		return ""
	}
	last, _ := utf8.DecodeLastRuneInString(first)
	if multi && strings.TrimSpace(rest) != "" {
		if strings.ContainsRune(".:;,", last) {
			return ""
		}
		return first
	}
	if sentenceEnd(first) {
		return ""
	}
	return first
}

// unit is a section, a paragraph or a Q&A pair.
type unit struct {
	heading string
	paras   []int // indexes into the paragraphs
	score   int
}

// Select picks the opening paragraph and the best-scoring units on policy:
// sections whose heading or first paragraph has a keyword (a heading
// counts more), or paragraphs of a text without headings, or question and
// answer pairs of a labelled Q&A. Units are whole and in text order.
func Select(body string, r Rules) Result {
	ps, dups := paragraphs(body)
	res := Result{Total: len(ps), Dups: len(dups), Paragraphs: []string{}}
	if len(ps) == 0 {
		res.NoMatch = true
		return res
	}
	hits := func(s string) int {
		if r.Keywords == nil {
			return 0
		}
		return len(r.Keywords.FindAllStringIndex(s, -1))
	}
	units, intro, capN := split(ps, r)
	for i := range units {
		u := &units[i]
		first := ps[u.paras[0]]
		switch {
		case u.heading != "":
			body := strings.TrimSpace(strings.TrimPrefix(first, u.heading))
			if body == "" && len(u.paras) > 1 {
				body = ps[u.paras[1]]
			}
			u.score = 10*hits(u.heading) + hits(body)
		case strings.HasPrefix(first, QuestionLabel) && len(u.paras) > 1:
			u.score = hits(first) + hits(ps[u.paras[1]])
		default:
			u.score = hits(first)
		}
	}
	var picked []int // indexes into units
	for i, u := range units {
		if u.score > 0 {
			picked = append(picked, i)
		}
	}
	if len(picked) == 0 {
		res.NoMatch = true
		for _, u := range units {
			if u.heading != "" {
				res.OmittedSections = append(res.OmittedSections, u.heading)
			}
		}
		return res
	}
	byScore := func(a, b int) int {
		if units[a].score != units[b].score {
			return units[b].score - units[a].score
		}
		return a - b
	}
	slices.SortStableFunc(picked, byScore)
	if capN > 0 && len(picked) > capN {
		picked = picked[:capN]
	}
	slices.Sort(picked)
	keep := slices.Clone(intro)
	if !strings.HasPrefix(ps[0], QuestionLabel) && intro == nil && units[picked[0]].paras[0] != 0 {
		keep = append(keep, 0) // the opening paragraph of a text without headings
	}
	share := 0 // runes per unit when the whole selection is over the backstop
	if r.MaxChars > 0 {
		n := runes(ps, intro)
		for _, k := range picked {
			n += runes(ps, units[k].paras)
		}
		if n > r.MaxChars {
			share = max((r.MaxChars-runes(ps, intro))/len(picked), 1)
		}
	}
	for _, k := range picked {
		n := 0
		for j, i := range units[k].paras {
			n += utf8.RuneCountInString(ps[i])
			if share > 0 && j > 0 && n > share {
				break // a long unit: its leading paragraphs
			}
			keep = append(keep, i)
		}
	}
	for _, i := range keep {
		res.Paragraphs = append(res.Paragraphs, ps[i])
	}
	for k, u := range units {
		if u.heading != "" && !slices.Contains(picked, k) {
			res.OmittedSections = append(res.OmittedSections, u.heading)
		}
	}
	return res
}

// runes is the length of the paragraphs idx.
func runes(ps []string, idx []int) int {
	n := 0
	for _, i := range idx {
		n += utf8.RuneCountInString(ps[i])
	}
	return n
}

// split groups the paragraphs into units and names the intro kept with
// any selection; capN bounds the units picked.
func split(ps []string, r Rules) (units []unit, intro []int, capN int) {
	if slices.ContainsFunc(ps, func(p string) bool { return strings.HasPrefix(p, QuestionLabel) }) {
		for i, p := range ps {
			if strings.HasPrefix(p, QuestionLabel) || len(units) == 0 {
				units = append(units, unit{})
			}
			units[len(units)-1].paras = append(units[len(units)-1].paras, i)
		}
		return units, nil, r.MaxParagraphs
	}
	headed := false
	for _, p := range ps[1:] {
		if headingOf(p) != "" {
			headed = true
			break
		}
	}
	if !headed {
		// Every paragraph is a candidate; the first is added to any
		// selection by Select.
		for i := range ps {
			units = append(units, unit{paras: []int{i}})
		}
		return units, nil, r.MaxParagraphs
	}
	intro = []int{0}
	// The text before the first heading is the intro, kept with any
	// selection and not picked on its own.
	for i := 1; i < len(ps); i++ {
		h := headingOf(ps[i])
		switch {
		case h != "":
			units = append(units, unit{heading: h})
		case len(units) == 0:
			intro = append(intro, i)
			continue
		}
		units[len(units)-1].paras = append(units[len(units)-1].paras, i)
	}
	return units, intro, r.MaxSections
}

// Lead keeps the opening paragraphs up to maxChars, the first always.
func Lead(body string, maxChars int) Result {
	ps, dups := paragraphs(body)
	res := Result{Total: len(ps), Dups: len(dups), Paragraphs: []string{}}
	n := 0
	for i, p := range ps {
		n += utf8.RuneCountInString(p)
		if i > 0 && n > maxChars {
			break
		}
		res.Paragraphs = append(res.Paragraphs, p)
	}
	return res
}

// Pick keeps the paragraphs that match, whole, in text order, while they
// fit in maxChars; a paragraph that does not fit is skipped and counted.
func Pick(body string, match func(string) bool, maxChars int) Result {
	ps, dups := paragraphs(body)
	res := Result{Total: len(ps), Paragraphs: []string{}}
	for _, p := range dups {
		if match(p) {
			res.Dups++
		}
	}
	left := maxChars
	for _, p := range ps {
		if !match(p) {
			continue
		}
		n := utf8.RuneCountInString(p)
		if maxChars > 0 && n > left {
			res.Skipped++
			continue
		}
		res.Paragraphs = append(res.Paragraphs, p)
		left -= n
	}
	return res
}
