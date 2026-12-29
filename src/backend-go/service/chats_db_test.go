package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/queue"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

// A statement that fails in a chat call reaches the caller; only what
// follows a completed chat (its analytics) is logged instead.
func TestChatDatabaseFailures(t *testing.T) {
	view := func(u *model.User) func(r *rig) error {
		return func(r *rig) error { return only(r.sessions.View(bg, u, idChat)) }
	}
	task := &model.Task{ID: idTask, ClassID: idClass, Title: "Essay"}
	sweep(t, []dbCase{
		{"view as the student", school(), view(ani), nil},
		{"view as the teacher", school(), view(budi), nil},
		{"list the student's chats", school(q(`EXISTS (SELECT 1 FROM chat_histories h`, chatRow)),
			func(r *rig) error { return only(r.sessions.MyChats(bg, ani, 0, 10)) }, nil},
		{"list for a teacher", school(), func(r *rig) error {
			return only(r.sessions.ListForTeacher(bg, budi, idStudent, &idTask, 0, 10))
		}, nil},
		{"one chat for a teacher", school(), func(r *rig) error { return only(r.sessions.GetForTeacher(bg, budi, idChat)) }, nil},
		{"open the chat that exists", school(), func(r *rig) error { return only2(r.sessions.Start(bg, ani, idTask)) }, nil},
		{"open a new chat", school(q(chatsOnTask), q(`FROM "chat_sessions" WHERE student_id = $1 AND task_id = $2`, chatRow)),
			func(r *rig) error { return only2(r.sessions.Start(bg, ani, idTask)) }, nil},
		{"may send", school(), func(r *rig) error {
			return r.sessions.CanSend(bg, ani, &model.ChatSession{ID: idChat, StudentID: idStudent, TaskID: idTask})
		}, nil},
		{"complete", school(q(chatByID, chatRow).Once(), q(chatByID, doneRow)),
			func(r *rig) error { return only(r.sessions.Complete(bg, ani, idChat)) },
			[]string{`FROM "chat_histories" WHERE session_id = $1`, `"session_analytics"`, "BEGIN", "COMMIT"}},
		{"statuses of chats on one task", school(), func(r *rig) error {
			got, err := r.sessions.Statuses(bg, []model.ChatSession{{ID: idChat, TaskID: idTask}, {ID: idOther, TaskID: idTask}})
			if err == nil && (got[idChat] != model.ChatInProgress || got[idOther] != model.ChatNotStarted) {
				t.Errorf("statuses %v", got)
			}
			return err
		}, nil},
		{"keep a context summary", nil, func(r *rig) error { return r.sessions.SaveContextSummary(bg, idChat, "s", 3) }, nil},
		{"tasks with my chat", school(), func(r *rig) error { return only(r.tasks.ListByClass(bg, ani, idClass, 0, 10)) }, nil},
		{"one task with my chat", school(), func(r *rig) error { return only(r.tasks.Detail(bg, ani, idTask)) }, nil},
		{"tasks that ended", []step{q(`FROM "tasks" JOIN classes`, taskRow), q(`FROM "classes" WHERE id IN`, endedRow)},
			func(r *rig) error {
				got, err := r.ends.Due(bg, clock)
				if err == nil && (len(got) != 1 || got[0].TaskID != idTask) {
					t.Errorf("due %v", got)
				}
				return err
			}, nil},
		{"end a task", []step{q(taskByID, taskRow), q(classByID, endedRow)},
			func(r *rig) error { return only(r.ends.Process(bg, idTask)) }, nil},
		{"reopen a class", []step{q(`due_date IS NULL`, row{"id": idTask, "class_id": idClass, "ended_processed_at": clock})},
			func(r *rig) error {
				return r.ends.ReopenClass(bg, &model.Class{ID: idClass, StartDate: day("2026-12-01"), EndDate: day("2027-01-31")})
			}, nil},
		{"chat is open", school(), func(r *rig) error { return only(r.sessions.ChatOpen(bg, idStudent, task)) }, nil},
	})
}

