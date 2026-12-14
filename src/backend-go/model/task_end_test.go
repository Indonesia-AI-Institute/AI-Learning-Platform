package model

import (
	"testing"
	"time"
)

func wib(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, SchoolZone)
	if err != nil {
		panic(err)
	}
	return t
}

func date(s string) time.Time {
	t, _ := time.Parse(time.DateOnly, s)
	return t
}

// E-1 as written (D-024 Q-2): the due date, else 23:59 WIB on the class end
// date, even when the due date is after the class end.
func TestTaskEnd(t *testing.T) {
	class := &Class{StartDate: date("2026-12-01"), EndDate: date("2026-12-20")}
	due := wib("2026-12-17 23:59")
	late := wib("2026-12-28 23:59")
	cases := []struct {
		name    string
		due     *time.Time
		now     time.Time
		wantEnd time.Time
		ended   bool
	}{
		{"due date, a minute before", &due, wib("2026-12-17 23:58"), due, false},
		{"due date, at 23:59", &due, due, due, false},
		{"due date, just after", &due, due.Add(time.Second), due, true},
		{"no due date ends with the class", nil, wib("2026-12-20 23:58"), wib("2026-12-20 23:59"), false},
		{"no due date, class end passed", nil, wib("2026-12-21 00:00"), wib("2026-12-20 23:59"), true},
		{"due after the class end keeps its due date", &late, wib("2026-12-22 10:00"), late, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			task := &Task{DueDate: c.due}
			if got := TaskEnd(task, class); !got.Equal(c.wantEnd) {
				t.Fatalf("TaskEnd = %v, want %v", got, c.wantEnd)
			}
			if got := TaskEnded(task, class, c.now); got != c.ended {
				t.Fatalf("TaskEnded = %v, want %v", got, c.ended)
			}
		})
	}
}

// PRD p.7: Not started until the first message (even after the end),
// Completed once completed or ended, In progress otherwise.
func TestChatStatusOf(t *testing.T) {
	now := time.Now()
	by := CompletedByStudent
	done := &ChatSession{CompletedAt: &now, CompletedBy: &by}
	cases := []struct {
		name     string
		chat     *ChatSession
		messages bool
		ended    bool
		want     ChatStatus
	}{
		{"no chat", nil, false, false, ChatNotStarted},
		{"no chat, task ended", nil, false, true, ChatNotStarted},
		{"opened, no message yet", &ChatSession{}, false, false, ChatNotStarted},
		{"opened, no message, task ended", &ChatSession{}, false, true, ChatNotStarted},
		{"a message", &ChatSession{}, true, false, ChatInProgress},
		{"a message, task ended before the check ran", &ChatSession{}, true, true, ChatCompleted},
		{"completed by the student", done, true, false, ChatCompleted},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ChatStatusOf(c.chat, c.messages, c.ended); got != c.want {
				t.Fatalf("got %s, want %s", got, c.want)
			}
		})
	}
}

// The read-only note (PRD p.26, D-024 Q-5): own completion first, then the
// task end, then the class end.
func TestReadOnly(t *testing.T) {
	class := &Class{StartDate: date("2026-12-01"), EndDate: date("2026-12-20")}
	due := wib("2026-12-17 23:59")
	late := wib("2026-12-28 23:59")
	at := wib("2026-12-15 10:00")
	student, end := CompletedByStudent, CompletedByTaskEnd
	cases := []struct {
		name       string
		chat       *ChatSession
		due        *time.Time
		now        time.Time
		wantReason string
		wantNote   string
	}{
		{"open", &ChatSession{}, &due, wib("2026-12-16 10:00"), "", ""},
		{"completed by the student", &ChatSession{CompletedAt: &at, CompletedBy: &student}, &due, wib("2026-12-16 10:00"),
			ReadOnlyCompleted, MsgChatCompleted},
		{"student completion wins after the end", &ChatSession{CompletedAt: &at, CompletedBy: &student}, &due, wib("2026-12-18 10:00"),
			ReadOnlyCompleted, MsgChatCompleted},
		{"task ended", &ChatSession{}, &due, wib("2026-12-18 10:00"),
			ReadOnlyTaskEnded, "This task ended on Thu 17 Dec. Your chat stays readable but takes no new messages."},
		{"locked by the end job", &ChatSession{CompletedAt: &due, CompletedBy: &end}, &due, wib("2026-12-18 10:00"),
			ReadOnlyTaskEnded, "This task ended on Thu 17 Dec. Your chat stays readable but takes no new messages."},
		{"no chat yet, task ended", nil, &due, wib("2026-12-18 10:00"),
			ReadOnlyTaskEnded, "This task ended on Thu 17 Dec. Your chat stays readable but takes no new messages."},
		{"class ended, task due later", &ChatSession{}, &late, wib("2026-12-22 10:00"), ReadOnlyClassEnded, MsgClassEnded},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reason, note := ReadOnly(c.chat, &Task{DueDate: c.due}, class, c.now)
			if reason != c.wantReason || note != c.wantNote {
				t.Fatalf("got (%q, %q), want (%q, %q)", reason, note, c.wantReason, c.wantNote)
			}
		})
	}
}
