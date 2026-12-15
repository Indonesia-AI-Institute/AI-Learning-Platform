package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// LiteracyScope is whose submitted attempts a list covers: students
// enrolled in a class owned by OwnerID, or in ClassID, or (both nil) every
// student.
type LiteracyScope struct {
	OwnerID *uuid.UUID
	ClassID *uuid.UUID
}

type LiteracyResultFilter struct {
	Scope LiteracyScope
	// Search matches the student's name or ID number.
	Search string
	// Status is a model.Review* value, or "" for any.
	Status      string
	Skip, Limit int
}

// LiteracyResultRow is one submitted attempt with its essays' status
// counts, from which the review status is derived.
type LiteracyResultRow struct {
	AttemptID   uuid.UUID
	StudentID   uuid.UUID
	FullName    string
	IDNumber    *string
	MCScore     int `gorm:"column:mc_score"`
	MCMax       int `gorm:"column:mc_max"`
	EssayScore  int
	EssayMax    int
	IsFinal     bool
	SubmittedAt time.Time
	Failed      int64
	Pending     int64
	Revised     int64
}

// ReviewStatus is the row's model.Review* status.
func (r *LiteracyResultRow) ReviewStatus() string {
	var st []string
	if r.Failed > 0 {
		st = append(st, model.EssayFailed)
	}
	if r.Pending > 0 {
		st = append(st, model.EssayPending)
	}
	if r.Revised > 0 {
		st = append(st, model.EssayRevised)
	}
	return model.ReviewStatus(st)
}

type LiteracyTiles struct {
	Submitted    int64
	NeedsGrading int64
	Students     int64
}

// LiteracyClassOption is a class for the results page's class filter.
type LiteracyClassOption struct {
	ID       uuid.UUID
	Name     string
	Students int64
}

type LiteracyGraderRow struct {
	UserID   uuid.UUID
	FullName string
	Email    string
	AddedAt  time.Time
}

// LiteracyAttemptDetail is an attempt with its answers, its student, the
// classes the student is in and the names of whoever revised a grade.
type LiteracyAttemptDetail struct {
	Attempt     model.LiteracyAttempt
	Student     model.User
	ClassNames  []string
	Answers     []model.LiteracyAnswer
	RevisedName map[uuid.UUID]string
}

// ErrAttemptNotFound and ErrAnswerNotFound are returned by UpdateAnswer.
var (
	ErrAttemptNotFound = errors.New("literacy attempt not found")
	ErrAnswerNotFound  = errors.New("literacy answer not found")
)

type LiteracyRepository interface {
	IsGrader(ctx context.Context, userID uuid.UUID) (bool, error)
	Graders(ctx context.Context) ([]LiteracyGraderRow, error)
	// Teachers returns which of ids are active, undeleted teachers.
	Teachers(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error)
	// SetGraders makes ids the whole set of graders, in one transaction.
	SetGraders(ctx context.Context, ids []uuid.UUID, by uuid.UUID) error

	Results(ctx context.Context, f LiteracyResultFilter) ([]LiteracyResultRow, int64, error)
	Tiles(ctx context.Context, scope LiteracyScope) (LiteracyTiles, error)
	// ClassOptions lists the classes owned by owner, or every class (nil),
	// with their student counts, by name.
	ClassOptions(ctx context.Context, owner *uuid.UUID) ([]LiteracyClassOption, error)
	// InScope reports whether the student is in the scope (owner or class).
	InScope(ctx context.Context, scope LiteracyScope, studentID uuid.UUID) (bool, error)

	Attempt(ctx context.Context, id uuid.UUID) (*LiteracyAttemptDetail, error)
	// UpdateAnswer locks the attempt, applies change to one of its answers,
	// saves it and recomputes the attempt's score, in one transaction.
	UpdateAnswer(ctx context.Context, attemptID, answerID uuid.UUID,
		change func(a *model.LiteracyAttempt, ans *model.LiteracyAnswer) error) error
}

type literacyRepository struct{ db *gorm.DB }

func NewLiteracyRepository(db *gorm.DB) LiteracyRepository { return &literacyRepository{db: db} }

func (r *literacyRepository) IsGrader(ctx context.Context, userID uuid.UUID) (bool, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&model.LiteracyGrader{}).Where("user_id = ?", userID).Count(&n).Error
	return n > 0, err
}

func (r *literacyRepository) Graders(ctx context.Context) ([]LiteracyGraderRow, error) {
	var out []LiteracyGraderRow
	err := r.db.WithContext(ctx).Table("literacy_graders AS g").
		Select("g.user_id, u.full_name, u.email, g.added_at").
		Joins("JOIN users u ON u.id = g.user_id").
		Where("NOT u.is_deleted").
		Order("u.full_name ASC, g.user_id").Scan(&out).Error
	return out, err
}

