package service

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/storage"
)

// memChatImages is the chat_images table in memory.
type memChatImages struct {
	repository.ChatImageRepository
	rows []*model.ChatImage
}

func (m *memChatImages) Create(_ context.Context, img *model.ChatImage) error {
	cp := *img
	m.rows = append(m.rows, &cp)
	return nil
}

func (m *memChatImages) Get(_ context.Context, id uuid.UUID) (*model.ChatImage, error) {
	for _, r := range m.rows {
		if r.ID == id {
			cp := *r
			return &cp, nil
		}
	}
	return nil, nil
}

func (m *memChatImages) match(sid uuid.UUID, ids []uuid.UUID, do func(*model.ChatImage)) int64 {
	var n int64
	for _, r := range m.rows {
		for _, id := range ids {
			if r.ID == id && r.SessionID == sid && r.MessageID == nil {
				do(r)
				n++
			}
		}
	}
	return n
}

func (m *memChatImages) Unattached(_ context.Context, sid uuid.UUID, ids []uuid.UUID) (int64, error) {
	return m.match(sid, ids, func(*model.ChatImage) {}), nil
}

func (m *memChatImages) Attach(_ context.Context, sid, msg uuid.UUID, ids []uuid.UUID) (int64, error) {
	return m.match(sid, ids, func(r *model.ChatImage) { r.MessageID = &msg }), nil
}

func (m *memChatImages) BySession(_ context.Context, sid uuid.UUID) ([]model.ChatImage, error) {
	var out []model.ChatImage
	for _, r := range m.rows {
		if r.SessionID == sid && r.MessageID != nil {
			out = append(out, *r)
		}
	}
	return out, nil
}

var gifBytes = append([]byte("GIF89a"), bytes.Repeat([]byte{3}, 32)...)

type mediaWorld struct {
	*turnWorld
	imgs       *memChatImages
	store      *storage.Memory
	svc        *ChatImageService
	multimodal bool
	owner      *model.User
}

func newMediaWorld(t *testing.T, prov *scriptProvider) *mediaWorld {
	t.Helper()
	tw := newTurnWorld(t, prov)
	w := &mediaWorld{turnWorld: tw, imgs: &memChatImages{}, store: storage.NewMemory(), multimodal: true}
	accepts := func(context.Context) bool { return w.multimodal }
	w.svc = NewChatImageService(w.imgs, tw.sessionSvc, w.store, accepts)
	tw.conv.SetChatImages(w.svc)
	tw.conv.SetTaskImages(nil, accepts)
	w.owner = &model.User{ID: tw.class.OwnerID, Role: model.RoleTeacher}
	return w
}

func (w *mediaWorld) upload(t *testing.T, data []byte) uuid.UUID {
	t.Helper()
	img, err := w.svc.Upload(context.Background(), w.student, w.chat.ID, int64(len(data)), bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return img.ID
}

// PRD p.24 "Images from students": only while the Chat model accepts
// images, PNG or JPG up to 5 MB, by the chat's student while it takes
// messages.
func TestChatImageUpload(t *testing.T) {
	cases := []struct {
		name  string
		user  func(w *mediaWorld) *model.User
		data  []byte
		size  int64
		off   bool
		check func(error) bool
	}{
		{"png", func(w *mediaWorld) *model.User { return w.student }, pngBytes, 0, false, func(e error) bool { return e == nil }},
		{"jpg", func(w *mediaWorld) *model.User { return w.student }, jpegBytes, 0, false, func(e error) bool { return e == nil }},
		{"gif refused", func(w *mediaWorld) *model.User { return w.student }, gifBytes, 0, false, func(e error) bool { return isValue(e, MsgChatImageType) }},
		{"over 5 MB", func(w *mediaWorld) *model.User { return w.student }, pngBytes, MaxChatImageSize + 1, false, func(e error) bool { return isValue(e, MsgChatImageSize) }},
		{"model takes no images", func(w *mediaWorld) *model.User { return w.student }, pngBytes, 0, true, func(e error) bool { return isValue(e, MsgNoChatImages) }},
		{"another student", func(w *mediaWorld) *model.User { return w.other }, pngBytes, 0, false, isPermission},
		{"the teacher", func(w *mediaWorld) *model.User { return w.owner }, pngBytes, 0, false, isPermission},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newMediaWorld(t, &scriptProvider{})
			w.multimodal = !c.off
			size := c.size
			if size == 0 {
				size = int64(len(c.data))
			}
			img, err := w.svc.Upload(context.Background(), c.user(w), w.chat.ID, size, bytes.NewReader(c.data))
			if !c.check(err) {
				t.Fatalf("got %v", err)
			}
			if err == nil {
				want := "chat-images/" + w.class.ID.String() + "/" + w.chat.ID.String() + "/" + img.ID.String()
				if keys := w.store.Keys(); len(keys) != 1 || keys[0] != want || img.MessageID != nil {
					t.Fatalf("keys %v, message %v", keys, img.MessageID)
				}
			} else if len(w.store.Keys()) != 0 {
				t.Fatal("refused upload stored an object")
			}
		})
	}
}

