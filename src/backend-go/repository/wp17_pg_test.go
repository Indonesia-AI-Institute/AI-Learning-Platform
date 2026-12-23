package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

const (
	pgTeacherA = "00000000-0000-4000-8000-0000000000a1"
	pgTeacherB = "00000000-0000-4000-8000-0000000000a2"
	pgStudent  = "00000000-0000-4000-8000-0000000000a3"
	pgStudent2 = "00000000-0000-4000-8000-0000000000a4"
	pgClass    = "00000000-0000-4000-8000-0000000000c1"
	pgClass2   = "00000000-0000-4000-8000-0000000000c2"
	pgShared   = "00000000-0000-4000-8000-0000000000e1"
	pgPrivA    = "00000000-0000-4000-8000-0000000000e2"
	pgPrivB    = "00000000-0000-4000-8000-0000000000e3"
	pgTask1    = "00000000-0000-4000-8000-0000000000f1"
	pgTask2    = "00000000-0000-4000-8000-0000000000f2"
	pgTask3    = "00000000-0000-4000-8000-0000000000f3"
)

func pgUser(id, role, email, idNumber string) string {
	return "INSERT INTO users (id, full_name, email, hashed_password, role, is_deleted, status, id_number) VALUES ('" +
		id + "', 'U', '" + email + "', 'h', '" + role + "', false, 'ACTIVE', '" + idNumber + "')"
}

func pgAgent(id, name, owner string, shared bool) string {
	s := "false"
	if shared {
		s = "true"
	}
	return "INSERT INTO tutor_agents (id, name, persona, owner_id, is_shared) VALUES ('" + id + "', '" + name +
		"', 'p', '" + owner + "', " + s + ")"
}

func pgTask(id, class, agent string) string {
	return "INSERT INTO tasks (id, class_id, title, is_active, agent_id) VALUES ('" + id + "', '" + class +
		"', 'T', true, '" + agent + "')"
}

// pgWorld: teacher A owns a class whose tasks use a Shared agent and A's
// Private "Coach" (twice); teacher B already has a Private "coach".
func pgWorld(t *testing.T) *classRepository {
	db := pgDB(t)
	pgExec(t, db,
		pgUser(pgTeacherA, "TEACHER", "a@x.id", "T-A"), pgUser(pgTeacherB, "TEACHER", "b@x.id", "T-B"),
		pgUser(pgStudent, "STUDENT", "s@x.id", "S-1"), pgUser(pgStudent2, "STUDENT", "s2@x.id", "S-2"),
		pgAgent(pgShared, "Socratic", pgTeacherA, true),
		pgAgent(pgPrivA, "Coach", pgTeacherA, false),
		pgAgent(pgPrivB, "coach", pgTeacherB, false),
		"INSERT INTO classes (id, name, owner_id, start_date, end_date) VALUES ('"+pgClass+"', 'C', '"+pgTeacherA+
			"', '2026-12-01', '2026-12-31')",
		pgTask(pgTask1, pgClass, pgShared), pgTask(pgTask2, pgClass, pgPrivA), pgTask(pgTask3, pgClass, pgPrivA),
	)
	return &classRepository{db: db}
}

// D-043 Q-f: moving a class copies the Private agents its tasks use for
// the new owner, once each, under a free name; Shared agents stay.
func TestReassignCopiesAgents(t *testing.T) {
	r := pgWorld(t)
	ctx := context.Background()
	c, err := r.Get(ctx, uuid.MustParse(pgClass))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Update(ctx, c, map[string]any{"owner_id": uuid.MustParse(pgTeacherB)}); err != nil {
		t.Fatal(err)
	}
	type row struct {
		ID      string
		AgentID string
		Name    string
		Owner   string
		Shared  bool
	}
	var rows []row
	if err := r.db.Raw(`SELECT t.id, t.agent_id, a.name, a.owner_id AS owner, a.is_shared AS shared
		FROM tasks t JOIN tutor_agents a ON a.id = t.agent_id ORDER BY t.id`).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name       string
		task       string
		wantAgent  string // "" = a new copy
		wantName   string
		wantOwner  string
		wantShared bool
	}{
		{"shared agent kept", pgTask1, pgShared, "Socratic", pgTeacherA, true},
		{"private agent copied with (2)", pgTask2, "", "Coach (2)", pgTeacherB, false},
		{"second task links the same copy", pgTask3, "", "Coach (2)", pgTeacherB, false},
	}
	copyID := ""
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := rows[i]
			if got.ID != c.task || got.Name != c.wantName || got.Owner != c.wantOwner || got.Shared != c.wantShared {
				t.Fatalf("task %+v, want %+v", got, c)
			}
			if c.wantAgent != "" && got.AgentID != c.wantAgent {
				t.Fatalf("agent %s, want %s", got.AgentID, c.wantAgent)
			}
			if c.wantAgent == "" {
				if got.AgentID == pgPrivA || (copyID != "" && copyID != got.AgentID) {
					t.Fatalf("agent %s: want one copy for both tasks", got.AgentID)
				}
				copyID = got.AgentID
			}
		})
	}
	var orig int64
	r.db.Model(&model.TutorAgent{}).Where("id = ? AND owner_id = ?", pgPrivA, pgTeacherA).Count(&orig)
	if orig != 1 {
		t.Fatal("the old owner lost their agent")
	}
}

