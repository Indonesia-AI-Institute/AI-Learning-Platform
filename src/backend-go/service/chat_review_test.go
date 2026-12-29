package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

// fakeChatReviews holds one chat and records the filters and revisions.
type fakeChatReviews struct {
	review    *repository.ChatReview
	filter    repository.ChatFilter
	revisions []model.ChatClassificationRevision
}

func (f *fakeChatReviews) ClassChats(_ context.Context, _ uuid.UUID, flt repository.ChatFilter) ([]repository.ChatListRow, int64, error) {
	f.filter = flt
	return []repository.ChatListRow{{ChatID: f.review.Chat.ID}}, 1, nil
}

func (f *fakeChatReviews) Review(_ context.Context, id uuid.UUID) (*repository.ChatReview, error) {
	if f.review == nil || f.review.Chat.ID != id {
		return nil, nil
	}
	r := *f.review
	return &r, nil
}

func (f *fakeChatReviews) Revise(_ context.Context, id uuid.UUID, l model.ICAPLevel, reason string, by uuid.UUID, at time.Time) error {
	c := &f.review.Chat
	c.TeacherLevel, c.TeacherReason, c.RevisedBy, c.RevisedAt = &l, &reason, &by, &at
	f.revisions = append(f.revisions, model.ChatClassificationRevision{ChatID: id, Level: l, Reason: reason, RevisedBy: &by})
	return nil
}

type reviewFixture struct {
	svc     *ChatReviewService
	repo    *fakeChatReviews
	owner   *model.User
	other   *model.User
	classID uuid.UUID
	chatID  uuid.UUID
}

func newReviewFixture(status model.ICAPStatus) *reviewFixture {
	owner, other := teacher(), teacher()
	classes := newFakeClasses()
	class := classes.add(&model.Class{OwnerID: owner.ID, Name: "Biology"})
	chat := model.ChatSession{ID: uuid.New(), AIStatus: status}
	if status == model.ICAPReady {
		chat.AILevel, chat.AIReason = level(model.ICAPActive), strp("Asked for the answer twice.")
	}
	repo := &fakeChatReviews{review: &repository.ChatReview{Chat: chat, ClassID: class.ID, OwnerID: owner.ID}}
	svc := NewChatReviewService(repo, classes)
	svc.now = func() time.Time { return clock }
	return &reviewFixture{svc: svc, repo: repo, owner: owner, other: other, classID: class.ID, chatID: chat.ID}
}

// PRD T-12..T-14: only the class owner and the Admin see a class's chats.
func TestClassChats(t *testing.T) {
	for _, tc := range []struct {
		name    string
		who     func(f *reviewFixture) *model.User
		class   func(f *reviewFixture) uuid.UUID
		wantErr func(error) bool
	}{
		{"owner", func(f *reviewFixture) *model.User { return f.owner }, func(f *reviewFixture) uuid.UUID { return f.classID }, noErr},
		{"admin", func(*reviewFixture) *model.User { return admin }, func(f *reviewFixture) uuid.UUID { return f.classID }, noErr},
		{"another teacher", func(f *reviewFixture) *model.User { return f.other }, func(f *reviewFixture) uuid.UUID { return f.classID },
			isPermissionWith(MsgChatsOwner)},
		{"unknown class", func(f *reviewFixture) *model.User { return f.owner }, func(*reviewFixture) uuid.UUID { return uuid.New() },
			valueIs(msgNoClass)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newReviewFixture(model.ICAPPending)
			rows, total, err := f.svc.Chats(context.Background(), tc.who(f), tc.class(f),
				repository.ChatFilter{Search: "  ana  ", Classifier: "ai", Limit: 20})
			if !tc.wantErr(err) {
				t.Fatalf("err = %v", err)
			}
			if err == nil && (total != 1 || len(rows) != 1 || f.repo.filter.Search != "ana" || f.repo.filter.Classifier != "ai") {
				t.Errorf("rows %v total %d filter %+v", rows, total, f.repo.filter)
			}
		})
	}
}

