package model

import (
	"testing"

	"github.com/google/uuid"
)

// A reply cut off before it finished (Stop, a reload, a lost connection) is
// saved ABORTED; the history marks it stopped so the chat can say so.
func TestNewChatHistoryResponseStopped(t *testing.T) {
	cases := []struct {
		name   string
		status MessageStatus
		want   bool
	}{
		{"aborted reply is stopped", MessageAborted, true},
		{"completed reply is not", MessageCompleted, false},
		{"streaming reply is not", MessageStreaming, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			msg := ChatHistory{ID: uuid.New(), Role: MessageRoleAssistant, Content: "x", Status: c.status}
			got := NewChatHistoryResponse(uuid.New(), []ChatHistory{msg}, nil)
			if got.Messages[0].Stopped != c.want {
				t.Fatalf("Stopped = %v, want %v", got.Messages[0].Stopped, c.want)
			}
		})
	}
}
