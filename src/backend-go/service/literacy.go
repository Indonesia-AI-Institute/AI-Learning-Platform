package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

// Messages the literacy routes answer with (PRD p.17, D-013).
const (
	MsgRevisionReason = "Enter a reason of 10 to 500 characters."
	MsgNotEssay       = "Only essay grades can be revised."
	MsgNotTeacher     = "Only active teachers can be graders."
	MsgNoAIGrade      = "There is no AI grade to restore."
	MsgNotRevised     = "This grade has not been revised."
	msgNoAttempt      = "Literacy test attempt not found"
	msgNoAnswer       = "Answer not found"
	msgNotGrader      = "You do not have permission to access this resource."
)

// MsgRevisionScore is the score error for an essay worth max points.
func MsgRevisionScore(max int) string {
	return fmt.Sprintf("Enter a whole number from 0 to %d.", max)
}

// IsRevisionInputError reports a refused revision the routes answer 422.
func IsRevisionInputError(msg string) bool {
	return msg == MsgRevisionReason || msg == MsgNotEssay || msg == MsgNotTeacher ||
		strings.HasPrefix(msg, "Enter a whole number from 0 to ")
}

// Results scopes (the class filter's special values).
const (
	LiteracyScopeMine = "mine"
	LiteracyScopeAll  = "all"
)

// LiteracyService is the teacher and admin side of the literacy test:
// results, the attempt page, grade revisions and the graders (AS-6, A-8).
type LiteracyService struct {
	events.Hook
	repo repository.LiteracyRepository
	now  func() time.Time
}

func NewLiteracyService(repo repository.LiteracyRepository) *LiteracyService {
	return &LiteracyService{repo: repo, now: time.Now}
}

// CanGrade is whether the user may open attempts and revise grades: every
// admin, and the teachers an admin made graders (PRD p.6, AS-6).
func (s *LiteracyService) CanGrade(ctx context.Context, u *model.User) (bool, error) {
	switch u.Role {
	case model.RoleAdmin:
		return true, nil
	case model.RoleTeacher:
		return s.repo.IsGrader(ctx, u.ID)
	}
	return false, nil
}

type LiteracyResultsQuery struct {
	// Class is "mine", "all" or a class ID; "" is the role's default.
	Class  string
	Search string
	Status string
	Skip   int
	Limit  int
}

type LiteracyResults struct {
	CanGrade bool
	// Class is the class filter actually applied.
	Class   string
	Tiles   repository.LiteracyTiles
	Classes []repository.LiteracyClassOption
	Items   []repository.LiteracyResultRow
	Total   int64
}

// Results lists submitted attempts. A non-grader teacher sees only students
// in classes they own; graders and admins see every student and may pick
// any class (D-013 = A, AS-6). Teachers start on their own classes.
func (s *LiteracyService) Results(ctx context.Context, u *model.User, q LiteracyResultsQuery) (*LiteracyResults, error) {
	canGrade, err := s.CanGrade(ctx, u)
	if err != nil {
		return nil, err
	}
	var owner *uuid.UUID
	if !canGrade {
		owner = &u.ID
	}
	classes, err := s.repo.ClassOptions(ctx, owner)
	if err != nil {
		return nil, err
	}
	class := q.Class
	if class == "" {
		class = LiteracyScopeMine
		if u.Role == model.RoleAdmin {
			class = LiteracyScopeAll
		}
	}
	var scope repository.LiteracyScope
	switch class {
	case LiteracyScopeMine:
		id := u.ID
		scope.OwnerID = &id
	case LiteracyScopeAll:
		if !canGrade {
			return nil, permissionErr(msgNotGrader)
		}
	default:
		id, err := uuid.Parse(class)
		if err != nil {
			return nil, valueErr(msgNoClass)
		}
		found := false
		for _, c := range classes {
			found = found || c.ID == id
		}
		if !found {
			return nil, valueErr(msgNoClass)
		}
		scope.ClassID = &id
	}
	tiles, err := s.repo.Tiles(ctx, scope)
	if err != nil {
		return nil, err
	}
	items, total, err := s.repo.Results(ctx, repository.LiteracyResultFilter{
		Scope: scope, Search: strings.TrimSpace(q.Search), Status: q.Status, Skip: q.Skip, Limit: q.Limit,
	})
	if err != nil {
		return nil, err
	}
	return &LiteracyResults{CanGrade: canGrade, Class: class, Tiles: tiles, Classes: classes, Items: items, Total: total}, nil
}

// Attempt is one submitted attempt for the attempt page: graders and
// admins only, for any student (AS-6).
func (s *LiteracyService) Attempt(ctx context.Context, u *model.User, id uuid.UUID) (*repository.LiteracyAttemptDetail, error) {
	if err := s.requireGrader(ctx, u); err != nil {
		return nil, err
	}
	d, err := s.repo.Attempt(ctx, id)
	if err != nil {
		return nil, err
	}
	if d == nil || d.Attempt.Status != model.AttemptSubmitted || d.Student.IsDeleted {
		return nil, valueErr(msgNoAttempt)
	}
	return d, nil
}

// MsgNoAccess is the PRD's no-permission text (p.35).
const MsgNoAccess = "You don't have access to this page."

