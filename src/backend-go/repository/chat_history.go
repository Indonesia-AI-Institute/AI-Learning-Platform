package repository

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type ChatHistoryRepository interface {
	// LastMessageIndex is the highest message_index in the session, or 0.
	LastMessageIndex(ctx context.Context, sessionID uuid.UUID) (int, error)
	Create(ctx context.Context, m *model.ChatHistory) error
	Update(ctx context.Context, id uuid.UUID, fields map[string]any) error
	AppendContent(ctx context.Context, id uuid.UUID, text string) error
	// ListForContext returns the session's messages except aborted ones,
	// in conversation order.
	ListForContext(ctx context.Context, sessionID uuid.UUID) ([]model.ChatHistory, error)
	// ListMessages returns every message in conversation order.
	ListMessages(ctx context.Context, sessionID uuid.UUID) ([]model.ChatHistory, error)
	// LastMessage is the session's newest message, or nil.
	LastMessage(ctx context.Context, sessionID uuid.UUID) (*model.ChatHistory, error)
}

type chatHistoryRepository struct{ db *gorm.DB }

func NewChatHistoryRepository(db *gorm.DB) ChatHistoryRepository {
	return &chatHistoryRepository{db: db}
}

func (r *chatHistoryRepository) LastMessageIndex(ctx context.Context, sessionID uuid.UUID) (int, error) {
	var last *int
	err := r.db.WithContext(ctx).Model(&model.ChatHistory{}).Select("MAX(message_index)").
		Where("session_id = ?", sessionID).Scan(&last).Error
	if err != nil || last == nil {
		return 0, err
	}
	return *last, nil
}

func (r *chatHistoryRepository) Create(ctx context.Context, m *model.ChatHistory) error {
	return r.db.WithContext(ctx).Create(m).Error
}

func (r *chatHistoryRepository) Update(ctx context.Context, id uuid.UUID, fields map[string]any) error {
	fields["updated_at"] = utils.Now()
	return r.db.WithContext(ctx).Model(&model.ChatHistory{}).Where("id = ?", id).Updates(fields).Error
}

func (r *chatHistoryRepository) AppendContent(ctx context.Context, id uuid.UUID, text string) error {
	return r.db.WithContext(ctx).Model(&model.ChatHistory{}).Where("id = ?", id).Updates(map[string]any{
		"content":    gorm.Expr("content || ?", text),
		"updated_at": utils.Now(),
	}).Error
}

func (r *chatHistoryRepository) ListForContext(ctx context.Context, sessionID uuid.UUID) ([]model.ChatHistory, error) {
	var out []model.ChatHistory
	err := r.db.WithContext(ctx).Where("session_id = ? AND status <> ?", sessionID, model.MessageAborted).
		Order("message_index ASC").Find(&out).Error
	return out, err
}

func (r *chatHistoryRepository) ListMessages(ctx context.Context, sessionID uuid.UUID) ([]model.ChatHistory, error) {
	var out []model.ChatHistory
	err := r.db.WithContext(ctx).Where("session_id = ?", sessionID).
		Order("message_index ASC").Find(&out).Error
	return out, err
}

func (r *chatHistoryRepository) LastMessage(ctx context.Context, sessionID uuid.UUID) (*model.ChatHistory, error) {
	var out []model.ChatHistory
	err := r.db.WithContext(ctx).Where("session_id = ?", sessionID).
		Order("message_index DESC").Limit(1).Find(&out).Error
	if err != nil || len(out) == 0 {
		return nil, err
	}
	return &out[0], nil
}
