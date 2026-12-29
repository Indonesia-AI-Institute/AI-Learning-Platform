package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/agent"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/storage"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// These tests run the services on the real repositories over a mocked
// database (dbtest), for what the in-memory fakes cannot show: what a
// service answers when a statement fails, and its smaller refusals.

type (
	step = dbtest.Step
	row  = dbtest.Row
)

var (
	q     = dbtest.Q
	x     = dbtest.X
	n     = dbtest.N
	bg    = context.Background()
	errDB = dbtest.ErrDB
)

func uid(b byte) uuid.UUID { return uuid.UUID{15: b} }

func ptr[T any](v T) *T { return &v }

// The one class, its people and its task that school() answers with.
var (
	idTeacher, idStudent, idClass, idTask, idChat = uid(1), uid(2), uid(3), uid(4), uid(5)
	idAgent, idMessage, idImage, idConn, idOther  = uid(6), uid(7), uid(8), uid(9), uid(10)
	idAttempt, idAnswer, idQuestion               = uid(11), uid(12), uid(13)

	budi    = &model.User{ID: idTeacher, Role: model.RoleTeacher, Status: model.StatusActive, FullName: "Budi"}
	ani     = &model.User{ID: idStudent, Role: model.RoleStudent, Status: model.StatusActive, FullName: "Ani"}
	someone = &model.User{ID: idOther, Role: model.RoleTeacher, Status: model.StatusActive, FullName: "Sari"}

	classRow = row{"id": idClass, "owner_id": idTeacher, "name": "7A", "start_date": day("2026-12-01"), "end_date": day("2027-01-31")}
	endedRow = row{"id": idClass, "owner_id": idTeacher, "name": "7A", "start_date": day("2026-10-01"), "end_date": day("2026-11-30")}
	taskRow  = row{"id": idTask, "class_id": idClass, "title": "Essay", "description": "<p>Write</p>", "agent_id": idAgent, "updated_at": clock}
	chatRow  = row{"id": idChat, "student_id": idStudent, "task_id": idTask, "created_at": clock.Add(-30 * time.Minute)}
	doneRow  = row{"id": idChat, "student_id": idStudent, "task_id": idTask, "created_at": clock.Add(-30 * time.Minute),
		"completed_at": clock, "completed_by": model.CompletedByStudent}
	agentRow = row{"id": idAgent, "name": "Tutor", "is_shared": true}
	userRow  = row{"id": idTeacher, "full_name": "Budi", "email": "b@x.id", "role": model.RoleTeacher, "status": model.StatusActive}
)

// plus is a row with one more column.
func plus(r row, column string, v any) row {
	out := row{column: v}
	for k, old := range r {
		if k != column {
			out[k] = old
		}
	}
	return out
}

const (
	classByID   = `FROM "classes" WHERE id = $1`
	taskByID    = `FROM "tasks" WHERE id = $1`
	chatByID    = `FROM "chat_sessions" WHERE id = $1`
	chatsOnTask = `FROM "chat_sessions" WHERE student_id = $1 AND task_id IN`
	enrolment   = `FROM "enrollments" WHERE student_id = $1 AND class_id = $2`
	agentByID   = `FROM "tutor_agents" WHERE id = $1`
	userByID    = `FROM "users" WHERE id = $1`
	prompts     = `GROUP BY "session_id"`
)

// rightHash is "right-password-1" hashed once: hashing is slow, more so with
// -race.
var rightHash = sync.OnceValue(func() string {
	hash, err := utils.HashPassword("right-password-1")
	if err != nil {
		panic(err)
	}
	return hash
})

// school is a class that runs at the tests' clock, with its teacher, an
// enrolled student, a task and that student's chat. The steps in over are
// matched first.
func school(over ...step) []step {
	return append(append([]step{}, over...),
		q(classByID, classRow),
		q(enrolment, row{"id": idOther, "student_id": idStudent, "class_id": idClass}),
		q(taskByID, taskRow),
		q(`FROM "tasks" WHERE class_id = $1 ORDER BY`, taskRow),
		q(chatByID, chatRow),
		q(chatsOnTask, chatRow),
		q(prompts, row{"session_id": idChat, "n": 2}),
		q(`SELECT DISTINCT "session_id"`, row{"session_id": idChat}),
		q(agentByID, agentRow),
		q(`FROM "tutor_agents" WHERE is_default`, agentRow),
	)
}

