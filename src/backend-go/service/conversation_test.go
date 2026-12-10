package service

import (
	"strings"
	"testing"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
)

func msg(n int) llm.Message { return llm.Message{Role: "user", Content: strings.Repeat("é", n)} }

// The context keeps the newest messages that fit 10000 tokens, at 4
// characters (not bytes) per token, and stops at the first that does not
// fit, even if an older one would.
func TestTrimContextKeepsNewestThatFit(t *testing.T) {
	cases := []struct {
		name     string
		in       []llm.Message
		wantKept int
	}{
		{"oldest dropped once the budget is full", []llm.Message{msg(4000), msg(36000), msg(4000)}, 2},
		{"stops at the first that does not fit", []llm.Message{msg(4), msg(40000), msg(4)}, 1},
		{"short messages count one token each", []llm.Message{msg(0), msg(1), msg(3)}, 3},
		{"nothing to trim", nil, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := trimContext(c.in)
			if len(got) != c.wantKept {
				t.Fatalf("kept %d messages, want %d", len(got), c.wantKept)
			}
			for i := range got {
				if got[i].Content != c.in[len(c.in)-c.wantKept+i].Content {
					t.Fatalf("message %d is not one of the newest", i)
				}
			}
		})
	}
}

func TestMetadataLooksLikePythonJSON(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{`{"finish_reason":"stop"}`, `{"finish_reason": "stop"}`},
		{`{"finish_reason":null}`, `{"finish_reason": null}`},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			if got := pyJSONSpacing([]byte(c.in)); got != c.want {
				t.Fatalf("got %s, want %s", got, c.want)
			}
		})
	}
}
