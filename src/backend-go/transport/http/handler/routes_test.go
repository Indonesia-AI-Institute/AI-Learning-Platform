package handler_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// call is one route: what it answers on steps, and what it answers when
// the database has only the caller.
type call struct {
	route  string // as in routes.json
	as     uuid.UUID
	path   string // the route with its IDs
	body   payload
	steps  []step
	status int
	text   string // part of the answer
	empty  int    // the status without rows; 0 when it says nothing new
	// logged are statements whose failure is only logged.
	logged  []string
	options options
	// once skips the failing-statement runs: the answer has started before
	// the statement (a stream), or the service tests have them.
	once bool
}

type m = map[string]any

var (
	password = "Right-password-1"
	hash     = func() string {
		h, err := utils.HashPassword(password)
		if err != nil {
			panic(err)
		}
		return h
	}()

	png       = []byte("\x89PNG\r\n\x1a\n0000")
	classBody = m{"name": "Physics 7A", "description": "Physics", "start_date": model.FormatDate(onDay(-30)), "end_date": model.FormatDate(onDay(40))}
	ownedBody = m{"name": "Physics 7A", "start_date": model.FormatDate(onDay(-30)), "end_date": model.FormatDate(onDay(40)), "owner_id": idTeacher}
	taskBody  = m{"title": "Essay", "description": "<p>Write</p>", "due_date": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339), "agent_id": idAgent}
	agentBody = m{"name": "Socrates", "persona": "Kind.", "description": "d", "web_search": true, "web_fetch": false}
	person    = m{"full_name": "Ani", "email": "new@x.id", "password": password, "role": "student", "id_number": "S-1"}
	admin1    = m{"setup_code": "ABCD-1234", "full_name": "Ani", "email": "new@x.id", "password": password, "id_number": "A-1"}
	edited    = m{"full_name": "Ani B", "email": "b@x.id", "id_number": "S-2"}
	csv       = m{"csv": "full_name,email,id,role\nBudi,budi@x.id,2024-1,student\n"}
	essay     = m{"title": "Why", "type": model.LiteracyEssay, "prompt": "<p>Why?</p>", "rubric": "Be fair.", "max_score": 10}
	revision  = m{"score": 8, "reason": "A better reading of it."}
	conn      = m{"type": llm.TypeOpenAI, "name": "Main", "api_key": "sk-new-key-00001", "base_url": "https://proxy.example/v1"}
	webSearch = m{"enabled": false, "provider": "google", "results": 5, "safe_search": true, "blocked_domains": []string{"spam.com"}, "engine_id": "cx", "url": ""}
	webFetch  = m{"enabled": false, "mode": "direct", "reader": "jina", "timeout": 10, "max_page_mb": 2, "respect_robots": true, "allowed_domains": []string{}}

	settingsRow = q(`FROM "school_settings" WHERE id = 1`, row{"id": 1, "chat_connection_id": idConn, "chat_model": "m", "chat_temperature": 0.5, "chat_max_tokens": 1024,
		"web_search_provider": "tavily", "web_search_results": 5, "web_fetch_mode": "direct", "web_fetch_reader": "jina", "web_fetch_timeout": 15, "web_fetch_max_mb": 2})
	freeSettings = q(`FROM "school_settings" WHERE id = 1`, row{"id": 1})
	connRow      = q(`FROM "ai_connections" WHERE id = $1`, row{"id": idConn, "name": "Main", "type": llm.TypeOpenAI, "base_url": "https://api.openai.com/v1", "status": model.ConnConnected, "tested_at": recent})
	connList     = q(`SELECT * FROM "ai_connections" ORDER BY`, row{"id": idConn, "name": "Main"}, row{"id": idOther, "name": "Other"})
	promptRow    = q(`FROM "ai_prompts" WHERE kind = $1`, row{"kind": "icap", "version": 1, "text": "P"})

	fileSteps = []step{q(`FROM class_materials AS m`, plus(fileRow, "uploader_name", "Budi")), q(`FROM "class_materials" WHERE id = $1`, fileRow), q(`SELECT 1 FROM classes`, row{"n": 1})}
	privately = q(`FROM "tutor_agents" WHERE id = $1`, plus(plus(agentRow, "is_shared", false), "owner_id", idTeacher))
	grader    = n(`FROM "literacy_graders"`, 1)
	attempt   = []step{
		q(`FROM "literacy_attempts" WHERE id = $1`, row{"id": idAttempt, "student_id": idStudent, "status": model.AttemptSubmitted, "submitted_at": recent, "is_final": true, "mc_score": 1, "mc_max": 2}),
		q(`FROM "literacy_answers" WHERE attempt_id = $1`, row{"id": idAnswer, "attempt_id": idAttempt, "position": 1, "q_type": model.LiteracyEssay, "q_max_score": 10, "essay_text": "x",
			"ai_score": 6, "revised_score": 7, "revised_by": idTeacher, "grading_status": model.EssayRevised}),
		q(`FROM "users" WHERE id IN`, row{"id": idTeacher, "full_name": "Budi"}),
	}
	openAttempt = row{"id": idAttempt, "student_id": idStudent, "status": model.AttemptInProgress, "started_at": recent}
	submitted   = row{"id": idAttempt, "student_id": idStudent, "status": model.AttemptSubmitted, "submitted_at": recent, "mc_score": 1, "mc_max": 2}
	openTest    = []step{
		q(`FROM "literacy_attempts" WHERE student_id = $1`, openAttempt),
		q(`FROM "literacy_answers" WHERE attempt_id = $1`, row{"id": idAnswer, "attempt_id": idAttempt, "position": 1, "q_type": model.LiteracyEssay, "q_max_score": 10, "essay_text": "x"}),
	}
	bankRow = row{"id": idQuestion, "number": 1, "title": "Why", "type": model.LiteracyEssay, "prompt": "<p>Why?</p>", "max_score": 10, "options": `["a","b"]`, "updated_at": recent}
	review  = []step{q(`FROM chat_sessions s … WHERE s.id = $1`, row{"class_id": idClass, "owner_id": idTeacher, "task_title": "Essay", "prompts": 1, "last_active": recent}),
		q(`FROM "chat_sessions" WHERE id = $1`, plus(plus(plus(doneRow, "teacher_level", model.ICAPActive), "ai_level", model.ICAPPassive), "ai_status", model.ICAPReady)),
		q(`FROM "chat_histories" WHERE session_id = $1`, message), q(`FROM "chat_images"`, image)}
)

