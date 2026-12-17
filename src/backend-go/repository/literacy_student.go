package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// ErrNoAttempt is returned by UpdateStudentAttempt when the student has not
// started the test.
var ErrNoAttempt = ErrAttemptNotFound

// LiteracyTestRepository is the student side of the literacy test (S-1,
// A-9, G-1..G-3) and the school setting that gates it (P-0).
type LiteracyTestRepository interface {
	// Gate reads the setting, whether the bank has a live question and
	// whether the student has submitted, in one query. It runs on every
	// student request, so a settings change applies at once (G-3).
	Gate(ctx context.Context, studentID uuid.UUID) (model.LiteracyGate, error)
	Settings(ctx context.Context) (*model.SchoolSettings, error)
	SetRequireLiteracy(ctx context.Context, on bool, by uuid.UUID) error

	// LiveQuestions is the bank without deleted questions, by number.
	LiveQuestions(ctx context.Context) ([]model.LiteracyQuestion, error)
	// StudentAttempt is the student's attempt and its answers by position,
	// or nil.
	StudentAttempt(ctx context.Context, studentID uuid.UUID) (*model.LiteracyAttempt, []model.LiteracyAnswer, error)
	// CreateAttempt inserts the attempt and its answers in one transaction.
	// It inserts nothing and reports false when the student already has an
	// attempt (one per student, A-9).
	CreateAttempt(ctx context.Context, a *model.LiteracyAttempt, answers []model.LiteracyAnswer) (bool, error)
	// UpdateStudentAttempt locks the student's attempt, lets change edit it
	// and its answers, then saves the attempt and the answers change says
	// it touched, in one transaction. ErrNoAttempt when there is none.
	UpdateStudentAttempt(ctx context.Context, studentID uuid.UUID,
		change func(a *model.LiteracyAttempt, answers []model.LiteracyAnswer) ([]int, error)) error
}

type literacyTestRepository struct{ db *gorm.DB }

func NewLiteracyTestRepository(db *gorm.DB) LiteracyTestRepository {
	return &literacyTestRepository{db: db}
}

func (r *literacyTestRepository) Gate(ctx context.Context, studentID uuid.UUID) (model.LiteracyGate, error) {
	var row struct {
		Required  *bool
		Ready     bool
		Submitted bool
	}
	err := r.db.WithContext(ctx).Raw(`SELECT
			(SELECT s.require_literacy_test FROM school_settings s WHERE s.id = 1) AS required,
			EXISTS (SELECT 1 FROM literacy_questions q WHERE NOT q.is_deleted) AS ready,
			EXISTS (SELECT 1 FROM literacy_attempts a WHERE a.student_id = ? AND a.status = ?) AS submitted`,
		studentID, model.AttemptSubmitted).Scan(&row).Error
	// The revision inserts the settings row; if it is ever missing, the
	// PRD's default (on) applies.
	g := model.LiteracyGate{Required: row.Required == nil || *row.Required, Ready: row.Ready, Submitted: row.Submitted}
	return g, err
}

func (r *literacyTestRepository) Settings(ctx context.Context) (*model.SchoolSettings, error) {
	s, err := findOne[model.SchoolSettings](r.db.WithContext(ctx).Where("id = 1"))
	if err != nil || s != nil {
		return s, err
	}
	return &model.SchoolSettings{ID: 1, RequireLiteracyTest: true}, nil
}

func (r *literacyTestRepository) SetRequireLiteracy(ctx context.Context, on bool, by uuid.UUID) error {
	// The revision inserts the one row; an upsert would have to fill the
	// AI columns' limits too. A change writes its audit row (PRD p.31), now
	// that the switch is saved on the Literacy test page (D-035).
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var was bool
		if err := tx.Model(&model.SchoolSettings{}).Where("id = 1").Select("require_literacy_test").
			Clauses(clause.Locking{Strength: "UPDATE"}).Scan(&was).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.SchoolSettings{}).Where("id = 1").Updates(map[string]any{
			"require_literacy_test": on, "updated_by": by, "updated_at": time.Now().UTC(),
		}).Error; err != nil {
			return err
		}
		if was == on {
			return nil
		}
		return writeAudit(tx, Audit{Actor: &by, Area: model.AuditSettings, Fields: []string{"require_literacy_test"}})
	})
}

func (r *literacyTestRepository) LiveQuestions(ctx context.Context) ([]model.LiteracyQuestion, error) {
	var out []model.LiteracyQuestion
	err := r.db.WithContext(ctx).Where("NOT is_deleted").Order("number ASC").Find(&out).Error
	return out, err
}

func (r *literacyTestRepository) StudentAttempt(ctx context.Context, studentID uuid.UUID) (*model.LiteracyAttempt, []model.LiteracyAnswer, error) {
	db := r.db.WithContext(ctx)
	a, err := findOne[model.LiteracyAttempt](db.Where("student_id = ?", studentID))
	if err != nil || a == nil {
		return nil, nil, err
	}
	var answers []model.LiteracyAnswer
	err = db.Where("attempt_id = ?", a.ID).Order("position ASC").Find(&answers).Error
	return a, answers, err
}

func (r *literacyTestRepository) CreateAttempt(ctx context.Context, a *model.LiteracyAttempt, answers []model.LiteracyAnswer) (bool, error) {
	created := false
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "student_id"}}, DoNothing: true}).Create(a)
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		created = true
		if len(answers) == 0 {
			return nil
		}
		return tx.Create(&answers).Error
	})
	return created, err
}

func (r *literacyTestRepository) UpdateStudentAttempt(ctx context.Context, studentID uuid.UUID,
	change func(a *model.LiteracyAttempt, answers []model.LiteracyAnswer) ([]int, error)) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var a model.LiteracyAttempt
		res := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("student_id = ?", studentID).Limit(1).Find(&a)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNoAttempt
		}
		var answers []model.LiteracyAnswer
		if err := tx.Where("attempt_id = ?", a.ID).Order("position ASC").Find(&answers).Error; err != nil {
			return err
		}
		touched, err := change(&a, answers)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		for _, i := range touched {
			ans := answers[i]
			if err := tx.Model(&model.LiteracyAnswer{}).Where("id = ?", ans.ID).Updates(map[string]any{
				"chosen_index": ans.ChosenIndex, "essay_text": ans.EssayText,
				"auto_score": ans.AutoScore, "grading_status": ans.GradingStatus, "updated_at": now,
			}).Error; err != nil {
				return err
			}
		}
		return tx.Model(&model.LiteracyAttempt{}).Where("id = ?", a.ID).Updates(map[string]any{
			"status": a.Status, "submitted_at": a.SubmittedAt,
			"mc_score": a.MCScore, "mc_max": a.MCMax, "essay_score": a.EssayScore, "essay_max": a.EssayMax,
			"is_final": a.IsFinal, "final_at": a.FinalAt, "updated_at": now,
		}).Error
	})
}
