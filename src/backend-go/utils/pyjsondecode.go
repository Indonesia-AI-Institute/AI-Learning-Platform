package utils

import (
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// DecodeBody reads a request body the way FastAPI does before validating
// it: JSON when the Content-Type is absent, application/json or
// application/*+json; otherwise the raw text, which then fails model
// validation. An empty body is Missing.
//
// JSON is parsed with the same rules, error messages and character offsets
// as CPython's json module, because FastAPI puts them in the 422 response.
// Numbers are returned as json.Number so ints and floats stay distinct.
func DecodeBody(contentType string, raw []byte) (any, error) {
	if len(raw) == 0 {
		return Missing, nil
	}
	if contentType != "" && !isJSONContentType(contentType) {
		return string(raw), nil
	}
	raw = []byte(strings.TrimPrefix(string(raw), "\uFEFF"))
	if !utf8.Valid(raw) {
		return nil, NewHTTPError(http.StatusBadRequest, "There was an error parsing the body")
	}
	p := &pyJSON{s: []rune(string(raw))}
	v, err := p.decode()
	if err != nil {
		return nil, &ValidationError{Errors: []ErrorDetail{{
			Type:  "json_invalid",
			Loc:   []any{"body", err.pos},
			Msg:   "JSON decode error",
			Input: map[string]any{},
			Ctx:   map[string]any{"error": err.msg},
		}}}
	}
	return v, nil
}

func isJSONContentType(ct string) bool {
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return false // Python's email parser falls back to text/plain
	}
	main, sub, _ := strings.Cut(mt, "/")
	return main == "application" && (sub == "json" || strings.HasSuffix(sub, "+json"))
}

type jsonErr struct {
	msg string
	pos int
}

// stopIteration is the scanner's "no value here" signal, reported by the
// caller as "Expecting value".
type stopIteration struct{ pos int }

type pyJSON struct{ s []rune }

