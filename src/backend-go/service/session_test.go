package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// Chats need an enrolled student, an Active class and a task that has not
// ended (E-1): Upcoming says when chats open; a task without a due date
// ends with its class; one due after the class end is closed by the class.
func TestChatOpen(t *testing.T) {
	late := time.Date(2026, 12, 28, 23, 59, 0, 0, model.SchoolZone)
	cases := []struct {
		name       string
		start, end string
		due        *time.Time
		enrolled   bool
		check      func(err error) bool
	}{
		{"active", "2026-12-01", "2027-01-01", nil, true, func(err error) bool { return err == nil }},
		{"upcoming says when chats open", "2026-12-14", "2027-01-01", nil, true, func(err error) bool {
			pe, ok := IsPermissionError(err)
			return ok && strings.Contains(pe.Msg, "Chats open on Mon 14 Dec")
		}},
		{"class ended, task ends with it", "2026-01-01", "2026-12-06", nil, true, func(err error) bool {
			return isPermissionMsg(err, "This task ended on Sun 6 Dec. Your chat stays readable but takes no new messages.")
		}},
		{"class ended, task due later", "2026-01-01", "2026-12-06", &late, true, func(err error) bool {
			return isPermissionMsg(err, MsgClassEndedChat)
		}},
		{"not enrolled", "2026-12-01", "2027-01-01", nil, false, isPermission},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			student := uuid.New()
			k := w.classes.add(&model.Class{Name: c.name, StartDate: day(c.start), EndDate: day(c.end)})
			if c.enrolled {
				w.enrollments.enroll(student, k.ID)
			}
			_, err := w.sessionSvc.ChatOpen(context.Background(), student, &model.Task{ID: uuid.New(), ClassID: k.ID, DueDate: c.due})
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
