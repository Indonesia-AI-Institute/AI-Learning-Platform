package repository

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// LiteracyQuestionFilter is the bank list's search (title, text or the
// Q-number), type and page.
type LiteracyQuestionFilter struct {
	Search      string
	Type        string
	Skip, Limit int
}

// LiteracyQuestionRow is a live question with how many images it holds.
type LiteracyQuestionRow struct {
	model.LiteracyQuestion
	ImageCount int
}

// LiteracyTeacherRow is a teacher in the Graders tab (A-8): their classes,
// how many essay grades they revised, and whether they grade.
type LiteracyTeacherRow struct {
	ID       uuid.UUID
	FullName string
	Email    string
	Classes  []string `gorm:"-"`
	// ClassList is the class names joined by unitSep, split into Classes.
	ClassList string
	Revisions int
	IsGrader  bool
}

// LiteracyBankRepository is the question bank an admin authors (A-7) and
// the images in its questions (D-026). Questions are soft deleted: answer
// snapshots keep a deleted question's text.
type LiteracyBankRepository interface {
	ListQuestions(ctx context.Context, f LiteracyQuestionFilter) ([]LiteracyQuestionRow, int64, error)
	// CountQuestions is the live bank by type.
	CountQuestions(ctx context.Context) (mcq, essay int64, err error)
	// GetQuestion is a live question, or nil.
	GetQuestion(ctx context.Context, id uuid.UUID) (*model.LiteracyQuestion, error)
	// SaveQuestion inserts or updates q and attaches the images it uses,
	// in one transaction; it reloads q (its number).
	SaveQuestion(ctx context.Context, q *model.LiteracyQuestion, create bool, images []uuid.UUID) error
	// DeleteQuestion soft deletes a live question; false if there was none.
	DeleteQuestion(ctx context.Context, id uuid.UUID) (bool, error)

	CreateImage(ctx context.Context, img *model.LiteracyImage) error
	GetImage(ctx context.Context, id uuid.UUID) (*model.LiteracyImage, error)
	// UsableImages is which of ids a question's text may show: images
	// that are unattached or already the question's (nil for a new one).
	UsableImages(ctx context.Context, questionID *uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error)
	// DeleteUnattachedImages deletes images no question used, created
	// before the time, returning their object keys.
	DeleteUnattachedImages(ctx context.Context, before time.Time) ([]string, error)

	// Teachers lists every active teacher for the Graders tab, by name.
	Teachers(ctx context.Context) ([]LiteracyTeacherRow, error)
}

type literacyBankRepository struct{ db *gorm.DB }

func NewLiteracyBankRepository(db *gorm.DB) LiteracyBankRepository {
	return &literacyBankRepository{db: db}
}

func (r *literacyBankRepository) ListQuestions(ctx context.Context, f LiteracyQuestionFilter) ([]LiteracyQuestionRow, int64, error) {
	q := r.db.WithContext(ctx).Table("literacy_questions AS q").Where("NOT q.is_deleted")
	if f.Type != "" {
		q = q.Where("q.type = ?", f.Type)
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		like := "%" + escapeLike(strings.ToLower(s)) + "%"
		q = q.Where("lower(q.title) LIKE ? OR lower(q.prompt) LIKE ? OR 'q-' || q.number LIKE ?", like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []LiteracyQuestionRow
	err := q.Select("q.*, (SELECT count(*) FROM literacy_images i WHERE i.question_id = q.id) AS image_count").
		Order("q.number DESC").Offset(f.Skip).Limit(f.Limit).Scan(&rows).Error
	return rows, total, err
}

func (r *literacyBankRepository) CountQuestions(ctx context.Context) (int64, int64, error) {
	var rows []struct {
		Type string
		N    int64
	}
	err := r.db.WithContext(ctx).Model(&model.LiteracyQuestion{}).Select("type, count(*) AS n").
		Where("NOT is_deleted").Group("type").Scan(&rows).Error
	var mcq, essay int64
	for _, row := range rows {
		if row.Type == model.LiteracyMCQ {
			mcq = row.N
		} else {
			essay = row.N
		}
	}
	return mcq, essay, err
}

func (r *literacyBankRepository) GetQuestion(ctx context.Context, id uuid.UUID) (*model.LiteracyQuestion, error) {
	return findOne[model.LiteracyQuestion](r.db.WithContext(ctx).Where("id = ? AND NOT is_deleted", id))
}

func (r *literacyBankRepository) SaveQuestion(ctx context.Context, q *model.LiteracyQuestion, create bool, images []uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if create {
			if err := tx.Create(q).Error; err != nil {
				return err
			}
		} else if err := tx.Model(&model.LiteracyQuestion{}).Where("id = ?", q.ID).Updates(map[string]any{
			"title": q.Title, "prompt": q.Prompt, "options": q.Options, "correct_index": q.CorrectIndex,
			"rubric": q.Rubric, "max_score": q.MaxScore, "updated_at": q.UpdatedAt,
		}).Error; err != nil {
			return err
		}
		if len(images) > 0 {
			if err := tx.Model(&model.LiteracyImage{}).Where("id IN ? AND question_id IS NULL", images).
				Updates(map[string]any{"question_id": q.ID, "updated_at": q.UpdatedAt}).Error; err != nil {
				return err
			}
		}
		return tx.Where("id = ?", q.ID).First(q).Error
	})
}

