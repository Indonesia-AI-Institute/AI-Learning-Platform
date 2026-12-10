package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

type fakeDashboard struct {
	classes []repository.DashboardClassRow
	avg     *float64
	n       int64
	owners  []*uuid.UUID
	since   time.Time
}

func (f *fakeDashboard) Classes(_ context.Context, owner *uuid.UUID) ([]repository.DashboardClassRow, error) {
	f.owners = append(f.owners, owner)
	return f.classes, nil
}
func (f *fakeDashboard) Students(context.Context, *uuid.UUID) (int64, error) { return 7, nil }
func (f *fakeDashboard) ChatsSince(_ context.Context, _ *uuid.UUID, since time.Time) (int64, error) {
	f.since = since
	return 2, nil
}
func (f *fakeDashboard) RecentChats(context.Context, *uuid.UUID, int) ([]repository.DashboardChatRow, error) {
	return nil, nil
}
func (f *fakeDashboard) LiteracyAverage(context.Context, *uuid.UUID) (*float64, int64, error) {
	return f.avg, f.n, nil
}

// "Today" for Chats today turns at midnight in Asia/Jakarta (Go rule 8).
func TestStartOfSchoolDay(t *testing.T) {
	for _, tc := range []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{"already the next day in Jakarta", time.Date(2026, 12, 8, 23, 30, 0, 0, time.UTC),
			time.Date(2026, 12, 8, 17, 0, 0, 0, time.UTC)}, // 9 Dec 00:00 WIB
		{"mid-morning", time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC), time.Date(2026, 12, 8, 17, 0, 0, 0, time.UTC)},
		{"just before midnight in Jakarta", time.Date(2026, 12, 9, 16, 59, 0, 0, time.UTC),
			time.Date(2026, 12, 8, 17, 0, 0, 0, time.UTC)},
		{"midnight in Jakarta", time.Date(2026, 12, 9, 17, 0, 0, 0, time.UTC), time.Date(2026, 12, 9, 17, 0, 0, 0, time.UTC)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := StartOfSchoolDay(tc.now); !got.Equal(tc.want) {
				t.Errorf("got %v, want %v", got.UTC(), tc.want)
			}
		})
	}
}

func dashboardClasses(n, upcoming int) []repository.DashboardClassRow {
	var out []repository.DashboardClassRow
	for i := 0; i < n; i++ {
		start := day("2026-12-01")
		if i < upcoming {
			start = day("2026-12-20")
		}
		out = append(out, repository.DashboardClassRow{ID: uuid.New(), StartDate: start, EndDate: day("2027-01-31")})
	}
	return out
}

func TestTeacherDashboard(t *testing.T) {
	now := time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC)
	avg := 70.5
	tchr := teacher()
	for _, tc := range []struct {
		name        string
		user        *model.User
		classes     []repository.DashboardClassRow
		avg         *float64
		n           int64
		wantByState map[string]int
		wantTop     int
		wantAvg     *int
		wantScoped  bool
	}{
		{"a teacher with seven classes: top five, newest first", tchr, dashboardClasses(7, 1), &avg, 3,
			map[string]int{model.ClassActive: 6, model.ClassUpcoming: 1}, 5, iptr(71), true},
		{"no final literacy score: no average, not 0", tchr, dashboardClasses(2, 0), nil, 0,
			map[string]int{model.ClassActive: 2}, 2, nil, true},
		{"no classes", tchr, nil, nil, 0, map[string]int{}, 0, nil, true},
		{"an admin sees every class", admin, dashboardClasses(1, 0), &avg, 1,
			map[string]int{model.ClassActive: 1}, 1, iptr(71), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeDashboard{classes: tc.classes, avg: tc.avg, n: tc.n}
			svc := NewTeacherDashboardService(f)
			svc.now = func() time.Time { return now }
			d, err := svc.Dashboard(context.Background(), tc.user)
			if err != nil {
				t.Fatal(err)
			}
			if d.Classes != len(tc.classes) || len(d.ByState) != len(tc.wantByState) || len(d.TopClasses) != tc.wantTop {
				t.Errorf("classes: %+v", d)
			}
			for st, n := range tc.wantByState {
				if d.ByState[st] != n {
					t.Errorf("ByState[%s] = %d, want %d", st, d.ByState[st], n)
				}
			}
			if len(tc.classes) > 0 && tc.wantTop > 0 && d.TopClasses[0].State != model.ClassState(tc.classes[0].StartDate, tc.classes[0].EndDate, now) {
				t.Errorf("top class state: %+v", d.TopClasses[0])
			}
			if (d.LiteracyAverage == nil) != (tc.wantAvg == nil) || d.LiteracyAverage != nil && *d.LiteracyAverage != *tc.wantAvg ||
				d.LiteracyCount != tc.n {
				t.Errorf("literacy: %v of %d", d.LiteracyAverage, d.LiteracyCount)
			}
			if d.Students != 7 || d.ChatsToday != 2 || !f.since.Equal(StartOfSchoolDay(now)) {
				t.Errorf("tiles: %+v, chats since %v", d, f.since)
			}
			scoped := f.owners[0] != nil && *f.owners[0] == tc.user.ID
			if scoped != tc.wantScoped || !tc.wantScoped && f.owners[0] != nil {
				t.Errorf("scope: %v", f.owners[0])
			}
		})
	}
}