// What a chat call refuses when a row is missing or belongs to another.
func TestChatRefusals(t *testing.T) {
	start := func(r *rig) error { return only2(r.sessions.Start(bg, ani, idTask)) }
	complete := func(u *model.User) func(r *rig) error {
		return func(r *rig) error { return only(r.sessions.Complete(bg, u, idChat)) }
	}
	send := func(r *rig) error {
		return r.sessions.CanSend(bg, ani, &model.ChatSession{ID: idChat, StudentID: idStudent, TaskID: idTask})
	}
	refuse(t, []refusal{
		{"start on a missing task", nil, start, valueIs(msgNoTask)},
		{"start on a task whose class is gone", []step{q(taskByID, taskRow)}, start, valueIs(msgNoClass)},
		{"send on a missing task", nil, send, valueIs(msgNoTask)},
		{"send on a task whose class is gone", []step{q(taskByID, taskRow)}, send, valueIs(msgNoClass)},
		{"complete a missing chat", nil, complete(ani), valueIs(MsgNoChat)},
		{"complete another's chat", school(), complete(budi), deniedIs("Only the student can complete this task.")},
		{"complete a chat a second tab completed", school(x(`UPDATE chat_sessions s SET`, 0)), complete(ani), valueIs(MsgCompleteDone)},
		{"view a missing chat", nil, func(r *rig) error { return only(r.sessions.View(bg, ani, idChat)) }, valueIs("Session not found.")},
		{"a teacher lists their own chats", nil, func(r *rig) error { return only(r.sessions.MyChats(bg, budi, 0, 10)) },
			deniedIs("Only students can access their sessions.")},
	})
}

// The end of a task completes its chats and queues them; a queue that is
// down does not undo the completion (the sweep queues them later, E-6).
func TestTaskEndQueues(t *testing.T) {
	for _, c := range []struct {
		name   string
		queue  error
		events []string
	}{
		{"queued", nil, []string{events.ClassificationQueued, events.TaskEnded}},
		{"queue down", errors.New("redis is down"), []string{events.TaskEnded}},
	} {
		t.Run(c.name, func(t *testing.T) {
			ended := row{"id": idChat, "student_id": idStudent, "task_id": idTask, "completed_by": model.CompletedByTaskEnd}
			w := dbtest.NewWorld(q(taskByID, taskRow), q(classByID, endedRow), q(`WHERE s.task_id = $3 AND s.completed_at IS NULL`, ended))
			r := newRig(t, w.DB)
			enq := &recordingQueue{err: c.queue}
			r.sessions.SetChatQueuer(NewICAPQueue(repository.NewICAPRepository(w.DB), enq, queue.SourceScheduler))
			got, err := r.ends.Process(bg, idTask)
			if err != nil || got != 1 || len(enq.tasks) != 1 {
				t.Fatalf("completed %d, queued %d, err %v", got, len(enq.tasks), err)
			}
			if names := r.events.names(); !equal(names, c.events) {
				t.Fatalf("events %v, want %v", names, c.events)
			}
		})
	}
}

func equal[T comparable](a, b []T) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// A failed statement while a send is prepared reaches the student as an
// error, before any token.
func TestSendDatabaseFailures(t *testing.T) {
	send := func(images ...uuid.UUID) func(r *rig) error {
		return func(r *rig) error {
			s, err := r.chat.StartSessionStream(bg, ani, idChat, "Why?", images)
			if err == nil {
				s.release()
				s.stream.Close()
			}
			return err
		}
	}
	message := row{"id": idMessage, "session_id": idChat, "role": model.MessageRoleUser, "status": model.MessageCompleted, "content": "Why?", "message_index": 1}
	sweep(t, []dbCase{
		{"send", school(), send(), nil},
		{"send an image", school(n(`FROM "chat_images" WHERE id IN`, 1)), send(idImage), nil},
		{"retry", school(q(`ORDER BY message_index DESC`, message)), func(r *rig) error {
			s, err := r.chat.RetrySessionStream(bg, ani, idChat)
			if err == nil {
				s.release()
				s.stream.Close()
			}
			return err
		}, nil},
		{"history", []step{q(`FROM "chat_histories"`, message)}, func(r *rig) error { return only(r.chat.History(bg, idChat)) }, nil},
	})
	refuse(t, []refusal{
		{"images before they are set up", school(), func(r *rig) error {
			r.chat.SetChatImages(nil)
			return send(idImage)(r)
		}, valueIs(MsgNoChatImages)},
		{"retry an empty chat", school(), func(r *rig) error { return only(r.chat.RetrySessionStream(bg, ani, idChat)) },
			conflictIs(msgNothingToRetry)},
	})
}

