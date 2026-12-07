//go:build parity

package parity

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Tutor agents exist in the Go backend only. This drives their routes on
// the throwaway database against the real Postgres (the partial unique
// index, ON DELETE SET NULL, the make-default pin) and checks that a
// session chat sends the task's agent prompt to the model.
//
// The file sorts after goauth_test.go and parity_test.go on purpose:
// TestGoAuth checks first-run setup before any admin exists, and TestParity
// needs the seeded agent as the default. The default is put back anyway.
func TestGoAgents(t *testing.T) {
	const api = "/api/v1"
	type body = map[string]any
	tag := fmt.Sprint(time.Now().UnixNano() % 1e9)
	admin := goAdmin(t)
	a := admin.user
	r := newRun(t, "go", env("GO_BASE", "http://127.0.0.1:8200"), "agents"+tag)
	r.approve = admin.approve

	expect := func(name, method, path string, q req, want int) any {
		t.Helper()
		if got := r.call(name, method, path, q); got != want {
			t.Fatalf("%s: status %d, want %d: %v", name, got, want, r.data)
		}
		return r.data
	}
	// ok is for setup steps whose exact 2xx is the Python contract's
	// business, not this test's (course create answers 200, for one).
	ok := func(name, method, path string, q req) body {
		t.Helper()
		if got := r.call(name, method, path, q); got/100 != 2 {
			t.Fatalf("%s: status %d: %v", name, got, r.data)
		}
		m, _ := r.data.(body)
		return m
	}
	list := func(name string) map[string]body {
		t.Helper()
		out := map[string]body{}
		for _, v := range expect(name, "GET", api+"/admin/agents", req{as: a}, 200).([]any) {
			m := v.(body)
			out[m["id"].(string)] = m
		}
		return out
	}
	taskAgent := func(name, task string, as *user) any {
		t.Helper()
		return expect(name, "GET", api+"/tasks/"+task, req{as: as}, 200).(body)["agent_id"]
	}

	// ---- the seeded default ----
	var seeded body
	for _, m := range list("list agents") {
		if m["is_default"] == true {
			seeded = m
		}
	}
	if seeded == nil || seeded["name"] != "Default assistant" || seeded["is_shared"] != true || seeded["owner_id"] != nil ||
		!strings.HasPrefix(seeded["persona"].(string), "You are an expert AI tutor.") {
		t.Fatalf("seeded default agent: %v", seeded)
	}
	seededID := seeded["id"].(string)
	var created []string
	t.Cleanup(func() {
		r.call("restore default", "POST", api+"/admin/agents/"+seededID+"/default", req{as: a})
		for _, id := range created {
			r.call("clean up agent", "DELETE", api+"/admin/agents/"+id, req{as: a})
		}
	})

	teacher := r.register("agents teacher", "Agents Teacher "+tag, "teacher")
	student := r.register("agents student", "Agents Student "+tag, "student")

	// ---- access ----
	expect("admin list as teacher", "GET", api+"/admin/agents", req{as: teacher}, 403)
	expect("create as teacher", "POST", api+"/admin/agents", req{as: teacher, body: body{"name": "x", "persona": "y"}}, 403)
	expect("picker as student", "GET", api+"/agents", req{as: student}, 403)
	expect("picker unauthenticated", "GET", api+"/agents", req{}, 401)

	// ---- create, validate, update, duplicate ----
	expect("create blank", "POST", api+"/admin/agents", req{as: a, body: body{"name": "  ", "persona": ""}}, 422)
	if n := len(r.data.(body)["detail"].([]any)); n != 2 {
		t.Fatalf("create blank: want 2 errors (name, persona), got %v", r.data)
	}
	persona := "You are a Socratic tutor for {student_name} in {course_name}."
	m := expect("create", "POST", api+"/admin/agents", req{as: a, body: body{
		"name": " Socratic tutor " + tag + " ", "description": "Asks, never tells.", "persona": persona,
		"approach": "One question at a time.", "guardrails": "", "response_style": nil}}, 201).(body)
	socratic := m["id"].(string)
	created = append(created, socratic)
	if m["name"] != "Socratic tutor "+tag || m["is_shared"] != true || m["is_default"] != false ||
		m["owner_name"] != "Parity Admin" || m["owner_role"] != "admin" || m["tasks_count"] != 0.0 ||
		m["response_style"] != "" || !regexp.MustCompile(`^AGT-\d{4,}$`).MatchString(m["code"].(string)) {
		t.Fatalf("created agent: %v", m)
	}
	m = expect("update", "PUT", api+"/admin/agents/"+socratic, req{as: a, body: body{
		"name": "Socratic tutor " + tag, "persona": persona, "approach": "One question at a time.",
		"guardrails": "Never give the final answer."}}, 200).(body)
	if m["guardrails"] != "Never give the final answer." || m["description"] != nil || m["code"] == "" {
		t.Fatalf("updated agent: %v", m)
	}
	expect("update unknown", "PUT", api+"/admin/agents/00000000-0000-4000-8000-000000000000",
		req{as: a, body: body{"name": "x", "persona": "y"}}, 404)
	m = expect("duplicate", "POST", api+"/admin/agents/"+socratic+"/duplicate", req{as: a}, 201).(body)
	copyID := m["id"].(string)
	created = append(created, copyID)
	if m["name"] != "Socratic tutor "+tag+" (copy)" || m["guardrails"] != "Never give the final answer." || m["is_default"] != false {
		t.Fatalf("duplicate: %v", m)
	}

	// ---- tasks name an agent ----
	course := ok("course", "POST", api+"/courses/create/", req{as: teacher, body: body{"title": "Physics " + tag}})["id"].(string)
	class := ok("class", "POST", api+"/classes/", req{as: teacher, body: body{"name": "11-A " + tag, "course_id": course}})["id"].(string)
	expect("task unknown agent", "POST", api+"/tasks/course/"+course, req{as: teacher, body: body{
		"title": "x", "agent_id": "00000000-0000-4000-8000-000000000000"}}, 404)
	expect("task bad agent id", "POST", api+"/tasks/course/"+course, req{as: teacher, body: body{"title": "x", "agent_id": "nope"}}, 422)
	m = ok("task with agent", "POST", api+"/tasks/course/"+course, req{as: teacher, body: body{
		"title": "Newton's laws", "description": "Explain the second law.", "agent_id": socratic}})
	task := m["id"].(string)
	if m["agent_id"] != socratic {
		t.Fatalf("task agent: %v", m)
	}
	followsDefault := ok("task on the default", "POST", api+"/tasks/course/"+course, req{as: teacher, body: body{"title": "Free"}})
	task2 := followsDefault["id"].(string)
	if followsDefault["agent_id"] != nil {
		t.Fatalf("a task without agent_id should follow the default: %v", followsDefault)
	}
	expect("task set class", "PUT", api+"/tasks/"+task, req{as: teacher, body: body{"class_id": class}}, 200)
	if got := list("list after tasks")[socratic]["tasks_count"]; got != 1.0 {
		t.Fatalf("socratic tasks_count = %v, want 1", got)
	}
	picker := expect("picker as teacher", "GET", api+"/agents", req{as: teacher}, 200).([]any)
	if len(picker) < 3 || picker[0].(body)["is_default"] != true {
		t.Fatalf("picker should list the default first and the shared agents: %v", picker)
	}

	// ---- the session chat uses the task's agent ----
	llm, err := startFakeLLM(env("FAKE_LLM_ADDR", "127.0.0.1:8300"))
	if err != nil {
		t.Fatal(err)
	}
	defer llm.close()
	ok("enroll", "POST", api+"/enrollments/", req{as: student, body: body{"class_id": class}})
	session := ok("session", "POST", api+"/chat/sessions/task/"+task, req{as: student, body: body{}})["id"].(string)
	ok("stream", "POST", api+"/chat/sessions/"+session+"/stream", req{as: student, body: body{
		"messages": []any{body{"role": "user", "content": "Why does a heavier cart accelerate less?"}}}})
	var prompt string
	for _, q := range llm.take("go") {
		first := q["messages"].([]any)[0].(body)["content"].(string)
		if !strings.HasPrefix(first, classifierMarker) {
			prompt = first
		}
	}
	want := "Context\nYou are tutoring a student in the course \"Physics " + tag + "\" on the task \"Newton's laws\". " +
		"Task instructions: Explain the second law." +
		"\n\n## Persona\nYou are a Socratic tutor for Agents Student " + tag + " in Physics " + tag + "." +
		"\n\n## Teaching approach\nOne question at a time." +
		"\n\n## Guardrails\nNever give the final answer."
	if prompt != want {
		t.Fatalf("tutor prompt:\n got  %q\n want %q", prompt, want)
	}

	// ---- make default pins the tasks that followed the old one ----
	expect("make default", "POST", api+"/admin/agents/"+socratic+"/default", req{as: a}, 200)
	agents := list("list after make default")
	if agents[socratic]["is_default"] != true || agents[seededID]["is_default"] != false {
		t.Fatalf("default not moved: %v / %v", agents[socratic], agents[seededID])
	}
	if got := taskAgent("task2 after make default", task2, teacher); got != seededID {
		t.Fatalf("a task that followed the old default should keep it, got %v", got)
	}
	expect("delete the default", "DELETE", api+"/admin/agents/"+socratic, req{as: a}, 409)
	expect("make default unknown", "POST", api+"/admin/agents/00000000-0000-4000-8000-000000000000/default", req{as: a}, 404)

	// ---- delete: tasks fall back to the default ----
	expect("restore the seeded default", "POST", api+"/admin/agents/"+seededID+"/default", req{as: a}, 200)
	expect("delete", "DELETE", api+"/admin/agents/"+socratic, req{as: a}, 204)
	created = created[1:]
	expect("delete again", "DELETE", api+"/admin/agents/"+socratic, req{as: a}, 404)
	if got := taskAgent("task after its agent is deleted", task, teacher); got != nil {
		t.Fatalf("a deleted agent's task should follow the default, got %v", got)
	}
	expect("task back on the default by null", "PUT", api+"/tasks/"+task2, req{as: teacher, body: body{"agent_id": nil}}, 200)
	if got := taskAgent("task2 after null", task2, teacher); got != nil {
		t.Fatalf("agent_id null should clear the agent, got %v", got)
	}
}
