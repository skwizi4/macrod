package fedtexts

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readFed(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The 2026-06-17 transcript shows a few glyphs in a Type0 font (two-byte
// <hex> codes, ToUnicode map), its fonts and pages in object streams: it
// was rejected as unreadable. Read now: whole, in page order (pages 7 and
// 8 have no "Page N of M" footer), without unknown characters.
func TestPDFTextType0Transcript(t *testing.T) {
	text, err := pdfText(readFed(t, "FOMCpresconf20260617.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(text, "Transcript of Chairman Warsh’s Press Conference June 17, 2026") {
		t.Errorf("starts %.80q", text)
	}
	if strings.ContainsRune(text, '�') {
		t.Error("unknown characters in the text")
	}
	// Page 2, page 7 (no footer), page 9, in this order.
	order := []string{"But the recent past need not be prologue", "You’ve said you, you don’t like forward guidance", "and the Iran war at this point"}
	last := -1
	for _, s := range order {
		i := strings.Index(text, s)
		if i <= last {
			t.Errorf("%q at %d, after %d", s, i, last)
		}
		last = i
	}
	// "CHAIRMAN" on page 7 has "IR" in the Type0 font.
	if !strings.Contains(text, "HAIRMAN WARSH. I’m") {
		t.Error("the Type0 glyphs of page 7 are missing")
	}
	if n := strings.Count(text, "\n\n"); n < 40 {
		t.Errorf("%d speaker turns", n)
	}
}

// A transcript in single-byte fonts reads as it did before Type0 fonts
// were read: the text of the recorded 2026-10-28 file is unchanged.
func TestPDFTextUnchangedForSimpleFonts(t *testing.T) {
	text, err := pdfText(readFed(t, "FOMCpresconf20261028.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256([]byte(text))); got != "58bcffe53242edc4f71f8f4a069e734fcf47aaf7b02fb9d63ecce62f03942c4a" {
		t.Errorf("text changed: sha256 %s, %d chars", got, len(text))
	}
}

// pdfDoc builds a small PDF: objects 1… in order, those in packed go into
// an uncompressed object stream.
func pdfDoc(objs []string, packed map[int]bool) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.6\n")
	var head, body strings.Builder
	n := 0
	for i, o := range objs {
		num := i + 1
		if packed[num] {
			fmt.Fprintf(&head, "%d %d ", num, body.Len())
			body.WriteString(o + "\n")
			n++
			continue
		}
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", num, o)
	}
	if n > 0 {
		data := head.String() + body.String()
		fmt.Fprintf(&b, "%d 0 obj\n<</Type/ObjStm/N %d/First %d/Length %d>>stream\n%sendstream\nendobj\n",
			len(objs)+1, n, head.Len(), len(data), data)
	}
	b.WriteString("trailer\n<</Root 1 0 R>>\n%%EOF\n")
	return b.Bytes()
}

func stream(dict, data string) string {
	return fmt.Sprintf("<<%s/Length %d>>stream\n%s\nendstream", dict, len(data), data)
}

// The objects of a synthetic PDF: catalog and page tree in an object
// stream, resources inherited from the Pages node, a WinAnsi font and a
// Type0 font with a ToUnicode map (bfchar, both kinds of bfrange, a
// surrogate pair), the font changed within a line.
func syntheticPDF(toUnicode bool) []byte {
	cmap := `/CIDInit /ProcSet findresource begin
begincmap
1 begincodespacerange <0000> <FFFF> endcodespacerange
2 beginbfchar
<0001> <0049>
<0002> <D83DDE00>
endbfchar
2 beginbfrange
<0010> <0012> <0061>
<0020> <0021> [<004F> <0052>]
endbfrange
endcmap`
	line := `BT /F1 12 Tf 72 700 Td (The Committee kept the rate. ) Tj /F2 12 Tf <0001 0010 0011 0012> Tj /F1 12 Tf [(and) -300 (more)] TJ /F2 12 Tf [<00200021>] TJ <0002> Tj ET`
	content := strings.Repeat(line+"\n", 8)
	type0 := "<</Type/Font/Subtype/Type0/BaseFont/X/Encoding/Identity-H/ToUnicode 7 0 R>>"
	if !toUnicode {
		type0 = "<</Type/Font/Subtype/Type0/BaseFont/X/Encoding/Identity-H>>"
	}
	return pdfDoc([]string{
		"<</Type/Catalog/Pages 2 0 R>>",
		"<</Type/Pages/Kids[3 0 R]/Count 1/Resources<</Font<</F1 5 0 R/F2 6 0 R>>>>>>",
		"<</Type/Page/Parent 2 0 R/Contents 4 0 R>>",
		stream("", content),
		"<</Type/Font/Subtype/TrueType/BaseFont/Times/Encoding/WinAnsiEncoding>>",
		type0,
		stream("", cmap),
	}, map[int]bool{1: true, 2: true, 3: true, 5: true, 6: true})
}

func TestPDFTextSyntheticType0(t *testing.T) {
	text, err := pdfText(syntheticPDF(true))
	if err != nil {
		t.Fatal(err)
	}
	want := "The Committee kept the rate. Iabcand moreOR😀"
	if !strings.HasPrefix(text, want) || strings.Count(text, want) != 8 {
		t.Errorf("text %q, want %q ×8", text, want)
	}
	// Without the ToUnicode map the Type0 codes are unknown: not stored.
	if _, err := pdfText(syntheticPDF(false)); !errors.Is(err, errPDFText) {
		t.Errorf("Type0 without ToUnicode: %v", err)
	}
}

func TestParseCMap(t *testing.T) {
	m := parseCMap([]byte(`2 beginbfchar <20> <0020> <0003> <0041> endbfchar
1 beginbfrange <0041> <0043> <0061> endbfrange
1 beginbfrange <0050> <0051> [<0078> <D835DC00>] endbfrange`))
	for code, want := range map[uint32]string{0x20: " ", 3: "A", 0x41: "a", 0x42: "b", 0x43: "c", 0x50: "x", 0x51: "𝐀"} {
		if m[code] != want {
			t.Errorf("code %#x = %q, want %q", code, m[code], want)
		}
	}
	if len(m) != 7 {
		t.Errorf("%d codes: %v", len(m), m)
	}
}

func TestPDFTextRejectsUnreadable(t *testing.T) {
	if _, err := pdfText([]byte("%PDF-1.4\nnot much here")); err == nil {
		t.Error("no error for a PDF without text")
	}
}
