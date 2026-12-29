package model

import (
	"database/sql/driver"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func ref[T any](v T) *T { return &v }

// Every model names its table: a missing or changed name would send GORM to
// another one.
func TestTableNames(t *testing.T) {
	for _, c := range []struct {
		want  string
		model interface{ TableName() string }
	}{
		{"users", User{}}, {"token_blacklist", TokenBlacklist{}},
		{"classes", Class{}}, {"enrollments", Enrollment{}}, {"tasks", Task{}}, {"class_materials", ClassMaterial{}},
		{"task_images", TaskImage{}}, {"chat_images", ChatImage{}}, {"tutor_agents", TutorAgent{}},
		{"chat_sessions", ChatSession{}}, {"chat_histories", ChatHistory{}}, {"session_analytics", SessionAnalytics{}},
		{"chat_classification_revisions", ChatClassificationRevision{}},
		{"literacy_graders", LiteracyGrader{}}, {"literacy_attempts", LiteracyAttempt{}}, {"literacy_answers", LiteracyAnswer{}},
		{"literacy_questions", LiteracyQuestion{}}, {"literacy_images", LiteracyImage{}}, {"school_settings", SchoolSettings{}},
		{"ai_connections", AIConnection{}}, {"ai_prompts", AIPrompt{}},
		{"analytics_events", AnalyticsEvent{}}, {"scheduler_runs", SchedulerRun{}},
	} {
		t.Run(c.want, func(t *testing.T) {
			if got := c.model.TableName(); got != c.want {
				t.Fatalf("table %q", got)
			}
		})
	}
}

// Rule 7: a teacher manages their own classes, an admin everyone's.
func TestRoles(t *testing.T) {
	me, other := uuid.New(), uuid.New()
	for _, c := range []struct {
		role                      UserRole
		api                       string
		admin, manages, mine, all bool
	}{
		{RoleStudent, "student", false, false, false, false},
		{RoleTeacher, "teacher", false, true, true, false},
		{RoleAdmin, "admin", true, true, true, true},
	} {
		t.Run(c.api, func(t *testing.T) {
			u := &User{ID: me, Role: c.role}
			if u.Role.APIValue() != c.api || RoleFromAPI(c.api) != c.role {
				t.Fatalf("role %q ↔ %q", u.Role.APIValue(), RoleFromAPI(c.api))
			}
			if u.IsAdmin() != c.admin || u.ManagesClasses() != c.manages {
				t.Fatalf("admin %v, manages classes %v", u.IsAdmin(), u.ManagesClasses())
			}
			if u.Manages(&Class{OwnerID: other}) != c.all {
				t.Fatalf("manages another's class: %v", !c.all)
			}
			if c.manages && u.Manages(&Class{OwnerID: me}) != c.mine {
				t.Fatal("does not manage their own class")
			}
			if scope := u.TeacherScope(); (scope == nil) != c.all || (scope != nil && *scope != me) {
				t.Fatalf("scope %v", scope)
			}
		})
	}
}

func TestStatusNames(t *testing.T) {
	for _, c := range []struct {
		status UserStatus
		api    string
	}{{StatusPending, "pending"}, {StatusActive, "active"}, {StatusRejected, "rejected"}, {StatusSuspended, "suspended"}} {
		t.Run(c.api, func(t *testing.T) {
			if c.status.APIValue() != c.api || StatusFromAPI(c.api) != c.status {
				t.Fatalf("%q ↔ %q", c.status.APIValue(), StatusFromAPI(c.api))
			}
		})
	}
}

func TestDefaults(t *testing.T) {
	for _, c := range []struct {
		name      string
		got, want any
	}{
		{"a message role as the API sends it", MessageRoleUser.APIValue(), "user"},
		{"a class number", ClassCode(7), "CLS-0007"},
		{"a class date", FormatDate(time.Date(2026, 12, 8, 23, 0, 0, 0, time.UTC)), "2026-12-08"},
		{"an essay without a status is Pending", (&LiteracyAnswer{}).Status(), EssayPending},
		{"an essay with one", (&LiteracyAnswer{GradingStatus: ref(EssayRevised)}).Status(), EssayRevised},
		{"the gate holds", LiteracyGate{Required: true, Ready: true}.Holds(), true},
		{"the gate is off", LiteracyGate{Ready: true}.Holds(), false},
		{"the bank is empty", LiteracyGate{Required: true}.Holds(), false},
		{"the test is submitted", LiteracyGate{Required: true, Ready: true, Submitted: true}.Holds(), false},
		{"a flag not set", deref(nil), false},
		{"a flag set", deref(ref(true)), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.got != c.want {
				t.Fatalf("got %v, want %v", c.got, c.want)
			}
		})
	}
}

func TestJSONObject(t *testing.T) {
	for _, c := range []struct {
		name  string
		in    any
		want  JSONObject
		value driver.Value
		bad   bool
	}{
		{"null column", nil, JSONObject{}, "{}", false},
		{"bytes", []byte(`{"a":1}`), JSONObject{"a": float64(1)}, `{"a":1}`, false},
		{"text", `{"b":"x"}`, JSONObject{"b": "x"}, `{"b":"x"}`, false},
		{"a number", 5, nil, "{}", true},
		{"not JSON", "{", nil, "{}", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var o JSONObject
			if err := o.Scan(c.in); (err != nil) != c.bad || !reflect.DeepEqual(o, c.want) {
				t.Fatalf("Scan = %v, %v", o, err)
			}
			if v, err := o.Value(); err != nil || v != c.value {
				t.Fatalf("Value = %v, %v", v, err)
			}
		})
	}
}

