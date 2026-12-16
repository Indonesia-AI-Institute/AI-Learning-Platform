package service

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

// fakeChats is the chats table: one per student and task (D-024), with
// whether the student has sent a message.
type fakeChats struct {
	repository.SessionRepository
	byID    map[uuid.UUID]*model.ChatSession
	sent    map[uuid.UUID]bool
	prompts map[uuid.UUID]int
}

func newFakeChats() *fakeChats {
	return &fakeChats{byID: map[uuid.UUID]*model.ChatSession{}, sent: map[uuid.UUID]bool{}, prompts: map[uuid.UUID]int{}}
}

func (f *fakeChats) add(student, task uuid.UUID, sent bool, by *model.ChatCompletedBy) *model.ChatSession {
	c := &model.ChatSession{ID: uuid.New(), StudentID: student, TaskID: task}
	if by != nil {
		at := clock
		c.CompletedAt, c.CompletedBy = &at, by
	}
	f.byID[c.ID] = c
	f.sent[c.ID] = sent
	return c
}

func (f *fakeChats) Get(_ context.Context, id uuid.UUID) (*model.ChatSession, error) {
	if c, ok := f.byID[id]; ok {
		cp := *c
		return &cp, nil
	}
	return nil, nil
}

func (f *fakeChats) Open(_ context.Context, student, task uuid.UUID) (*model.ChatSession, bool, error) {
	for _, c := range f.byID {
		if c.StudentID == student && c.TaskID == task {
			cp := *c
			return &cp, false, nil
		}
	}
	c := f.add(student, task, false, nil)
	cp := *c
	return &cp, true, nil
}

func (f *fakeChats) ListByStudentTasks(_ context.Context, student uuid.UUID, tasks []uuid.UUID) ([]model.ChatSession, error) {
	var out []model.ChatSession
	for _, c := range f.byID {
		for _, t := range tasks {
			if c.StudentID == student && c.TaskID == t {
				out = append(out, *c)
			}
		}
	}
	return out, nil
}

func (f *fakeChats) SetContextSummary(_ context.Context, id uuid.UUID, summary string, until int) error {
	c := f.byID[id]
	c.ContextSummary, c.ContextSummaryUntil = &summary, &until
	return nil
}

// PromptCounts counts one message for a chat marked sent, unless prompts
// sets the number.
func (f *fakeChats) PromptCounts(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]int, error) {
	out := map[uuid.UUID]int{}
	for _, id := range ids {
		if n, ok := f.prompts[id]; ok {
			out[id] = n
		} else if f.sent[id] {
			out[id] = 1
		}
	}
	return out, nil
}

func (f *fakeChats) WithMessages(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for _, id := range ids {
		if f.sent[id] {
			out[id] = true
		}
	}
	return out, nil
}

func (f *fakeChats) Complete(_ context.Context, id uuid.UUID, at time.Time, by model.ChatCompletedBy) (bool, error) {
	c := f.byID[id]
	if c == nil || c.CompletedAt != nil || !f.sent[id] {
		return false, nil
	}
	c.CompletedAt, c.CompletedBy = &at, &by
	return true, nil
}

func (f *fakeChats) CompleteForTaskEnd(_ context.Context, task uuid.UUID, at time.Time) ([]model.ChatSession, error) {
	var out []model.ChatSession
	by := model.CompletedByTaskEnd
	for _, c := range f.byID {
		if c.TaskID == task && c.CompletedAt == nil && f.sent[c.ID] {
			c.CompletedAt, c.CompletedBy = &at, &by
			out = append(out, *c)
		}
	}
	return out, nil
}

func (f *fakeChats) ReopenTaskEnd(_ context.Context, tasks []uuid.UUID) (int64, error) {
	var n int64
	for _, c := range f.byID {
		for _, t := range tasks {
			if c.TaskID == t && c.CompletedBy != nil && *c.CompletedBy == model.CompletedByTaskEnd {
				c.CompletedAt, c.CompletedBy = nil, nil
				n++
			}
		}
	}
	return n, nil
}

func (f *fakeTasks) SetEndProcessed(_ context.Context, id uuid.UUID, at *time.Time) error {
	f.byID[id].EndedProcessedAt = at
	return nil
}

