package handler_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
)

// long is a file one byte over limit; a body over the limit's margin is cut
// off while it is read.
func long(limit int) payload { return form("file", "a.png", make([]byte, limit+1)) }
func cut(limit int) payload  { return form("file", "a.png", make([]byte, limit+(1<<20))) }

// chat is a message list ending with the student's own.
func chat(messages ...any) payload { return js(m{"messages": messages}) }

func many(n int, v any) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = v
	}
	return out
}

// The answers that depend on the query, the body or the state of the rows.
func TestAnswers(t *testing.T) {
	said := m{"role": "user", "content": "Why?"}
	stream, images := at("/chat/sessions/%s/stream", idChat), at("/chat/sessions/%s/images", idChat)
	materials := at("/classes/%s/materials", idClass)
	saveChat := func(key string, v any) payload {
		return js(m{"chat": plus(row{"connection_id": idConn, "model": "m", "temperature": 0.5, "max_tokens": 100, "multimodal": false}, key, v)})
	}
	save := func(section string, body m, key string, v any) payload {
		return js(m{"web": m{section: plus(body, key, v)}})
	}
	const missing, tooBig, invalid = "Field required", http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity
	cases := []struct {
		name string
		call
	}{
		// Query parameters.
		{"class list: skip", call{route: "GET", as: idTeacher, path: "/classes/?skip=x", status: invalid, text: `["query","skip"]`}},
		{"class cards: state", call{route: "GET", as: idAdmin, path: "/admin/classes?state=old", status: invalid, text: "Input should be upcoming, active, ended"}},
		{"school classes: state", call{route: "GET", as: idTeacher, path: "/classes/school?state=old", status: invalid, text: `["query","state"]`}},
		{"my enrollments: limit", call{route: "GET", as: idStudent, path: "/enrollments/me?limit=0", status: invalid, text: `["query","limit"]`}},
		{"my chats: skip", call{route: "GET", as: idStudent, path: "/chat/sessions/my?skip=x", status: invalid, text: `["query","skip"]`}},
		{"users: limit", call{route: "GET", as: idAdmin, path: "/admin/users?limit=1001", status: invalid, text: `["query","limit"]`}},
		{"agents: class", call{route: "GET", as: idTeacher, path: "/agents?class_id=x", status: invalid, text: `["query","class_id"]`}},
		{"class chats: classifier", call{route: "GET", as: idTeacher, path: at("/classes/%s/chats?classifier=me", idClass), steps: school(), status: invalid, text: "'all', 'ai' or 'teacher'"}},
		{"results: status", call{route: "GET", as: idTeacher, path: "/literacy/results?status=old", steps: []step{grader}, status: invalid, text: "one of the review statuses"}},
		{"questions: type and limit", call{route: "GET", as: idAdmin, path: "/admin/literacy/questions?type=OLD&limit=0", status: invalid, text: "'MCQ' or 'ESSAY'"}},

		// Sign-in.
		{"log out without a session", call{route: "POST", path: "/auth/logout", status: 200, text: "Logged out"}},
		{"log out when the token cannot be revoked", call{route: "POST", as: idStudent, path: "/auth/logout", steps: []step{x(`INSERT INTO "token_blacklist"`, 1).Fails(dbtest.ErrDB)}, status: 400, text: "Logout failed"}},

		// Classes and joining.
		{"a teacher cannot join", call{route: "POST", as: idTeacher, path: "/enrollments/join", body: js(m{"code": "ABCD-2345"}), status: 403, text: "Requires student role"}},
		{"joining again", call{route: "POST", as: idStudent, path: "/enrollments/join", body: js(m{"code": "ABCD-2345"}), status: 200, text: idEnroll.String(),
			steps: school(q(`WHERE invite_code = $1`, plus(classRow, "invite_expires_at", time.Now().Add(time.Hour))))}},
		{"a due date is cleared", call{route: "PUT", as: idTeacher, path: at("/tasks/%s", idTask), body: js(m{"due_date": nil, "description": "<p>x</p>"}), steps: school(), status: 200, text: `"due_date":null`}},
		{"instructions are not cleared", call{route: "PUT", as: idTeacher, path: at("/tasks/%s", idTask), body: js(m{"description": nil}), steps: school(), status: invalid, text: service.MsgNoInstructions}},
		{"approved as a teacher", call{route: "POST", as: idAdmin, path: at("/admin/users/%s/approve", idOther), body: js(m{"role": "teacher"}), steps: target(model.StatusPending), status: 200}},
		{"an import without rows", call{route: "POST", as: idAdmin, path: "/admin/users/import", body: js(m{"csv": "full_name,email,id,role\n"}), status: 400}},

		{"a task is closed", call{route: "PUT", as: idTeacher, path: at("/tasks/%s", idTask), body: js(m{"is_active": false}), steps: school(), status: 200}},
		{"an agent deleted while it was saved", call{route: "POST", as: idTeacher, path: "/agents", body: js(plus(agentBody, "approach", "Ask first.")), steps: []step{q(`FROM "tutor_agents" WHERE id = $1`, agentRow)}, status: 201, text: `"name":"Tutor"`}},

		// Uploads.
		{"task image: no file", call{route: "POST", as: idTeacher, path: at("/classes/%s/task-images", idClass), body: form("other", "a.png", png), steps: school(), status: invalid, text: missing}},
		{"task image: over the limit", call{route: "POST", as: idTeacher, path: at("/classes/%s/task-images", idClass), body: long(service.MaxTaskImageSize), steps: school(), status: tooBig, text: service.MsgImageSize}},
		{"task image: far over the limit", call{route: "POST", as: idTeacher, path: at("/classes/%s/task-images", idClass), body: cut(service.MaxTaskImageSize), steps: school(), status: tooBig, text: service.MsgImageSize}},
		{"question image: no file", call{route: "POST", as: idAdmin, path: "/admin/literacy/images", body: form("other", "a.png", png), status: invalid, text: missing}},
		{"question image: over the limit", call{route: "POST", as: idAdmin, path: "/admin/literacy/images", body: long(service.MaxTaskImageSize), status: tooBig, text: service.MsgImageSize}},
		{"question image: far over the limit", call{route: "POST", as: idAdmin, path: "/admin/literacy/images", body: cut(service.MaxTaskImageSize), status: tooBig, text: service.MsgImageSize}},
		{"chat image: no file", call{route: "POST", as: idStudent, path: images, body: form("other", "a.png", png), steps: school(), status: invalid, text: missing}},
		{"chat image: over the limit", call{route: "POST", as: idStudent, path: images, body: long(service.MaxChatImageSize), steps: school(), status: tooBig, text: service.MsgChatImageSize}},
		{"chat image: far over the limit", call{route: "POST", as: idStudent, path: images, body: cut(service.MaxChatImageSize), steps: school(), status: tooBig, text: service.MsgChatImageSize}},
		{"chat image: the model takes none", call{route: "POST", as: idStudent, path: images, body: form("file", "a.png", png), steps: school(), options: options{noImages: true}, status: 400, text: service.MsgNoChatImages}},
		{"material: no file", call{route: "POST", as: idTeacher, path: materials, body: form("other", "a.pdf", png), steps: school(), status: invalid, text: missing}},
		{"material: over the limit", call{route: "POST", as: idTeacher, path: materials, body: long(service.MaxMaterialSize), steps: school(), status: tooBig, text: service.MsgMaterialTooBig}},
		{"material: far over the limit", call{route: "POST", as: idTeacher, path: materials, body: cut(service.MaxMaterialSize), steps: school(), status: tooBig, text: service.MsgMaterialTooBig}},
		{"material: no content type", call{route: "GET", as: idStudent, path: at("/materials/%s/download", idFile), status: 200, text: "bytes",
			steps: school(append([]step{q(`FROM "class_materials" WHERE id = $1`, plus(fileRow, "content_type", ""))}, fileSteps...)...)}},

		// Chats.
		{"a first chat is created", call{route: "POST", as: idStudent, path: at("/chat/sessions/task/%s", idTask), status: 201,
			steps: school(q(`FROM "chat_sessions" WHERE student_id = $1 AND task_id IN`), q(`FROM "chat_sessions" WHERE student_id = $1 AND task_id = $2`, chatRow))}},
		{"a chat that is not started cannot be completed", call{route: "POST", as: idStudent, path: at("/chat/sessions/%s/complete", idChat), steps: school(q(`GROUP BY "session_id"`), q(`SELECT DISTINCT "session_id"`)), status: 400}},
		{"a message that is not an object", call{route: "POST", as: idStudent, path: stream, body: chat("x", said), steps: school(), status: invalid, text: `["body","messages",0]`}},
		{"a message without content", call{route: "POST", as: idStudent, path: stream, body: chat(m{"role": "user"}, said), steps: school(), status: invalid, text: `["body","messages",0,"content"]`}},
		{"only the last message counts", call{route: "POST", as: idStudent, path: stream, body: chat(m{"role": "user", "content": " "}, said), steps: school(), status: 200, text: `{"done":true}`}},
		{"too many messages", call{route: "POST", as: idStudent, path: stream, body: chat(many(201, said)...), steps: school(), status: invalid, text: `"too_long"`}},
		{"an image ID that is not text", call{route: "POST", as: idStudent, path: stream, body: js(m{"messages": []any{said}, "image_ids": []any{1}}), steps: school(), status: invalid, text: `["body","image_ids",0]`}},
		{"the tutor searched the web", call{route: "POST", as: idStudent, path: stream, body: chat(said), options: options{tutor: &tutor{tokens: []string{"Hi"}, search: true}}, status: 200, text: `"sources":[{`,
			steps: school(q(`FROM "tutor_agents" WHERE id = $1`, plus(agentRow, "web_search", true)))}},
		{"the tutor cannot be reached", call{route: "POST", as: idStudent, path: stream, body: chat(said), options: options{tutor: &tutor{openErr: errors.New("down")}}, steps: school(), status: http.StatusBadGateway, text: service.MsgTutorFailed}},
		{"a completed chat is not revised without a reason", call{route: "PUT", as: idTeacher, path: at("/chats/%s/revision", idChat), body: js(m{"level": "Active", "reason": "no"}), steps: review, status: 400}},
		{"a session without analytics", call{route: "GET", as: idTeacher, path: at("/analytics/sessions/%s", idChat), steps: school(), status: 404, text: "Analytics not found."}},

		{"a revised chat shows why", call{route: "GET", as: idTeacher, path: at("/chats/%s/review", idChat), status: 200, text: `"reason":"Good."`,
			steps: append([]step{review[0], q(`FROM "chat_sessions" WHERE id = $1`, plus(plus(doneRow, "teacher_level", model.ICAPActive), "teacher_reason", "Good."))}, review...)}},

		// Literacy test.
		{"a grader that is not text", call{route: "PUT", as: idAdmin, path: "/admin/literacy/graders", body: js(m{"user_ids": []any{1}}), status: invalid, text: `["body","user_ids",0]`}},

		{"a question without a right answer", call{route: "POST", as: idAdmin, path: "/admin/literacy/questions", body: js(plus(essay, "correct_index", nil)), steps: []step{q(`FROM "literacy_questions" WHERE id = $1`, bankRow)}, status: 201}},

		// Admin settings.
		{"a connection in use", call{route: "DELETE", as: idAdmin, path: at("/admin/ai-connections/%s", idConn), steps: []step{settingsRow, connRow}, status: 409, text: `"used_by":["Chat`}},
		{"chat: no temperature", call{route: "PUT", as: idAdmin, path: "/admin/settings", body: js(m{"chat": m{"max_tokens": 1, "multimodal": true}}), status: invalid, text: `["body","chat","temperature"]`}},
		{"chat: tokens are text", call{route: "PUT", as: idAdmin, path: "/admin/settings", body: saveChat("max_tokens", "x"), status: invalid, text: "Input should be a valid number"}},
		{"chat: a part of a token", call{route: "PUT", as: idAdmin, path: "/admin/settings", body: saveChat("max_tokens", 1.5), status: invalid, text: `"int_from_float"`}},
		{"chat: too hot", call{route: "PUT", as: idAdmin, path: "/admin/settings", body: saveChat("temperature", 9), steps: []step{settingsRow, connRow}, status: invalid}},
		{"chat: not an object", call{route: "PUT", as: idAdmin, path: "/admin/settings", body: js(m{"chat": 1}), status: invalid, text: `["body","chat"]`}},
		{"icap: no prompt", call{route: "PUT", as: idAdmin, path: "/admin/settings", body: js(m{"icap": m{"model": "m"}}), status: invalid, text: `["body","icap","prompt"]`}},
		{"web search: no block list", call{route: "PUT", as: idAdmin, path: "/admin/settings", body: save("search", webSearch, "blocked_domains", nil), status: invalid, text: `["body","web","search","blocked_domains"]`}},
		{"web search: a blocked site that is not text", call{route: "PUT", as: idAdmin, path: "/admin/settings", body: save("search", webSearch, "blocked_domains", []any{1}), status: invalid, text: `["body","web","search","blocked_domains",0]`}},
		{"web fetch: too many sites", call{route: "PUT", as: idAdmin, path: "/admin/settings", body: save("fetch", webFetch, "allowed_domains", many(1001, "a.org")), status: invalid, text: `"too_long"`}},
		{"web fetch: no time limit", call{route: "PUT", as: idAdmin, path: "/admin/settings", body: save("fetch", webFetch, "timeout", nil), status: invalid, text: `["body","web","fetch","timeout"]`}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			rec := send(serve(t, c.world(), c.options), request(c.as, c.method(), c.path, c.body))
			if err := answered(rec, c.status, c.text); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Log out revokes the cookie's token too, once when both are the same.
func TestLogoutRevokesBothTokens(t *testing.T) {
	one, two := uuid.NewString(), uuid.NewString()
	cases := []struct {
		name, header, cookie string
		revoked              int
	}{
		{"none", "", "", 0},
		{"header", one, "", 1},
		{"cookie", "", one, 1},
		{"the same", one, one, 1},
		{"two", one, two, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			token := func(subject string) string { s, _ := jwt.CreateAccessToken(subject, "x"); return s }
			w := dbtest.NewWorld(callers()...)
			r := request(uuid.Nil, http.MethodPost, "/auth/logout", payload{})
			header, cookie := "", ""
			if c.header != "" {
				header = token(c.header)
				r.Header.Set("Authorization", "Bearer "+header)
			}
			if c.cookie != "" {
				cookie = header
				if c.cookie != c.header {
					cookie = token(c.cookie)
				}
				r.AddCookie(&http.Cookie{Name: "access_token", Value: cookie})
			}
			rec := send(serve(t, w.DB, options{}), r)
			if err := answered(rec, http.StatusOK, "Logged out"); err != nil {
				t.Fatal(err)
			}
			if got := w.Sent(`INSERT INTO "token_blacklist"`); got != c.revoked {
				t.Fatalf("revoked %d tokens, want %d: %v", got, c.revoked, w.Log())
			}
			if set := rec.Header().Get("Set-Cookie"); !strings.Contains(set, "access_token=;") || !strings.Contains(set, "Max-Age=0") {
				t.Fatalf("the cookie is kept: %q", set)
			}
		})
	}
}

// gone is a client that leaves after some writes.
type gone struct {
	*httptest.ResponseRecorder
	writes int
}

func (g *gone) Write(b []byte) (int, error) {
	if g.writes == 0 {
		return 0, errors.New("the client left")
	}
	g.writes--
	return g.ResponseRecorder.Write(b)
}

// A client that leaves in the middle of a reply ends the request: nothing
// more is written, whichever event it missed.
func TestStreamToAClientThatLeft(t *testing.T) {
	cases := []struct {
		name   string
		writes int
		text   string
	}{
		{"before the first token", 0, ""},
		{"before the sources", 1, `{"t":"Found."}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := serve(t, dbtest.NewWorld(append(school(q(`FROM "tutor_agents" WHERE id = $1`, plus(agentRow, "web_search", true))), callers()...)...).DB,
				options{tutor: &tutor{tokens: []string{"Hi"}, search: true}})
			w := &gone{httptest.NewRecorder(), c.writes}
			defer func() {
				if r := recover(); r != http.ErrAbortHandler {
					t.Fatalf("recovered %v", r)
				}
				if got := strings.TrimSpace(strings.TrimPrefix(w.Body.String(), "data: ")); got != c.text {
					t.Fatalf("wrote %q, want %q", got, c.text)
				}
			}()
			e.ServeHTTP(w, request(idStudent, http.MethodPost, at("/chat/sessions/%s/stream", idChat), js(m{"messages": []m{{"role": "user", "content": "Why?"}}})))
		})
	}
}
