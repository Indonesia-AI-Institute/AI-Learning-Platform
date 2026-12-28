package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// ICAPSource is what the classify_chat job reads: the chat, its task and
// its messages in conversation order (aborted replies left out).
type ICAPSource struct {
	Chat     model.ChatSession
	Task     model.Task
	Messages []model.ChatHistory
	// Images is how many images each message carries (D-031 Q-1): the
	// classifier reads them as "[Image]".
	Images map[uuid.UUID]int
}

// messageImages maps each message of the chat to its image IDs, in order.
func messageImages(db *gorm.DB, chatID uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	var rows []model.ChatImage
	err := db.Where("session_id = ? AND message_id IS NOT NULL", chatID).Order("created_at ASC, id ASC").Find(&rows).Error
	out := map[uuid.UUID][]uuid.UUID{}
	for _, r := range rows {
		out[*r.MessageID] = append(out[*r.MessageID], r.ID)
	}
	return out, err
}

// ICAPResult is a valid AI classification.
type ICAPResult struct {
	Level         model.ICAPLevel
	Reason        string
	Model         string
	PromptVersion int
	SourceHash    string
	At            time.Time
}

// ICAPRepository holds the ICAP record of each chat (PRD p.28-29, WP-6).
type ICAPRepository interface {
	// Source is the chat with its task and messages; nil when it is gone.
	Source(ctx context.Context, chatID uuid.UUID) (*ICAPSource, error)
	// MarkQueued notes when the chat was queued; a Failed chat shows
	// Pending again, a Ready one keeps its level until the new run.
	MarkQueued(ctx context.Context, chatID uuid.UUID, at time.Time) error
	// StartRerun counts a re-queue of a Failed chat (D-028 Q-3).
	StartRerun(ctx context.Context, chatID uuid.UUID) error
	// SaveResult stores the AI result; it never touches the revision.
	SaveResult(ctx context.Context, chatID uuid.UUID, r ICAPResult) error
	// SaveFailure marks the chat Failed after its last retry.
	SaveFailure(ctx context.Context, chatID uuid.UUID, code string, at time.Time) error
	// SavePendingError keeps the chat Pending with an error code (no
	// model set): the sweep queues it again.
	SavePendingError(ctx context.Context, chatID uuid.UUID, code string) error
	// Stuck is every completed chat to queue again: Pending since before
	// pendingBefore, or Failed since before failedBefore with fewer than
	// maxRequeues re-runs (PRD E-1 row, D-028 Q-3). It only reads.
	Stuck(ctx context.Context, pendingBefore, failedBefore time.Time, maxRequeues int) ([]uuid.UUID, error)
	// ResetFailed clears the re-run count of every Failed chat and returns
	// them, after the ICAP settings changed (D-028 Q-3).
	ResetFailed(ctx context.Context) ([]uuid.UUID, error)
	// CountFailed is the Admin's "failing classification jobs" (DASH).
	CountFailed(ctx context.Context) (int64, error)
}

type icapRepository struct{ db *gorm.DB }

func NewICAPRepository(db *gorm.DB) ICAPRepository { return &icapRepository{db: db} }

func (r *icapRepository) Source(ctx context.Context, chatID uuid.UUID) (*ICAPSource, error) {
	chat, err := findOne[model.ChatSession](r.db.WithContext(ctx).Where("id = ?", chatID))
	if err != nil || chat == nil {
		return nil, err
	}
	task, err := findOne[model.Task](r.db.WithContext(ctx).Where("id = ?", chat.TaskID))
	if err != nil || task == nil {
		return nil, err
	}
	var msgs []model.ChatHistory
	err = r.db.WithContext(ctx).Where("session_id = ? AND status = ?", chatID, model.MessageCompleted).
		Order("message_index ASC, created_at ASC").Find(&msgs).Error
	if err != nil {
		return nil, err
	}
	imgs, err := messageImages(r.db.WithContext(ctx), chatID)
	if err != nil {
		return nil, err
	}
	counts := map[uuid.UUID]int{}
	for id, ids := range imgs {
		counts[id] = len(ids)
	}
	return &ICAPSource{Chat: *chat, Task: *task, Messages: msgs, Images: counts}, nil
}

func (r *icapRepository) chat(ctx context.Context, chatID uuid.UUID) *gorm.DB {
	return r.db.WithContext(ctx).Model(&model.ChatSession{}).Where("id = ?", chatID)
}

func (r *icapRepository) MarkQueued(ctx context.Context, chatID uuid.UUID, at time.Time) error {
	return r.chat(ctx, chatID).UpdateColumns(map[string]any{
		"ai_queued_at": at,
		"ai_status":    gorm.Expr("CASE WHEN ai_status = ? THEN ai_status ELSE ? END", model.ICAPReady, model.ICAPPending),
	}).Error
}

