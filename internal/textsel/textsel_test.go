package textsel

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// policy mirrors config.DefaultTexts (the config package is not imported
// here to keep textsel free of dependencies).
var policy = regexp.MustCompile(`(?i)\b(?:monetary policy|policy rates?|interest rates?|inflation|outlook|tightening|easing|` +
	`rate (cuts?|hikes?|increases?|reductions?)|\bFOMC\b|federal funds|price stability|policy (path|stance)|deposit facility)\b`)

var rules = Rules{Keywords: policy, MaxSections: 5, MaxParagraphs: 8, MaxChars: 12000}

func load(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", path))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// noCut: every kept paragraph is a paragraph of the source, whole.
func noCut(t *testing.T, body string, r Result) {
	t.Helper()
	src := map[string]bool{}
	for _, p := range strings.Split(body, "\n\n") {
		src[strings.TrimSpace(p)] = true
	}
	for _, p := range r.Paragraphs {
		if !src[p] {
			t.Errorf("paragraph not whole in the source: %.80q", p)
		}
		if strings.HasSuffix(p, "[…]") || strings.HasSuffix(p, "…") {
			t.Errorf("cut paragraph: %.80q", p)
		}
	}
	if len(r.Text()) > rules.MaxChars*4 { // bytes, not runes: loose bound
		t.Errorf("selection of %d bytes", len(r.Text()))
	}
}

// A4: Waller 2026-11-10 has no headings; the paragraphs on policy are kept,
// the labour-market digression is left out.
func TestSelectWallerPolicy(t *testing.T) {
	body := load(t, "fed/texts/waller20261110a.txt")
	r := Select(body, rules)
	noCut(t, body, r)
	text := r.Text()
	for _, want := range []string{"further tightening", "September's inflation data were bad", "To recap my economic outlook"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(text, "The answer is that the churn in hiring and firing is actually good") {
		t.Error("labour-market digression kept")
	}
	if r.NoMatch || r.Omitted() == 0 || r.Total != 31 {
		t.Errorf("total %d omitted %d nomatch %v", r.Total, r.Omitted(), r.NoMatch)
	}
}

// A4: Bowman's sections on policy are kept whole, the others named.
func TestSelectBowmanSections(t *testing.T) {
	body := load(t, "fed/texts/bowman20261110a.txt")
	r := Select(body, rules)
	noCut(t, body, r)
	text := r.Text()
	if !strings.Contains(text, "The Path Forward for Monetary Policy\n") {
		t.Errorf("no policy-path section:\n%s", text)
	}
	if len(r.OmittedSections) == 0 {
		t.Error("no omitted sections named")
	}
}

// A4/EA5: speeches without a section on policy give nothing.
func TestSelectNoPolicy(t *testing.T) {
	for _, f := range []string{"fed/texts/barr20261112a.txt", "ecb_texts/texts/cipollone20261110.txt", "ecb_texts/texts/schnabel20261113.txt"} {
		r := Select(load(t, f), rules)
		if !r.NoMatch || len(r.Paragraphs) != 0 || r.Total == 0 {
			t.Errorf("%s: nomatch %v, %d of %d paragraphs: %.200q", f, r.NoMatch, len(r.Paragraphs), r.Total, r.Text())
		}
	}
}

// EA5: Lane keeps "The practice of monetary policy communication", without
// chart blocks, within the backstop.
func TestSelectLanePractice(t *testing.T) {
	body := load(t, "ecb_texts/texts/lane20261110.txt")
	r := Select(body, rules)
	noCut(t, body, r)
	text := r.Text()
	if !strings.Contains(text, "The practice of monetary policy communication") {
		t.Errorf("no practice section; omitted %v", r.OmittedSections)
	}
	for _, bad := range []string{"\n\nChart 1\n\n", "\n\n|\n\n", "Source: ECB staff calculations."} {
		if strings.Contains("\n\n"+text+"\n\n", bad) {
			t.Errorf("chart block kept: %q", bad)
		}
	}
	if n := len([]rune(text)); n > rules.MaxChars+200 {
		t.Errorf("%d runes over the backstop", n)
	}
}

func TestParagraphsDropsRepeats(t *testing.T) {
	r := Lead("A first one.\n\nB.\n\nA first one.\n\nC.", 100)
	if r.Dups != 1 || r.Total != 3 || r.Text() != "A first one.\n\nB.\n\nC." {
		t.Errorf("%+v", r)
	}
}

func TestLeadWholeParagraphs(t *testing.T) {
	body := strings.Repeat("x", 50) + ".\n\n" + strings.Repeat("y", 50) + ".\n\n" + strings.Repeat("z", 50) + "."
	r := Lead(body, 120)
	if len(r.Paragraphs) != 2 || r.Omitted() != 1 {
		t.Errorf("%+v", r)
	}
	if r := Lead(body, 10); len(r.Paragraphs) != 1 { // the first always
		t.Errorf("%+v", r)
	}
}

func TestSelectQAPairs(t *testing.T) {
	body := QuestionLabel + "How do you see inflation?\n\nLagarde: Inflation is high.\n\nMore on it.\n\n" +
		QuestionLabel + "What about the glass ceiling?\n\nLagarde: It is changing."
	r := Select(body, rules)
	if r.Text() != QuestionLabel+"How do you see inflation?\n\nLagarde: Inflation is high.\n\nMore on it." || r.Omitted() != 2 {
		t.Errorf("%q omitted %d", r.Text(), r.Omitted())
	}
}

func TestPickBudget(t *testing.T) {
	body := "We expect growth.\n\n" + strings.Repeat("long expect ", 20) + ".\n\nOther.\n\nWe expect growth."
	r := Pick(body, func(p string) bool { return strings.Contains(p, "expect") }, 50)
	if r.Text() != "We expect growth." || r.Dups != 1 || r.Total != 3 {
		t.Errorf("%+v", r)
	}
}

// Whole words: "increasing" is not "easing" (Barr 2026-11-16 on AI and
// financial stability has no section on policy).
func TestSelectWholeWords(t *testing.T) {
	r := Select("Intro.\n\nAI Risk\nDebt is increasing fast.\n\nMore.", rules)
	if !r.NoMatch {
		t.Errorf("%q", r.Text())
	}
}
