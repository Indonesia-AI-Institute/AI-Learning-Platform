//go:build parity

package parity

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// Account approval, first-run setup and admin account management exist in
// the Go backend only, so they are tested here against it alone (on the
// same throwaway database as TestParity), with expected statuses instead
// of a comparison.

const (
	adminEmail    = "admin@parity.example.com"
	adminPassword = "admin-password-1"
)

type adminClient struct {
	r    *run
	user *user
	id   string
}

// goAdmin signs in the first admin, creating it through first-run setup
// if no admin exists yet.
func goAdmin(t *testing.T) *adminClient {
	t.Helper()
	r := newRun(t, "go", env("GO_BASE", "http://127.0.0.1:8200"), "admin")
	if r.call("setup status", "GET", "/api/v1/setup/status", req{}) != 200 {
		t.Fatalf("setup status: %v", r.data)
	}
	if r.data.(map[string]any)["setup_required"] == true {
		if r.call("setup admin", "POST", "/api/v1/setup/admin", req{body: map[string]any{
			"setup_code": env("SETUP_CODE", ""), "full_name": "Parity Admin", "email": adminEmail,
			"id_number": "ADM-1", "password": adminPassword}}) != 201 {
			t.Fatalf("first-run setup failed: %v", r.data)
		}
	}
	if r.call("admin sign in", "POST", "/api/v1/auth/login", req{body: map[string]any{
		"email": adminEmail, "password": adminPassword}}) != 200 {
		t.Fatalf("admin sign in failed: %v", r.data)
	}
	a := &adminClient{r: r, user: &user{token: r.get("access_token"), email: adminEmail}}
	r.call("admin me", "GET", "/api/v1/auth/me", req{as: a.user})
	a.id, a.user.id = r.get("id"), r.get("id")
	return a
}

func (a *adminClient) approve(id string) {
	if code := a.r.call("approve", "POST", "/api/v1/admin/users/"+id+"/approve", req{as: a.user}); code != 200 {
		a.r.t.Fatalf("approve %s: %d %v", id, code, a.r.data)
	}
}