func (f *fakeTasks) ListWithoutDueDate(_ context.Context, class uuid.UUID) ([]model.Task, error) {
	var out []model.Task
	for _, t := range f.byID {
		if t.ClassID == class && t.DueDate == nil {
			out = append(out, *t)
		}
	}
	return out, nil
}

func (f *fakeTasks) ListByClass(_ context.Context, class uuid.UUID, _, _ int) ([]model.Task, error) {
	var out []model.Task
	for _, t := range f.byID {
		if t.ClassID == class {
			out = append(out, *t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out, nil
}

// recordQueue records the chats queued for classification.
type recordQueue struct{ chats []uuid.UUID }

func (q *recordQueue) QueueChat(_ context.Context, id uuid.UUID) error {
	q.chats = append(q.chats, id)
	return nil
}

// chatWorld is a class that is Active on the test clock (Mon 7 Dec, 16:00
// WIB) with a teacher, an enrolled student and tasks.
type chatWorld struct {
	*world
	chats   *fakeChats
	queue   *recordQueue
	ends    *TaskEndService
	class   *model.Class
	student *model.User
	other   *model.User
}

func newChatWorld() *chatWorld {
	w := &chatWorld{world: newWorld(), chats: newFakeChats(), queue: &recordQueue{}}
	w.sessionSvc = NewSessionService(w.chats, w.tasks, w.classes, w.enrollments, nil)
	w.sessionSvc.now = func() time.Time { return clock }
	w.sessionSvc.SetChatQueuer(w.queue)
	w.ends = NewTaskEndService(w.tasks, w.classes, w.chats, w.sessionSvc)
	w.ends.now = w.sessionSvc.now
	w.taskSvc.SetChats(w.sessionSvc)
	w.taskSvc.SetTaskEnds(w.ends)
	w.classSvc.SetTaskEnds(w.ends)
	w.class = w.classes.add(&model.Class{Name: "Physics", OwnerID: uuid.New(), StartDate: day("2026-12-01"), EndDate: day("2026-12-20")})
	w.student = &model.User{Role: model.RoleStudent}
	w.addUser(w.student)
	w.other = &model.User{Role: model.RoleStudent}
	w.addUser(w.other)
	w.enrollments.enroll(w.student.ID, w.class.ID)
	w.enrollments.enroll(w.other.ID, w.class.ID)
	return w
}

// task adds a task due at the given WIB time, or ending with the class.
func (w *chatWorld) task(title, due string) *model.Task {
	t := &model.Task{ID: uuid.New(), ClassID: w.class.ID, Title: title}
	if due != "" {
		d, _ := time.ParseInLocation("2006-01-02 15:04", due, model.SchoolZone)
		t.DueDate = &d
	}
	w.tasks.byID[t.ID] = t
	return t
}

func ptrBy(b model.ChatCompletedBy) *model.ChatCompletedBy { return &b }

func isPermissionWith(msg string) func(error) bool {
	return func(err error) bool { return isPermissionMsg(err, msg) }
}

// SS-2 and PRD p.7: Start chat opens the one chat, creating it only while
// chats are open; a student who never started gets none after the end.
func TestStartChat(t *testing.T) {
	cases := []struct {
		name        string
		due         string
		existing    bool
		sent        bool
		user        func(w *chatWorld) *model.User
		check       func(error) bool
		wantCreated bool
		wantStatus  model.ChatStatus
	}{
		{name: "first time creates an empty chat", due: "2026-12-10 23:59", check: noErr, wantCreated: true, wantStatus: model.ChatNotStarted},
		{name: "again returns the same chat", due: "2026-12-10 23:59", existing: true, sent: true, check: noErr, wantStatus: model.ChatInProgress},
		{name: "after the end without a chat", due: "2026-12-06 23:59",
			check: isPermissionWith("This task ended on Sun 6 Dec. Your chat stays readable but takes no new messages.")},
		{name: "after the end, the chat is still readable", due: "2026-12-06 23:59", existing: true, sent: true, check: noErr,
			wantStatus: model.ChatCompleted},
		{name: "a teacher cannot start one", due: "2026-12-10 23:59", user: func(w *chatWorld) *model.User { return w.teacher() },
			check: isPermissionWith("Only students can start a chat.")},
		{name: "a student not in the class", due: "2026-12-10 23:59", user: func(*chatWorld) *model.User {
			return &model.User{ID: uuid.New(), Role: model.RoleStudent}
		}, check: isPermission},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newChatWorld()
			task := w.task("T", c.due)
			var prior *model.ChatSession
			if c.existing {
				prior = w.chats.add(w.student.ID, task.ID, c.sent, nil)
			}
			user := w.student
			if c.user != nil {
				user = c.user(w)
			}
			v, created, err := w.sessionSvc.Start(context.Background(), user, task.ID)
			if !c.check(err) {
				t.Fatalf("err %v", err)
			}
			if err != nil {
				return
			}
			if created != c.wantCreated || v.Status != c.wantStatus {
				t.Fatalf("created %v status %s", created, v.Status)
			}
			if prior != nil && v.Chat.ID != prior.ID {
				t.Fatal("a second chat was made")
			}
			if len(w.chats.byID) != 1 {
				t.Fatalf("%d chats", len(w.chats.byID))
			}
		})
	}
}

// S-6, SS-4: only In progress, once, by the chat's student, while it takes
// messages; then it is queued for classification.
func TestCompleteTask(t *testing.T) {
	cases := []struct {
		name      string
		due       string
		sent      bool
		by        *model.ChatCompletedBy
		asOther   bool
		check     func(error) bool
		wantQueue int
	}{
		{name: "in progress", due: "2026-12-10 23:59", sent: true, check: noErr, wantQueue: 1},
		{name: "not started", due: "2026-12-10 23:59", check: valueIs(MsgCompleteNotStarted)},
		{name: "already completed", due: "2026-12-10 23:59", sent: true, by: ptrBy(model.CompletedByStudent), check: valueIs(MsgCompleteDone)},
		{name: "task ended", due: "2026-12-06 23:59", sent: true, check: valueIs(MsgCompleteDone)},
		{name: "another student's chat", due: "2026-12-10 23:59", sent: true, asOther: true,
			check: isPermissionWith("Only the student can complete this task.")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newChatWorld()
			task := w.task("T", c.due)
			chat := w.chats.add(w.student.ID, task.ID, c.sent, c.by)
			user := w.student
			if c.asOther {
				user = w.other
			}
			v, err := w.sessionSvc.Complete(context.Background(), user, chat.ID)
			if !c.check(err) {
				t.Fatalf("err %v", err)
			}
			if len(w.queue.chats) != c.wantQueue {
				t.Fatalf("queued %v", w.queue.chats)
			}
			if err != nil {
				return
			}
			stored := w.chats.byID[chat.ID]
			if v.Status != model.ChatCompleted || *stored.CompletedBy != model.CompletedByStudent ||
				v.ReadOnlyReason != model.ReadOnlyCompleted || v.ReadOnlyNote != model.MsgChatCompleted {
				t.Fatalf("view %+v stored %+v", v, stored)
			}
			// A second click changes nothing.
			if _, err := w.sessionSvc.Complete(context.Background(), user, chat.ID); !isValue(err, MsgCompleteDone) {
				t.Fatalf("second complete: %v", err)
			}
		})
	}
}