func (r *literacyBankRepository) DeleteQuestion(ctx context.Context, id uuid.UUID) (bool, error) {
	res := r.db.WithContext(ctx).Model(&model.LiteracyQuestion{}).Where("id = ? AND NOT is_deleted", id).
		Updates(map[string]any{"is_deleted": true, "updated_at": time.Now().UTC()})
	return res.RowsAffected > 0, res.Error
}

func (r *literacyBankRepository) CreateImage(ctx context.Context, img *model.LiteracyImage) error {
	return r.db.WithContext(ctx).Create(img).Error
}

func (r *literacyBankRepository) GetImage(ctx context.Context, id uuid.UUID) (*model.LiteracyImage, error) {
	return findOne[model.LiteracyImage](r.db.WithContext(ctx).Where("id = ?", id))
}

func (r *literacyBankRepository) UsableImages(ctx context.Context, questionID *uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	q := r.db.WithContext(ctx).Model(&model.LiteracyImage{}).Where("id IN ?", ids)
	if questionID == nil {
		q = q.Where("question_id IS NULL")
	} else {
		q = q.Where("question_id IS NULL OR question_id = ?", *questionID)
	}
	var found []uuid.UUID
	if err := q.Pluck("id", &found).Error; err != nil {
		return nil, err
	}
	for _, id := range found {
		out[id] = true
	}
	return out, nil
}

func (r *literacyBankRepository) DeleteUnattachedImages(ctx context.Context, before time.Time) ([]string, error) {
	var rows []model.LiteracyImage
	err := r.db.WithContext(ctx).Raw(
		"DELETE FROM literacy_images WHERE question_id IS NULL AND created_at < ? RETURNING object_key", before,
	).Scan(&rows).Error
	keys := make([]string, len(rows))
	for i, row := range rows {
		keys[i] = row.ObjectKey
	}
	return keys, err
}

func (r *literacyBankRepository) Teachers(ctx context.Context) ([]LiteracyTeacherRow, error) {
	var out []LiteracyTeacherRow
	err := r.db.WithContext(ctx).Raw(`
SELECT u.id, u.full_name, u.email,
       COALESCE((SELECT string_agg(c.name, chr(31) ORDER BY c.name) FROM classes c WHERE c.owner_id = u.id), '') AS class_list,
       (SELECT count(*) FROM literacy_answers a WHERE a.revised_by = u.id) AS revisions,
       EXISTS (SELECT 1 FROM literacy_graders g WHERE g.user_id = u.id) AS is_grader
FROM users u
WHERE u.role = ? AND u.status = ? AND NOT u.is_deleted
ORDER BY u.full_name, u.id`, model.RoleTeacher, model.StatusActive).Scan(&out).Error
	for i := range out {
		out[i].Classes = []string{}
		if out[i].ClassList != "" {
			out[i].Classes = strings.Split(out[i].ClassList, "\x1f")
		}
	}
	return out, err
}