func isWS(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' }

func (p *pyJSON) skipWS(i int) int {
	for i < len(p.s) && isWS(p.s[i]) {
		i++
	}
	return i
}

func (p *pyJSON) decode() (v any, err *jsonErr) {
	defer func() {
		if r := recover(); r != nil {
			switch e := r.(type) {
			case stopIteration:
				err = &jsonErr{"Expecting value", e.pos}
			default:
				err = e.(*jsonErr) // anything else is a bug and panics again
			}
		}
	}()
	idx := p.skipWS(0)
	v, end := p.scanOnce(idx)
	end = p.skipWS(end)
	if end != len(p.s) {
		return nil, &jsonErr{"Extra data", end}
	}
	return v, nil
}

func (p *pyJSON) has(i int, lit string) bool {
	r := []rune(lit)
	if i+len(r) > len(p.s) {
		return false
	}
	for k := range r {
		if p.s[i+k] != r[k] {
			return false
		}
	}
	return true
}

func (p *pyJSON) scanOnce(idx int) (any, int) {
	if idx >= len(p.s) {
		panic(stopIteration{idx})
	}
	switch p.s[idx] {
	case '"':
		return p.scanString(idx + 1)
	case '{':
		return p.parseObject(idx + 1)
	case '[':
		return p.parseArray(idx + 1)
	case 'n':
		if p.has(idx, "null") {
			return nil, idx + 4
		}
	case 't':
		if p.has(idx, "true") {
			return true, idx + 4
		}
	case 'f':
		if p.has(idx, "false") {
			return false, idx + 5
		}
	}
	return p.matchNumber(idx)
}

func (p *pyJSON) matchNumber(start int) (any, int) {
	s, idx, end := p.s, start, len(p.s)-1
	digit := func(i int) bool { return i <= end && s[i] >= '0' && s[i] <= '9' }
	if s[idx] == '-' {
		idx++
		if idx > end {
			panic(stopIteration{start})
		}
	}
	switch {
	case s[idx] >= '1' && s[idx] <= '9':
		idx++
		for digit(idx) {
			idx++
		}
	case s[idx] == '0':
		idx++
	default:
		panic(stopIteration{start})
	}
	if idx < end && s[idx] == '.' && digit(idx+1) {
		idx += 2
		for digit(idx) {
			idx++
		}
	}
	if idx < end && (s[idx] == 'e' || s[idx] == 'E') {
		eStart := idx
		idx++
		if idx < end && (s[idx] == '-' || s[idx] == '+') {
			idx++
		}
		for digit(idx) {
			idx++
		}
		if !(s[idx-1] >= '0' && s[idx-1] <= '9') {
			idx = eStart
		}
	}
	return json.Number(string(s[start:idx])), idx
}

func (p *pyJSON) scanString(end int) (string, int) {
	begin := end - 1
	var b strings.Builder
	s := p.s
	for {
		next := end
		var c rune
		for ; next < len(s); next++ {
			c = s[next]
			if c == '"' || c == '\\' {
				break
			}
			if c <= 0x1f {
				panic(&jsonErr{"Invalid control character at", next})
			}
		}
		if next >= len(s) {
			panic(&jsonErr{"Unterminated string starting at", begin})
		}
		b.WriteString(string(s[end:next]))
		next++
		if c == '"' {
			return b.String(), next
		}
		if next == len(s) {
			panic(&jsonErr{"Unterminated string starting at", begin})
		}
		c = s[next]
		if c != 'u' {
			end = next + 1
			switch c {
			case '"', '\\', '/':
			case 'b':
				c = '\b'
			case 'f':
				c = '\f'
			case 'n':
				c = '\n'
			case 'r':
				c = '\r'
			case 't':
				c = '\t'
			default:
				panic(&jsonErr{"Invalid \\escape", end - 2})
			}
			b.WriteRune(c)
			continue
		}
		next++
		end = next + 4
		if end >= len(s) {
			panic(&jsonErr{"Invalid \\uXXXX escape", next - 1})
		}
		u, ok := hex4(s[next:end])
		if !ok {
			panic(&jsonErr{"Invalid \\uXXXX escape", end - 5})
		}
		if utf16.IsSurrogate(u) && u < 0xdc00 && end+6 <= len(s) && s[end] == '\\' && s[end+1] == 'u' {
			if u2, ok := hex4(s[end+2 : end+6]); ok && u2 >= 0xdc00 && u2 <= 0xdfff {
				u = utf16.DecodeRune(u, u2)
				end += 6
			}
		}
		b.WriteRune(u)
	}
}

func hex4(rs []rune) (rune, bool) {
	var v rune
	for _, r := range rs {
		v <<= 4
		switch {
		case r >= '0' && r <= '9':
			v |= r - '0'
		case r >= 'a' && r <= 'f':
			v |= r - 'a' + 10
		case r >= 'A' && r <= 'F':
			v |= r - 'A' + 10
		default:
			return 0, false
		}
	}
	return v, true
}

func (p *pyJSON) parseObject(idx int) (any, int) {
	s, end := p.s, len(p.s)-1
	obj := map[string]any{}
	idx = p.skipWS(idx)
	if idx > end || s[idx] != '}' {
		for {
			if idx > end || s[idx] != '"' {
				panic(&jsonErr{"Expecting property name enclosed in double quotes", idx})
			}
			key, next := p.scanString(idx + 1)
			idx = p.skipWS(next)
			if idx > end || s[idx] != ':' {
				panic(&jsonErr{"Expecting ':' delimiter", idx})
			}
			idx = p.skipWS(idx + 1)
			val, next := p.scanOnce(idx)
			obj[key] = val
			idx = p.skipWS(next)
			if idx <= end && s[idx] == '}' {
				break
			}
			if idx > end || s[idx] != ',' {
				panic(&jsonErr{"Expecting ',' delimiter", idx})
			}
			idx = p.skipWS(idx + 1)
		}
	}
	return obj, idx + 1
}

func (p *pyJSON) parseArray(idx int) (any, int) {
	s, end := p.s, len(p.s)-1
	arr := []any{}
	idx = p.skipWS(idx)
	if idx > end || s[idx] != ']' {
		for {
			val, next := p.scanOnce(idx)
			arr = append(arr, val)
			idx = p.skipWS(next)
			if idx <= end && s[idx] == ']' {
				break
			}
			if idx > end || s[idx] != ',' {
				panic(&jsonErr{"Expecting ',' delimiter", idx})
			}
			idx = p.skipWS(idx + 1)
		}
	}
	return arr, idx + 1
}

// ParsePythonJSON is json.loads for a str: same grammar (including the
// error cases) as the request-body decoder.
func ParsePythonJSON(s string) (any, error) {
	p := &pyJSON{s: []rune(s)}
	v, jerr := p.decode()
	if jerr != nil {
		return nil, fmt.Errorf("%s: line 1 column %d (char %d)", jerr.msg, jerr.pos+1, jerr.pos)
	}
	return v, nil
}

// PyTruthy is Python's bool() for a decoded JSON value.
func PyTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case json.Number:
		f, err := x.Float64()
		return err != nil || f != 0
	case string:
		return x != ""
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	}
	return true
}
