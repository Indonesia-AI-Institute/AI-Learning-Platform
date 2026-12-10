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
	cases := []struct {
		name       string
		start, end string
		enrolled   bool
		check      func(err error) bool
	}{
		{"active", "2026-12-01", "2027-01-01", true, func(err error) bool { return err == nil }},
		{"upcoming says when chats open", "2026-12-14", "2027-01-01", true, func(err error) bool {
			pe, ok := IsPermissionError(err)
			return ok && strings.Contains(pe.Msg, "Chats open on Mon 14 Dec")
		}},
		{"ended is read-only", "2026-01-01", "2026-12-06", true, func(err error) bool { return isPermissionMsg(err, MsgClassEndedChat) }},
		{"not enrolled", "2026-12-01", "2027-01-01", false, isPermission},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			student := uuid.New()
			k := w.classes.add(&model.Class{Name: c.name, StartDate: day(c.start), EndDate: day(c.end)})
			if c.enrolled {
				w.enrollments.enroll(student, k.ID)
			}
			_, err := w.sessionSvc.ChatOpen(context.Background(), student, &model.Task{ID: uuid.New(), ClassID: k.ID})
			if !c.check(err) {
				t.Fatalf("err %v", err)
			}
		})
	}
}

func isPermissionMsg(err error, msg string) bool {
	pe, ok := IsPermissionError(err)
	return ok && pe.Msg == msg
}
