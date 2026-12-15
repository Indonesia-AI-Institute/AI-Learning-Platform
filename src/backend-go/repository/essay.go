package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// EssaySource is what the grade_essay job reads: one answer and its
// attempt.
type EssaySource struct {
	Attempt model.LiteracyAttempt
	Answer  model.LiteracyAnswer
}

// EssayRepository holds the AI grade of each essay answer (PRD p.17, WP-7,
// D-029). A grade is saved through UpdateAnswer, so the attempt's score
// and final flag move with it in one transaction (flow 8).
type EssayRepository interface {
	// Source is the answer with its attempt; nil when either is gone.
	Source(ctx context.Context, answerID uuid.UUID) (*EssaySource, error)
	// MarkQueued notes when the answers were queued for grading.
	MarkQueued(ctx context.Context, answerIDs []uuid.UUID, at time.Time) error
	// Save is LiteracyRepository.UpdateAnswer: it locks the attempt, lets
	// change edit the answer, saves it and recomputes the attempt's score.
	Save(ctx context.Context, attemptID, answerID uuid.UUID,
		change func(a *model.LiteracyAttempt, ans *model.LiteracyAnswer) error) error
	// Stuck is every essay of a submitted attempt still Pending with no AI
	// grade, queued (or, if never queued, submitted) before before. Failed
	// essays are not in it: they wait for a grader (PRD p.17). It only
	// reads.
	Stuck(ctx context.Context, before time.Time) ([]uuid.UUID, error)
}

type essayRepository struct {
	db       *gorm.DB
	literacy *literacyRepository
}

func NewEssayRepository(db *gorm.DB) EssayRepository {
	return &essayRepository{db: db, literacy: &literacyRepository{db: db}}
}

func (r *essayRepository) Source(ctx context.Context, answerID uuid.UUID) (*EssaySource, error) {
	ans, err := findOne[model.LiteracyAnswer](r.db.WithContext(ctx).Where("id = ?", answerID))
	if err != nil || ans == nil {
		return nil, err
	}
	a, err := findOne[model.LiteracyAttempt](r.db.WithContext(ctx).Where("id = ?", ans.AttemptID))
	if err != nil || a == nil {
		return nil, err
	}
	return &EssaySource{Attempt: *a, Answer: *ans}, nil
}

func (r *essayRepository) MarkQueued(ctx context.Context, answerIDs []uuid.UUID, at time.Time) error {
	if len(answerIDs) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Model(&model.LiteracyAnswer{}).Where("id IN ?", answerIDs).
		UpdateColumn("ai_queued_at", at).Error
}

func (r *essayRepository) Save(ctx context.Context, attemptID, answerID uuid.UUID,
	change func(a *model.LiteracyAttempt, ans *model.LiteracyAnswer) error) error {
	return r.literacy.UpdateAnswer(ctx, attemptID, answerID, change)
}

func (r *essayRepository) Stuck(ctx context.Context, before time.Time) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := r.db.WithContext(ctx).Table("literacy_answers AS x").
		Joins("JOIN literacy_attempts a ON a.id = x.attempt_id").
		Where("x.q_type = ? AND a.status = ?", model.LiteracyEssay, model.AttemptSubmitted).
		Where("coalesce(x.grading_status, ?) = ? AND x.ai_graded_at IS NULL", model.EssayPending, model.EssayPending).
		Where("coalesce(x.ai_queued_at, a.submitted_at) < ?", before).
		Order("a.submitted_at ASC, x.position ASC").Pluck("x.id", &ids).Error
	return ids, err
}
