package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/agent"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/storage"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/web"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/handler"
	mw "github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/routes"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// These tests send real requests through the real routes, access rules and
// services, over a mocked database (dbtest), an in-memory bucket and a
// scripted AI provider.

type (
	step = dbtest.Step
	row  = dbtest.Row
)

var (
	q = dbtest.Q
	x = dbtest.X
	n = dbtest.N
)

func uid(b byte) uuid.UUID { return uuid.UUID{15: b} }

var (
	idAdmin, idTeacher, idStudent, idOther = uid(1), uid(2), uid(3), uid(4)
	idClass, idTask, idChat, idAgent       = uid(5), uid(6), uid(7), uid(8)
	idFile, idMessage, idConn, idEnroll    = uid(9), uid(10), uid(11), uid(12)
	idAttempt, idAnswer, idQuestion        = uid(13), uid(14), uid(15)

	jwt    = utils.NewJWT("secret", time.Hour)
	recent = time.Now().UTC().Truncate(time.Second)
)

// onDay is a school day, days from today.
func onDay(days int) time.Time { return model.SchoolDay(time.Now()).AddDate(0, 0, days) }

// account is a stored user, found by ID by every read of one.
func account(id uuid.UUID, role model.UserRole, status model.UserStatus) []step {
	r := row{"id": id, "full_name": "Ani", "email": "a@x.id", "role": role, "status": status, "created_at": recent}
	return []step{q(`FROM "users" WHERE id = $1`, r).With(id, dbtest.Any)}
}

// callers are the signed-in users of the requests.
func callers() []step {
	return append(append(account(idAdmin, model.RoleAdmin, model.StatusActive),
		account(idTeacher, model.RoleTeacher, model.StatusActive)...), account(idStudent, model.RoleStudent, model.StatusActive)...)
}

var (
	classRow = row{"id": idClass, "owner_id": idTeacher, "name": "Physics 7A", "start_date": onDay(-30), "end_date": onDay(30), "created_at": recent}
	listRow  = row{"id": idClass, "owner_id": idTeacher, "owner_name": "Budi", "number": 1, "name": "Physics 7A", "start_date": onDay(-30), "end_date": onDay(30), "created_at": recent}
	taskRow  = row{"id": idTask, "class_id": idClass, "title": "Essay", "description": "<p>Write</p>", "agent_id": idAgent, "created_at": recent, "updated_at": recent}
	chatRow  = row{"id": idChat, "student_id": idStudent, "task_id": idTask, "created_at": recent, "updated_at": recent}
	doneRow  = row{"id": idChat, "student_id": idStudent, "task_id": idTask, "created_at": recent, "completed_at": recent, "completed_by": model.CompletedByStudent}
	agentRow = row{"id": idAgent, "name": "Tutor", "is_shared": true, "created_at": recent, "updated_at": recent}
	fileRow  = row{"id": idFile, "class_id": idClass, "file_name": "bab satu é.pdf", "file_type": "pdf", "size_bytes": 1, "object_key": "k", "content_type": "application/pdf", "created_at": recent}
	image    = row{"id": idFile, "class_id": idClass, "session_id": idChat, "message_id": idMessage, "object_key": "k", "content_type": "image/png"}
	message  = row{"id": idMessage, "session_id": idChat, "role": model.MessageRoleUser, "status": model.MessageCompleted, "content": "Why?", "message_index": 1, "created_at": recent}
)

// school is a class that runs today, with its teacher, an enrolled student,
// a task and that student's chat. The steps in over are matched first.
func school(over ...step) []step {
	return append(append([]step{}, over...),
		n(`SELECT count(*) FROM "classes"`, 0),
		q(`FROM "classes" WHERE id = $1`, classRow),
		q(`FROM "classes" WHERE owner_id = $1`, classRow),
		q(`FROM classes AS k`, listRow),
		q(`FROM "enrollments" WHERE student_id = $1 AND class_id = $2`, row{"id": idEnroll, "student_id": idStudent, "class_id": idClass}),
		q(`FROM "tasks" WHERE id = $1`, taskRow),
		q(`FROM "tasks" WHERE class_id = $1 ORDER BY`, taskRow),
		q(`FROM tasks AS t JOIN tutor_agents a`, plus(taskRow, "agent_name", "Tutor")),
		q(`FROM "chat_sessions" WHERE id = $1`, chatRow),
		q(`FROM "chat_sessions" WHERE student_id = $1 AND task_id IN`, chatRow),
		q(`GROUP BY "session_id"`, row{"session_id": idChat, "n": 2}),
		q(`SELECT DISTINCT "session_id"`, row{"session_id": idChat}),
		q(`FROM "tutor_agents" WHERE id = $1`, agentRow),
		q(`FROM "tutor_agents" WHERE is_default`, agentRow),
		q(`FROM tutor_agents AS a`, agentRow),
	)
}

