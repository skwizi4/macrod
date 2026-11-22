package export

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// paragraphRe is issuers.paragraphs of presets/eu-equities.yaml.
var paragraphRe = regexp.MustCompile(`(?i)(?:\boutlook\b|\bguidance\b|\bexpect(s|ed|ing|ations?)?\b|\bforecast|\bfull[- ]year\b|\btariffs?\b)`)

func releaseBody(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "irpress", "bodies", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// EB2 (W46 audit): Siemens 2026-11-09 — no repeated guidance bullets, no
// quote cut inside a word; releases without outlook paragraphs (ÖBB
// deliveries, Cathay order) are lines.
func TestReleaseParagraphsW46(t *testing.T) {
	body := releaseBody(t, "sie-20261109-outlook.txt")
	if !hasOutlook(body, paragraphRe) {
		t.Fatal("Siemens outlook release has no outlook paragraph")
	}
	paras, repeats, over := releaseParagraphs(body, paragraphRe, 1500)
	seen := map[string]bool{}
	for _, p := range paras {
		if seen[p] {
			t.Errorf("repeated: %.80q", p)
		}
		seen[p] = true
		if strings.HasSuffix(p, "…") || !strings.Contains(body, p) {
			t.Errorf("not whole: %.80q", p)
		}
	}
	if repeats == 0 || len(paras) == 0 {
		t.Errorf("%d paragraphs, %d repeats, %d over limit", len(paras), repeats, over)
	}
	if n := len([]rune(strings.Join(paras, ""))); n > 1500 {
		t.Errorf("%d runes over release_chars", n)
	}
	if strings.Contains(strings.Join(paras, "\n"), "Siemens Xc…") {
		t.Error("quote cut inside a word")
	}
	for _, f := range []string{"sie-20261111-obb.txt", "air-20261111-cathay.txt"} {
		if hasOutlook(releaseBody(t, f), paragraphRe) {
			t.Errorf("%s: no outlook expected (quotes only)", f)
		}
	}
	if !hasOutlook(releaseBody(t, "sie-20261109-lauterbach.txt"), paragraphRe) {
		t.Error("Lauterbach: 'Siemens expects significant revenue synergies' is outlook")
	}
}

func TestReleaseOmitted(t *testing.T) {
	if s := releaseOmitted(IssuerRelease{Repeats: 2, OverLimit: 1}); s != "[Опущено абзацев: повторов — 2, не вошло в лимит целиком — 1.]" {
		t.Error(s)
	}
	if s := releaseOmitted(IssuerRelease{}); s != "" {
		t.Error(s)
	}
}

func TestDocumentOmitted(t *testing.T) {
	for _, c := range []struct {
		d    DocumentItem
		want string
	}{
		{DocumentItem{Selection: selectionPolicy, ParagraphsTotal: 31, ParagraphsKept: 9}, "[Опущено 22 из 31 абзаца.]"},
		{DocumentItem{Selection: selectionPolicy, ParagraphsTotal: 37, ParagraphsKept: 18, OmittedSections: []string{"Energy Markets", "AI Buildout"}},
			"[Опущено 19 из 37 абзацев; разделы: «Energy Markets», «AI Buildout».]"},
		{DocumentItem{Selection: selectionPolicy, ParagraphsTotal: 28, NoPolicy: true}, "Раздела о денежной политике нет (абзацев в тексте: 28) — только заголовок и ссылка."},
		{DocumentItem{Selection: selectionLead, ParagraphsTotal: 40, ParagraphsKept: 6}, "[Опущено 34 из 40 абзацев; полный текст — по ссылке.]"},
		{DocumentItem{Selection: selectionLead, ParagraphsTotal: 5, ParagraphsKept: 5}, ""},
	} {
		if got := documentOmitted(c.d); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}
