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

// icapMixDays is the ICAP mix window: the last 30 school days, today
// included (PRD DASH, D-032 Q-1).
const icapMixDays = 30

// schedulerAlertWindow is how recently a job must have run for its failures
// to raise the Scheduler alert, so a removed job cannot alert for ever
// (D-032 Q-3).
const schedulerAlertWindow = 24 * time.Hour

// AdminDashboardService builds the admin Dashboard (PRD A-1, DASH; D-021,
// D-032, D-034): the design's cards (Users, Active classes, Literacy
// attempts, Average score) and panels, which the screen shows (D-034), and
// the PRD's figures (Activity, ICAP mix, Needs attention), which the API
// keeps.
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
	if d.Activity.ChatsCompleted, err = s.repo.ChatsCompletedSince(ctx, since); err != nil {
		return nil, err
	}
	if d.Literacy.Attempts7d, err = s.repo.AttemptsSubmittedSince(ctx, since); err != nil {
		return nil, err
	}
	avg, n, err := s.repo.LiteracyAverage(ctx)
	if err != nil {
		return nil, err
	}
	if avg != nil && n > 0 {
		v := int(math.Round(*avg))
		d.Literacy.AverageScore = &v
	}
	levels, err := s.repo.ICAPLevelsSince(ctx, StartOfSchoolDay(now).AddDate(0, 0, -(icapMixDays-1)))
	if err != nil {
		return nil, err
	}
	d.ICAPMix = icapMix(levels)

	if d.NeedsAttention.AttemptsWaitingGrading, err = s.repo.AttemptsWaitingGrading(ctx); err != nil {
		return nil, err
	}
	if d.NeedsAttention.UnreachableProviders, err = s.repo.UnreachableProviders(ctx); err != nil {
		return nil, err
	}
	if d.NeedsAttention.FailingClassificationJobs, err = s.repo.FailingClassifications(ctx); err != nil {
		return nil, err
	}
	runs, err := s.repo.RecentJobRuns(ctx, now.Add(-schedulerAlertWindow), model.SchedulerAlertAfter)
	if err != nil {
		return nil, err
	}
	for _, statuses := range runs {
		if model.LeadingFailures(statuses) >= model.SchedulerAlertAfter {
			d.NeedsAttention.FailingSchedulerJobs++
		}
	}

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

// people is the Users card: every account not rejected, active accounts
// by role, and pending registrations.
func people(counts []repository.RoleStatusCount) model.AdminPeople {
	var p model.AdminPeople
	for _, c := range counts {
		if c.Status != model.StatusRejected {
			p.Total += c.N
		}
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

// icapMix is the ICAP mix card (D-032 Q-1, Q-2): the classified chats by
// level, chats with no level counted apart, and whole percents that add
// up to 100.
func icapMix(levels map[model.ICAPLevel]int64) model.AdminICAPMix {
	m := model.AdminICAPMix{
		NotClassified: levels[""],
		Levels: model.AdminICAPLevels{
			Interactive:  levels[model.ICAPInteractive],
			Constructive: levels[model.ICAPConstructive],
			Active:       levels[model.ICAPActive],
			Passive:      levels[model.ICAPPassive],
		},
	}
	l := m.Levels
	counts := []int64{l.Interactive, l.Constructive, l.Active, l.Passive}
	for _, n := range counts {
		m.Classified += n
	}
	p := wholePercents(counts)
	m.Percent = model.AdminICAPPercent{Interactive: p[0], Constructive: p[1], Active: p[2], Passive: p[3]}
	return m
}

// wholePercents rounds each count's share to a whole percent by the
// largest remainder, so the percents add up to exactly 100; ties go to the
// earlier count (the higher ICAP level). All zero when there is nothing.
func wholePercents(counts []int64) []int {
	out := make([]int, len(counts))
	var total int64
	for _, n := range counts {
		total += n
	}
	if total == 0 {
		return out
	}
	rest := make([]int64, len(counts))
	given := 0
	for i, n := range counts {
		out[i] = int(n * 100 / total)
		rest[i] = n * 100 % total
		given += out[i]
	}
	for ; given < 100; given++ {
		best := 0
		for i := range rest {
			if rest[i] > rest[best] {
				best = i
			}
		}
		out[best]++
		rest[best] = -1
	}
	return out
}
