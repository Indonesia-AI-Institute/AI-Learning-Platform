package utils

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// The Python backend serializes values two ways, depending on whether a
// route declares a pydantic response_model or returns a plain dict. These
// types reproduce both, so a client sees the same text from either backend.

// PyTime serializes like a pydantic v2 response model: UTC with a "Z"
// suffix, microseconds only when non-zero (2026-12-01T04:31:48.288237Z).
type PyTime struct{ time.Time }

// IsoTime serializes like datetime.isoformat() on a UTC value, which is what
// plain-dict responses produce (2026-12-01T04:31:48.288237+00:00).
type IsoTime struct{ time.Time }

func (t PyTime) MarshalJSON() ([]byte, error)  { return quoteTime(t.Time, "Z"), nil }
func (t IsoTime) MarshalJSON() ([]byte, error) { return quoteTime(t.Time, "+00:00"), nil }

func (t PyTime) String() string  { return string(quoteTime(t.Time, "Z")) }
func (t IsoTime) String() string { return string(quoteTime(t.Time, "+00:00")) }

func quoteTime(t time.Time, zone string) []byte {
	t = t.UTC()
	layout := "2006-01-02T15:04:05"
	if t.Nanosecond()/1000 != 0 {
		layout += ".000000"
	}
	return []byte(`"` + t.Format(layout) + zone + `"`)
}

// PyTimePtr and IsoTimePtr return nil (JSON null) for a nil time.
func PyTimePtr(t *time.Time) *PyTime {
	if t == nil {
		return nil
	}
	return &PyTime{*t}
}

func IsoTimePtr(t *time.Time) *IsoTime {
	if t == nil {
		return nil
	}
	return &IsoTime{*t}
}

// PyFloat serializes like Python's json module: integral values keep a
// trailing ".0" (126.0, not 126).
type PyFloat float64

func (f PyFloat) MarshalJSON() ([]byte, error) {
	x := float64(f)
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return []byte("null"), nil
	}
	// repr() switches to exponent notation outside [1e-4, 1e16).
	if a := math.Abs(x); a != 0 && (a < 1e-4 || a >= 1e16) {
		return []byte(strconv.FormatFloat(x, 'e', -1, 64)), nil
	}
	s := strconv.FormatFloat(x, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return []byte(s), nil
}

// PyRound is Python's round(x, n): correctly rounded from the exact binary
// value, with exact ties going to the even digit (round(0.125, 2) == 0.12).
// strconv's fixed-precision formatting rounds the same way.
func PyRound(x float64, n int) float64 {
	r, err := strconv.ParseFloat(strconv.FormatFloat(x, 'f', n, 64), 64)
	if err != nil {
		return x
	}
	return r
}

// PyReprList formats a list of strings the way Python's repr() does,
// e.g. ['illegal', 'exploit'] — used where the Python backend interpolates a
// list into an error message.
func PyReprList(items []string) string {
	parts := make([]string, len(items))
	for i, s := range items {
		parts[i] = pyReprString(s)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func pyReprString(s string) string {
	quote := byte('\'')
	if strings.ContainsRune(s, '\'') && !strings.ContainsRune(s, '"') {
		quote = '"'
	}
	var b strings.Builder
	b.WriteByte(quote)
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == rune(quote):
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			b.WriteString(`\x` + strconv.FormatInt(int64(r)|0x100, 16)[1:])
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte(quote)
	return b.String()
}
