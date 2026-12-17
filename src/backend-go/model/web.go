package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"strings"
)

// Web search and fetch for the tutor (PRD P-6, P-7, AGENT-FIELDS; WP-5b,
// D-035). The settings are columns of the one school_settings row.

// Search providers (P-6).
const (
	SearchTavily  = "tavily"
	SearchBrave   = "brave"
	SearchSerpAPI = "serpapi"
	SearchGoogle  = "google"
	SearchSearXNG = "searxng"
)

// Fetch modes and reader services (P-7).
const (
	FetchDirect    = "direct"
	FetchReader    = "reader"
	ReaderJina     = "jina"
	ReaderFirecrwl = "firecrawl"
)

// Source kinds: a page a tool call fetched, or a search result.
const (
	SourceFetch  = "fetch"
	SourceSearch = "search"
)

// Source is one web page a tutor reply's tool calls brought in.
type Source struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

// Sources is chat_histories.sources (jsonb): nil is NULL, a reply that
// did not use the web.
type Sources []Source

func (s Sources) Value() (driver.Value, error) {
	if s == nil {
		return nil, nil
	}
	b, err := json.Marshal(s)
	return string(b), err
}

func (s *Sources) Scan(v any) error {
	switch b := v.(type) {
	case nil:
		*s = nil
		return nil
	case []byte:
		return json.Unmarshal(b, s)
	case string:
		return json.Unmarshal([]byte(b), s)
	}
	return errors.New("sources: unsupported type")
}

// TextArray is a Postgres text[] column (domain lists). It reads and
// writes the array literal, quoting every element.
type TextArray []string

func (a TextArray) Value() (driver.Value, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, s := range a {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('"')
		b.WriteString(strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s))
		b.WriteByte('"')
	}
	b.WriteByte('}')
	return b.String(), nil
}

func (a *TextArray) Scan(v any) error {
	var raw string
	switch t := v.(type) {
	case nil:
		*a = nil
		return nil
	case []byte:
		raw = string(t)
	case string:
		raw = t
	default:
		return errors.New("text[]: unsupported type")
	}
	out, err := parseTextArray(raw)
	if err != nil {
		return err
	}
	*a = out
	return nil
}

// parseTextArray reads a one-dimensional array literal: {a,"b c",NULL}.
// NULL elements are dropped (the columns never hold them).
func parseTextArray(raw string) ([]string, error) {
	if len(raw) < 2 || raw[0] != '{' || raw[len(raw)-1] != '}' {
		return nil, errors.New("text[]: not an array literal")
	}
	body := raw[1 : len(raw)-1]
	out := []string{}
	if body == "" {
		return out, nil
	}
	var cur strings.Builder
	quoted, inQuotes, escaped := false, false, false
	flush := func() {
		if s := cur.String(); quoted || s != "NULL" {
			out = append(out, s)
		}
		cur.Reset()
		quoted = false
	}
	for i := 0; i < len(body); i++ {
		c := body[i]
		switch {
		case escaped:
			cur.WriteByte(c)
			escaped = false
		case c == '\\':
			escaped = true
		case c == '"':
			inQuotes, quoted = !inQuotes, true
		case c == ',' && !inQuotes:
			flush()
		default:
			cur.WriteByte(c)
		}
	}
	if inQuotes || escaped {
		return nil, errors.New("text[]: unterminated element")
	}
	flush()
	return out, nil
}
