package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
)

type stubLoader struct{ calls int }

func (s *stubLoader) Load(_ context.Context, ids []uuid.UUID) []TutorImage {
	s.calls++
	out := make([]TutorImage, len(ids))
	for i := range ids {
		out[i] = TutorImage{ContentType: "image/png", Data: []byte{byte(i)}}
	}
	return out
}

// D-012 (E-2): images reach the model only when it is multimodal; the
// setting is read in both states.
func TestTutorImagesFollowTheMultimodalSetting(t *testing.T) {
	ids := []uuid.UUID{uuid.New(), uuid.New()}
	for _, on := range []bool{false, true} {
		loader := &stubLoader{}
		c := &ConversationService{}
		c.SetTaskImages(loader, on)
		got := c.tutorImages(context.Background(), ids)
		if on && (len(got) != 2 || got[1].Data[0] != 1 || loader.calls != 1) {
			t.Errorf("multimodal: %+v (loads %d)", got, loader.calls)
		}
		if !on && (got != nil || loader.calls != 0) {
			t.Errorf("text only: %+v (loads %d)", got, loader.calls)
		}
	}
}

// Images ride on the first student turn left after trimming, never on a
// system or assistant message, and the caller's slice is not changed.
func TestWithImagesUsesTheFirstStudentTurn(t *testing.T) {
	imgs := []llm.Image{{ContentType: "image/png", Data: []byte("x")}}
	msgs := []llm.Message{
		{Role: "system", Content: "tutor"},
		{Role: "user", Content: "first"},
		{Role: "assistant", Content: "reply"},
		{Role: "user", Content: "second"},
	}
	out := withImages(msgs, imgs)
	for i, m := range out {
		if (i == 1) != (len(m.Images) == 1) {
			t.Errorf("message %d (%s) images: %d", i, m.Role, len(m.Images))
		}
	}
	if len(msgs[1].Images) != 0 {
		t.Error("input slice was changed")
	}
	if got := withImages(msgs[:1], imgs); len(got[0].Images) != 0 {
		t.Error("no student turn: images must not go on the system prompt")
	}
}