func TestGoAuth(t *testing.T) {
	const api = "/api/v1"
	tag := fmt.Sprint(time.Now().UnixNano() % 1e9)
	r := newRun(t, "go", env("GO_BASE", "http://127.0.0.1:8200"), tag)
	type body = map[string]any

	expect := func(name, method, path string, q req, want int) body {
		t.Helper()
		if got := r.call(name, method, path, q); got != want {
			t.Fatalf("%s: status %d, want %d: %v", name, got, want, r.data)
		}
		m, _ := r.data.(body)
		return m
	}
	detailCode := func(name, want string) {
		t.Helper()
		d, _ := r.data.(body)["detail"].(body)
		if d["code"] != want {
			t.Fatalf("%s: detail %v, want code %q", name, r.data, want)
		}
	}
	login := func(name, email, password string, want int) *user {
		t.Helper()
		expect(name, "POST", api+"/auth/login", req{body: body{"email": email, "password": password}}, want)
		return &user{token: r.get("access_token"), email: email}
	}
	email := func(name string) string {
		return strings.ToLower(strings.ReplaceAll(name, " ", ".")) + "." + tag + "@example.com"
	}

	// ---- first-run setup ----
	r.call("setup status", "GET", api+"/setup/status", req{})
	code := env("SETUP_CODE", "")
	if r.data.(body)["setup_required"] == true {
		expect("verify wrong code", "POST", api+"/setup/verify", req{body: body{"setup_code": "WRONG-CODE"}}, 403)
		expect("verify code, any case", "POST", api+"/setup/verify", req{body: body{"setup_code": strings.ToLower(code)}}, 200)
		expect("setup admin wrong code", "POST", api+"/setup/admin", req{body: body{"setup_code": "WRONG",
			"full_name": "X", "email": email("x"), "id_number": "X", "password": "password123"}}, 403)
		expect("setup admin missing id", "POST", api+"/setup/admin", req{body: body{"setup_code": code,
			"full_name": "X", "email": email("x"), "password": "password123"}}, 422)
	} else {
		t.Log("an admin already exists: first-run checks skipped")
	}
	admin := goAdmin(t)
	a := admin.user
	if m := expect("setup status after", "GET", api+"/setup/status", req{}, 200); m["setup_required"] != false {
		t.Fatalf("setup still required after the first admin: %v", m)
	}
	expect("setup admin again", "POST", api+"/setup/admin", req{body: body{"setup_code": code,
		"full_name": "Late", "email": email("late"), "id_number": "L", "password": "password123"}}, 409)
	expect("verify after setup", "POST", api+"/setup/verify", req{body: body{"setup_code": code}}, 409)

	// ---- registrations wait for an admin ----
	expect("register as admin", "POST", api+"/auth/register", req{body: body{"full_name": "Sneaky",
		"email": email("sneaky"), "password": "password123", "role": "admin", "id_number": "S"}}, 422)
	expect("register without id", "POST", api+"/auth/register", req{body: body{"full_name": "NoID",
		"email": email("noid"), "password": "password123", "role": "student"}}, 422)
	expect("register blank id", "POST", api+"/auth/register", req{body: body{"full_name": "Blank",
		"email": email("blank"), "password": "password123", "role": "student", "id_number": "   "}}, 422)
	register := func(name, role string) (string, string) {
		t.Helper()
		e := email(name)
		m := expect("register "+name, "POST", api+"/auth/register", req{body: body{"full_name": name,
			"email": e, "password": "password123", "role": role, "id_number": "  ID-" + name + " "}}, 201)
		if m["status"] != "pending" || m["id_number"] != "ID-"+name || m["role"] != role {
			t.Fatalf("register %s: %v", name, m)
		}
		if ck := r.results[len(r.results)-1].Headers["Set-Cookie"]; ck != "" {
			t.Fatalf("a pending registration got a session cookie: %s", ck)
		}
		return m["id"].(string), e
	}
	teacherID, teacherEmail := register("Teacher", "teacher")
	teacher2ID, teacher2Email := register("Teacher Two", "teacher")
	studentID, studentEmail := register("Student", "student")

	login("pending, wrong password", teacherEmail, "password999", 400) // the status is told only with the password
	login("pending", teacherEmail, "password123", 403)
	detailCode("pending", "account_pending")

	if m := expect("summary", "GET", api+"/admin/users/summary", req{as: a}, 200); m["pending"].(float64) < 3 {
		t.Fatalf("summary: %v", m)
	}
	expect("list pending", "GET", api+"/admin/users?status=pending&q="+tag, req{as: a}, 200)
	if n := len(r.data.([]any)); n != 3 {
		t.Fatalf("pending list for this run has %d users: %v", n, r.data)
	}
	expect("list bad filter", "GET", api+"/admin/users?status=nope&role=owner", req{as: a}, 422)
	expect("admin routes anonymous", "GET", api+"/admin/users", req{}, 401)

	userPath := func(id, action string) string { return api + "/admin/users/" + id + "/" + action }
	if m := expect("approve teacher", "POST", userPath(teacherID, "approve"), req{as: a}, 200); m["status"] != "active" {
		t.Fatalf("approve: %v", m)
	}
	expect("approve active", "POST", userPath(teacherID, "approve"), req{as: a}, 409)
	expect("approve unknown", "POST", userPath("00000000-0000-4000-8000-000000000000", "approve"), req{as: a}, 404)
	expect("approve bad id", "POST", userPath("nope", "approve"), req{as: a}, 422)
	expect("approve teacher2", "POST", userPath(teacher2ID, "approve"), req{as: a}, 200)
	expect("reject student", "POST", userPath(studentID, "reject"), req{as: a}, 200)
	login("rejected", studentEmail, "password123", 403)
	detailCode("rejected", "account_rejected")
	expect("reject rejected", "POST", userPath(studentID, "reject"), req{as: a}, 409)
	expect("approve rejected", "POST", userPath(studentID, "approve"), req{as: a}, 200)

	teacher := login("teacher", teacherEmail, "password123", 200)
	if r.data.(body)["role"] != "teacher" || r.data.(body)["must_change_password"] != false {
		t.Fatalf("login body: %v", r.data)
	}
	teacher2 := login("teacher2", teacher2Email, "password123", 200)
	student := login("student", studentEmail, "password123", 200)
	expect("admin routes as teacher", "GET", api+"/admin/users", req{as: teacher}, 403)

	// ---- suspending ends the sessions already open ----
	expect("suspend student", "POST", userPath(studentID, "suspend"), req{as: a}, 200)
	expect("suspended session", "GET", api+"/auth/me", req{as: student, cookie: true}, 403)
	detailCode("suspended session", "account_suspended")
	login("suspended", studentEmail, "password123", 403)
	detailCode("suspended", "account_suspended")
	expect("suspend suspended", "POST", userPath(studentID, "suspend"), req{as: a}, 409)
	expect("reactivate student", "POST", userPath(studentID, "reactivate"), req{as: a}, 200)
	expect("reactivated session", "GET", api+"/auth/me", req{as: student}, 200)
	expect("suspend self", "POST", userPath(admin.id, "suspend"), req{as: a}, 409)

	// ---- admin-created accounts must set their own password ----
	admin2Email := email("Second Admin")
	m := expect("create admin2", "POST", api+"/admin/users", req{as: a, body: body{
		"full_name": "Second Admin", "email": admin2Email, "role": "admin"}}, 201)
	temp, _ := m["temporary_password"].(string)
	created, _ := m["user"].(body)
	if len(temp) < 8 || created["status"] != "active" || created["must_change_password"] != true || created["id_number"] != nil {
		t.Fatalf("create admin2: %v", m)
	}
	admin2ID := created["id"].(string)
	expect("create duplicate", "POST", api+"/admin/users", req{as: a, body: body{
		"full_name": "Dup", "email": admin2Email, "role": "student"}}, 400)
	expect("create bad role", "POST", api+"/admin/users", req{as: a, body: body{
		"full_name": "X", "email": email("bad role"), "role": "owner"}}, 422)
	a2 := login("admin2 temporary", admin2Email, temp, 200)
	if r.data.(body)["must_change_password"] != true {
		t.Fatalf("login with a temporary password: %v", r.data)
	}
	expect("forced change blocks", "GET", api+"/courses/", req{as: a2}, 403)
	detailCode("forced change blocks", "password_change_required")
	expect("forced change allows me", "GET", api+"/auth/me", req{as: a2}, 200)
	change := api + "/auth/change-password"
	expect("change wrong current", "POST", change, req{as: a2, body: body{"current_password": "wrong-one", "new_password": "admin2-password"}}, 400)
	expect("change to same", "POST", change, req{as: a2, body: body{"current_password": temp, "new_password": temp}}, 400)
	expect("change too short", "POST", change, req{as: a2, body: body{"current_password": temp, "new_password": "short"}}, 422)
	if m := expect("change password", "POST", change, req{as: a2, body: body{"current_password": temp, "new_password": "admin2-password"}}, 200); m["must_change_password"] != false {
		t.Fatalf("change password: %v", m)
	}
	expect("after change", "GET", api+"/admin/users/summary", req{as: a2}, 200)

	m = expect("reset student", "POST", userPath(studentID, "reset-password"), req{as: a2}, 200)
	temp2, _ := m["temporary_password"].(string)
	expect("session after reset", "GET", api+"/courses/", req{as: student}, 403)
	detailCode("session after reset", "password_change_required")
	login("old password after reset", studentEmail, "password123", 400)
	student = login("student temporary", studentEmail, temp2, 200)
	expect("student sets password", "POST", change, req{as: student, body: body{"current_password": temp2, "new_password": "student-password-2"}}, 200)
	expect("student courses", "GET", api+"/courses/", req{as: student}, 200)
	expect("reset self", "POST", userPath(admin2ID, "reset-password"), req{as: a2}, 409)

	// ---- two admins suspending each other at once leave one active ----
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, pair := range [][2]any{{a, admin2ID}, {a2, admin.id}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			side := newRun(t, "go", r.base, tag)
			codes[i] = side.call("mutual suspend", "POST", userPath(pair[1].(string), "suspend"), req{as: pair[0].(*user)})
		}()
	}
	wg.Wait()
	ok := 0
	for _, c := range codes {
		switch c {
		case 200:
			ok++
		case 403, 409: // suspended first, or refused as the last active admin
		default:
			t.Fatalf("mutual suspend: unexpected status %v", codes)
		}
	}
	if ok != 1 {
		t.Fatalf("mutual suspend: %v, want exactly one success", codes)
	}
	survivor, suspendedID := a, admin2ID
	if codes[1] == 200 {
		survivor, suspendedID = a2, admin.id
	}
	expect("reactivate admin", "POST", userPath(suspendedID, "reactivate"), req{as: survivor}, 200)

	// ---- admins manage every teacher's courses ----
	m = expect("teacher course", "POST", api+"/courses/create/", req{as: teacher, body: body{"title": "Physics " + tag}}, 200)
	course := m["id"].(string)
	expect("admin course detail", "GET", api+"/courses/"+course, req{as: a}, 200)
	expect("admin course list", "GET", api+"/courses/?limit=100", req{as: a}, 200)
	if !strings.Contains(js(r.data), course) {
		t.Fatal("the admin's course list does not include the teacher's course")
	}
	expect("admin updates course", "PUT", api+"/courses/"+course, req{as: a, body: body{"title": "Physics II " + tag}}, 200)
	expect("other teacher still blocked", "GET", api+"/courses/"+course, req{as: teacher2}, 403)
	expect("admin course without teacher", "POST", api+"/courses/create/", req{as: a, body: body{"title": "X"}}, 400)
	expect("admin course for a student", "POST", api+"/courses/create/", req{as: a, body: body{"title": "X", "teacher_id": studentID}}, 400)
	if m := expect("admin course for teacher2", "POST", api+"/courses/create/", req{as: a, body: body{
		"title": "Chemistry " + tag, "teacher_id": teacher2ID}}, 200); m["teacher_id"] != teacher2ID {
		t.Fatalf("admin-created course: %v", m)
	}
	expect("teacher names another teacher", "POST", api+"/courses/create/", req{as: teacher, body: body{
		"title": "X", "teacher_id": teacher2ID}}, 403)
	m = expect("admin class", "POST", api+"/classes/", req{as: a, body: body{"name": "Class " + tag, "course_id": course}}, 200)
	class := m["id"].(string)
	expect("admin class list", "GET", api+"/classes/?limit=100", req{as: a}, 200)
	if !strings.Contains(js(r.data), class) {
		t.Fatal("the admin's class list does not include the new class")
	}
	expect("admin task", "POST", api+"/tasks/course/"+course, req{as: a, body: body{"title": "Task " + tag}}, 201)
	expect("teacher sees admin's class", "GET", api+"/classes/"+class, req{as: teacher}, 200)
	expect("admin class enrollments", "GET", api+"/enrollments/class/"+class, req{as: a}, 200)
	expect("admin class analytics", "GET", api+"/analytics/class/"+class, req{as: a}, 200)
	expect("admin class classifications", "GET", api+"/analytics/class/"+class+"/classifications", req{as: a}, 200)
	expect("admin is not a student", "GET", api+"/enrollments/me", req{as: a}, 403)
	expect("admin cannot chat", "GET", api+"/chat/sessions/my", req{as: a}, 403)
}
