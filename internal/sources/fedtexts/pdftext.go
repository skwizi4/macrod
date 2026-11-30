package fedtexts

import (
	"bytes"
	"compress/zlib"
	"errors"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// The press conference transcript is published only as a PDF. The Fed's
// transcripts are simple PDFs: Flate-compressed page content streams
// drawing strings in single-byte (WinAnsi) TrueType fonts, page header and
// footer marked as /Artifact. Some (Acrobat PDFMaker for Word: 2024-11-07,
// 2025-01-29, 2025-03-19, 2026-06-17) show a few glyphs in a Type0 font,
// two-byte <hex> codes read through its ToUnicode map; their fonts and
// pages sit in object streams. pdfText reads that with the standard
// library; a PDF it cannot read (other fonts without a map, no text) is an
// error, so no garbage is stored.

var (
	streamStart = regexp.MustCompile(`stream\r?\n`)
	pageOf      = regexp.MustCompile(`Page (\d+) of \d+`)
)

// errPDFText: the PDF has no text pdfText can read.
var errPDFText = errors.New("pdf: no readable text (only single-byte fonts are supported)")

// pdfText returns the text of a PDF, one paragraph per speaker turn, pages
// in page-tree order, headers and footers left out. Without a page tree the
// content streams are read in file order, sorted by their footer ("Page N
// of M"), and a <hex> string (a font pdfText cannot know) is an error. The
// footer does not order a page tree: some pages lack it (2026-06-17, pages
// 7 and 8).
func pdfText(b []byte) (string, error) {
	type page struct {
		n    int
		text string
	}
	var pages []page
	add := func(data []byte, fonts map[pdfName]*pdfFont) error {
		body, artifacts, err := contentText(data, fonts)
		if err != nil {
			return err
		}
		if strings.TrimSpace(body) == "" {
			return nil
		}
		n := 0
		if pm := pageOf.FindStringSubmatch(artifacts); pm != nil {
			n, _ = strconv.Atoi(pm[1])
		}
		pages = append(pages, page{n, body})
		return nil
	}
	tree, inTree := readObjects(b).pages()
	if inTree {
		for _, p := range tree {
			if err := add(p.content, p.fonts); err != nil {
				return "", err
			}
		}
	} else {
		for _, m := range streamStart.FindAllIndex(b, -1) {
			end := bytes.Index(b[m[1]:], []byte("endstream"))
			if end < 0 {
				continue
			}
			data, ok := inflate(b[m[1] : m[1]+end])
			if !ok || !isContent(data) {
				continue
			}
			if err := add(data, nil); err != nil {
				return "", err
			}
		}
	}
	if !inTree {
		sort.SliceStable(pages, func(i, j int) bool { return pages[i].n < pages[j].n })
	}
	var parts []string
	for _, p := range pages {
		parts = append(parts, p.text)
	}
	text := paragraphs(strings.Join(parts, "\n"))
	letters, unknown := 0, 0
	for _, r := range text {
		if unicode.IsLetter(r) {
			letters++
		}
		if r == '\uFFFD' {
			unknown++
		}
	}
	if len(text) < 200 || letters*2 < len([]rune(text)) || unknown*100 > len([]rune(text)) {
		return "", errPDFText
	}
	return text, nil
}

func inflate(raw []byte) ([]byte, bool) {
	r, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, false
	}
	out, err := io.ReadAll(r)
	if err != nil && len(out) == 0 {
		return nil, false
	}
	return out, true
}

// isContent tells a page content stream with text from fonts, images and
// cross-reference data: mostly printable ASCII with text operators.
func isContent(d []byte) bool {
	if !bytes.Contains(d, []byte("BT")) || !(bytes.Contains(d, []byte("Tj")) || bytes.Contains(d, []byte("TJ"))) {
		return false
	}
	printable := 0
	for _, c := range d {
		if c == '\n' || c == '\r' || c == '\t' || (c >= 0x20 && c < 0x7f) {
			printable++
		}
	}
	return printable*100 >= len(d)*95
}