// The images of a chat: uploads, reads, attaching and clean-up.
func TestChatImageDatabaseFailures(t *testing.T) {
	image := row{"id": idImage, "class_id": idClass, "session_id": idChat, "object_key": "k", "content_type": "image/png"}
	open := func(prepare func(r *rig)) func(r *rig) error {
		return func(r *rig) error {
			_ = r.store.Put(bg, "k", reader(pngBytes), int64(len(pngBytes)), "image/png")
			if prepare != nil {
				prepare(r)
			}
			return only2(r.chatImages.Open(bg, ani, idImage))
		}
	}
	upload := func(r *rig) error {
		return only(r.chatImages.Upload(bg, ani, idChat, int64(len(pngBytes)), reader(pngBytes)))
	}
	imageByID := q(`FROM "chat_images" WHERE id = $1`, image)
	keys := q(`SELECT "object_key" FROM "chat_images"`, row{"object_key": "k"})
	sweep(t, []dbCase{
		{"upload", school(), upload, nil},
		{"open", school(imageByID), open(nil), nil},
		{"check", []step{n(`FROM "chat_images" WHERE id IN`, 1)}, func(r *rig) error { return r.chatImages.Check(bg, idChat, []uuid.UUID{idImage}) }, nil},
		{"attach", nil, func(r *rig) error { return r.chatImages.Attach(bg, idChat, idMessage, []uuid.UUID{idImage}) }, nil},
		{"attach fewer than asked is only logged", nil, func(r *rig) error {
			return r.chatImages.Attach(bg, idChat, idMessage, []uuid.UUID{idImage, idOther})
		}, nil},
		{"by message", []step{q(`FROM "chat_images"`, row{"id": idImage, "message_id": idMessage})}, func(r *rig) error {
			got, err := r.chatImages.ByMessage(bg, idChat)
			if err == nil && len(got[idMessage]) != 1 {
				t.Errorf("by message %v", got)
			}
			return err
		}, nil},
		{"keys of a class", []step{keys}, func(r *rig) error { return only(r.chatImages.ObjectKeys(bg, idClass)) }, nil},
		{"keys of a task", []step{keys}, func(r *rig) error { return only(r.chatImages.TaskObjectKeys(bg, idTask)) }, nil},
		{"sweep", []step{q(`DELETE FROM chat_images`, row{"object_key": "k"})}, func(r *rig) error {
			got, err := r.chatImages.Sweep(bg)
			if err == nil && got != 1 {
				t.Errorf("swept %d", got)
			}
			return err
		}, nil},
	})
	refuse(t, []refusal{
		{"open a missing image", nil, open(nil), valueIs(msgNoImage)},
		{"open an image whose object is gone", school(imageByID), open(func(r *rig) { _ = r.store.Memory.Delete(bg, "k") }), valueIs(msgNoImage)},
		{"open while storage is down", school(imageByID), open(func(r *rig) { r.store.getErr = errStorage }), errIs(errStorage)},
		{"upload while storage is down", school(), func(r *rig) error { r.store.FailPut = errStorage; return upload(r) }, errIs(errStorage)},
		{"upload to a task that was just deleted", school(q(taskByID, taskRow).Once(), q(taskByID)), upload, valueIs(msgNoTask)},
	})
}

var errStorage = errors.New("storage is down")

// Images that cannot be read are left out of what the tutor sees; the
// reply goes on without them.
func TestLoadSkipsUnreadableImages(t *testing.T) {
	for _, c := range []struct {
		name  string
		steps []step
		store func(s *flakyStore)
		want  int
	}{
		{"readable", []step{q(`_images" WHERE id = $1`, row{"id": idImage, "object_key": "k"})}, func(*flakyStore) {}, 1},
		{"no such image", nil, func(*flakyStore) {}, 0},
		{"the lookup fails", []step{q(`_images" WHERE id = $1`).Fails(errDB)}, func(*flakyStore) {}, 0},
		{"storage is down", []step{q(`_images" WHERE id = $1`, row{"id": idImage, "object_key": "k"})},
			func(s *flakyStore) { s.getErr = errStorage }, 0},
		{"the object breaks off", []step{q(`_images" WHERE id = $1`, row{"id": idImage, "object_key": "k"})},
			func(s *flakyStore) { s.body = brokenBody{} }, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, dbtest.NewWorld(c.steps...).DB)
			_ = r.store.Put(bg, "k", reader(pngBytes), int64(len(pngBytes)), "image/png")
			c.store(r.store)
			for name, load := range map[string]func(context.Context, []uuid.UUID) []TutorImage{"chat": r.chatImages.Load, "task": r.taskImages.Load} {
				if got := load(bg, []uuid.UUID{idImage}); len(got) != c.want {
					t.Errorf("%s images: %d, want %d", name, len(got), c.want)
				}
			}
		})
	}
}

// Removing objects is best effort: a failure is logged and the others are
// still removed.
func TestRemoveObjectsIsBestEffort(t *testing.T) {
	for _, c := range []struct {
		name   string
		remove func(r *rig, keys []string)
	}{
		{"materials", func(r *rig, keys []string) { r.materials.RemoveObjects(bg, keys) }},
		{"task images", func(r *rig, keys []string) { r.taskImages.RemoveObjects(bg, keys) }},
		{"chat images", func(r *rig, keys []string) { r.chatImages.RemoveObjects(bg, keys) }},
		{"literacy images", func(r *rig, keys []string) { r.bank.removeObjects(bg, keys) }},
		{"a class copy", func(r *rig, keys []string) { r.copies.remove(bg, keys) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, dbtest.NewWorld().DB)
			_ = r.store.Put(bg, "k", reader(pngBytes), int64(len(pngBytes)), "image/png")
			r.store.deleteErr = errStorage
			c.remove(r, []string{"k"})
			if len(r.store.Keys()) != 1 {
				t.Fatal("the failing delete removed the object")
			}
			r.store.deleteErr = nil
			c.remove(r, []string{"k", "missing"})
			if left := r.store.Keys(); len(left) != 0 {
				t.Fatalf("left %v", left)
			}
		})
	}
}