func TestScanSources(t *testing.T) {
	for _, c := range []struct {
		name string
		in   any
		n    int
		bad  bool
	}{
		{"bytes", []byte(`[{"kind":"fetch"}]`), 1, false},
		{"a number", 5, 0, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var s Sources
			if err := s.Scan(c.in); (err != nil) != c.bad || len(s) != c.n {
				t.Fatalf("Scan = %v, %v", s, err)
			}
		})
	}
}

// What the API sends, as JSON: the parts of it a caller relies on, and what
// must stay out.
func TestResponses(t *testing.T) {
	id := uuid.MustParse("00000000-0000-0000-0000-00000000000a")
	owner := uuid.MustParse("00000000-0000-0000-0000-00000000000b")
	at := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	const atText = `"2026-12-07T09:00:00Z"`
	user := User{ID: id, FullName: "Ani", Email: "ani@x.id", Role: RoleStudent, Status: StatusActive, HashedPassword: "secret-hash", CreatedAt: at, UpdatedAt: at}
	class := Class{ID: id, Number: 3, Name: "Physics", OwnerID: owner, StartDate: at, EndDate: at.AddDate(0, 0, 7), CreatedAt: &at}
	owned := class
	owned.Owner = &User{ID: owner, FullName: "Budi", Email: "budi@x.id"}
	due := at.Add(time.Hour)
	level, reason, by := ICAPInteractive, "A reason of ten characters at least.", CompletedByTaskEnd
	const guard = "read only"
	for _, c := range []struct {
		name string
		v    any
		has  []string
		not  []string
	}{
		{"a user", NewUserResponse(&user), []string{`"role":"student"`, `"status":"active"`, `"created_at":` + atText}, []string{"secret-hash"}},
		{"users", NewUserResponses([]User{user, user}), []string{`"full_name":"Ani"`}, []string{"secret-hash"}},
		{"no users is a list", NewUserResponses(nil), []string{`[]`}, nil},
		{"an admin's row starts with no classes", NewAdminUserRow(&user), []string{`"class_names":[]`}, []string{"secret-hash"}},
		{"a class", NewClassResponse(&class, at), []string{`"code":"CLS-0003"`, `"state":"active"`, `"start_date":"2026-12-07"`, `"owner":null`}, nil},
		{"a class with its owner", NewClassResponse(&owned, at.AddDate(0, 1, 0)), []string{`"state":"ended"`, `"full_name":"Budi"`}, []string{"budi@x.id"}},
		{"an enrollment", NewEnrollmentResponse(&Enrollment{ID: id, StudentID: id, ClassID: owner, EnrolledAt: &at}),
			[]string{`"class_id":"` + owner.String() + `"`, `"enrolled_at":` + atText}, nil},
		{"a task", NewTaskResponse(&Task{ID: id, Title: "Lab", CreatedAt: at}, nil), []string{`"title":"Lab"`, `"class_info":null`, `"ends_at":null`}, nil},
		{"a task of a class", NewTaskResponse(&Task{ID: id, Title: "Lab", DueDate: &due}, &class),
			[]string{`"name":"Physics"`, `"ends_at":"2026-12-07T10:00:00Z"`}, nil},
		{"a chat locked by the task end", NewChatSessionResponse(&ChatSession{ID: id, CompletedBy: &by}, &Task{Title: "T"}, ChatCompleted, "task_ended", guard, &due),
			[]string{`"completed_by":"task_end"`, `"read_only_reason":"task_ended"`, `"read_only_note":"read only"`, `"task_title":"T"`}, nil},
		// PRD p.29: students never see ICAP levels, reasons or revisions.
		{"a chat carries no ICAP", NewChatSessionResponse(&ChatSession{ID: id, AIStatus: ICAPReady, AILevel: &level, AIReason: &reason, AIAt: &at,
			TeacherLevel: &level, TeacherReason: &reason, RevisedAt: &at, EffectiveLevel: &level}, nil, ChatCompleted, "", "", nil),
			[]string{`"completed_by":null`, `"read_only_reason":null`}, []string{"ai_", "teacher_", "level", "classifier", "revis", strings.ToLower(reason)}},
		{"a tutor agent", NewTutorAgentResponse(&TutorAgent{ID: id, Number: 12, Name: "Guide"}, nil, nil, 2), []string{`"code":"AGT-0012"`, `"owner_role":null`, `"tasks_count":2`}, nil},
		{"a teacher's tutor agent", NewTutorAgentResponse(&TutorAgent{ID: id}, ref("Budi"), ref(RoleTeacher), 0), []string{`"owner_role":"teacher"`, `"owner_name":"Budi"`}, nil},
		{"a choice answer", NewLiteracyAnswerResponse(&LiteracyAnswer{ID: id, QType: LiteracyMCQ, QOptions: ref(`["a","b"]`), AutoScore: ref(5)}, nil),
			[]string{`"options":["a","b"]`, `"score":5`, `"grading_status":null`}, nil},
		{"an essay waiting", NewLiteracyAnswerResponse(&LiteracyAnswer{ID: id, QType: LiteracyEssay}, nil),
			[]string{`"options":[]`, `"score":null`, `"grading_status":"PENDING"`}, nil},
		{"an essay revised", NewLiteracyAnswerResponse(&LiteracyAnswer{ID: id, QType: LiteracyEssay, GradingStatus: ref(EssayRevised), AIScore: ref(3), RevisedScore: ref(8)}, ref("Budi")),
			[]string{`"score":8`, `"ai_score":3`, `"grading_status":"REVISED"`, `"revised_by_name":"Budi"`}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, err := json.Marshal(c.v)
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range c.has {
				if !strings.Contains(string(b), s) {
					t.Errorf("lacks %s: %s", s, b)
				}
			}
			for _, s := range c.not {
				if strings.Contains(strings.ToLower(string(b)), s) {
					t.Errorf("carries %q: %s", s, b)
				}
			}
		})
	}
}
