package fedtexts

import (
	"bytes"
	"regexp"
	"strconv"
)

// A minimal reader of PDF objects for pdfText: the objects of the file and
// of its object streams (/Type/ObjStm), found by scanning rather than by
// the cross-reference table, the page tree and the fonts of each page. It
// reads what the Fed's transcripts (Acrobat PDFMaker for Word) use and no
// more: Flate streams, dictionaries, arrays, names, numbers, strings and
// references.

type (
	pdfRef  struct{ num int }
	pdfDict map[pdfName]any
	// pdfString is the bytes of a (literal) string and hexString those of
	// a <hex> string, decoded by the font they are shown in.
	pdfString []byte
	hexString []byte
	pdfStream struct {
		dict pdfDict
		raw  []byte
	}
)

var objStart = regexp.MustCompile(`(\d+)\s+\d+\s+obj\b`)

// pdfObjects are the objects of a file by number; a later definition
// (an incremental update) replaces an earlier one.
type pdfObjects map[int]any

// readObjects collects the objects of b, those packed in object streams
// included, in file order.
func readObjects(b []byte) pdfObjects {
	objs := pdfObjects{}
	skip := 0 // the end of the last stream: no objects are looked for in stream data
	for _, m := range objStart.FindAllSubmatchIndex(b, -1) {
		if m[0] < skip {
			continue
		}
		num, err := strconv.Atoi(string(b[m[2]:m[3]]))
		if err != nil {
			continue
		}
		p := &pdfParser{lex: pdfLexer{b: b, i: m[1], values: true}}
		v, ok := p.value()
		if !ok {
			continue
		}
		if d, isDict := v.(pdfDict); isDict {
			if raw, end, ok := streamAfter(b, p.lex.i); ok {
				skip = end
				s := pdfStream{dict: d, raw: raw}
				objs[num] = s
				if d["Type"] == pdfName("ObjStm") {
					objs.unpack(s)
				}
				continue
			}
		}
		objs[num] = v
	}
	return objs
}

var streamKeyword = regexp.MustCompile(`^\s*stream\r?\n`)

// streamAfter is the data of a stream whose dictionary ends at i: from the
// line after "stream" to "endstream", without the end-of-line before it;
// end is the offset after "endstream".
func streamAfter(b []byte, i int) (data []byte, end int, ok bool) {
	m := streamKeyword.FindIndex(b[i:])
	if m == nil {
		return nil, 0, false
	}
	start := i + m[1]
	n := bytes.Index(b[start:], []byte("endstream"))
	if n < 0 {
		return nil, 0, false
	}
	data = b[start : start+n]
	data = bytes.TrimSuffix(data, []byte("\n"))
	data = bytes.TrimSuffix(data, []byte("\r"))
	return data, start + n + len("endstream"), true
}

// unpack adds the objects of an object stream: /N pairs "number offset"
// before /First, each object at /First + offset.
func (objs pdfObjects) unpack(s pdfStream) {
	data, ok := s.decoded()
	if !ok {
		return
	}
	n, _ := s.dict["N"].(float64)
	first, _ := s.dict["First"].(float64)
	if n <= 0 || first <= 0 || int(first) > len(data) {
		return
	}
	head := &pdfParser{lex: pdfLexer{b: data[:int(first)], values: true}}
	for range int(n) {
		num, ok1 := head.value()
		off, ok2 := head.value()
		fn, isNum := num.(float64)
		fo, isOff := off.(float64)
		if !ok1 || !ok2 || !isNum || !isOff {
			return
		}
		at := int(first) + int(fo)
		if at < 0 || at >= len(data) {
			continue
		}
		p := &pdfParser{lex: pdfLexer{b: data, i: at, values: true}}
		if v, ok := p.value(); ok {
			objs[int(fn)] = v
		}
	}
}

// decoded is the data of a stream without filter or with /FlateDecode;
// ok is false for any other filter.
func (s pdfStream) decoded() ([]byte, bool) {
	switch f := s.dict["Filter"].(type) {
	case nil:
		return s.raw, true
	case pdfName:
		if f == "FlateDecode" {
			return inflate(s.raw)
		}
	case []any:
		if len(f) == 1 && f[0] == pdfName("FlateDecode") {
			return inflate(s.raw)
		}
		if len(f) == 0 {
			return s.raw, true
		}
	}
	return nil, false
}

// get resolves a reference (also one to a reference); other values are
// returned as they are.
func (objs pdfObjects) get(v any) any {
	for range 8 {
		r, ok := v.(pdfRef)
		if !ok {
			return v
		}
		v = objs[r.num]
	}
	return nil
}

func (objs pdfObjects) dict(v any) pdfDict {
	switch d := objs.get(v).(type) {
	case pdfDict:
		return d
	case pdfStream:
		return d.dict
	}
	return nil
}