// Who sees a chat image: its student, the class's managers and admins;
// anyone else gets "Image not found." (404).
func TestChatImageOpen(t *testing.T) {
	cases := []struct {
		name string
		user func(w *mediaWorld) *model.User
		ok   bool
	}{
		{"its student", func(w *mediaWorld) *model.User { return w.student }, true},
		{"the class owner", func(w *mediaWorld) *model.User { return w.owner }, true},
		{"an admin", func(*mediaWorld) *model.User { return admin }, true},
		{"another student", func(w *mediaWorld) *model.User { return w.other }, false},
		{"another teacher", func(*mediaWorld) *model.User { return teacher() }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newMediaWorld(t, &scriptProvider{})
			id := w.upload(t, pngBytes)
			_, obj, err := w.svc.Open(context.Background(), c.user(w), id)
			if c.ok {
				if err != nil {
					t.Fatal(err)
				}
				obj.Body.Close()
			} else if !isValue(err, msgNoImage) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

// A send carries the chat's own unattached images: they are attached to
// the message and go to a multimodal tutor as image parts, or as
// "[Image]" to a text-only one.
func TestSendWithImages(t *testing.T) {
	cases := []struct {
		name   string
		ids    func(w *mediaWorld) []uuid.UUID
		off    bool
		check  func(error) bool
		parts  int
		inText bool
	}{
		{"two images", func(w *mediaWorld) []uuid.UUID { return []uuid.UUID{w.upload(t, pngBytes), w.upload(t, jpegBytes)} },
			false, func(e error) bool { return e == nil }, 2, false},
		{"the same image twice", func(w *mediaWorld) []uuid.UUID { id := w.upload(t, pngBytes); return []uuid.UUID{id, id} },
			false, func(e error) bool { return e == nil }, 1, false},
		{"unknown image", func(*mediaWorld) []uuid.UUID { return []uuid.UUID{uuid.New()} },
			false, func(e error) bool { return isValue(e, MsgChatImagesUsed) }, 0, false},
		{"already sent", func(w *mediaWorld) []uuid.UUID {
			id := w.upload(t, pngBytes)
			msg := uuid.New()
			w.imgs.rows[0].MessageID = &msg
			return []uuid.UUID{id}
		}, false, func(e error) bool { return isValue(e, MsgChatImagesUsed) }, 0, false},
		{"model turned off since the upload", func(w *mediaWorld) []uuid.UUID { return []uuid.UUID{w.upload(t, pngBytes)} },
			true, func(e error) bool { return isValue(e, MsgNoChatImages) }, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newMediaWorld(t, &scriptProvider{tokens: []string{"I see it."}})
			ids := c.ids(w)
			w.multimodal = !c.off
			s, err := w.conv.StartSessionStream(context.Background(), w.student, w.chat.ID, "What is this?", ids)
			if !c.check(err) {
				t.Fatalf("got %v", err)
			}
			if err != nil {
				if r := w.roles(); r != "" {
					t.Fatalf("a refused send stored %s", r)
				}
				return
			}
			if _, err := run(s); err != nil {
				t.Fatal(err)
			}
			last := w.prov.got[0][len(w.prov.got[0])-1]
			if len(last.Images) != c.parts || last.Content != "What is this?" {
				t.Fatalf("tutor got %d images, %q", len(last.Images), last.Content)
			}
			by, _ := w.svc.ByMessage(context.Background(), w.chat.ID)
			if len(by) != 1 {
				t.Fatalf("attached to %d messages", len(by))
			}
		})
	}
}

// A chat with images, once the Chat model no longer takes them, sends the
// images as "[Image]" in the text.
func TestImagesAsTextForTextOnlyModel(t *testing.T) {
	for _, c := range []struct {
		name       string
		multimodal bool
		want       string
		images     int
	}{
		{"a model that takes images", true, "Look", 1},
		{"a text-only model", false, "Look\n[Image]", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newMediaWorld(t, &scriptProvider{tokens: []string{"ok"}})
			ids := []uuid.UUID{w.upload(t, pngBytes)}
			for _, send := range []struct {
				text   string
				images []uuid.UUID
			}{{"Look", ids}, {"And now?", nil}} {
				s, err := w.conv.StartSessionStream(context.Background(), w.student, w.chat.ID, send.text, send.images)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := run(s); err != nil {
					t.Fatal(err)
				}
				w.multimodal = c.multimodal
			}
			if first := w.prov.got[1][1]; first.Content != c.want || len(first.Images) != c.images {
				t.Fatalf("the model got %q with %d images", first.Content, len(first.Images))
			}
		})
	}
}

// PRD p.35 (D-031 Q-2): a chat past the context window sends the oldest
// turns as a summary, stored and reused; it is made again only once more
// turns fall out; a failed summary falls back to dropping them.
func TestContextSummary(t *testing.T) {
	long := strings.Repeat("word ", 1600) // about 2,000 estimated tokens
	cases := []struct {
		name      string
		fail      bool
		turns     int
		calls     int
		summaries int
	}{
		{"short chat needs none", false, 2, 0, 0},
		{"long chat is summarised once", false, 6, 1, 1},
		// Nothing is stored, so the next send tries again.
		{"summary fails, oldest dropped", true, 6, 2, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newTurnWorld(t, &scriptProvider{tokens: []string{"ok"}})
			calls := 0
			w.conv.SetSummarizer(func(_ context.Context, msgs []llm.Message) (string, error) {
				calls++
				if msgs[0].Role != "system" || !strings.Contains(msgs[1].Content, "Student: ") {
					t.Fatalf("summary request %+v", msgs[:1])
				}
				if c.fail {
					return "", errors.New("down")
				}
				return "The student worked on forces.", nil
			})
			for i := 0; i < c.turns; i++ {
				w.history.add(w.chat.ID, model.MessageRoleUser, model.MessageCompleted, long)
				w.history.add(w.chat.ID, model.MessageRoleAssistant, model.MessageCompleted, long)
			}
			// Two sends in a row: the second reuses the stored summary.
			for range 2 {
				s, err := w.conv.StartSessionStream(context.Background(), w.student, w.chat.ID, "Next?", nil)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := run(s); err != nil {
					t.Fatal(err)
				}
			}
			if calls != c.calls {
				t.Fatalf("summarizer called %d times, want %d", calls, c.calls)
			}
			for _, got := range w.prov.got {
				n := 0
				for _, m := range got {
					if m.Role == "system" && strings.HasPrefix(m.Content, summaryIntro) {
						n++
					}
				}
				if n != c.summaries {
					t.Fatalf("%d summaries in the context, want %d", n, c.summaries)
				}
				if tokensOf(got) > contextMaxTokens-contextReserveTokens+tokensOf(got[:1]) {
					t.Fatalf("context of %d tokens is over the budget", tokensOf(got))
				}
			}
			chat := w.chats.byID[w.chat.ID]
			if (chat.ContextSummary != nil) != (c.summaries > 0) {
				t.Fatalf("stored summary %v", chat.ContextSummary)
			}
		})
	}
}

// A task's delete removes its chats' image objects too (the rows go with
// the cascade).
func TestTaskDeleteRemovesOtherFiles(t *testing.T) {
	for _, c := range []struct {
		name string
		keys []string
	}{{"images in its chats", []string{"chat-images/a", "chat-images/b"}}, {"none", nil}} {
		t.Run(c.name, func(t *testing.T) {
			w := newChatWorld()
			owner := &model.User{ID: w.class.OwnerID, Role: model.RoleTeacher}
			files := &recordFiles{keys: c.keys}
			w.taskSvc.AddTaskFiles(files)
			if err := w.taskSvc.Delete(context.Background(), owner, w.task("Forces", "").ID); err != nil {
				t.Fatal(err)
			}
			if !equal(files.removed, c.keys) {
				t.Fatalf("removed %v", files.removed)
			}
		})
	}
}

type recordFiles struct {
	keys, removed []string
}

func (r *recordFiles) TaskObjectKeys(context.Context, uuid.UUID) ([]string, error) {
	return r.keys, nil
}
func (r *recordFiles) RemoveObjects(_ context.Context, keys []string) {
	r.removed = append(r.removed, keys...)
}
