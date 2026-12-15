package service

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// adminPanelSize is how many rows each admin Dashboard panel lists.
const adminPanelSize = 4

// activityDays is the Activity card's window: the last 7 school days,
// today included (PRD DASH).
const activityDays = 7

// AdminDashboardService builds the admin Dashboard (PRD A-1, DASH; D-021):
// the PRD's cards, with null for the figures whose data does not exist
// yet, and the design's Pending registrations and Recent literacy attempts
// panels.
type AdminDashboardService struct {
	users repository.UserRepository
	repo  repository.AdminInsightsRepository
	now   func() time.Time
}

func NewAdminDashboardService(users repository.UserRepository, repo repository.AdminInsightsRepository) *AdminDashboardService {
	return &AdminDashboardService{users: users, repo: repo, now: time.Now}
}

func (s *AdminDashboardService) Dashboard(ctx context.Context) (*model.AdminDashboard, error) {
	now := s.now()
	d := &model.AdminDashboard{
		PendingRegistrations: []model.UserResponse{},
		RecentAttempts:       []model.AdminRecentAttempt{},
	}

	counts, err := s.users.CountByRoleAndStatus(ctx)
	if err != nil {
		return nil, err
	}
	d.People = people(counts)
	d.NeedsAttention.PendingRegistrations = d.People.Pending

	dates, err := s.repo.ClassDates(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range dates {
		switch model.ClassState(c.StartDate, c.EndDate, now) {
		case model.ClassActive:
			d.Classes.Active++
		case model.ClassUpcoming:
			d.Classes.Upcoming++
		case model.ClassEnded:
			d.Classes.Ended++
		}
	}

	since := StartOfSchoolDay(now).AddDate(0, 0, -(activityDays - 1))
	if d.Activity.ChatsStarted, err = s.repo.ChatsSince(ctx, since); err != nil {
		return nil, err
	}
	if d.NeedsAttention.AttemptsWaitingGrading, err = s.repo.AttemptsWaitingGrading(ctx); err != nil {
		return nil, err
	}

	unreachable, err := s.repo.UnreachableProviders(ctx)
	if err != nil {
		return nil, err
	}
	d.NeedsAttention.UnreachableProviders = &unreachable
	failing, err := s.repo.FailingClassifications(ctx)
	if err != nil {
		return nil, err
	}
	d.NeedsAttention.FailingClassificationJobs = &failing

	pendingStatus := model.StatusPending
	pending, err := s.users.List(ctx, repository.UserFilter{Status: &pendingStatus}, 0, adminPanelSize)
	if err != nil {
		return nil, err
	}
	for i := range pending {
		d.PendingRegistrations = append(d.PendingRegistrations, model.NewUserResponse(&pending[i]))
	}

	attempts, err := s.repo.RecentAttempts(ctx, adminPanelSize)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(attempts))
	for i, a := range attempts {
		ids[i] = a.StudentID
	}
	names, err := s.repo.ClassNames(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, a := range attempts {
		row := model.AdminRecentAttempt{
			AttemptID: a.AttemptID, StudentID: a.StudentID, StudentName: a.StudentName,
			ClassNames: names[a.StudentID], MaxScore: a.MCMax + a.EssayMax, IsFinal: a.IsFinal,
			SubmittedAt: utils.IsoTime{Time: a.SubmittedAt},
		}
		if row.ClassNames == nil {
			row.ClassNames = []string{}
		}
		if a.IsFinal {
			score := a.MCScore + a.EssayScore
			row.Score = &score
			row.Percent = literacyPercent(score, row.MaxScore)
		}
		d.RecentAttempts = append(d.RecentAttempts, row)
	}
	return d, nil
}

// people is the People card: active accounts by role, and pending
// registrations.
func people(counts []repository.RoleStatusCount) model.AdminPeople {
	var p model.AdminPeople
	for _, c := range counts {
		switch {
		case c.Status == model.StatusPending:
			p.Pending += c.N
		case c.Status != model.StatusActive:
		case c.Role == model.RoleAdmin:
			p.Admins += c.N
		case c.Role == model.RoleTeacher:
			p.Teachers += c.N
		case c.Role == model.RoleStudent:
			p.Students += c.N
		}
	}
	return p
}

// literacyPercent is a score as a whole percentage, as the teacher
// dashboard rounds it; nil when there is no maximum.
func literacyPercent(score, max int) *int {
	if max <= 0 {
		return nil
	}
	v := int(math.Round(float64(score) * 100 / float64(max)))
	return &v
}