// flakyStore is a bucket whose parts can be made to fail.
type flakyStore struct {
	*storage.Memory
	getErr, deleteErr error
	body              io.ReadCloser // what Get opens instead of the object
}

func (s *flakyStore) Get(ctx context.Context, key string) (*storage.Object, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	if s.body != nil {
		return &storage.Object{Body: s.body}, nil
	}
	return s.Memory.Get(ctx, key)
}

func (s *flakyStore) Delete(ctx context.Context, key string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	return s.Memory.Delete(ctx, key)
}

// brokenBody fails as soon as it is read.
type brokenBody struct{}

var errReset = errors.New("connection reset")

func (brokenBody) Read([]byte) (int, error) { return 0, errReset }
func (brokenBody) Close() error             { return nil }

// rig is every service on one database, wired as main.go wires them.
type rig struct {
	store      *flakyStore
	events     *recorder
	provider   *scriptProvider
	box        *utils.SecretBox
	multimodal bool
	testErr    error // what a connection test answers

	auth        *AuthService
	setup       *SetupService
	users       *UserAdminService
	classes     *ClassService
	copies      *ClassCopyService
	enrollments *EnrollmentService
	tasks       *TaskService
	agents      *TutorAgentService
	catalog     *AdminCatalogService
	materials   *MaterialService
	taskImages  *TaskImageService
	chatImages  *ChatImageService
	sessions    *SessionService
	ends        *TaskEndService
	chat        *ConversationService
	analytics   *AnalyticsService
	reviews     *ChatReviewService
	settings    *AISettingsService
	bank        *LiteracyBankService
	test        *LiteracyTestService
	literacy    *LiteracyService
	admins      *AdminDashboardService
	teachers    *TeacherDashboardService
	students    *StudentDashboardService
}

var testJWT = utils.NewJWT("secret", utils.AccessTokenTTL)

func newRig(t *testing.T, db *gorm.DB) *rig {
	t.Helper()
	now := func() time.Time { return clock }
	users, classes, enrollments := repository.NewUserRepository(db), repository.NewClassRepository(db), repository.NewEnrollmentRepository(db)
	tasks, sessions, insights := repository.NewTaskRepository(db), repository.NewSessionRepository(db), repository.NewAdminInsightsRepository(db)
	box, err := utils.NewSecretBox(bytes.Repeat([]byte{3}, 32))
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{store: &flakyStore{Memory: storage.NewMemory()}, events: &recorder{t: t}, provider: &scriptProvider{tokens: []string{"ok"}},
		box: box, multimodal: true}

	r.auth = NewAuthService(users, repository.NewTokenBlacklistRepository(db), testJWT)
	r.setup = &SetupService{users: users, code: "ABCD-1234"}
	r.analytics = NewAnalyticsService(db)
	r.users = NewUserAdminService(users, classes, r.analytics, insights)
	r.classes = NewClassService(classes, users, enrollments)
	r.copies = NewClassCopyService(r.classes, repository.NewClassCopyRepository(db), r.store)
	r.enrollments = NewEnrollmentService(enrollments, classes)
	r.agents = NewTutorAgentService(repository.NewTutorAgentRepository(db))
	r.agents.SetClasses(classes)
	r.tasks = NewTaskService(tasks, classes, enrollments, r.agents)
	r.catalog = NewAdminCatalogService(repository.NewAdminCatalogRepository(db), r.classes, r.tasks)
	r.materials = NewMaterialService(repository.NewMaterialRepository(db), classes, enrollments, r.store)
	r.taskImages = NewTaskImageService(repository.NewTaskImageRepository(db), classes, enrollments, r.store)
	r.sessions = NewSessionService(sessions, tasks, classes, enrollments, r.analytics)
	r.ends = NewTaskEndService(tasks, classes, sessions, r.sessions)
	r.chatImages = NewChatImageService(repository.NewChatImageRepository(db), r.sessions, r.store,
		func(context.Context) bool { return r.multimodal })
	r.reviews = NewChatReviewService(repository.NewChatReviewRepository(db), classes)
	r.bank = NewLiteracyBankService(repository.NewLiteracyBankRepository(db), r.store)
	r.test = NewLiteracyTestService(repository.NewLiteracyTestRepository(db))
	r.literacy = NewLiteracyService(repository.NewLiteracyRepository(db))
	r.admins = NewAdminDashboardService(users, insights)
	r.teachers = NewTeacherDashboardService(repository.NewTeacherDashboardRepository(db))
	r.students = NewStudentDashboardService(repository.NewStudentDashboardRepository(db), r.test)
	r.settings = NewAISettingsService(repository.NewAISettingsRepository(db), box, []string{"vllm.internal"},
		func(context.Context, llm.Target) (time.Duration, error) { return 42 * time.Millisecond, r.testErr }, r.test)
	r.chat = NewConversationService(r.sessions, repository.NewChatHistoryRepository(db),
		agent.NewRegistry(llm.NewServiceWithProvider(false, nil, r.provider)), r.analytics, r.agents)

	r.tasks.SetChats(r.sessions)
	r.tasks.SetTaskEnds(r.ends)
	r.tasks.SetInstructions(r.taskImages)
	r.tasks.AddTaskFiles(r.chatImages)
	r.classes.SetTaskEnds(r.ends)
	r.classes.AddFiles(r.materials)
	r.classes.AddFiles(r.taskImages)
	r.classes.AddFiles(r.chatImages)
	r.chat.SetChatImages(r.chatImages)

	r.classes.now, r.copies.now, r.enrollments.now, r.tasks.now, r.catalog.now = now, now, now, now, now
	r.materials.now, r.taskImages.now, r.sessions.now, r.ends.now, r.chatImages.now = now, now, now, now, now
	r.reviews.now, r.bank.now, r.test.now, r.literacy.now, r.admins.now = now, now, now, now, now
	r.teachers.now, r.students.now, r.settings.now = now, now, now
	for _, h := range []interface{ SetEvents(events.Emitter) }{r.auth, r.users, r.classes, r.enrollments, r.tasks,
		r.materials, r.sessions, r.chat, r.reviews, r.settings, r.test, r.literacy} {
		h.SetEvents(r.events)
	}
	return r
}