// pdfPage is a page: its content, decoded and joined, and its fonts by
// resource name.
type pdfPage struct {
	content []byte
	fonts   map[pdfName]*pdfFont
}

// pages walks the page tree from the catalog, in order. Resources are
// inherited from the parent nodes. ok is false without a page tree.
func (objs pdfObjects) pages() ([]pdfPage, bool) {
	var root pdfDict
	for _, v := range objs {
		if d, ok := v.(pdfDict); ok && d["Type"] == pdfName("Catalog") {
			root = d
			break
		}
	}
	if root == nil {
		return nil, false
	}
	var out []pdfPage
	fonts := map[int]*pdfFont{} // by object number: shared by the pages
	var walk func(node pdfDict, res any, depth int) bool
	walk = func(node pdfDict, res any, depth int) bool {
		if node == nil || depth > 32 {
			return false
		}
		if r, ok := node["Resources"]; ok {
			res = r
		}
		switch node["Type"] {
		case pdfName("Pages"):
			kids, _ := objs.get(node["Kids"]).([]any)
			for _, k := range kids {
				if !walk(objs.dict(k), res, depth+1) {
					return false
				}
			}
			return true
		case pdfName("Page"):
			out = append(out, pdfPage{content: objs.content(node["Contents"]), fonts: objs.fonts(res, fonts)})
			return true
		}
		return false
	}
	if !walk(objs.dict(root["Pages"]), nil, 0) || len(out) == 0 {
		return nil, false
	}
	return out, true
}

// content is the decoded content of a page: one stream or an array of
// them, joined by line breaks.
func (objs pdfObjects) content(v any) []byte {
	var parts []any
	switch c := objs.get(v).(type) {
	case []any:
		parts = c
	default:
		parts = []any{v}
	}
	var out [][]byte
	for _, p := range parts {
		if s, ok := objs.get(p).(pdfStream); ok {
			if d, ok := s.decoded(); ok {
				out = append(out, d)
			}
		}
	}
	return bytes.Join(out, []byte("\n"))
}

// fonts are the fonts of a resource dictionary by name; cache keeps the
// fonts already read by object number.
func (objs pdfObjects) fonts(res any, cache map[int]*pdfFont) map[pdfName]*pdfFont {
	out := map[pdfName]*pdfFont{}
	for name, ref := range objs.dict(objs.dict(res)["Font"]) {
		r, isRef := ref.(pdfRef)
		if isRef {
			if f, ok := cache[r.num]; ok {
				out[name] = f
				continue
			}
		}
		f := objs.font(objs.dict(ref))
		if isRef {
			cache[r.num] = f
		}
		out[name] = f
	}
	return out
}

// font reads a font dictionary: a Type0 font takes two-byte codes; the
// ToUnicode map, if any, gives the text of its codes.
func (objs pdfObjects) font(d pdfDict) *pdfFont {
	f := &pdfFont{composite: d["Subtype"] == pdfName("Type0")}
	if s, ok := objs.get(d["ToUnicode"]).(pdfStream); ok {
		if data, ok := s.decoded(); ok {
			f.toUnicode = parseCMap(data)
		}
	}
	return f
}

// pdfParser builds values from the tokens of a lexer in values mode.
type pdfParser struct{ lex pdfLexer }

func (p *pdfParser) token() (any, bool) {
	t, ok, err := p.lex.next()
	return t, ok && err == nil
}

// value reads one value: a dictionary, an array, a reference or a scalar.
func (p *pdfParser) value() (any, bool) {
	t, ok := p.token()
	if !ok {
		return nil, false
	}
	switch v := t.(type) {
	case pdfOp:
		switch v {
		case "<<":
			d := pdfDict{}
			for {
				k, ok := p.token()
				if !ok {
					return d, true
				}
				if k == pdfOp(">>") {
					return d, true
				}
				name, isName := k.(pdfName)
				if !isName {
					continue
				}
				val, ok := p.value()
				if !ok {
					return d, true
				}
				d[name] = val
			}
		case "[":
			var arr []any
			for {
				at := p.lex.i
				e, ok := p.token()
				if !ok || e == pdfOp("]") {
					return arr, true
				}
				p.lex.i = at
				val, ok := p.value()
				if !ok {
					return arr, true
				}
				arr = append(arr, val)
			}
		case ">>", "]":
			return nil, false
		}
		return v, true // true, false, null, other keywords
	case float64:
		// "N G R" is a reference: look two tokens ahead, and go back to
		// where the number ended if it is not one.
		at := p.lex.i
		gen, ok1 := p.token()
		r, ok2 := p.token()
		if g, isNum := gen.(float64); ok1 && ok2 && isNum && r == pdfOp("R") && g >= 0 {
			return pdfRef{num: int(v)}, true
		}
		p.lex.i = at
		return v, true
	}
	return t, true
}
