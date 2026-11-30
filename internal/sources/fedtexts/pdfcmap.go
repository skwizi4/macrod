package fedtexts

import (
	"strings"
	"unicode/utf16"
)

// pdfFont is what pdfText needs of a font: whether its codes are two
// bytes (a Type0 font) and the text of its codes (ToUnicode).
type pdfFont struct {
	composite bool
	toUnicode map[uint32]string
}

// text decodes a string shown in f. A Type0 font is read two bytes per code
// through its ToUnicode map (a code missing from it is U+FFFD); a simple
// font is read as WinAnsi, as before Type0 fonts were read, so the text of
// those transcripts does not change.
func (f *pdfFont) text(s pdfString) string {
	var sb strings.Builder
	if f != nil && f.composite {
		for i := 0; i+1 < len(s); i += 2 {
			code := uint32(s[i])<<8 | uint32(s[i+1])
			if t, ok := f.toUnicode[code]; ok {
				sb.WriteString(t)
			} else {
				sb.WriteRune('�')
			}
		}
		return sb.String()
	}
	for _, c := range s {
		sb.WriteRune(winAnsi(c))
	}
	return sb.String()
}

// parseCMap reads the bfchar and bfrange sections of a ToUnicode CMap:
// "<src> <dst>", "<lo> <hi> <dst>" (dst counting up) and
// "<lo> <hi> [<d1> <d2> …]"; destinations are UTF-16BE.
func parseCMap(data []byte) map[uint32]string {
	out := map[uint32]string{}
	lex := &pdfLexer{b: data, values: true}
	var toks []any
	for {
		t, ok, err := lex.next()
		if err != nil || !ok {
			break
		}
		toks = append(toks, t)
	}
	for i, t := range toks {
		if h, ok := t.(hexString); ok {
			toks[i] = pdfString(h) // codes and destinations are <hex>
		}
	}
	for i := 0; i < len(toks); i++ {
		switch toks[i] {
		case pdfOp("beginbfchar"):
			for i++; i+1 < len(toks) && toks[i] != pdfOp("endbfchar"); i += 2 {
				src, ok1 := toks[i].(pdfString)
				dst, ok2 := toks[i+1].(pdfString)
				if ok1 && ok2 {
					out[codeOf(src)] = utf16BE(dst)
				}
			}
		case pdfOp("beginbfrange"):
			for i++; i+2 < len(toks) && toks[i] != pdfOp("endbfrange"); i += 3 {
				lo, ok1 := toks[i].(pdfString)
				hi, ok2 := toks[i+1].(pdfString)
				if !ok1 || !ok2 {
					continue
				}
				a, b := codeOf(lo), codeOf(hi)
				if b < a || b-a > 0xFFFF {
					continue
				}
				if toks[i+2] == pdfOp("[") {
					j := i + 3
					for c := a; j < len(toks) && toks[j] != pdfOp("]"); j, c = j+1, c+1 {
						if d, ok := toks[j].(pdfString); ok && c <= b {
							out[c] = utf16BE(d)
						}
					}
					i = j - 2 // the loop adds 3: next entry after "]"
					continue
				}
				dst, ok := toks[i+2].(pdfString)
				if !ok || len(dst) < 2 {
					continue
				}
				units := toUnits(dst)
				for c := a; c <= b; c++ {
					u := append([]uint16(nil), units...)
					u[len(u)-1] += uint16(c - a)
					out[c] = string(utf16.Decode(u))
				}
			}
		}
	}
	return out
}

// codeOf is a source code: its bytes big-endian.
func codeOf(s pdfString) uint32 {
	var c uint32
	for _, b := range s {
		c = c<<8 | uint32(b)
	}
	return c
}

func toUnits(s pdfString) []uint16 {
	u := make([]uint16, 0, len(s)/2)
	for i := 0; i+1 < len(s); i += 2 {
		u = append(u, uint16(s[i])<<8|uint16(s[i+1]))
	}
	return u
}

// utf16BE decodes UTF-16BE bytes, surrogate pairs included.
func utf16BE(s pdfString) string { return string(utf16.Decode(toUnits(s))) }
