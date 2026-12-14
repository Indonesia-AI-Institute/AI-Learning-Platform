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
	cases := []struct {
		name       string
		multimodal bool
		wantImages int
		wantLoads  int
	}{
		{"text only", false, 0, 0},
		{"multimodal", true, 2, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			loader := &stubLoader{}
			conv := &ConversationService{}
			multimodal := c.multimodal
			conv.SetTaskImages(loader, func(context.Context) bool { return multimodal })
			got := conv.tutorImages(context.Background(), ids)
			if len(got) != c.wantImages || loader.calls != c.wantLoads {
				t.Fatalf("%d images, %d loads", len(got), loader.calls)
			}
			if c.wantImages > 0 && got[1].Data[0] != 1 {
				t.Fatalf("images out of order: %+v", got)
			}
		})
	}
}

// Images ride on the first student turn left after trimming, never on a
// system or assistant message, and the caller's slice is not changed.
func TestWithImagesUsesTheFirstStudentTurn(t *testing.T) {
	imgs := []llm.Image{{ContentType: "image/png", Data: []byte("x")}}
	all := []llm.Message{
		{Role: "system", Content: "tutor"},
		{Role: "user", Content: "first"},
		{Role: "assistant", Content: "reply"},
		{Role: "user", Content: "second"},
	}
	cases := []struct {
		name string
		msgs []llm.Message
		with int // index of the message that carries the images; -1 none
	}{
		{"first student turn", all, 1},
		{"student turn after the reply", all[2:], 1},
		{"no student turn: not on the system prompt", all[:1], -1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := append([]llm.Message(nil), c.msgs...)
			out := withImages(in, imgs)
			for i, m := range out {
				if (i == c.with) != (len(m.Images) == 1) {
					t.Fatalf("message %d (%s) images: %d", i, m.Role, len(m.Images))
				}
			}
			for i, m := range in {
				if len(m.Images) != 0 {
					t.Fatalf("input message %d was changed", i)
				}
			}
		})
	}
}