// PRD flow 5 and the edge cases: every send re-checks who writes, the
// enrolment, the task's end and the chat's completion.
func TestCanSend(t *testing.T) {
	ended := "This task ended on Sun 6 Dec. Your chat stays readable but takes no new messages."
	cases := []struct {
		name  string
		due   string
		by    *model.ChatCompletedBy
		user  func(w *chatWorld) *model.User
		setup func(w *chatWorld)
		check func(error) bool
	}{
		{name: "open", due: "2026-12-10 23:59", check: noErr},
		{name: "a teacher reads but does not write", due: "2026-12-10 23:59",
			user: func(w *chatWorld) *model.User { return w.teacher() }, check: isPermissionWith(MsgOnlyStudentWrites)},
		{name: "another student", due: "2026-12-10 23:59", user: func(w *chatWorld) *model.User { return w.other },
			check: isPermissionWith(MsgOnlyStudentWrites)},
		{name: "completed by the student", due: "2026-12-10 23:59", by: ptrBy(model.CompletedByStudent),
			check: isPermissionWith(model.MsgChatCompleted)},
		{name: "task ended a minute ago, before the check", due: "2026-12-07 15:59", check: isPermissionWith(
			"This task ended on Mon 7 Dec. Your chat stays readable but takes no new messages.")},
		{name: "locked by the end job", due: "2026-12-06 23:59", by: ptrBy(model.CompletedByTaskEnd), check: isPermissionWith(ended)},
		{name: "removed from the class", due: "2026-12-10 23:59", setup: func(w *chatWorld) {
			w.enrollments.rows = nil
		}, check: isPermission},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newChatWorld()
			task := w.task("T", c.due)
			chat := w.chats.add(w.student.ID, task.ID, true, c.by)
			if c.setup != nil {
				c.setup(w)
			}
			user := w.student
			if c.user != nil {
				user = c.user(w)
			}
			if err := w.sessionSvc.CanSend(context.Background(), user, chat); !c.check(err) {
				t.Fatalf("err %v", err)
			}
		})
	}
}