func (r *literacyRepository) Teachers(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	var found []uuid.UUID
	err := r.db.WithContext(ctx).Model(&model.User{}).
		Where("id IN ? AND role = ? AND status = ? AND NOT is_deleted", ids, model.RoleTeacher, model.StatusActive).
		Pluck("id", &found).Error
	for _, id := range found {
		out[id] = true
	}
	return out, err
}

func (r *literacyRepository) SetGraders(ctx context.Context, ids []uuid.UUID, by uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		del := tx.Where("1 = 1")
		if len(ids) > 0 {
			del = tx.Where("user_id NOT IN ?", ids)
		}
		if err := del.Delete(&model.LiteracyGrader{}).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		now := time.Now().UTC()
		rows := make([]model.LiteracyGrader, len(ids))
		for i, id := range ids {
			rows[i] = model.LiteracyGrader{UserID: id, AddedBy: &by, AddedAt: now}
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
	})
}

// scoped is the submitted attempts in scope, of undeleted students, with
// each attempt's essay status counts as g.failed, g.pending, g.revised.
func (r *literacyRepository) scoped(ctx context.Context, s LiteracyScope) *gorm.DB {
	q := r.db.WithContext(ctx).Table("literacy_attempts AS a").
		Joins("JOIN users u ON u.id = a.student_id AND NOT u.is_deleted").
		Joins(`LEFT JOIN LATERAL (SELECT
				count(*) FILTER (WHERE x.grading_status = 'FAILED') AS failed,
				count(*) FILTER (WHERE x.q_type = 'ESSAY' AND COALESCE(x.grading_status, 'PENDING') = 'PENDING') AS pending,
				count(*) FILTER (WHERE x.grading_status = 'REVISED') AS revised
			FROM literacy_answers x WHERE x.attempt_id = a.id) g ON true`).
		Where("a.status = ?", model.AttemptSubmitted)
	switch {
	case s.ClassID != nil:
		q = q.Where("EXISTS (SELECT 1 FROM enrollments e WHERE e.student_id = a.student_id AND e.class_id = ?)", *s.ClassID)
	case s.OwnerID != nil:
		q = q.Where(`EXISTS (SELECT 1 FROM enrollments e JOIN classes c ON c.id = e.class_id
			WHERE e.student_id = a.student_id AND c.owner_id = ?)`, *s.OwnerID)
	}
	return q
}

func statusWhere(q *gorm.DB, status string) *gorm.DB {
	switch status {
	case model.ReviewNeedsManual:
		return q.Where("g.failed > 0")
	case model.ReviewGrading:
		return q.Where("g.failed = 0 AND g.pending > 0")
	case model.ReviewRevised:
		return q.Where("g.failed = 0 AND g.pending = 0 AND g.revised > 0")
	case model.ReviewAIGraded:
		return q.Where("g.failed = 0 AND g.pending = 0 AND g.revised = 0")
	}
	return q
}

func (r *literacyRepository) Results(ctx context.Context, f LiteracyResultFilter) ([]LiteracyResultRow, int64, error) {
	// Built twice: a gorm chain that has run Count must not be reused.
	build := func() *gorm.DB {
		q := r.scoped(ctx, f.Scope)
		if f.Search != "" {
			like := "%" + escapeLike(f.Search) + "%"
			q = q.Where("(u.full_name ILIKE ? OR u.id_number ILIKE ?)", like, like)
		}
		return statusWhere(q, f.Status)
	}
	var total int64
	if err := build().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var out []LiteracyResultRow
	err := page(build().Select(`a.id AS attempt_id, a.student_id, u.full_name, u.id_number,
			a.mc_score, a.mc_max, a.essay_score, a.essay_max, a.is_final, a.submitted_at,
			g.failed, g.pending, g.revised`).
		Order("a.submitted_at DESC, a.id"), f.Skip, f.Limit).Scan(&out).Error
	return out, total, err
}

func (r *literacyRepository) Tiles(ctx context.Context, s LiteracyScope) (LiteracyTiles, error) {
	var t LiteracyTiles
	if err := r.scoped(ctx, s).Count(&t.Submitted).Error; err != nil {
		return t, err
	}
	if err := r.scoped(ctx, s).Where("g.failed > 0 OR g.pending > 0").Count(&t.NeedsGrading).Error; err != nil {
		return t, err
	}
	q := r.db.WithContext(ctx).Table("users AS u").
		Where("u.role = ? AND NOT u.is_deleted", model.RoleStudent)
	switch {
	case s.ClassID != nil:
		q = q.Where("EXISTS (SELECT 1 FROM enrollments e WHERE e.student_id = u.id AND e.class_id = ?)", *s.ClassID)
	case s.OwnerID != nil:
		q = q.Where(`EXISTS (SELECT 1 FROM enrollments e JOIN classes c ON c.id = e.class_id
			WHERE e.student_id = u.id AND c.owner_id = ?)`, *s.OwnerID)
	}
	err := q.Count(&t.Students).Error
	return t, err
}