func (r *icapRepository) StartRerun(ctx context.Context, chatID uuid.UUID) error {
	return r.chat(ctx, chatID).Where("ai_status = ?", model.ICAPFailed).
		UpdateColumn("ai_requeues", gorm.Expr("ai_requeues + 1")).Error
}

func (r *icapRepository) SaveResult(ctx context.Context, chatID uuid.UUID, res ICAPResult) error {
	return r.chat(ctx, chatID).UpdateColumns(map[string]any{
		"ai_status": model.ICAPReady, "ai_level": res.Level, "ai_reason": res.Reason, "ai_model": res.Model,
		"ai_prompt_version": res.PromptVersion, "ai_at": res.At, "ai_source_hash": res.SourceHash,
		"ai_error": nil, "ai_failed_at": nil, "ai_requeues": 0,
	}).Error
}

func (r *icapRepository) SaveFailure(ctx context.Context, chatID uuid.UUID, code string, at time.Time) error {
	// A chat that already has a level keeps it: the failure was a re-run
	// after the chat changed, and the old result is still the last valid one.
	return r.chat(ctx, chatID).UpdateColumns(map[string]any{
		"ai_status":    gorm.Expr("CASE WHEN ai_level IS NULL THEN ? ELSE ? END", model.ICAPFailed, model.ICAPReady),
		"ai_error":     code,
		"ai_failed_at": at,
	}).Error
}

func (r *icapRepository) SavePendingError(ctx context.Context, chatID uuid.UUID, code string) error {
	return r.chat(ctx, chatID).Where("ai_status <> ?", model.ICAPReady).
		UpdateColumns(map[string]any{"ai_status": model.ICAPPending, "ai_error": code}).Error
}

func (r *icapRepository) Stuck(ctx context.Context, pendingBefore, failedBefore time.Time, maxRequeues int) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := r.db.WithContext(ctx).Model(&model.ChatSession{}).
		Where("completed_at IS NOT NULL").
		Where("(ai_status = ? AND coalesce(ai_queued_at, completed_at) < ?) OR "+
			"(ai_status = ? AND ai_failed_at < ? AND ai_requeues < ?)",
			model.ICAPPending, pendingBefore, model.ICAPFailed, failedBefore, maxRequeues).
		Order("completed_at ASC").Pluck("id", &ids).Error
	return ids, err
}

func (r *icapRepository) ResetFailed(ctx context.Context) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := r.db.WithContext(ctx).Raw(
		"UPDATE chat_sessions SET ai_requeues = 0 WHERE ai_status = ? RETURNING id", model.ICAPFailed).
		Scan(&ids).Error
	return ids, err
}

func (r *icapRepository) CountFailed(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&model.ChatSession{}).Where("ai_status = ?", model.ICAPFailed).Count(&n).Error
	return n, err
}

// ChatFilter is the Chats tab's filters (PRD T-12, p.29).
type ChatFilter struct {
	Search string     // student name or ID
	TaskID *uuid.UUID // nil: all tasks
	// Classifier is "" (all), "ai" or "teacher"; a pending chat counts as
	// AI (I-4).
	Classifier  string
	Skip, Limit int
}

// ChatListRow is one row of the Chats tab (PRD T-13).
type ChatListRow struct {
	ChatID      uuid.UUID
	StudentID   uuid.UUID
	StudentName string
	IDNumber    *string
	TaskID      uuid.UUID
	TaskTitle   string
	Prompts     int64
	Level       *model.ICAPLevel // effective level
	Revised     bool
	AIStatus    model.ICAPStatus
	LastActive  time.Time
}

// ChatReview is what the chat review modal shows (PRD I-5..I-10).
type ChatReview struct {
	Chat          model.ChatSession
	ClassID       uuid.UUID
	OwnerID       uuid.UUID
	TaskTitle     string
	StudentName   string
	IDNumber      *string
	RevisedByName *string
	Messages      []model.ChatHistory
	// Images is each message's image IDs (D-031 Q-1).
	Images     map[uuid.UUID][]uuid.UUID
	LastActive time.Time
	Prompts    int64
}

// ChatReviewRepository reads chats for teachers and Admins and saves the
// teacher's revision (PRD T-12..T-14, I-5..I-10, REV).
type ChatReviewRepository interface {
	ClassChats(ctx context.Context, classID uuid.UUID, f ChatFilter) ([]ChatListRow, int64, error)
	// Review is one chat with its class, task, student and messages; nil
	// when it does not exist.
	Review(ctx context.Context, chatID uuid.UUID) (*ChatReview, error)
	// Revise saves the teacher's level and reason on the chat and adds a
	// history row, in one transaction.
	Revise(ctx context.Context, chatID uuid.UUID, level model.ICAPLevel, reason string, by uuid.UUID, at time.Time) error
}

type chatReviewRepository struct{ db *gorm.DB }