// PRD REV, I-9, I-10: who may revise, the level and the reason, while
// Pending too; every save is kept and the AI result stays.
func TestReviseClassification(t *testing.T) {
	ten := "Explained it"
	for _, tc := range []struct {
		name    string
		status  model.ICAPStatus
		who     func(f *reviewFixture) *model.User
		chat    func(f *reviewFixture) uuid.UUID
		level   string
		reason  string
		wantErr func(error) bool
	}{
		{"owner", model.ICAPReady, func(f *reviewFixture) *model.User { return f.owner }, nil, "Interactive", ten, noErr},
		{"admin", model.ICAPReady, func(*reviewFixture) *model.User { return admin }, nil, "constructive", ten, noErr},
		{"while Pending", model.ICAPPending, func(f *reviewFixture) *model.User { return f.owner }, nil, "Passive", ten, noErr},
		{"another teacher", model.ICAPReady, func(f *reviewFixture) *model.User { return f.other }, nil, "Active", ten,
			isPermissionWith(MsgReviseOwner)},
		{"unknown chat", model.ICAPReady, func(f *reviewFixture) *model.User { return f.owner },
			func(*reviewFixture) uuid.UUID { return uuid.New() }, "Active", ten, valueIs(MsgNoChat)},
		{"no level", model.ICAPReady, func(f *reviewFixture) *model.User { return f.owner }, nil, "", ten, valueIs(MsgChooseLevel)},
		{"unknown level", model.ICAPReady, func(f *reviewFixture) *model.User { return f.owner }, nil, "Curious", ten, valueIs(MsgChooseLevel)},
		{"reason of 9", model.ICAPReady, func(f *reviewFixture) *model.User { return f.owner }, nil, "Active", "Too short", valueIs(MsgRevisionReason)},
		{"reason of 10 after trimming", model.ICAPReady, func(f *reviewFixture) *model.User { return f.owner }, nil, "Active", "   " + ten + "   ", noErr},
		{"reason of 500", model.ICAPReady, func(f *reviewFixture) *model.User { return f.owner }, nil, "Active", strings.Repeat("r", 500), noErr},
		{"reason of 501", model.ICAPReady, func(f *reviewFixture) *model.User { return f.owner }, nil, "Active", strings.Repeat("r", 501), valueIs(MsgRevisionReason)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newReviewFixture(tc.status)
			id := f.chatID
			if tc.chat != nil {
				id = tc.chat(f)
			}
			r, err := f.svc.Revise(context.Background(), tc.who(f), id, tc.level, tc.reason)
			if !tc.wantErr(err) {
				t.Fatalf("err = %v", err)
			}
			if err != nil {
				if len(f.repo.revisions) != 0 {
					t.Fatal("a refused revision was saved")
				}
				return
			}
			want, _ := model.ParseICAPLevel(tc.level)
			if *r.Chat.TeacherLevel != want || *r.Chat.TeacherReason != strings.TrimSpace(tc.reason) ||
				r.Chat.Classifier() != "Teacher" || len(f.repo.revisions) != 1 {
				t.Errorf("chat %+v, revisions %d", r.Chat, len(f.repo.revisions))
			}
			if r.Chat.AIStatus != tc.status || (tc.status == model.ICAPReady && *r.Chat.AILevel != model.ICAPActive) {
				t.Errorf("the AI result changed: %s %v", r.Chat.AIStatus, r.Chat.AILevel)
			}
		})
	}
}

// Every save of a revision is kept in the history; the last one counts.
func TestRevisionsKeepHistory(t *testing.T) {
	for _, c := range []struct {
		name   string
		levels []string
		want   model.ICAPLevel
	}{
		{"one save", []string{"Active"}, model.ICAPActive},
		{"edited once", []string{"Active", "Interactive"}, model.ICAPInteractive},
		{"back to the first level", []string{"Active", "Interactive", "Active"}, model.ICAPActive},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newReviewFixture(model.ICAPReady)
			for _, l := range c.levels {
				if _, err := f.svc.Revise(context.Background(), f.owner, f.chatID, l, "Because I said so."); err != nil {
					t.Fatal(err)
				}
			}
			if len(f.repo.revisions) != len(c.levels) || *f.repo.review.Chat.TeacherLevel != c.want {
				t.Fatalf("revisions %d, level %v", len(f.repo.revisions), *f.repo.review.Chat.TeacherLevel)
			}
		})
	}
}