// View is the attempt page. Graders and admins read any student's attempt
// and may revise it; a teacher who is not a grader reads, without
// revising, the attempt of a student enrolled in one of their own classes
// (PRD T-5, G-4; D-037 A, WP-13). Anyone else is refused.
func (s *LiteracyService) View(ctx context.Context, u *model.User, id uuid.UUID) (*repository.LiteracyAttemptDetail, bool, error) {
	canGrade, err := s.CanGrade(ctx, u)
	if err != nil {
		return nil, false, err
	}
	if canGrade {
		d, err := s.Attempt(ctx, u, id)
		return d, true, err
	}
	if u.Role != model.RoleTeacher {
		return nil, false, permissionErr(MsgNoAccess)
	}
	d, err := s.repo.Attempt(ctx, id)
	if err != nil {
		return nil, false, err
	}
	if d == nil || d.Attempt.Status != model.AttemptSubmitted || d.Student.IsDeleted {
		return nil, false, valueErr(msgNoAttempt)
	}
	owner := u.ID
	ok, err := s.repo.InScope(ctx, repository.LiteracyScope{OwnerID: &owner}, d.Attempt.StudentID)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return nil, false, permissionErr(MsgNoAccess)
	}
	return d, false, nil
}

func (s *LiteracyService) requireGrader(ctx context.Context, u *model.User) error {
	ok, err := s.CanGrade(ctx, u)
	if err != nil {
		return err
	}
	if !ok {
		return permissionErr(msgNotGrader)
	}
	return nil
}

// Revise replaces an essay's grade with a grader's score and reason (PRD
// p.17): a whole number from 0 to the question's maximum, and a reason of
// 10 to 500 characters. It may revise a Pending or Failed essay too: the
// grader has the final say. The attempt's total is recomputed.
func (s *LiteracyService) Revise(ctx context.Context, u *model.User, attemptID, answerID uuid.UUID,
	score int, reason string) (*repository.LiteracyAttemptDetail, error) {
	if err := s.requireGrader(ctx, u); err != nil {
		return nil, err
	}
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < 10 || n > 500 {
		return nil, valueErr(MsgRevisionReason)
	}
	var from *int
	err := s.repo.UpdateAnswer(ctx, attemptID, answerID, func(a *model.LiteracyAttempt, ans *model.LiteracyAnswer) error {
		if a.Status != model.AttemptSubmitted {
			return valueErr(msgNoAttempt)
		}
		if ans.QType != model.LiteracyEssay {
			return valueErr(MsgNotEssay)
		}
		if score < 0 || score > ans.QMaxScore {
			return valueErr(MsgRevisionScore(ans.QMaxScore))
		}
		// from_score is the score the grader saw: an earlier revision, or
		// the AI's (none while Pending or Failed).
		from = ans.AIScore
		if ans.RevisedScore != nil {
			from = ans.RevisedScore
		}
		now := s.now().UTC()
		st := model.EssayRevised
		by := u.ID
		ans.GradingStatus, ans.RevisedScore, ans.RevisionReason = &st, &score, &reason
		ans.RevisedBy, ans.RevisedAt = &by, &now
		return nil
	})
	if err := updateError(err); err != nil {
		return nil, err
	}
	p := events.Props{"to_score": score}
	if from != nil {
		p["from_score"] = *from
	}
	s.Emit(ctx, events.Event{Name: events.EssayRevised, Properties: p})
	return s.Attempt(ctx, u, attemptID)
}

// Restore removes a revision and puts the AI grade back. It needs an AI
// grade to go back to.
func (s *LiteracyService) Restore(ctx context.Context, u *model.User, attemptID, answerID uuid.UUID) (*repository.LiteracyAttemptDetail, error) {
	if err := s.requireGrader(ctx, u); err != nil {
		return nil, err
	}
	err := s.repo.UpdateAnswer(ctx, attemptID, answerID, func(a *model.LiteracyAttempt, ans *model.LiteracyAnswer) error {
		if a.Status != model.AttemptSubmitted {
			return valueErr(msgNoAttempt)
		}
		if ans.QType != model.LiteracyEssay {
			return valueErr(MsgNotEssay)
		}
		if ans.RevisedScore == nil {
			return conflictErr(MsgNotRevised)
		}
		if ans.AIScore == nil {
			return conflictErr(MsgNoAIGrade)
		}
		st := model.EssayAIGraded
		ans.GradingStatus = &st
		ans.RevisedScore, ans.RevisionReason, ans.RevisedBy, ans.RevisedAt = nil, nil, nil, nil
		return nil
	})
	if err := updateError(err); err != nil {
		return nil, err
	}
	return s.Attempt(ctx, u, attemptID)
}

func updateError(err error) error {
	switch {
	case errors.Is(err, repository.ErrAttemptNotFound):
		return valueErr(msgNoAttempt)
	case errors.Is(err, repository.ErrAnswerNotFound):
		return valueErr(msgNoAnswer)
	}
	return err
}

func (s *LiteracyService) Graders(ctx context.Context) ([]repository.LiteracyGraderRow, error) {
	return s.repo.Graders(ctx)
}

// SetGraders makes ids the graders (A-8). Every one must be an active
// teacher.
func (s *LiteracyService) SetGraders(ctx context.Context, admin *model.User, ids []uuid.UUID) ([]repository.LiteracyGraderRow, error) {
	seen := map[uuid.UUID]bool{}
	var uniq []uuid.UUID
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	teachers, err := s.repo.Teachers(ctx, uniq)
	if err != nil {
		return nil, err
	}
	for _, id := range uniq {
		if !teachers[id] {
			return nil, valueErr(MsgNotTeacher)
		}
	}
	if err := s.repo.SetGraders(ctx, uniq, admin.ID); err != nil {
		return nil, err
	}
	return s.repo.Graders(ctx)
}