func plus(r row, column string, v any) row {
	out := row{column: v}
	for k, old := range r {
		if k != column {
			out[k] = old
		}
	}
	return out
}

// tutor is a scripted AI provider: its tool rounds, then its stream.
type tutor struct {
	tokens  []string
	search  bool  // the first round asks for a web search
	fail    error // ends the stream
	openErr error
}

func (p *tutor) Generate(_ context.Context, msgs []llm.Message, _ llm.Params) (*llm.Response, error) {
	if p.search && msgs[len(msgs)-1].Role != "tool" {
		return &llm.Response{ToolCalls: []llm.ToolCall{{ID: "a", Name: service.ToolWebSearch, Arguments: `{"query":"x"}`}}}, nil
	}
	text := "Found."
	return &llm.Response{Content: &text}, nil
}

func (p *tutor) OpenStream(context.Context, []llm.Message, llm.Params) (llm.Stream, error) {
	if p.openErr != nil {
		return nil, p.openErr
	}
	return &tutorStream{tokens: p.tokens, fail: p.fail}, nil
}

type tutorStream struct {
	tokens []string
	fail   error
}

func (s *tutorStream) Recv() (llm.Event, error) {
	if len(s.tokens) == 0 {
		if s.fail != nil {
			return llm.Event{}, s.fail
		}
		return llm.Event{}, io.EOF
	}
	t := s.tokens[0]
	s.tokens = s.tokens[1:]
	return llm.Event{Type: "token", Content: t}, nil
}

func (s *tutorStream) Close() error { return nil }

// oneResult is a web search that finds one page.
type oneResult struct{}

func (oneResult) Search(context.Context, web.SearchConfig, string) ([]web.Result, error) {
	return []web.Result{{Title: "A", URL: "https://a.org", Snippet: "s"}}, nil
}

func (oneResult) Fetch(context.Context, web.FetchConfig, string, *web.Robots) (*web.Page, error) {
	return nil, errors.New("not used")
}

var box = func() *utils.SecretBox {
	b, err := utils.NewSecretBox(bytes.Repeat([]byte{3}, 32))
	if err != nil {
		panic(err)
	}
	return b
}()

// options are what a test changes about the server.
type options struct {
	tutor *tutor
	// noVisibility leaves the tutor agents out of the task service: its
	// events look the agent up once more and ignore a failure.
	noVisibility bool
	noImages     bool // the Chat model does not take images
	emptyStore   bool // the bucket has no objects
}