// dbCase is one call that must succeed on steps, and must report every
// statement that fails, except the ones it only logs.
type dbCase struct {
	name   string
	steps  []step
	call   func(r *rig) error
	logged []string
}

func sweep(t *testing.T, cases []dbCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel() // each has its own database; some hash passwords
			dbtest.Sweep(t, c.steps, func(db *gorm.DB) error { return c.call(newRig(t, db)) }, c.logged...)
		})
	}
}

// refusal is one call and the error it must answer.
type refusal struct {
	name  string
	steps []step
	call  func(r *rig) error
	want  func(error) bool
}

func refuse(t *testing.T, cases []refusal) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := dbtest.NewWorld(c.steps...)
			if err := c.call(newRig(t, w.DB)); !c.want(err) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func deniedIs(msg string) func(error) bool {
	return func(err error) bool { return isPermissionMsg(err, msg) }
}

func conflictIs(msg string) func(error) bool {
	return func(err error) bool { ce, ok := IsConflictError(err); return ok && ce.Msg == msg }
}

func errIs(want error) func(error) bool {
	return func(err error) bool { return errors.Is(err, want) }
}

func takenIs(fields ...string) func(error) bool {
	return func(err error) bool {
		fe, ok := IsFieldErrors(err)
		if !ok || len(fe) != len(fields) {
			return false
		}
		for i, f := range fields {
			if fe[i] != (FieldError{Field: f, Msg: MsgTaken}) {
				return false
			}
		}
		return true
	}
}

// withoutRandom makes the system's random source fail for one test.
func withoutRandom(t *testing.T) {
	t.Helper()
	old := rand.Reader
	rand.Reader = brokenBody{}
	t.Cleanup(func() { rand.Reader = old })
}

// only drops a call's result: these tests look at its error.
func only[T any](_ T, err error) error { return err }

func only2[T, U any](_ T, _ U, err error) error { return err }

func reader(b []byte) io.Reader { return bytes.NewReader(b) }

type zeros struct{}

func (zeros) Read(b []byte) (int, error) { clear(b); return len(b), nil }

// limitRandom gives the system's random source max zero bytes, then it
// fails. A random character takes one.
func limitRandom(t *testing.T, max int64) {
	t.Helper()
	old := rand.Reader
	rand.Reader = io.MultiReader(io.LimitReader(zeros{}, max), brokenBody{})
	t.Cleanup(func() { rand.Reader = old })
}

type gormDB = gorm.DB

// repositories are the ones the worker's jobs use.
type repositories struct {
	essays repository.EssayRepository
	icap   repository.ICAPRepository
}

func newRepositories(db *gorm.DB) *repositories {
	return &repositories{essays: repository.NewEssayRepository(db), icap: repository.NewICAPRepository(db)}
}