// PRD p.4, D-043: the role lock counts owned classes, enrollments and
// classes with the user's chats (kept after a removal, TS-7).
func TestRoleDataCounts(t *testing.T) {
	r := pgWorld(t)
	pgExec(t, r.db,
		"INSERT INTO enrollments (id, student_id, class_id) VALUES (gen_random_uuid(), '"+pgStudent+"', '"+pgClass+"')",
		"INSERT INTO chat_sessions (id, student_id, task_id, is_active) VALUES (gen_random_uuid(), '"+pgStudent2+"', '"+
			pgTask1+"', true)",
	)
	cases := []struct {
		name string
		user string
		want RoleData
	}{
		{"teacher owns a class", pgTeacherA, RoleData{OwnedClasses: 1}},
		{"teacher with nothing", pgTeacherB, RoleData{}},
		{"enrolled student", pgStudent, RoleData{Enrollments: 1}},
		{"removed student with a chat", pgStudent2, RoleData{ChatClasses: 1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := roleData(r.db, uuid.MustParse(c.user))
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
	t.Run("ChangeRole refuses teacher to admin while they own a class", func(t *testing.T) {
		users := &userRepository{db: r.db}
		_, err := users.ChangeRole(context.Background(), uuid.MustParse(pgTeacherA), model.RoleAdmin, uuid.New())
		e, ok := err.(*RoleDataError)
		if !ok || e.Kind != RoleDataClasses || e.N != 1 {
			t.Fatalf("err %v, want the class lock", err)
		}
	})
}

// AS-1: taken email and ID number, the ID without case, the account itself
// excepted; edit writes the fields.
func TestAccountTaken(t *testing.T) {
	r := pgWorld(t)
	users := &userRepository{db: r.db}
	ctx := context.Background()
	a := uuid.MustParse(pgTeacherA)
	cases := []struct {
		name             string
		email, id        string
		except           uuid.UUID
		wantEmail, wantI bool
	}{
		{"free", "new@x.id", "N-1", uuid.Nil, false, false},
		{"email taken", "b@x.id", "N-1", uuid.Nil, true, false},
		{"ID taken in another case", "new@x.id", "t-b", uuid.Nil, false, true},
		{"own values are not taken", "a@x.id", "t-a", a, false, false},
		{"empty ID is never taken", "new@x.id", "", uuid.Nil, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, i, err := users.AccountTaken(ctx, c.email, c.id, c.except)
			if err != nil {
				t.Fatal(err)
			}
			if e != c.wantEmail || i != c.wantI {
				t.Fatalf("taken email %v id %v, want %v %v", e, i, c.wantEmail, c.wantI)
			}
		})
	}
	t.Run("edit writes; a taken ID hits the index", func(t *testing.T) {
		u, err := users.EditAccount(ctx, a, "Ana", "ana@x.id", "T-A2")
		if err != nil || u.FullName != "Ana" || u.Email != "ana@x.id" || *u.IDNumber != "T-A2" {
			t.Fatalf("edit %+v, %v", u, err)
		}
		if _, err := users.EditAccount(ctx, a, "Ana", "ana@x.id", "t-b"); err == nil {
			t.Fatal("a taken ID was written")
		}
	})
}

// PRD p.8 and p.22 (T-9, T-13, S-8): a chat counts as started once the
// student sent a message; an empty one is left out of every count and
// list. Student 1 has an empty chat on task 1 and a chat with one message
// on task 2; student 2 has a chat whose only message was stopped (aborted:
// still sent).
func TestStartedChatsCounted(t *testing.T) {
	r := pgWorld(t)
	ctx := context.Background()
	const (
		empty   = "00000000-0000-4000-8000-000000000d01"
		started = "00000000-0000-4000-8000-000000000d02"
		aborted = "00000000-0000-4000-8000-000000000d03"
	)
	chat := func(id, student, task string) string {
		return "INSERT INTO chat_sessions (id, student_id, task_id, is_active) VALUES ('" + id + "', '" + student +
			"', '" + task + "', true)"
	}
	msg := func(session, user, status string) string {
		return "INSERT INTO chat_histories (id, session_id, user_id, role, content, message_index, status, " +
			"input_tokens, output_tokens, latency_ms) VALUES (gen_random_uuid(), '" + session + "', '" + user +
			"', 'USER', 'Hi', 0, '" + status + "', 0, 0, 0)"
	}
	pgExec(t, r.db,
		"INSERT INTO enrollments (id, student_id, class_id) VALUES (gen_random_uuid(), '"+pgStudent+"', '"+pgClass+"')",
		"INSERT INTO enrollments (id, student_id, class_id) VALUES (gen_random_uuid(), '"+pgStudent2+"', '"+pgClass+"')",
		chat(empty, pgStudent, pgTask1), chat(started, pgStudent, pgTask2), chat(aborted, pgStudent2, pgTask2),
		msg(started, pgStudent, "COMPLETED"), msg(aborted, pgStudent2, "ABORTED"),
	)
	class := uuid.MustParse(pgClass)
	catalog := &adminCatalogRepository{db: r.db}

	tasks, err := catalog.Tasks(ctx, class)
	if err != nil {
		t.Fatal(err)
	}
	students, err := catalog.Students(ctx, class)
	if err != nil {
		t.Fatal(err)
	}
	chats, total, err := (&chatReviewRepository{db: r.db}).ClassChats(ctx, class, ChatFilter{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	mine, err := (&sessionRepository{db: r.db}).ListByStudent(ctx, uuid.MustParse(pgStudent), 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	dash, err := (&studentDashboardRepository{db: r.db}).Tasks(ctx, uuid.MustParse(pgStudent))
	if err != nil {
		t.Fatal(err)
	}
	recent, err := (&studentDashboardRepository{db: r.db}).RecentChats(ctx, uuid.MustParse(pgStudent), 10)
	if err != nil {
		t.Fatal(err)
	}
	teacherChats, err := (&teacherDashboardRepository{db: r.db}).ChatsSince(ctx, nil, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	teacherRecent, err := (&teacherDashboardRepository{db: r.db}).RecentChats(ctx, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	adminChats, err := (&adminInsightsRepository{db: r.db}).ChatsSince(ctx, time.Time{})
	if err != nil {
		t.Fatal(err)
	}

	count := func(id string) int64 {
		for _, x := range tasks {
			if x.ID.String() == id {
				return x.ChatsCount
			}
		}
		return -1
	}
	studentChats := func(id string) int64 {
		for _, x := range students {
			if x.StudentID.String() == id {
				return x.ChatsCount
			}
		}
		return -1
	}
	startedOn := func(id string) bool {
		for _, x := range dash {
			if x.ID.String() == id {
				return x.Started
			}
		}
		return false
	}
	cases := []struct {
		name      string
		got, want any
	}{
		{"Chats (n): task with only an empty chat", count(pgTask1), int64(0)},
		{"Chats (n): task with a message and an aborted one", count(pgTask2), int64(2)},
		{"Students tab: student 1", studentChats(pgStudent), int64(1)},
		{"Students tab: student 2 (aborted counts)", studentChats(pgStudent2), int64(1)},
		{"Chats tab total", total, int64(2)},
		{"Chats tab rows", len(chats), 2},
		{"My chats", len(mine), 1},
		{"student dashboard: empty chat is not started", startedOn(pgTask1), false},
		{"student dashboard: chat with a message is started", startedOn(pgTask2), true},
		{"student dashboard recent chats", len(recent), 1},
		{"teacher dashboard chats", teacherChats, int64(2)},
		{"teacher dashboard recent chats", len(teacherRecent), 2},
		{"admin dashboard chats", adminChats, int64(2)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.got != c.want {
				t.Fatalf("got %v, want %v", c.got, c.want)
			}
		})
	}
}