// serve is the API on db, wired like main.go's newServer.
func serve(t testing.TB, db *gorm.DB, o options) *echo.Echo {
	t.Helper()
	if o.tutor == nil {
		o.tutor = &tutor{tokens: []string{"Hi", " there"}}
	}
	store := storage.NewMemory()
	if !o.emptyStore {
		if err := store.Put(context.Background(), "k", strings.NewReader("bytes"), 5, "image/png"); err != nil {
			t.Fatal(err)
		}
	}
	users, classes, enrollments := repository.NewUserRepository(db), repository.NewClassRepository(db), repository.NewEnrollmentRepository(db)
	tasks, sessions, insights := repository.NewTaskRepository(db), repository.NewSessionRepository(db), repository.NewAdminInsightsRepository(db)

	auth := service.NewAuthService(users, repository.NewTokenBlacklistRepository(db), jwt)
	setup, err := service.NewSetupService(users, "ABCD-1234")
	if err != nil {
		t.Fatal(err)
	}
	analytics := service.NewAnalyticsService(db)
	classSvc := service.NewClassService(classes, users, enrollments)
	agents := service.NewTutorAgentService(repository.NewTutorAgentRepository(db))
	agents.SetClasses(classes)
	taskAgents := agents
	if o.noVisibility {
		taskAgents = nil
	}
	taskSvc := service.NewTaskService(tasks, classes, enrollments, taskAgents)
	catalog := service.NewAdminCatalogService(repository.NewAdminCatalogRepository(db), classSvc, taskSvc)
	sessionSvc := service.NewSessionService(sessions, tasks, classes, enrollments, analytics)
	ends := service.NewTaskEndService(tasks, classes, sessions, sessionSvc)
	materials := service.NewMaterialService(repository.NewMaterialRepository(db), classes, enrollments, store)
	taskImages := service.NewTaskImageService(repository.NewTaskImageRepository(db), classes, enrollments, store)
	chatImages := service.NewChatImageService(repository.NewChatImageRepository(db), sessionSvc, store, func(context.Context) bool { return !o.noImages })
	test := service.NewLiteracyTestService(repository.NewLiteracyTestRepository(db))
	settings := service.NewAISettingsService(repository.NewAISettingsRepository(db), box, nil,
		func(context.Context, llm.Target) (time.Duration, error) { return time.Millisecond, nil }, test)
	conv := service.NewConversationService(sessionSvc, repository.NewChatHistoryRepository(db),
		agent.NewRegistry(llm.NewServiceWithProvider(false, nil, o.tutor)), analytics, agents)
	classSvc.SetTaskEnds(ends)
	taskSvc.SetChats(sessionSvc)
	taskSvc.SetTaskEnds(ends)
	taskSvc.SetInstructions(taskImages)
	conv.SetChatImages(chatImages)
	if o.tutor.search {
		conv.SetWebTools(func(context.Context) (*service.WebTools, error) {
			return &service.WebTools{Search: &web.SearchConfig{}}, nil
		}, oneResult{})
	}

	agentHandler := handler.NewAgentHandler(agents)
	agentHandler.SetWebAvailable(settings.WebAvailable)
	e := echo.New()
	e.HTTPErrorHandler = utils.ErrorHandler
	_, err = routes.SetupRoutes(e, &routes.Router{
		Health:     handler.NewHealthHandler(handler.ReadyCheck{Name: "storage", Check: store.Ready}),
		Auth:       handler.NewAuthHandler(auth, &utils.Config{}),
		Class:      handler.NewClassHandler(classSvc),
		Enrollment: handler.NewEnrollmentHandler(service.NewEnrollmentService(enrollments, classes), catalog),
		Task:       handler.NewTaskHandler(taskSvc),
		Chat:       handler.NewChatHandler(sessionSvc, conv, chatImages),
		Analytics:  handler.NewAnalyticsHandler(analytics, sessionSvc),
		Setup:      handler.NewSetupHandler(setup),
		Admin:      handler.NewAdminHandler(service.NewUserAdminService(users, classes, analytics, insights), service.NewAdminDashboardService(users, insights)),
		Agent:      agentHandler,
		Catalog:    handler.NewCatalogHandler(catalog, materials, service.NewClassCopyService(classSvc, repository.NewClassCopyRepository(db), store)),
		TaskImage:  handler.NewTaskImageHandler(taskImages),
		Literacy:   handler.NewLiteracyHandler(service.NewLiteracyService(repository.NewLiteracyRepository(db)), service.NewTeacherDashboardService(repository.NewTeacherDashboardRepository(db))),
		Student:    handler.NewStudentHandler(test, service.NewStudentDashboardService(repository.NewStudentDashboardRepository(db), test)),
		Bank:       handler.NewLiteracyBankHandler(service.NewLiteracyBankService(repository.NewLiteracyBankRepository(db), store)),
		AISettings: handler.NewAISettingsHandler(settings),
		ChatReview: handler.NewChatReviewHandler(service.NewChatReviewService(repository.NewChatReviewRepository(db), classes)),
	}, mw.NewAuth(auth))
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// payload is a request body and its content type.
type payload struct {
	contentType string
	data        []byte
}

func js(v any) payload {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return payload{"application/json", b}
}

// form is a multipart body with one file in field.
func form(field, name string, data []byte) payload {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	part, err := w.CreateFormFile(field, name)
	if err != nil {
		panic(err)
	}
	_, _ = part.Write(data)
	_ = w.Close()
	return payload{w.FormDataContentType(), b.Bytes()}
}

// request is one request, signed in as as (no one when it is nil).
func request(as uuid.UUID, method, path string, body payload) *http.Request {
	r := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(body.data))
	if body.contentType != "" {
		r.Header.Set("Content-Type", body.contentType)
	}
	if as != uuid.Nil {
		token, _ := jwt.CreateAccessToken(as.String(), "x")
		r.Header.Set("Authorization", "Bearer "+token)
	}
	return r
}

func send(e *echo.Echo, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, r)
	return rec
}

// answered is nil when the response has the status and the text.
func answered(rec *httptest.ResponseRecorder, status int, text string) error {
	if rec.Code != status || !strings.Contains(rec.Body.String(), text) {
		return fmt.Errorf("answered %d %.300s; want %d with %q", rec.Code, rec.Body, status, text)
	}
	return nil
}