func NewChatReviewRepository(db *gorm.DB) ChatReviewRepository { return &chatReviewRepository{db: db} }

// chatActivity is a chat's last message time, else its own update time.
const chatActivity = "coalesce((SELECT max(h.created_at) FROM chat_histories h WHERE h.session_id = s.id), s.updated_at)"

// chatPrompts counts the student's messages in a chat (Total prompts, T-13).
const chatPrompts = "(SELECT count(*) FROM chat_histories h WHERE h.session_id = s.id AND h.role = 'USER' AND h.status <> 'ABORTED')"

func (r *chatReviewRepository) ClassChats(ctx context.Context, classID uuid.UUID, f ChatFilter) ([]ChatListRow, int64, error) {
	q := r.db.WithContext(ctx).Table("chat_sessions s").
		Joins("JOIN tasks t ON t.id = s.task_id").
		Joins("JOIN users u ON u.id = s.student_id").
		// A removed student's chats leave the class but are kept (TS-7).
		Joins("JOIN enrollments e ON e.class_id = t.class_id AND e.student_id = s.student_id").
		Where("t.class_id = ? AND "+fmt.Sprintf(hasMessage, "s"), classID)
	if s := f.Search; s != "" {
		like := "%" + escapeLike(s) + "%"
		q = q.Where("(u.full_name ILIKE ? OR u.id_number ILIKE ?)", like, like)
	}
	if f.TaskID != nil {
		q = q.Where("s.task_id = ?", *f.TaskID)
	}
	switch f.Classifier {
	case "teacher":
		q = q.Where("s.teacher_level IS NOT NULL")
	case "ai":
		q = q.Where("s.teacher_level IS NULL")
	}
	var total int64
	if err := q.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []ChatListRow
	err := q.Select("s.id AS chat_id, s.student_id, u.full_name AS student_name, u.id_number, s.task_id, " +
		"t.title AS task_title, " + chatPrompts + " AS prompts, s.effective_level AS level, " +
		"(s.teacher_level IS NOT NULL) AS revised, s.ai_status, " + chatActivity + " AS last_active").
		Order("last_active DESC, s.id").Offset(f.Skip).Limit(f.Limit).Scan(&rows).Error
	return rows, total, err
}

func (r *chatReviewRepository) Review(ctx context.Context, chatID uuid.UUID) (*ChatReview, error) {
	var head struct {
		ClassID       uuid.UUID
		OwnerID       uuid.UUID
		TaskTitle     string
		StudentName   string
		IDNumber      *string
		RevisedByName *string
		Prompts       int64
		LastActive    time.Time
	}
	res := r.db.WithContext(ctx).Table("chat_sessions s").
		Joins("JOIN tasks t ON t.id = s.task_id").
		Joins("JOIN classes c ON c.id = t.class_id").
		Joins("JOIN users u ON u.id = s.student_id").
		Joins("LEFT JOIN users rv ON rv.id = s.revised_by").
		Where("s.id = ?", chatID).
		Select("c.id AS class_id, c.owner_id, t.title AS task_title, u.full_name AS student_name, u.id_number, " +
			"rv.full_name AS revised_by_name, " + chatPrompts + " AS prompts, " + chatActivity + " AS last_active").
		Limit(1).Scan(&head)
	if res.Error != nil || res.RowsAffected == 0 {
		return nil, res.Error
	}
	chat, err := findOne[model.ChatSession](r.db.WithContext(ctx).Where("id = ?", chatID))
	if err != nil || chat == nil {
		return nil, err
	}
	var msgs []model.ChatHistory
	err = r.db.WithContext(ctx).Where("session_id = ? AND status <> ?", chatID, model.MessageAborted).
		Order("message_index ASC, created_at ASC").Find(&msgs).Error
	if err != nil {
		return nil, err
	}
	imgs, err := messageImages(r.db.WithContext(ctx), chatID)
	if err != nil {
		return nil, err
	}
	return &ChatReview{Chat: *chat, ClassID: head.ClassID, OwnerID: head.OwnerID, TaskTitle: head.TaskTitle,
		StudentName: head.StudentName, IDNumber: head.IDNumber, RevisedByName: head.RevisedByName,
		Messages: msgs, Images: imgs, LastActive: head.LastActive, Prompts: head.Prompts}, nil
}

func (r *chatReviewRepository) Revise(ctx context.Context, chatID uuid.UUID, level model.ICAPLevel, reason string, by uuid.UUID, at time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.ChatSession{}).Where("id = ?", chatID).UpdateColumns(map[string]any{
			"teacher_level": level, "teacher_reason": reason, "revised_by": by, "revised_at": at,
		}).Error; err != nil {
			return err
		}
		return tx.Create(&model.ChatClassificationRevision{ID: uuid.New(), ChatID: chatID, Level: level,
			Reason: reason, RevisedBy: &by, CreatedAt: at, UpdatedAt: at}).Error
	})
}
