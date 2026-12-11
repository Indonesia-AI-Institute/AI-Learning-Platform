package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

type fakeStudentDashboard struct {
	classes []repository.StudentClassRow
	tasks   []repository.StudentTaskRow
	chats   []repository.StudentChatRow
}

func (f *fakeStudentDashboard) Classes(context.Context, uuid.UUID) ([]repository.StudentClassRow, error) {
	return f.classes, nil
}
func (f *fakeStudentDashboard) Tasks(context.Context, uuid.UUID) ([]repository.StudentTaskRow, error) {
	return f.tasks, nil
}
func (f *fakeStudentDashboard) RecentChats(_ context.Context, _ uuid.UUID, limit int) ([]repository.StudentChatRow, error) {
	if len(f.chats) > limit {
		return f.chats[:limit], nil
	}
	return f.chats, nil
}

// due is the end of a school day, as tasks store it (23:59 WIB).
func due(s string) *time.Time {
	t := time.Date(day(s).Year(), day(s).Month(), day(s).Day(), 23, 59, 0, 0, model.SchoolZone)
	return &t
}

// TestStudentDashboard: D-019's tiles and lists. The clock's school day is
// 7 Dec 2026.
func TestStudentDashboard(t *testing.T) {
	active := repository.StudentClassRow{ID: uuid.New(), Name: "Physics", StartDate: day("2026-12-01"), EndDate: day("2026-12-31")}
	upcoming := repository.StudentClassRow{ID: uuid.New(), Name: "Later", StartDate: day("2026-12-08"), EndDate: day("2026-12-31")}
	ended := repository.StudentClassRow{ID: uuid.New(), Name: "Over", StartDate: day("2026-11-01"), EndDate: day("2026-12-06")}
	task := func(class repository.StudentClassRow, title string, dueOn *time.Time, started bool) repository.StudentTaskRow {
		return repository.StudentTaskRow{ID: uuid.New(), Title: title, ClassID: class.ID, ClassName: class.Name,
			DueDate: dueOn, Started: started}
	}
	titles := func(rows []repository.StudentTaskRow) []string {
		out := []string{}
		for _, r := range rows {
			out = append(out, r.Title)
		}
		return out
	}
	cases := []struct {
		name     string
		classes  []repository.StudentClassRow
		tasks    []repository.StudentTaskRow
		active   int
		ongoing  int
		upcoming []string
	}{
		{"nothing joined", nil, nil, 0, 0, []string{}},
		{"only Active classes count", []repository.StudentClassRow{active, upcoming, ended}, nil, 1, 0, []string{}},
		{"started tasks of Active classes are ongoing", []repository.StudentClassRow{active, ended}, []repository.StudentTaskRow{
			task(active, "A1", nil, true), task(active, "A2", nil, false), task(ended, "E1", nil, true),
		}, 1, 1, []string{}},
		{"due today counts, yesterday and no date do not", []repository.StudentClassRow{active}, []repository.StudentTaskRow{
			task(active, "today", due("2026-12-07"), false), task(active, "tomorrow", due("2026-12-08"), true),
			task(active, "none", nil, false),
			task(active, "yesterday", due("2026-12-06"), false),
		}, 1, 1, []string{"today", "tomorrow"}},
		{"upcoming only from Active classes", []repository.StudentClassRow{active, upcoming}, []repository.StudentTaskRow{
			task(upcoming, "later class", due("2026-12-09"), false), task(active, "mine", due("2026-12-10"), false),
		}, 1, 0, []string{"mine"}},
		{"at most five upcoming", []repository.StudentClassRow{active}, []repository.StudentTaskRow{
			task(active, "1", due("2026-12-08"), false), task(active, "2", due("2026-12-09"), false),
			task(active, "3", due("2026-12-10"), false), task(active, "4", due("2026-12-11"), false),
			task(active, "5", due("2026-12-12"), false), task(active, "6", due("2026-12-13"), false),
		}, 1, 0, []string{"1", "2", "3", "4", "5"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := &fakeStudentDashboard{classes: c.classes, tasks: c.tasks}
			lit := newFakeTest()
			s := NewStudentDashboardService(repo, newTestService(lit))
			s.now = func() time.Time { return clock }
			d, err := s.Dashboard(context.Background(), testStudent())
			must(t, err)
			got := titles(d.UpcomingTasks)
			if d.ActiveClasses != c.active || d.OngoingTasks != c.ongoing || len(got) != len(c.upcoming) {
				t.Fatalf("active %d ongoing %d upcoming %v", d.ActiveClasses, d.OngoingTasks, got)
			}
			for i := range got {
				if got[i] != c.upcoming[i] {
					t.Fatalf("upcoming %v, want %v", got, c.upcoming)
				}
			}
			if d.RecentChats == nil || d.Literacy == nil || d.Literacy.State != TestNotStarted {
				t.Fatalf("chats %v literacy %+v", d.RecentChats, d.Literacy)
			}
		})
	}
}

// The literacy tile hides the score until it is final (D-019).
func TestStudentDashboardLiteracy(t *testing.T) {
	cases := []struct {
		name      string
		bank      func() []model.LiteracyQuestion
		submit    bool
		state     string
		wantTotal bool
	}{
		{"not taken", bank, false, TestNotStarted, false},
		{"submitted with an essay: grading", bank, true, TestSubmitted, false},
		{"submitted, choices only: final", func() []model.LiteracyQuestion { return bank()[1:] }, true, TestSubmitted, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lit := newFakeTest()
			lit.questions = c.bank()
			ts := newTestService(lit)
			u := testStudent()
			if c.submit {
				_, err := ts.Start(context.Background(), u)
				must(t, err)
				_, err = ts.Submit(context.Background(), u)
				must(t, err)
			}
			s := NewStudentDashboardService(&fakeStudentDashboard{}, ts)
			s.now = func() time.Time { return clock }
			d, err := s.Dashboard(context.Background(), u)
			must(t, err)
			if d.Literacy.State != c.state {
				t.Fatalf("state %s", d.Literacy.State)
			}
			hasTotal := d.Literacy.Result != nil && d.Literacy.Result.Total != nil
			if hasTotal != c.wantTotal {
				t.Fatalf("total shown = %v, want %v", hasTotal, c.wantTotal)
			}
		})
	}
}
