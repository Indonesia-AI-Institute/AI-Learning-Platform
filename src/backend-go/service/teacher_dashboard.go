package service

import (
	"context"
	"math"
	"time"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

// dashboardListSize is how many classes and chats the dashboard lists.
const dashboardListSize = 5

// TeacherDashboardService builds the teacher dashboard (D-013 = A): the
// teacher's classes, students, today's chats and literacy average, with
// the newest classes and chats.
type TeacherDashboardService struct {
	repo repository.TeacherDashboardRepository
	now  func() time.Time
}

func NewTeacherDashboardService(repo repository.TeacherDashboardRepository) *TeacherDashboardService {
	return &TeacherDashboardService{repo: repo, now: time.Now}
}

type DashboardClass struct {
	repository.DashboardClassRow
	State string
}

type TeacherDashboard struct {
	Classes int
	// ByState counts the classes per model.Class* state.
	ByState    map[string]int
	Students   int64
	ChatsToday int64
	// LiteracyAverage is a whole percentage, nil when no student in scope
	// has a final score.
	LiteracyAverage *int
	LiteracyCount   int64
	TopClasses      []DashboardClass
	RecentChats     []repository.DashboardChatRow
}

// StartOfSchoolDay is midnight of t's day in the school's time zone, so
// "today" turns at midnight in Asia/Jakarta (rule 8).
func StartOfSchoolDay(t time.Time) time.Time {
	y, m, d := t.In(model.SchoolZone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, model.SchoolZone)
}

func (s *TeacherDashboardService) Dashboard(ctx context.Context, u *model.User) (*TeacherDashboard, error) {
	owner := u.TeacherScope()
	now := s.now()
	classes, err := s.repo.Classes(ctx, owner)
	if err != nil {
		return nil, err
	}
	d := &TeacherDashboard{Classes: len(classes), ByState: map[string]int{}}
	for i, c := range classes {
		st := model.ClassState(c.StartDate, c.EndDate, now)
		d.ByState[st]++
		if i < dashboardListSize {
			d.TopClasses = append(d.TopClasses, DashboardClass{DashboardClassRow: c, State: st})
		}
	}
	if d.Students, err = s.repo.Students(ctx, owner); err != nil {
		return nil, err
	}
	if d.ChatsToday, err = s.repo.ChatsSince(ctx, owner, StartOfSchoolDay(now)); err != nil {
		return nil, err
	}
	avg, n, err := s.repo.LiteracyAverage(ctx, owner)
	if err != nil {
		return nil, err
	}
	if avg != nil && n > 0 {
		v := int(math.Round(*avg))
		d.LiteracyAverage = &v
	}
	d.LiteracyCount = n
	if d.RecentChats, err = s.repo.RecentChats(ctx, owner, dashboardListSize); err != nil {
		return nil, err
	}
	return d, nil
}
