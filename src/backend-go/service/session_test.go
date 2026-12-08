package service

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// Chats need an enrolled student and an Active class: Upcoming says when
// chats open, Ended is read-only.
func TestChatOpen(t *testing.T) {
	w := newWorld()
	ctx := context.Background()
	student := uuid.New()
	mk := func(start, end string) *model.Task {
		c := w.classes.add(&model.Class{Name: start, StartDate: day(start), EndDate: day(end)})
		w.enrollments.enroll(student, c.ID)
		return &model.Task{ID: uuid.New(), ClassID: c.ID}
	}
	if _, err := w.sessionSvc.ChatOpen(ctx, student, mk("2026-12-01", "2027-01-01")); err != nil {
		t.Fatalf("active: %v", err)
	}
	_, err := w.sessionSvc.ChatOpen(ctx, student, mk("2026-12-14", "2027-01-01"))
	if pe, ok := IsPermissionError(err); !ok || !strings.Contains(pe.Msg, "Chats open on Mon 14 Dec") {
		t.Fatalf("upcoming: %v", err)
	}
	if _, err := w.sessionSvc.ChatOpen(ctx, student, mk("2026-01-01", "2026-12-06")); !isPermissionMsg(err, MsgClassEndedChat) {
		t.Fatalf("ended: %v", err)
	}
	other := w.classes.add(&model.Class{Name: "other", StartDate: day("2026-12-01"), EndDate: day("2027-01-01")})
	if _, err := w.sessionSvc.ChatOpen(ctx, student, &model.Task{ClassID: other.ID}); !isPermission(err) {
		t.Fatalf("not enrolled: %v", err)
	}
}

func isPermissionMsg(err error, msg string) bool {
	pe, ok := IsPermissionError(err)
	return ok && pe.Msg == msg
}
