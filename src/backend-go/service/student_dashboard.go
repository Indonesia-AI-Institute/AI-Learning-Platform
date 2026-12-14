package service

import (
	"context"
	"time"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

// StudentDashboardService builds the student Dashboard (D-019 = A; not in
// the PRD): the student's Active classes, the tasks they are working on,
// their literacy result, upcoming tasks and recent chats.
type StudentDashboardService struct {
	repo     repository.StudentDashboardRepository
	literacy *LiteracyTestService
	now      func() time.Time
}

func NewStudentDashboardService(repo repository.StudentDashboardRepository, literacy *LiteracyTestService) *StudentDashboardService {
	return &StudentDashboardService{repo: repo, literacy: literacy, now: time.Now}
}

type StudentDashboard struct {
	ActiveClasses int
	// OngoingTasks counts active tasks of Active classes the student has
	// started a chat on. Completion (S-6, WP-3) will take finished ones out.
	OngoingTasks int
	// Literacy is the student's test as the test page shows it.
	Literacy *TestView
	// UpcomingTasks are due today or later in Active classes, soonest first.
	UpcomingTasks []repository.StudentTaskRow
	RecentChats   []repository.StudentChatRow
}

func (s *StudentDashboardService) Dashboard(ctx context.Context, u *model.User) (*StudentDashboard, error) {
	now := s.now()
	classes, err := s.repo.Classes(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	d := &StudentDashboard{UpcomingTasks: []repository.StudentTaskRow{}}
	active := map[string]bool{}
	for _, c := range classes {
		if model.ClassState(c.StartDate, c.EndDate, now) == model.ClassActive {
			d.ActiveClasses++
			active[c.ID.String()] = true
		}
	}
	tasks, err := s.repo.Tasks(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	today := model.SchoolDay(now)
	for _, t := range tasks {
		if !active[t.ClassID.String()] {
			continue
		}
		if t.Started {
			d.OngoingTasks++
		}
		// The repository sorts by due date, so the first five kept are the
		// soonest.
		if t.DueDate != nil && !model.SchoolDay(*t.DueDate).Before(today) && len(d.UpcomingTasks) < dashboardListSize {
			d.UpcomingTasks = append(d.UpcomingTasks, t)
		}
	}
	if d.RecentChats, err = s.repo.RecentChats(ctx, u.ID, dashboardListSize); err != nil {
		return nil, err
	}
	if d.RecentChats == nil {
		d.RecentChats = []repository.StudentChatRow{}
	}
	if d.Literacy, err = s.literacy.Test(ctx, u); err != nil {
		return nil, err
	}
	return d, nil
}