// A completed chat's figures: averages and tokens from its messages, the
// finish reason of its last reply, and one row per chat.
func TestFinalizeAnalytics(t *testing.T) {
	first, last := clock.Add(-10*time.Minute), clock
	const update, insert = `UPDATE "session_analytics" SET`, `INSERT INTO "session_analytics"`
	messages := func(meta any) []step {
		return []step{
			q(`SELECT "content" FROM "chat_histories"`, row{"content": "Why?"}, row{"content": "Because"}),
			q(`MIN(created_at) AS first`, row{"first": first, "last": last}),
			q(`SUM(input_tokens)`, row{"in": 30, "out": 12}),
			q(`"message_metadata"`, row{"message_metadata": meta}),
		}
	}
	for _, c := range []struct {
		name    string
		steps   []step
		inserts int
	}{
		{"a chat with a row is updated", messages(`{"finish_reason": "stop"}`), 0},
		{"a new chat gets a row", append(messages(`{"finish_reason": "stop"}`), x(update, 0)), 1},
		{"metadata without a reason", append(messages(`{"finish_reason": null}`), x(update, 0)), 1},
		{"broken metadata", append(messages(`not json`), x(update, 0)), 1},
		{"an empty chat", []step{x(update, 0), q(`MIN(created_at) AS first`, row{"first": nil, "last": nil})}, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			chat := &model.ChatSession{ID: idChat, StudentID: idStudent, TaskID: idTask}
			w := dbtest.NewWorld(c.steps...)
			if err := NewAnalyticsService(w.DB).Finalize(bg, chat); err != nil {
				t.Fatal(err)
			}
			if w.Sent(update) != 1 || w.Sent(insert) != c.inserts {
				t.Fatalf("sent\n%v", w.Log())
			}
			sweep(t, []dbCase{{"and its failures", c.steps, func(r *rig) error { return r.analytics.Finalize(bg, chat) }, nil}})
		})
	}
}

// The per-chat aggregates behind /analytics/*.
func TestAnalyticsReads(t *testing.T) {
	student := row{"user_id": idStudent, "student_name": "Ani", "sessions": 2, "prompts": 5, "tokens": 90, "avg": 12.345, "duration": 60, "last_active": clock}
	list := func(got []model.StudentAnalytics, err error) error {
		if err == nil && (len(got) != 1 || got[0].StudentName != "Ani" || got[0].TotalPrompts != 5 || float64(got[0].AvgPromptLength) != 12.35) {
			t.Errorf("students %+v", got)
		}
		return err
	}
	sweep(t, []dbCase{
		{"of a user", []step{q(`FROM session_analytics WHERE user_id = $1`, row{"sessions": 2, "prompts": 5, "avg": 12.345})}, func(r *rig) error {
			got, err := r.analytics.ForUser(bg, idStudent)
			if err == nil && (got.TotalSessions != 2 || float64(got.AvgPromptLength) != 12.35) {
				t.Errorf("user %+v", got)
			}
			return err
		}, nil},
		{"of a class, for its owner", []step{q(`WHERE classes.id = $1 AND classes.owner_id = $2`, student)},
			func(r *rig) error { return list(r.analytics.ForClass(bg, idClass, &idTeacher)) }, nil},
		{"of a class, for an admin", []step{q(`WHERE classes.id = $1 GROUP BY`, student)},
			func(r *rig) error { return list(r.analytics.ForClass(bg, idClass, nil)) }, nil},
		{"of a task", []step{q(`WHERE session_analytics.task_id = $1 AND classes.owner_id = $2`, student)},
			func(r *rig) error { return list(r.analytics.ForTask(bg, idTask, &idTeacher)) }, nil},
		{"of a chat", []step{q(`FROM "session_analytics" WHERE chat_session_id = $1`, row{"chat_session_id": idChat, "user_id": idStudent, "total_prompts": 5})},
			func(r *rig) error {
				got, err := r.analytics.ForSession(bg, idChat)
				if err == nil && (got.StudentID != idStudent.String() || got.TotalPrompts != 5) {
					t.Errorf("chat %+v", got)
				}
				return err
			}, nil},
		{"of a chat without figures", nil, func(r *rig) error {
			got, err := r.analytics.ForSession(bg, idChat)
			if got != nil {
				t.Errorf("chat %+v", got)
			}
			return err
		}, nil},
	})
}