// contentText interprets the text operators of a content stream: body is
// the text outside /Artifact marked content, one line per text line;
// artifacts is the header and footer text. Strings are decoded by the
// current font (Tf) of fonts; with nil fonts (no page tree) literal strings
// are WinAnsi and a <hex> string is an error.
func contentText(d []byte, fonts map[pdfName]*pdfFont) (body, artifacts string, err error) {
	var out, art strings.Builder
	var operands []any // string, float64, []any, name (pdfName)
	var marks []bool   // marked-content stack: true for /Artifact
	inArtifact := func() bool {
		for _, a := range marks {
			if a {
				return true
			}
		}
		return false
	}
	w := func(s string) {
		if inArtifact() {
			art.WriteString(s)
		} else {
			out.WriteString(s)
		}
	}
	var font *pdfFont
	show := func(s pdfString, hex bool) error {
		if fonts == nil && hex {
			return errPDFText // a CID font without its map
		}
		w(font.text(s))
		return nil
	}
	lex := &pdfLexer{b: d}
	for {
		tok, ok, lerr := lex.next()
		if lerr != nil {
			return "", "", lerr
		}
		if !ok {
			break
		}
		op, isOp := tok.(pdfOp)
		if !isOp {
			operands = append(operands, tok)
			continue
		}
		switch op {
		case "Tf":
			if len(operands) >= 2 {
				if n, ok := operands[len(operands)-2].(pdfName); ok {
					font = fonts[n]
				}
			}
		case "BDC", "BMC":
			isArt := false
			for _, o := range operands {
				if n, ok := o.(pdfName); ok && n == "Artifact" {
					isArt = true
				}
			}
			marks = append(marks, isArt)
		case "EMC":
			if len(marks) > 0 {
				marks = marks[:len(marks)-1]
			}
		case "Td", "TD":
			if len(operands) >= 2 {
				if ty, ok := operands[len(operands)-1].(float64); ok && ty != 0 {
					w("\n")
				}
			}
		case "T*":
			w("\n")
		case "Tm":
			w("\n")
		case "Tj", "'", "\"":
			if op != "Tj" {
				w("\n")
			}
			if len(operands) > 0 {
				switch s := operands[len(operands)-1].(type) {
				case pdfString:
					if err := show(s, false); err != nil {
						return "", "", err
					}
				case hexString:
					if err := show(pdfString(s), true); err != nil {
						return "", "", err
					}
				}
			}
		case "TJ":
			if len(operands) > 0 {
				if arr, ok := operands[len(operands)-1].([]any); ok {
					for _, e := range arr {
						switch v := e.(type) {
						case pdfString:
							if err := show(v, false); err != nil {
								return "", "", err
							}
						case hexString:
							if err := show(pdfString(v), true); err != nil {
								return "", "", err
							}
						case float64:
							if v < -250 { // a gap wider than a quarter em reads as a space
								w(" ")
							}
						}
					}
				}
			}
		}
		operands = operands[:0]
	}
	return out.String(), art.String(), nil
}

// speakerTurn starts a turn in a transcript: "CHAIRMAN WARSH. ",
// "EDWARD LAWRENCE. ".
var speakerTurn = regexp.MustCompile(`\s([A-Z][A-Z'-]+(?: [A-Z][A-Z.'-]*)+)\. `)

// paragraphs joins the text lines and starts a paragraph at each speaker
// turn (line breaks in the PDF are layout, not paragraphs).
func paragraphs(s string) string {
	text := strings.Join(strings.Fields(s), " ")
	return strings.TrimSpace(speakerTurn.ReplaceAllString(text, "\n\n$1. "))
}

type (
	pdfOp   string
	pdfName string
)

// pdfLexer reads the tokens of a content stream. In values mode (objects,
// CMaps) "<<", ">>", "[" and "]" are tokens for the parser; otherwise
// dictionaries are skipped and an array is read whole.
type pdfLexer struct {
	b      []byte
	i      int
	values bool
}