// S-4: a student's task list carries their own status and chat.
func TestTaskListStatus(t *testing.T) {
	w := newChatWorld()
	notStarted := w.task("A not started", "2026-12-10 23:59")
	opened := w.task("B opened, no message", "2026-12-10 23:59")
	going := w.task("C in progress", "2026-12-10 23:59")
	done := w.task("D completed", "2026-12-10 23:59")
	ended := w.task("E ended", "2026-12-06 23:59")
	w.chats.add(w.student.ID, opened.ID, false, nil)
	w.chats.add(w.student.ID, going.ID, true, nil)
	w.chats.add(w.student.ID, done.ID, true, ptrBy(model.CompletedByStudent))
	w.chats.add(w.student.ID, ended.ID, true, nil)
	w.chats.add(w.other.ID, notStarted.ID, true, nil) // someone else's chat

	views, err := w.taskSvc.ListByClass(context.Background(), w.student, w.class.ID, 0, 20)
	if err != nil {
		t.Fatal(err)
	}
	want := map[uuid.UUID]model.ChatStatus{
		notStarted.ID: model.ChatNotStarted, opened.ID: model.ChatNotStarted, going.ID: model.ChatInProgress,
		done.ID: model.ChatCompleted, ended.ID: model.ChatCompleted,
	}
	for _, v := range views {
		t.Run(v.Task.Title, func(t *testing.T) {
			if v.My == nil || v.My.Status != want[v.Task.ID] {
				t.Fatalf("my %+v, want %s", v.My, want[v.Task.ID])
			}
			if (v.My.ChatID == nil) != (v.Task.ID == notStarted.ID) {
				t.Fatalf("chat id %v", v.My.ChatID)
			}
		})
	}
	teacherViews, _ := w.taskSvc.ListByClass(context.Background(), &model.User{ID: w.class.OwnerID, Role: model.RoleTeacher}, w.class.ID, 0, 20)
	if len(teacherViews) == 0 || teacherViews[0].My != nil {
		t.Fatal("a teacher's list has no own status")
	}
}

// E-3, E-4: the end job locks chats with messages, leaves the others Not
// started and a student's completion as it is, queues what it locked, and
// does nothing the second time or before the end.
func TestTaskEndProcess(t *testing.T) {
	cases := []struct {
		name       string
		due        string
		processed  bool
		wantLocked int
		wantMarked bool
	}{
		{"ended", "2026-12-06 23:59", false, 2, true},
		{"already processed", "2026-12-06 23:59", true, 0, true},
		{"not ended yet (moved since it was queued)", "2026-12-10 23:59", false, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newChatWorld()
			task := w.task("T", c.due)
			if c.processed {
				at := clock
				task.EndedProcessedAt = &at
			}
			a := w.chats.add(w.student.ID, task.ID, true, nil)
			b := w.chats.add(w.other.ID, task.ID, true, nil)
			third := &model.User{Role: model.RoleStudent}
			w.addUser(third)
			empty := w.chats.add(third.ID, task.ID, false, nil)
			fourth := &model.User{Role: model.RoleStudent}
			w.addUser(fourth)
			mine := w.chats.add(fourth.ID, task.ID, true, ptrBy(model.CompletedByStudent))

			n, err := w.ends.Process(context.Background(), task.ID)
			if err != nil || n != c.wantLocked || len(w.queue.chats) != c.wantLocked {
				t.Fatalf("locked %d, queued %v, err %v", n, w.queue.chats, err)
			}
			if (w.tasks.byID[task.ID].EndedProcessedAt != nil) != c.wantMarked {
				t.Fatal("ended_processed_at")
			}
			if c.wantLocked > 0 {
				for _, id := range []uuid.UUID{a.ID, b.ID} {
					if by := w.chats.byID[id].CompletedBy; by == nil || *by != model.CompletedByTaskEnd {
						t.Fatalf("chat %v not locked by the end", id)
					}
				}
			}
			if w.chats.byID[empty.ID].CompletedAt != nil || *w.chats.byID[mine.ID].CompletedBy != model.CompletedByStudent {
				t.Fatal("an empty chat was completed, or a student's completion changed")
			}
			if again, _ := w.ends.Process(context.Background(), task.ID); again != 0 {
				t.Fatalf("second run locked %d", again)
			}
		})
	}
}