func (r *literacyRepository) ClassOptions(ctx context.Context, owner *uuid.UUID) ([]LiteracyClassOption, error) {
	q := r.db.WithContext(ctx).Table("classes AS c").
		Select(`c.id, c.name, count(DISTINCT u.id) AS students`).
		Joins("LEFT JOIN enrollments e ON e.class_id = c.id").
		Joins("LEFT JOIN users u ON u.id = e.student_id AND NOT u.is_deleted").
		Group("c.id, c.name").Order("c.name ASC, c.id")
	if owner != nil {
		q = q.Where("c.owner_id = ?", *owner)
	}
	var out []LiteracyClassOption
	err := q.Scan(&out).Error
	return out, err
}

func (r *literacyRepository) InScope(ctx context.Context, s LiteracyScope, studentID uuid.UUID) (bool, error) {
	var n int64
	q := r.db.WithContext(ctx).Table("enrollments AS e").Where("e.student_id = ?", studentID)
	switch {
	case s.ClassID != nil:
		q = q.Where("e.class_id = ?", *s.ClassID)
	case s.OwnerID != nil:
		q = q.Joins("JOIN classes c ON c.id = e.class_id").Where("c.owner_id = ?", *s.OwnerID)
	default:
		return true, nil
	}
	err := q.Count(&n).Error
	return n > 0, err
}

func (r *literacyRepository) Attempt(ctx context.Context, id uuid.UUID) (*LiteracyAttemptDetail, error) {
	db := r.db.WithContext(ctx)
	a, err := findOne[model.LiteracyAttempt](db.Where("id = ?", id))
	if err != nil || a == nil {
		return nil, err
	}
	d := &LiteracyAttemptDetail{Attempt: *a, RevisedName: map[uuid.UUID]string{}}
	u, err := findOne[model.User](db.Where("id = ?", a.StudentID))
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, nil
	}
	d.Student = *u
	if err := db.Table("enrollments AS e").Joins("JOIN classes c ON c.id = e.class_id").
		Where("e.student_id = ?", a.StudentID).Order("c.name ASC").
		Pluck("c.name", &d.ClassNames).Error; err != nil {
		return nil, err
	}
	if err := db.Where("attempt_id = ?", id).Order("position ASC").Find(&d.Answers).Error; err != nil {
		return nil, err
	}
	var by []uuid.UUID
	for _, ans := range d.Answers {
		if ans.RevisedBy != nil {
			by = append(by, *ans.RevisedBy)
		}
	}
	if len(by) > 0 {
		var users []model.User
		if err := db.Where("id IN ?", by).Find(&users).Error; err != nil {
			return nil, err
		}
		for _, u := range users {
			d.RevisedName[u.ID] = u.FullName
		}
	}
	return d, nil
}

func (r *literacyRepository) UpdateAnswer(ctx context.Context, attemptID, answerID uuid.UUID,
	change func(a *model.LiteracyAttempt, ans *model.LiteracyAnswer) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var a model.LiteracyAttempt
		res := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", attemptID).Limit(1).Find(&a)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrAttemptNotFound
		}
		var answers []model.LiteracyAnswer
		if err := tx.Where("attempt_id = ?", attemptID).Order("position ASC").Find(&answers).Error; err != nil {
			return err
		}
		idx := -1
		for i := range answers {
			if answers[i].ID == answerID {
				idx = i
			}
		}
		if idx < 0 {
			return ErrAnswerNotFound
		}
		if err := change(&a, &answers[idx]); err != nil {
			return err
		}
		now := time.Now().UTC()
		ans := answers[idx]
		if err := tx.Model(&model.LiteracyAnswer{}).Where("id = ?", ans.ID).Updates(map[string]any{
			"grading_status": ans.GradingStatus, "revised_score": ans.RevisedScore,
			"revision_reason": ans.RevisionReason, "revised_by": ans.RevisedBy,
			"revised_at": ans.RevisedAt, "updated_at": now,
			// The grade_essay job saves its grade through here too (WP-7).
			"ai_score": ans.AIScore, "ai_feedback": ans.AIFeedback, "ai_prompt_version": ans.AIPromptVersion,
			"ai_graded_at": ans.AIGradedAt, "ai_model": ans.AIModel, "ai_error": ans.AIError,
		}).Error; err != nil {
			return err
		}
		s := model.ScoreAnswers(answers)
		fields := map[string]any{
			"mc_score": s.MC, "mc_max": s.MCMax, "essay_score": s.Essay, "essay_max": s.EssayMax,
			"is_final": s.Final, "updated_at": now, "final_at": nil,
		}
		if s.Final {
			fields["final_at"] = now
			if a.IsFinal && a.FinalAt != nil {
				fields["final_at"] = *a.FinalAt
			}
		}
		return tx.Model(&model.LiteracyAttempt{}).Where("id = ?", a.ID).Updates(fields).Error
	})
}
