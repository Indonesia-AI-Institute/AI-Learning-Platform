package service

import (
	"strings"
	"testing"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
)

func msg(n int) llm.Message { return llm.Message{Role: "user", Content: strings.Repeat("é", n)} }

func TestTrimContextKeepsNewestThatFit(t *testing.T) {
	// 10000 tokens of budget at 4 characters (not bytes) per token.
	in := []llm.Message{msg(4000), msg(36000), msg(4000)}
	got := trimContext(in)
	if len(got) != 2 || len(got[0].Content) != len(in[1].Content) {
		t.Fatalf("kept %d messages", len(got))
	}
	// It stops at the first message that does not fit, even if an older
	// one would.
	in = []llm.Message{msg(4), msg(40000), msg(4)}
	if got := trimContext(in); len(got) != 1 {
		t.Fatalf("kept %d messages, want only the newest", len(got))
	}
	// Short messages count as one token each.
	if got := trimContext([]llm.Message{msg(0), msg(1), msg(3)}); len(got) != 3 {
		t.Fatalf("kept %d short messages", len(got))
	}
}

func TestMetadataLooksLikePythonJSON(t *testing.T) {
	if got := pyJSONSpacing([]byte(`{"finish_reason":"stop"}`)); got != `{"finish_reason": "stop"}` {
		t.Errorf("got %s", got)
	}
	if got := pyJSONSpacing([]byte(`{"finish_reason":null}`)); got != `{"finish_reason": null}` {
		t.Errorf("got %s", got)
	}
}
