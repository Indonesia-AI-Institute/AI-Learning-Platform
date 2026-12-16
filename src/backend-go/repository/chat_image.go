package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// ChatImageRepository is the rows of images students attach to chat
// messages (PRD p.24, D-031 Q-1); their bytes are in the storage bucket
// under ObjectKey.
type ChatImageRepository interface {
	Create(ctx context.Context, img *model.ChatImage) error
	Get(ctx context.Context, id uuid.UUID) (*model.ChatImage, error)
	// Attach gives the chat's unattached images among ids to the message,
	// in one statement, and reports how many it took; the caller compares
	// it with len(ids).
	Attach(ctx context.Context, sessionID, messageID uuid.UUID, ids []uuid.UUID) (int64, error)
	// Unattached is how many of ids are the chat's and still unattached.
	Unattached(ctx context.Context, sessionID uuid.UUID, ids []uuid.UUID) (int64, error)
	// BySession is the chat's attached images, oldest first.
	BySession(ctx context.Context, sessionID uuid.UUID) ([]model.ChatImage, error)
	ObjectKeysByClass(ctx context.Context, classID uuid.UUID) ([]string, error)
	ObjectKeysByTask(ctx context.Context, taskID uuid.UUID) ([]string, error)
	// DeleteUnattached deletes images no message used, created before the
	// time, returning their object keys.
	DeleteUnattached(ctx context.Context, before time.Time) ([]string, error)
}

type chatImageRepository struct{ db *gorm.DB }

func NewChatImageRepository(db *gorm.DB) ChatImageRepository { return &chatImageRepository{db: db} }

func (r *chatImageRepository) Create(ctx context.Context, img *model.ChatImage) error {
	return r.db.WithContext(ctx).Create(img).Error
}

func (r *chatImageRepository) Get(ctx context.Context, id uuid.UUID) (*model.ChatImage, error) {
	var out []model.ChatImage
	if err := r.db.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&out).Error; err != nil || len(out) == 0 {
		return nil, err
	}
	return &out[0], nil
}

func (r *chatImageRepository) Attach(ctx context.Context, sessionID, messageID uuid.UUID, ids []uuid.UUID) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := r.db.WithContext(ctx).Model(&model.ChatImage{}).
		Where("id IN ? AND session_id = ? AND message_id IS NULL", ids, sessionID).
		Updates(map[string]any{"message_id": messageID, "updated_at": time.Now()})
	return res.RowsAffected, res.Error
}

func (r *chatImageRepository) Unattached(ctx context.Context, sessionID uuid.UUID, ids []uuid.UUID) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	var n int64
	err := r.db.WithContext(ctx).Model(&model.ChatImage{}).
		Where("id IN ? AND session_id = ? AND message_id IS NULL", ids, sessionID).Count(&n).Error
	return n, err
}

func (r *chatImageRepository) BySession(ctx context.Context, sessionID uuid.UUID) ([]model.ChatImage, error) {
	var out []model.ChatImage
	err := r.db.WithContext(ctx).Where("session_id = ? AND message_id IS NOT NULL", sessionID).
		Order("created_at ASC, id ASC").Find(&out).Error
	return out, err
}

func (r *chatImageRepository) ObjectKeysByClass(ctx context.Context, classID uuid.UUID) ([]string, error) {
	var keys []string
	err := r.db.WithContext(ctx).Model(&model.ChatImage{}).Where("class_id = ?", classID).Pluck("object_key", &keys).Error
	return keys, err
}

func (r *chatImageRepository) ObjectKeysByTask(ctx context.Context, taskID uuid.UUID) ([]string, error) {
	var keys []string
	err := r.db.WithContext(ctx).Model(&model.ChatImage{}).
		Where("session_id IN (?)", r.db.Model(&model.ChatSession{}).Select("id").Where("task_id = ?", taskID)).
		Pluck("object_key", &keys).Error
	return keys, err
}

func (r *chatImageRepository) DeleteUnattached(ctx context.Context, before time.Time) ([]string, error) {
	var rows []model.ChatImage
	err := r.db.WithContext(ctx).Raw(
		"DELETE FROM chat_images WHERE message_id IS NULL AND created_at < ? RETURNING object_key", before,
	).Scan(&rows).Error
	keys := make([]string, len(rows))
	for i := range rows {
		keys[i] = rows[i].ObjectKey
	}
	return keys, err
}