func at(format string, ids ...any) string { return fmt.Sprintf(format, ids...) }

// target is an account an admin acts on.
func target(status model.UserStatus) []step { return account(idOther, model.RoleStudent, status) }

var calls = []call{
	{route: "GET /health", path: "/health", status: 200, text: `"status":"ok"`},
	{route: "GET /health/ready", path: "/health/ready", status: 200, text: `"storage":true`},
	{route: "GET /health/live", path: "/health/live", status: 200, text: `"alive"`},

	{route: "POST /auth/register", path: "/auth/register", body: js(person), status: 201, text: `"pending"`},
	{route: "POST /auth/login", path: "/auth/login", body: js(m{"email": "a@x.id", "password": password}), status: 200, text: `"access_token"`, empty: 400,
		steps: []step{q(`FROM "users" WHERE email = $1`, row{"id": idStudent, "email": "a@x.id", "role": model.RoleStudent, "status": model.StatusActive, "hashed_password": hash})}},
	{route: "POST /auth/logout", as: idStudent, path: "/auth/logout", status: 200, text: "Logged out", once: true},
	{route: "GET /auth/me", as: idStudent, path: "/auth/me", status: 200, text: `"literacy_test_required":false`},
	{route: "POST /auth/change-password", as: idStudent, path: "/auth/change-password", body: js(m{"current_password": password, "new_password": "Other-password-2"}), status: 200, empty: 400,
		steps: []step{q(`FROM "users" WHERE id = $1`, row{"id": idStudent, "role": model.RoleStudent, "status": model.StatusActive, "hashed_password": hash})}},
	{route: "GET /setup/status", path: "/setup/status", status: 200, text: `"setup_required":true`},
	{route: "POST /setup/verify", path: "/setup/verify", body: js(m{"setup_code": "abcd1234"}), status: 200, text: `"valid":true`},
	{route: "POST /setup/admin", path: "/setup/admin", body: js(admin1), status: 201, text: `"admin"`},

	{route: "POST /classes/", as: idTeacher, path: "/classes/", body: js(classBody), status: 201, text: `"Physics 7A"`},
	{route: "GET /classes/", as: idTeacher, path: "/classes/", steps: school(), status: 200, text: idClass.String(), empty: 200},
	{route: "GET /classes/school", as: idTeacher, path: "/classes/school?state=active&q=7", steps: school(), status: 200, text: `"mine":true`, empty: 200},
	{route: "POST /classes/:class_id/copy", as: idTeacher, path: at("/classes/%s/copy", idClass), body: js(plus(classBody, "name", "Physics 7B")), steps: school(), status: 201, empty: 404},
	{route: "POST /classes/:class_id/invite-code", as: idTeacher, path: at("/classes/%s/invite-code", idClass), body: js(m{"renew": true}), steps: school(), status: 200, text: `"code"`, empty: 404},
	{route: "GET /classes/:class_id", as: idStudent, path: at("/classes/%s", idClass), steps: school(), status: 200, text: `"Physics 7A"`, empty: 404},
	{route: "PUT /classes/:class_id", as: idTeacher, path: at("/classes/%s", idClass), body: js(classBody), steps: school(), status: 200, text: `"Physics 7A"`, empty: 404},
	{route: "DELETE /classes/:class_id", as: idTeacher, path: at("/classes/%s", idClass), steps: school(), status: 200, text: `"deleted"`, empty: 404},
	{route: "GET /classes/:class_id/card", as: idTeacher, path: at("/classes/%s/card", idClass), steps: school(), status: 200, text: `"Physics 7A"`, empty: 404},
	{route: "GET /classes/:class_id/students", as: idTeacher, path: at("/classes/%s/students", idClass), status: 200, text: idStudent.String(), empty: 404,
		steps: school(q(`FROM enrollments AS e JOIN users u`, row{"student_id": idStudent, "status": model.StatusActive}))},
	{route: "DELETE /classes/:class_id/students/:student_id", as: idTeacher, path: at("/classes/%s/students/%s", idClass, idStudent), steps: school(), status: 204, empty: 404},
	{route: "GET /classes/:class_id/tasks", as: idTeacher, path: at("/classes/%s/tasks", idClass), steps: school(), status: 200, text: `"agent_name":"Tutor"`, empty: 404},
	{route: "POST /classes/:class_id/tasks", as: idTeacher, path: at("/classes/%s/tasks", idClass), body: js(taskBody), steps: school(), status: 201, text: `"agent_name":"Tutor"`, empty: 404, options: options{noVisibility: true}},
	{route: "GET /classes/:class_id/materials", as: idStudent, path: at("/classes/%s/materials", idClass), steps: school(fileSteps...), status: 200, text: `"file_type":"pdf"`, empty: 404},
	{route: "POST /classes/:class_id/materials", as: idTeacher, path: at("/classes/%s/materials", idClass), body: form("file", "a.pdf", []byte("x")), steps: school(fileSteps...), status: 201, empty: 404},
	{route: "GET /materials/:material_id/download", as: idStudent, path: at("/materials/%s/download", idFile), steps: school(fileSteps...), status: 200, text: "bytes", empty: 404},
	{route: "DELETE /materials/:material_id", as: idTeacher, path: at("/materials/%s", idFile), steps: school(fileSteps...), status: 204, empty: 404},
	{route: "GET /classes/:class_id/chats", as: idTeacher, path: at("/classes/%s/chats?search=a&task_id=%s&classifier=teacher", idClass, idTask), status: 200, text: `"classifier":"Teacher"`, empty: 404,
		steps: school(n(`SELECT count(*) FROM chat_sessions s`, 2), q(`FROM chat_sessions s`, row{"chat_id": idChat, "revised": true, "last_active": recent}, row{"chat_id": idOther, "last_active": recent}))},
	{route: "GET /chats/:chat_id/review", as: idTeacher, path: at("/chats/%s/review", idChat), steps: review, status: 200, text: `"images":["/chat-images/`, empty: 404},
	{route: "PUT /chats/:chat_id/revision", as: idTeacher, path: at("/chats/%s/revision", idChat), body: js(m{"level": "Active", "reason": "They asked good questions."}), steps: review, status: 200, empty: 404},

	{route: "POST /tasks/class/:class_id", as: idTeacher, path: at("/tasks/class/%s", idClass), body: js(taskBody), steps: school(), status: 201, text: `"Essay"`, empty: 404, options: options{noVisibility: true}},
	{route: "GET /tasks/class/:class_id", as: idStudent, path: at("/tasks/class/%s?limit=5", idClass), steps: school(), status: 200, text: `"my_status":"in_progress"`, empty: 404},
	{route: "GET /tasks/:task_id", as: idStudent, path: at("/tasks/%s", idTask), steps: school(), status: 200, text: `"Essay"`, empty: 404},
	{route: "PUT /tasks/:task_id", as: idTeacher, path: at("/tasks/%s", idTask), body: js(taskBody), steps: school(), status: 200, text: `"Essay"`, empty: 404, options: options{noVisibility: true}},
	{route: "DELETE /tasks/:task_id", as: idTeacher, path: at("/tasks/%s", idTask), steps: school(), status: 204, empty: 404, options: options{noVisibility: true}},
	{route: "POST /classes/:class_id/task-images", as: idTeacher, path: at("/classes/%s/task-images", idClass), body: form("file", "a.png", png), steps: school(), status: 201, text: "/task-images/", empty: 404},
	{route: "GET /task-images/:image_id", as: idStudent, path: at("/task-images/%s", idFile), steps: school(q(`FROM "task_images" WHERE id = $1`, image)), status: 200, text: "bytes", empty: 404},

	{route: "DELETE /enrollments/:enrollment_id", as: idStudent, path: at("/enrollments/%s", idEnroll), steps: []step{q(`FROM "enrollments" WHERE id = $1`, row{"id": idEnroll, "student_id": idStudent, "class_id": idClass})}, status: 204, empty: 404},
	{route: "GET /enrollments/me", as: idStudent, path: "/enrollments/me", steps: []step{q(`FROM "enrollments" WHERE student_id = $1`, row{"id": idEnroll, "class_id": idClass})}, status: 200, text: idEnroll.String(), empty: 200},
	{route: "GET /enrollments/class/:class_id", as: idTeacher, path: at("/enrollments/class/%s", idClass), steps: school(q(`FROM "enrollments" WHERE class_id = $1`, row{"id": idEnroll})), status: 200, text: idEnroll.String(), empty: 403},
	{route: "POST /enrollments/join", as: idStudent, path: "/enrollments/join", body: js(m{"code": "ABCD-2345"}), status: 201, empty: 404,
		steps: []step{q(`WHERE invite_code = $1`, plus(classRow, "invite_expires_at", time.Now().Add(time.Hour))), q(`FROM "classes" WHERE id = $1`, classRow)}},

	{route: "POST /chat/sessions/task/:task_id", as: idStudent, path: at("/chat/sessions/task/%s", idTask), steps: school(), status: 200, text: idChat.String(), empty: 404},
	{route: "GET /chat/sessions/my", as: idStudent, path: "/chat/sessions/my", steps: school(q(`EXISTS (SELECT 1 FROM chat_histories h`, chatRow)), status: 200, text: idChat.String(), empty: 200},
	{route: "GET /chat/sessions/:session_id", as: idStudent, path: at("/chat/sessions/%s", idChat), steps: school(), status: 200, text: `"accepts_images":true`, empty: 404},
	{route: "POST /chat/sessions/:session_id/stream", as: idStudent, path: at("/chat/sessions/%s/stream", idChat), body: js(m{"messages": []m{{"role": "user", "content": "Why?"}}}), steps: school(), status: 200,
		text: "data: {\"t\":\"Hi\"}\n\ndata: {\"t\":\" there\"}\n\ndata: {\"done\":true}", empty: 404, once: true},
	{route: "POST /chat/sessions/:session_id/retry", as: idStudent, path: at("/chat/sessions/%s/retry", idChat), steps: school(q(`ORDER BY message_index DESC`, message)), status: 200, text: `{"done":true}`, empty: 404, once: true},
	{route: "POST /chat/sessions/:session_id/images", as: idStudent, path: at("/chat/sessions/%s/images", idChat), body: form("file", "a.png", png), steps: school(), status: 201, text: "/chat-images/", empty: 404, once: true},
	{route: "GET /chat-images/:image_id", as: idStudent, path: at("/chat-images/%s", idFile), steps: school(q(`FROM "chat_images" WHERE id = $1`, image)), status: 200, text: "bytes", empty: 404},
	{route: "POST /chat/sessions/:session_id/complete", as: idStudent, path: at("/chat/sessions/%s/complete", idChat), status: 200, text: `"completed"`, empty: 404,
		steps:  school(q(`FROM "chat_sessions" WHERE id = $1`, chatRow).Once(), q(`FROM "chat_sessions" WHERE id = $1`, doneRow)),
		logged: []string{`FROM "chat_histories" WHERE session_id = $1`, `"session_analytics"`, "BEGIN", "COMMIT"}},
	{route: "GET /chat/sessions/:session_id/history", as: idStudent, path: at("/chat/sessions/%s/history", idChat), status: 200, text: "Why?", empty: 404,
		steps: school(q(`FROM "chat_histories" WHERE session_id = $1`, message), q(`FROM "chat_images"`, image))},
	{route: "GET /chat/teacher/student/:student_id/sessions", as: idTeacher, path: at("/chat/teacher/student/%s/sessions?task_id=%s", idStudent, idTask), status: 200, text: idChat.String(), empty: 200,
		steps: school(q(`FROM "chat_sessions" JOIN tasks`, chatRow), q(`FROM "tasks" WHERE "tasks"."id" = $1`, taskRow), q(`FROM "tasks" WHERE id IN`, taskRow))},
	{route: "GET /chat/teacher/sessions/:session_id/history", as: idTeacher, path: at("/chat/teacher/sessions/%s/history", idChat), status: 200, text: "Why?", empty: 404,
		steps: []step{q(`FROM "chat_sessions" JOIN tasks`, chatRow), q(`FROM "chat_histories" WHERE session_id = $1`, message)}},

	{route: "GET /analytics/me", as: idStudent, path: "/analytics/me", status: 200, text: `"total_sessions":0`},
	{route: "GET /analytics/class/:class_id", as: idTeacher, path: at("/analytics/class/%s", idClass), status: 200, text: `"students":[{`, empty: 200,
		steps: []step{q(`FROM session_analytics`, row{"user_id": idStudent, "student_name": "Ani"}), q(`JOIN classes`, row{"user_id": idStudent, "student_name": "Ani"})}},
	{route: "GET /analytics/task/:task_id", as: idTeacher, path: at("/analytics/task/%s", idTask), status: 200, text: `"students":[]`, empty: 200},
	{route: "GET /analytics/sessions/:session_id", as: idTeacher, path: at("/analytics/sessions/%s", idChat), steps: school(q(`FROM "session_analytics" WHERE chat_session_id = $1`, row{"chat_session_id": idChat, "total_prompts": 5})), status: 200, text: `"total_prompts":5`, empty: 404},

	{route: "GET /admin/users", as: idAdmin, path: "/admin/users?status=active&role=student&q=an", steps: []step{q(`FROM "users" WHERE is_deleted = false`, row{"id": idStudent, "role": model.RoleStudent, "status": model.StatusActive, "created_at": recent})}, status: 200, text: idStudent.String(), empty: 200},
	{route: "GET /admin/users/summary", as: idAdmin, path: "/admin/users/summary", status: 200, text: `"pending":0`},
	{route: "GET /admin/dashboard", as: idAdmin, path: "/admin/dashboard", status: 200, text: "{"},
	{route: "GET /admin/users/:user_id", as: idAdmin, path: at("/admin/users/%s", idOther), steps: target(model.StatusActive), status: 200, text: idOther.String(), empty: 404},
	{route: "POST /admin/users", as: idAdmin, path: "/admin/users", body: js(person), status: 201, text: `"temporary_password"`},
	{route: "POST /admin/users/:user_id/approve", as: idAdmin, path: at("/admin/users/%s/approve", idOther), steps: target(model.StatusPending), status: 200, empty: 404},
	{route: "POST /admin/users/:user_id/reject", as: idAdmin, path: at("/admin/users/%s/reject", idOther), steps: target(model.StatusPending), status: 200, empty: 404},
	{route: "POST /admin/users/:user_id/suspend", as: idAdmin, path: at("/admin/users/%s/suspend", idOther), steps: target(model.StatusActive), status: 200, empty: 404},
	{route: "POST /admin/users/:user_id/reactivate", as: idAdmin, path: at("/admin/users/%s/reactivate", idOther), steps: target(model.StatusSuspended), status: 200, empty: 404},
	{route: "POST /admin/users/:user_id/reset-password", as: idAdmin, path: at("/admin/users/%s/reset-password", idOther), steps: target(model.StatusActive), status: 200, text: `"temporary_password"`, empty: 404},
	{route: "PATCH /admin/users/:user_id", as: idAdmin, path: at("/admin/users/%s", idOther), body: js(edited), steps: target(model.StatusActive), status: 200, empty: 404},
	{route: "PATCH /admin/users/:user_id/role", as: idAdmin, path: at("/admin/users/%s/role", idOther), body: js(m{"role": "teacher"}), steps: target(model.StatusActive), status: 200, empty: 404},
	{route: "POST /admin/users/import/validate", as: idAdmin, path: "/admin/users/import/validate", body: js(csv), status: 200, text: `"budi@x.id"`},
	{route: "POST /admin/users/import", as: idAdmin, path: "/admin/users/import", body: js(csv), status: 200, text: `"created":1`, once: true},

	{route: "GET /admin/agents", as: idAdmin, path: "/admin/agents", steps: school(), status: 200, text: idAgent.String(), empty: 200},
	{route: "POST /admin/agents", as: idAdmin, path: "/admin/agents", body: js(agentBody), steps: school(), status: 201, text: `"name":"Tutor"`},
	{route: "PUT /admin/agents/:agent_id", as: idAdmin, path: at("/admin/agents/%s", idAgent), body: js(agentBody), steps: school(), status: 200, text: idAgent.String(), empty: 404},
	{route: "DELETE /admin/agents/:agent_id", as: idAdmin, path: at("/admin/agents/%s", idAgent), status: 204},
	{route: "POST /admin/agents/:agent_id/default", as: idAdmin, path: at("/admin/agents/%s/default", idAgent), steps: school(), status: 200, text: idAgent.String()},
	{route: "POST /admin/agents/:agent_id/duplicate", as: idAdmin, path: at("/admin/agents/%s/duplicate", idAgent), steps: school(), status: 201, empty: 404},
	{route: "GET /agents", as: idTeacher, path: at("/agents?class_id=%s", idClass), steps: school(), status: 200, text: idAgent.String(), empty: 404},
	{route: "GET /agents/web-tools", as: idTeacher, path: "/agents/web-tools", steps: []step{settingsRow}, status: 200, text: `"search":false`},
	{route: "POST /agents", as: idTeacher, path: "/agents", body: js(agentBody), steps: school(), status: 201, text: `"name":"Tutor"`},
	{route: "PUT /agents/:agent_id", as: idTeacher, path: at("/agents/%s", idAgent), body: js(agentBody), steps: school(privately), status: 200, empty: 404},
	{route: "DELETE /agents/:agent_id", as: idTeacher, path: at("/agents/%s", idAgent), steps: school(privately), status: 204, empty: 404},
	{route: "POST /agents/:agent_id/duplicate", as: idTeacher, path: at("/agents/%s/duplicate", idAgent), steps: school(privately), status: 201, empty: 404},

	{route: "GET /admin/classes", as: idAdmin, path: "/admin/classes?q=7", steps: school(), status: 200, text: `"full_name":"Budi"`, empty: 200},
	{route: "POST /admin/classes", as: idAdmin, path: "/admin/classes", body: js(ownedBody), steps: school(), status: 201, text: `"Physics 7A"`},
	{route: "GET /admin/classes/:class_id", as: idAdmin, path: at("/admin/classes/%s", idClass), steps: school(), status: 200, text: `"Physics 7A"`, empty: 404},
	{route: "PUT /admin/classes/:class_id", as: idAdmin, path: at("/admin/classes/%s", idClass), body: js(ownedBody), steps: school(), status: 200, text: `"Physics 7A"`, empty: 404},
	{route: "DELETE /admin/classes/:class_id", as: idAdmin, path: at("/admin/classes/%s", idClass), steps: school(), status: 204, empty: 404},
	{route: "POST /admin/classes/:class_id/invite-code", as: idAdmin, path: at("/admin/classes/%s/invite-code", idClass), steps: school(), status: 200, text: `"code"`, empty: 404},
	{route: "GET /admin/classes/:class_id/students", as: idAdmin, path: at("/admin/classes/%s/students", idClass), steps: school(), status: 200, text: `[]`, empty: 404},
	{route: "DELETE /admin/classes/:class_id/students/:student_id", as: idAdmin, path: at("/admin/classes/%s/students/%s", idClass, idStudent), steps: school(), status: 204, empty: 404},
	{route: "GET /admin/classes/:class_id/tasks", as: idAdmin, path: at("/admin/classes/%s/tasks", idClass), steps: school(), status: 200, text: `"Essay"`, empty: 404},
	{route: "POST /admin/classes/:class_id/tasks", as: idAdmin, path: at("/admin/classes/%s/tasks", idClass), body: js(taskBody), steps: school(), status: 201, text: `"agent_name":"Tutor"`, empty: 404, options: options{noVisibility: true}},
	{route: "PUT /admin/tasks/:task_id", as: idAdmin, path: at("/admin/tasks/%s", idTask), body: js(m{"title": "Essay 2"}), steps: school(), status: 200, text: `"agent_name":"Tutor"`, empty: 404, options: options{noVisibility: true}},
	{route: "DELETE /admin/tasks/:task_id", as: idAdmin, path: at("/admin/tasks/%s", idTask), steps: school(), status: 204, empty: 404, options: options{noVisibility: true}},
	{route: "GET /admin/classes/:class_id/materials", as: idAdmin, path: at("/admin/classes/%s/materials", idClass), steps: school(fileSteps...), status: 200, text: `"pdf"`, empty: 404},
	{route: "POST /admin/classes/:class_id/materials", as: idAdmin, path: at("/admin/classes/%s/materials", idClass), body: form("file", "a.pdf", []byte("x")), steps: school(fileSteps...), status: 201, empty: 404},
	{route: "GET /admin/materials/:material_id/download", as: idAdmin, path: at("/admin/materials/%s/download", idFile), steps: school(fileSteps...), status: 200, text: "bytes", empty: 404},
	{route: "DELETE /admin/materials/:material_id", as: idAdmin, path: at("/admin/materials/%s", idFile), steps: school(fileSteps...), status: 204, empty: 404},

	{route: "GET /teacher/dashboard", as: idTeacher, path: "/teacher/dashboard", status: 200, text: `"Essay"`, empty: 200,
		steps: []step{q(`ORDER BY s.updated_at DESC, s.id LIMIT`, row{"session_id": idChat, "task_title": "Essay", "at": recent}), q(`FROM classes AS c`, listRow)}},
	{route: "GET /literacy/results", as: idTeacher, path: "/literacy/results?class=all&q=a&status=ai_graded", status: 200, empty: 403, text: `"items":[`,
		steps: []step{grader, q(`FROM classes AS c`, row{"id": idClass, "name": "Physics 7A"}), q(`SELECT a.id AS attempt_id`, row{"attempt_id": idAttempt, "is_final": true, "mc_score": 1, "mc_max": 2, "submitted_at": recent})}},
	{route: "GET /literacy/attempts/:attempt_id", as: idTeacher, path: at("/literacy/attempts/%s", idAttempt), steps: append([]step{grader}, attempt...), status: 200, text: `"can_revise":true`, empty: 404},
	{route: "PUT /literacy/attempts/:attempt_id/answers/:answer_id/revision", as: idTeacher, path: at("/literacy/attempts/%s/answers/%s/revision", idAttempt, idAnswer), body: js(revision), steps: append([]step{grader}, attempt...), status: 200, empty: 403},
	{route: "DELETE /literacy/attempts/:attempt_id/answers/:answer_id/revision", as: idTeacher, path: at("/literacy/attempts/%s/answers/%s/revision", idAttempt, idAnswer), steps: append([]step{grader}, attempt...), status: 200, empty: 403},
	{route: "GET /admin/literacy/graders", as: idAdmin, path: "/admin/literacy/graders", steps: []step{q(`FROM literacy_graders AS g`, row{"user_id": idTeacher, "full_name": "Budi", "added_at": recent})}, status: 200, text: `"Budi"`, empty: 200},
	{route: "PUT /admin/literacy/graders", as: idAdmin, path: "/admin/literacy/graders", body: js(m{"user_ids": []any{idTeacher}}), steps: []step{q(`FROM "users" WHERE id IN`, row{"id": idTeacher})}, status: 200, empty: 422},
	{route: "GET /admin/literacy/questions", as: idAdmin, path: "/admin/literacy/questions?q=a&type=ESSAY", steps: []step{q(`SELECT q.*`, plus(bankRow, "image_count", 2))}, status: 200, text: `"image_count":2`, empty: 200},
	{route: "POST /admin/literacy/questions", as: idAdmin, path: "/admin/literacy/questions", body: js(essay), steps: []step{q(`FROM "literacy_questions" WHERE id = $1`, bankRow)}, status: 201, text: `"Q-1"`},
	{route: "GET /admin/literacy/questions/:question_id", as: idAdmin, path: at("/admin/literacy/questions/%s", idQuestion), steps: []step{q(`FROM "literacy_questions" WHERE id = $1`, bankRow)}, status: 200, text: `"options":["a","b"]`, empty: 404},
	{route: "PUT /admin/literacy/questions/:question_id", as: idAdmin, path: at("/admin/literacy/questions/%s", idQuestion), body: js(essay), steps: []step{q(`FROM "literacy_questions" WHERE id = $1`, bankRow)}, status: 200, empty: 404},
	{route: "DELETE /admin/literacy/questions/:question_id", as: idAdmin, path: at("/admin/literacy/questions/%s", idQuestion), status: 204},
	{route: "POST /admin/literacy/images", as: idAdmin, path: "/admin/literacy/images", body: form("file", "a.png", png), status: 201, text: "/literacy-images/"},
	{route: "GET /literacy-images/:image_id", as: idStudent, path: at("/literacy-images/%s", idFile), steps: []step{q(`FROM "literacy_images" WHERE id = $1`, image)}, status: 200, text: "bytes", empty: 404},
	{route: "GET /admin/literacy/teachers", as: idAdmin, path: "/admin/literacy/teachers", steps: []step{q(`AS is_grader`, row{"id": idTeacher, "full_name": "Budi", "is_grader": true})}, status: 200, text: `"is_grader":true`, empty: 200},

	{route: "GET /literacy/test", as: idStudent, path: "/literacy/test", steps: openTest, status: 200, text: `"position":1`, empty: 200},
	{route: "POST /literacy/test/start", as: idStudent, path: "/literacy/test/start", steps: openTest, status: 200, text: `"position":1`, empty: 409},
	{route: "PUT /literacy/test/answers/:position", as: idStudent, path: "/literacy/test/answers/1", body: js(m{"essay_text": "Because."}), steps: openTest, status: 200, text: `"position":1`, empty: 409},
	{route: "POST /literacy/test/submit", as: idStudent, path: "/literacy/test/submit", steps: append([]step{q(`FROM "literacy_attempts" WHERE student_id = $1 LIMIT $2 FOR UPDATE`, openAttempt), q(`FROM "literacy_attempts" WHERE student_id = $1`, submitted)}, openTest...), status: 200, text: `"result":{`, empty: 409},
	{route: "GET /student/dashboard", as: idStudent, path: "/student/dashboard", status: 200, text: `"upcoming_tasks":[{`, empty: 200,
		steps: []step{q(`WHERE s.student_id = $1 AND`, row{"session_id": idChat, "task_title": "Essay", "at": recent}), q(`SELECT c.id, c.name, c.start_date, c.end_date FROM enrollments AS e`, classRow), q(`t.due_date`, row{"id": idTask, "class_id": idClass, "title": "Essay", "due_date": time.Now().Add(24 * time.Hour)})}},
	{route: "GET /admin/settings/literacy", as: idAdmin, path: "/admin/settings/literacy", status: 200, text: `"require_literacy_test"`},
	{route: "PUT /admin/settings/literacy", as: idAdmin, path: "/admin/settings/literacy", body: js(m{"require_literacy_test": true}), status: 200},

	{route: "GET /admin/settings", as: idAdmin, path: "/admin/settings", steps: []step{settingsRow, promptRow}, status: 200, text: `"version":1`},
	{route: "PUT /admin/settings", as: idAdmin, path: "/admin/settings", steps: []step{settingsRow, connRow, promptRow}, status: 200, body: js(m{
		"chat": m{"connection_id": idConn, "model": "m2", "temperature": 0.2, "max_tokens": 2048, "multimodal": true},
		"icap": m{"connection_id": idConn, "model": "m", "prompt": "P"}, "essay": m{"prompt": "P"}, "web": m{"search": webSearch, "fetch": webFetch}})},
	{route: "GET /admin/ai-connections", as: idAdmin, path: "/admin/ai-connections", steps: []step{settingsRow, connList}, status: 200, text: `"used_by":["Chat`, empty: 200},
	{route: "POST /admin/ai-connections", as: idAdmin, path: "/admin/ai-connections", body: js(conn), status: 201, text: `"key_mask"`},
	{route: "PUT /admin/ai-connections/:connection_id", as: idAdmin, path: at("/admin/ai-connections/%s", idConn), body: js(conn), steps: []step{settingsRow, connRow}, status: 200, text: `"tested_at"`, empty: 404},
	{route: "DELETE /admin/ai-connections/:connection_id", as: idAdmin, path: at("/admin/ai-connections/%s", idConn), steps: []step{freeSettings, connRow}, status: 204, empty: 404},
	{route: "POST /admin/ai-connections/:connection_id/test", as: idAdmin, path: at("/admin/ai-connections/%s/test", idConn), steps: []step{freeSettings, connRow}, status: 200, text: `"used_by":[]`, empty: 404},
	// The draft needs a key: answered without a search or a fetch.
	{route: "POST /admin/settings/web/test-search", as: idAdmin, path: "/admin/settings/web/test-search", body: js(m{"search": plus(webSearch, "enabled", true), "query": "x"}), steps: []step{settingsRow}, status: 200, text: `"ok":false`},
	{route: "POST /admin/settings/web/test-fetch", as: idAdmin, path: "/admin/settings/web/test-fetch", body: js(m{"fetch": plus(plus(webFetch, "enabled", true), "mode", "reader"), "url": "https://x.id"}), steps: []step{settingsRow}, status: 200, text: `"ok":false`},
}