// next returns a pdfString, hexString, float64, []any, pdfName or pdfOp;
// ok is false at the end.
func (l *pdfLexer) next() (tok any, ok bool, err error) {
	for l.i < len(l.b) {
		c := l.b[l.i]
		switch {
		case c == '%':
			for l.i < len(l.b) && l.b[l.i] != '\n' && l.b[l.i] != '\r' {
				l.i++
			}
		case isPDFSpace(c):
			l.i++
		case c == '(':
			l.i++
			return l.literal(), true, nil
		case c == '<' && l.i+1 < len(l.b) && l.b[l.i+1] == '<', c == '>' && l.i+1 < len(l.b) && l.b[l.i+1] == '>':
			l.i += 2
			if l.values {
				return pdfOp(l.b[l.i-2 : l.i]), true, nil
			}
			// dictionaries (marked-content properties) are skipped
		case c == '<':
			l.i++
			return l.hex(), true, nil
		case l.values && (c == '[' || c == ']'):
			l.i++
			return pdfOp(l.b[l.i-1 : l.i]), true, nil
		case c == '[':
			l.i++
			var arr []any
			for {
				for l.i < len(l.b) && isPDFSpace(l.b[l.i]) {
					l.i++
				}
				if l.i >= len(l.b) {
					return arr, true, nil
				}
				if l.b[l.i] == ']' {
					l.i++
					return arr, true, nil
				}
				t, ok, err := l.next()
				if err != nil || !ok {
					return arr, ok, err
				}
				arr = append(arr, t)
			}
		case c == ']', c == '{', c == '}', c == ')', c == '>':
			l.i++
		case c == '/':
			start := l.i + 1
			l.i++
			for l.i < len(l.b) && !isPDFSpace(l.b[l.i]) && !isPDFDelim(l.b[l.i]) {
				l.i++
			}
			return pdfName(l.b[start:l.i]), true, nil
		default:
			start := l.i
			for l.i < len(l.b) && !isPDFSpace(l.b[l.i]) && !isPDFDelim(l.b[l.i]) {
				l.i++
			}
			if l.i == start { // a lone delimiter
				l.i++
				continue
			}
			w := string(l.b[start:l.i])
			if f, err := strconv.ParseFloat(w, 64); err == nil {
				return f, true, nil
			}
			return pdfOp(w), true, nil
		}
	}
	return nil, false, nil
}

// literal reads a (string) after its "(": escapes, nested parentheses. The
// escapes \n, \r, \t read as a space and \b, \f as nothing, as when
// the bytes were decoded here.
func (l *pdfLexer) literal() pdfString {
	var out []byte
	depth := 1
	for l.i < len(l.b) {
		c := l.b[l.i]
		l.i++
		switch c {
		case '\\':
			if l.i >= len(l.b) {
				return out
			}
			e := l.b[l.i]
			l.i++
			switch e {
			case 'n', 'r', 't':
				out = append(out, ' ')
			case 'b', 'f':
			case '\r', '\n':
				// line continuation
			default:
				if e >= '0' && e <= '7' {
					v := int(e - '0')
					for k := 0; k < 2 && l.i < len(l.b) && l.b[l.i] >= '0' && l.b[l.i] <= '7'; k++ {
						v = v*8 + int(l.b[l.i]-'0')
						l.i++
					}
					out = append(out, byte(v))
				} else {
					out = append(out, e)
				}
			}
		case '(':
			depth++
			out = append(out, '(')
		case ')':
			depth--
			if depth == 0 {
				return out
			}
			out = append(out, ')')
		default:
			out = append(out, c)
		}
	}
	return out
}

// hex reads a <hex> string after its "<": white space inside is ignored, a
// missing last digit is 0.
func (l *pdfLexer) hex() hexString {
	var out []byte
	var digits []byte
	for l.i < len(l.b) {
		c := l.b[l.i]
		l.i++
		if c == '>' {
			break
		}
		if v, ok := hexDigit(c); ok {
			digits = append(digits, v)
		}
	}
	if len(digits)%2 == 1 {
		digits = append(digits, 0)
	}
	for i := 0; i < len(digits); i += 2 {
		out = append(out, digits[i]<<4|digits[i+1])
	}
	return out
}

func hexDigit(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func isPDFSpace(c byte) bool {
	return c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' || c == 0
}

func isPDFDelim(c byte) bool { return strings.IndexByte("()<>[]{}/%", c) >= 0 }

// winAnsiHigh maps WinAnsiEncoding 0x80–0x9F (Windows-1252); other bytes
// are Latin-1.
var winAnsiHigh = [32]rune{
	'€', 0, '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', 0, 'Ž', 0,
	0, '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', 0, 'ž', 'Ÿ',
}

func winAnsi(c byte) rune {
	if c >= 0x80 && c <= 0x9f {
		if r := winAnsiHigh[c-0x80]; r != 0 {
			return r
		}
		return ' '
	}
	return rune(c)
}