// E-5, D-024 Q-3: an end moved into the future reopens chats locked by the
// end (due date, or the class end for tasks without one); a student's
// completion stays; an end still in the past reopens nothing.
func TestReopenOnExtend(t *testing.T) {
	cases := []struct {
		name       string
		due        string // "" = ends with the class
		classEnd   string
		newDue     string // task update; "" = class update instead
		newEnd     string
		wantReopen bool
	}{
		{name: "due date moved into the future", due: "2026-12-06 23:59", classEnd: "2026-12-20", newDue: "2026-12-12 23:59", wantReopen: true},
		{name: "due date moved but still past", due: "2026-12-05 23:59", classEnd: "2026-12-20", newDue: "2026-12-06 23:59"},
		{name: "class end moved, task ends with the class", classEnd: "2026-12-06", newEnd: "2026-12-30", wantReopen: true},
		{name: "class end moved, task has its own due date", due: "2026-12-06 23:59", classEnd: "2026-12-06", newEnd: "2026-12-30"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newChatWorld()
			w.class.StartDate, w.class.EndDate = day("2026-12-01"), day(c.classEnd)
			task := w.task("T", c.due)
			ended := w.chats.add(w.student.ID, task.ID, true, nil)
			mine := w.chats.add(w.other.ID, task.ID, true, ptrBy(model.CompletedByStudent))
			if _, err := w.ends.Process(context.Background(), task.ID); err != nil {
				t.Fatal(err)
			}
			owner := &model.User{ID: w.class.OwnerID, Role: model.RoleTeacher}
			w.users.byID[owner.ID] = owner
			var err error
			if c.newDue != "" {
				d, _ := time.ParseInLocation("2006-01-02 15:04", c.newDue, model.SchoolZone)
				_, err = w.taskSvc.Update(context.Background(), owner, task.ID, map[string]any{"due_date": &d})
			} else {
				_, err = w.classSvc.Update(context.Background(), owner, w.class.ID, ClassInput{
					Name: w.class.Name, StartDate: w.class.StartDate, EndDate: day(c.newEnd),
				})
			}
			if err != nil {
				t.Fatal(err)
			}
			reopened := w.chats.byID[ended.ID].CompletedAt == nil
			if reopened != c.wantReopen {
				t.Fatalf("reopened %v, want %v", reopened, c.wantReopen)
			}
			if c.wantReopen && w.tasks.byID[task.ID].EndedProcessedAt != nil {
				t.Fatal("ended_processed_at not cleared")
			}
			if *w.chats.byID[mine.ID].CompletedBy != model.CompletedByStudent {
				t.Fatal("a student's completion was reopened")
			}
		})
	}
}

// PRD S-8 "Prompts" (D-031 Q-4): a chat carries how many messages its
// student has sent, and a chat with none is Not started.
func TestChatPromptsCount(t *testing.T) {
	cases := []struct {
		name    string
		prompts int
		status  model.ChatStatus
	}{
		{"none", 0, model.ChatNotStarted},
		{"one", 1, model.ChatInProgress},
		{"several", 7, model.ChatInProgress},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newChatWorld()
			chat := w.chats.add(w.student.ID, w.task("Forces", "").ID, c.prompts > 0, nil)
			w.chats.prompts[chat.ID] = c.prompts
			v, err := w.sessionSvc.View(context.Background(), w.student, chat.ID)
			if err != nil {
				t.Fatal(err)
			}
			if v.Prompts != c.prompts || v.Status != c.status {
				t.Fatalf("prompts %d status %s, want %d %s", v.Prompts, v.Status, c.prompts, c.status)
			}
		})
	}
}