func (c call) method() string { method, _, _ := strings.Cut(c.route, " "); return method }

// rows are the caller and what the route reads; world is a database of them.
func (c call) rows() []step    { return append(append([]step{}, c.steps...), callers()...) }
func (c call) world() *gorm.DB { return dbtest.NewWorld(c.rows()...).DB }

// failure reports how an answer differs from c's: a 5xx is the error a
// failing statement must give; any other surprise fails the test.
func (c call) failure(t testing.TB, db *gorm.DB) error {
	rec := send(serve(t, db, c.options), request(c.as, c.method(), c.path, c.body))
	err := answered(rec, c.status, c.text)
	if err != nil && rec.Code < 500 {
		t.Errorf("%v", err)
	}
	return err
}

// Every route answers a good request, and answers a 5xx when any statement
// it sends to the database fails, except the ones it only logs.
func TestRoutes(t *testing.T) {
	for _, c := range calls {
		t.Run(c.route, func(t *testing.T) {
			t.Parallel()
			if c.once {
				if err := c.failure(t, c.world()); err != nil {
					t.Fatal(err)
				}
				return
			}
			dbtest.Sweep(t, c.rows(), func(db *gorm.DB) error { return c.failure(t, db) }, c.logged...)
		})
	}
}

// Every route in routes.json has its line in calls.
func TestEveryRouteIsCalled(t *testing.T) {
	raw, err := os.ReadFile("../routes/routes.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Routes []struct{ Method, Path string }
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	called := map[string]bool{}
	for _, c := range calls {
		called[c.route] = true
	}
	for _, r := range file.Routes {
		t.Run(r.Method+" "+r.Path, func(t *testing.T) {
			if !called[r.Method+" "+r.Path] {
				t.Fatal("no test calls this route")
			}
		})
	}
}

// What each route answers when what it names does not exist.
func TestRoutesWithoutRows(t *testing.T) {
	for _, c := range calls {
		if c.empty == 0 {
			continue
		}
		t.Run(c.route, func(t *testing.T) {
			t.Parallel()
			rec := send(serve(t, dbtest.NewWorld(callers()...).DB, c.options), request(c.as, c.method(), c.path, c.body))
			if err := answered(rec, c.empty, ""); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// An ID that is not a UUID is a 422 that names it, on every route that
// takes one.
func TestRoutesRefuseBadIDs(t *testing.T) {
	for _, c := range calls {
		_, pattern, _ := strings.Cut(c.route, " ")
		for i, part := range strings.Split(pattern, "/") {
			if !strings.HasPrefix(part, ":") {
				continue
			}
			t.Run(c.route+" "+part, func(t *testing.T) {
				t.Parallel()
				segments := strings.Split(c.path, "/")
				segments[i] = "x"
				rec := send(serve(t, c.world(), c.options), request(c.as, c.method(), strings.Join(segments, "/"), c.body))
				if err := answered(rec, http.StatusUnprocessableEntity, `["path","`+part[1:]+`"]`); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

// A JSON body that is not an object, and one without its fields.
func TestRoutesRefuseBadBodies(t *testing.T) {
	// Every field of these may be left out.
	optional := map[string]bool{
		"POST /admin/users/:user_id/approve": true, "POST /classes/:class_id/invite-code": true, "POST /admin/classes/:class_id/invite-code": true,
		"PUT /tasks/:task_id": true, "PUT /admin/tasks/:task_id": true, "PUT /admin/settings": true,
	}
	for _, c := range calls {
		withBody := c.body.contentType == "application/json" || optional[c.route]
		if !withBody {
			continue
		}
		missing := http.StatusUnprocessableEntity
		if optional[c.route] {
			missing = c.status
		}
		for _, bad := range []struct {
			name   string
			body   any
			status int
		}{{"a list", []any{}, http.StatusUnprocessableEntity}, {"no fields", m{}, missing}} {
			t.Run(c.route+" "+bad.name, func(t *testing.T) {
				t.Parallel()
				rec := send(serve(t, c.world(), c.options), request(c.as, c.method(), c.path, js(bad.body)))
				if err := answered(rec, bad.status, ""); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}
