package service

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// The Chats tab, the chat review modal and the teacher's revision (PRD
// T-12..T-14, I-5..I-10, p.29 revision rules; WP-6, D-028). Only the class
// owner and the Admin see a class's chats and revise; students never see
// ICAP (the routes are teacher-only and no student response carries it).

const (
	MsgChatsOwner  = "Only the class owner or an Admin can see this class's chats."
	MsgReviewOwner = "Only the class owner or an Admin can see this chat."
	MsgReviseOwner = "Only the class owner or an Admin can revise this classification."
	MsgChooseLevel = "Choose a level."
)

type ChatReviewService struct {
	events.Hook
	repo    repository.ChatReviewRepository
	classes repository.ClassRepository
	now     func() time.Time
}

func NewChatReviewService(repo repository.ChatReviewRepository, classes repository.ClassRepository) *ChatReviewService {
	return &ChatReviewService{repo: repo, classes: classes, now: utils.Now}
}

// Chats is one page of a class's chats with the Chats tab's filters.
func (s *ChatReviewService) Chats(ctx context.Context, u *model.User, classID uuid.UUID, f repository.ChatFilter) ([]repository.ChatListRow, int64, error) {
	class, err := s.classes.Get(ctx, classID)
	if err != nil {
		return nil, 0, err
	}
	if class == nil {
		return nil, 0, valueErr(msgNoClass)
	}
	if !u.Manages(class) {
		return nil, 0, permissionErr(MsgChatsOwner)
	}
	f.Search = strings.TrimSpace(f.Search)
	return s.repo.ClassChats(ctx, classID, f)
}

// Review is one chat for the review modal.
func (s *ChatReviewService) Review(ctx context.Context, u *model.User, chatID uuid.UUID) (*repository.ChatReview, error) {
	return s.review(ctx, u, chatID, MsgReviewOwner)
}

func (s *ChatReviewService) review(ctx context.Context, u *model.User, chatID uuid.UUID, denied string) (*repository.ChatReview, error) {
	r, err := s.repo.Review(ctx, chatID)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, valueErr(MsgNoChat)
	}
	if !u.Manages(&model.Class{ID: r.ClassID, OwnerID: r.OwnerID}) {
		return nil, permissionErr(denied)
	}
	return r, nil
}

// Revise saves the teacher's level and reason (REV): the class owner or an
// Admin, a reason of 10 to 500 characters, allowed while the AI result is
// still Pending; each save is kept in the history. The AI result is never
// touched (I-10).
func (s *ChatReviewService) Revise(ctx context.Context, u *model.User, chatID uuid.UUID, level, reason string) (*repository.ChatReview, error) {
	before, err := s.review(ctx, u, chatID, MsgReviseOwner)
	if err != nil {
		return nil, err
	}
	l, ok := model.ParseICAPLevel(level)
	if !ok {
		return nil, valueErr(MsgChooseLevel)
	}
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < 10 || n > 500 {
		return nil, valueErr(MsgRevisionReason)
	}
	if err := s.repo.Revise(ctx, chatID, l, reason, u.ID, s.now()); err != nil {
		return nil, err
	}
	// from_level is the level the teacher saw: their earlier revision, or
	// the AI's (empty while it is Pending).
	from := ""
	if lv := before.Chat.EffectiveLevel; lv != nil {
		from = string(*lv)
	} else if lv := before.Chat.TeacherLevel; lv != nil {
		from = string(*lv)
	} else if lv := before.Chat.AILevel; lv != nil {
		from = string(*lv)
	}
	p := events.Props{"to_level": string(l)}
	if from != "" {
		p["from_level"] = from
	}
	s.Emit(ctx, events.Event{Name: events.ClassificationRevised, ClassID: events.ID(before.ClassID),
		TaskID: events.ID(before.Chat.TaskID), Properties: p})
	return s.repo.Review(ctx, chatID)
}
