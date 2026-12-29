package repository

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	. "github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

func classID(c *model.Class) any {
	if c == nil {
		return nil
	}
	return c.ID
}

func TestAdminCatalogRepository(t *testing.T) {
	row := Row{"id": u1, "number": 7, "name": "7A", "owner_id": u2, "student_count": 2}
	ids := func(l []ClassRow) []uuid.UUID { return views(l, func(r ClassRow) uuid.UUID { return r.ID }) }
	list := func(f ClassFilter) func(db *gorm.DB) (any, error) {
		return func(db *gorm.DB) (any, error) {
			l, err := NewAdminCatalogRepository(db).Classes(bg, f)
			return ids(l), err
		}
	}
	runRepo(t, []repoCase{
		{"every class, newest first", []Step{Q(`FROM classes AS k LEFT JOIN users u ON u.id = k.owner_id ORDER BY k.created_at DESC, k.number DESC`, row)},
			list(ClassFilter{}), []uuid.UUID{u1}, nil},
		{"upcoming", []Step{Q(`WHERE k.start_date > $1`, row).With(at)}, list(ClassFilter{State: model.ClassUpcoming, Today: at}), []uuid.UUID{u1}, nil},
		{"ended", []Step{Q(`WHERE k.end_date < $1`, row).With(at)}, list(ClassFilter{State: model.ClassEnded, Today: at}), []uuid.UUID{u1}, nil},
		{"active with a search", []Step{Q(`WHERE (k.start_date <= $1 AND k.end_date >= $2) AND (k.name ILIKE $3 OR u.full_name ILIKE $4 OR 'CLS-'`, row).
			With(at, at, "%7%", "%7%", "%7%")}, list(ClassFilter{State: model.ClassActive, Today: at, Query: "7"}), []uuid.UUID{u1}, nil},
		{"one class", []Step{Q(`FROM classes AS k … WHERE k.id = $1`, row).With(u1)},
			func(db *gorm.DB) (any, error) {
				r, err := NewAdminCatalogRepository(db).Class(bg, u1)
				if r == nil {
					return nil, err
				}
				return [2]any{r.Number, r.StudentCount}, err
			}, [2]any{7, int64(2)}, nil},
		{"no such class", []Step{Q(`FROM classes AS k … WHERE k.id = $1`)},
			func(db *gorm.DB) (any, error) {
				r, err := NewAdminCatalogRepository(db).Class(bg, u1)
				return r == nil, err
			}, true, nil},
		{"tasks count only chats with a student message", []Step{
			Q(`h.role = 'USER' … AS chats_count FROM tasks AS t JOIN tutor_agents a … WHERE t.class_id = $1 ORDER BY t.created_at DESC`, Row{"id": u3, "agent_name": "Tutor", "chats_count": 5})},
			func(db *gorm.DB) (any, error) { return NewAdminCatalogRepository(db).Tasks(bg, u1) },
			[]AdminTaskRow{{ID: u3, AgentName: "Tutor", ChatsCount: 5}}, nil},
		{"store an invite code", Committed(X(`UPDATE "classes" SET "invite_code"=$1,"invite_expires_at"=$2 WHERE id = $3`, 1).With("ABCD2345", at, u1)),
			func(db *gorm.DB) (any, error) {
				return NewAdminCatalogRepository(db).SetInviteCode(bg, u1, "ABCD2345", at)
			}, true, nil},
		{"class by code", []Step{Q(`FROM "classes" WHERE invite_code = $1`, Row{"id": u1}).With("ABCD2345", 1)},
			func(db *gorm.DB) (any, error) {
				c, err := NewAdminCatalogRepository(db).ClassByInviteCode(bg, "ABCD2345")
				return classID(c), err
			}, u1, nil},
		{"students by name", []Step{Q(`FROM enrollments AS e JOIN users u … LEFT JOIN literacy_attempts la … WHERE e.class_id = $1 ORDER BY u.full_name ASC`,
			Row{"student_id": u3, "full_name": "Ani", "literacy_score": 80})},
			func(db *gorm.DB) (any, error) { return NewAdminCatalogRepository(db).Students(bg, u1) },
			[]ClassStudentRow{{StudentID: u3, FullName: "Ani", LiteracyScore: ptr(80)}}, nil},
		{"remove a student", Committed(X(`DELETE FROM "enrollments" WHERE class_id = $1 AND student_id = $2`, 1).With(u1, u3)),
			func(db *gorm.DB) (any, error) { return NewAdminCatalogRepository(db).RemoveStudent(bg, u1, u3) }, true, nil},
	})
	t.Run("a code another class has is not an error", func(t *testing.T) {
		db := Open(t, Undone(X(`UPDATE "classes"`, 0).Fails(ErrDuplicate))...)
		if ok, err := NewAdminCatalogRepository(db).SetInviteCode(bg, u1, "ABCD2345", at); ok || err != nil {
			t.Fatalf("got %v, %v", ok, err)
		}
	})
}

func TestClassRepository(t *testing.T) {
	class, owner := Row{"id": u1, "owner_id": u2, "name": "7A"}, Row{"id": u2, "full_name": "Budi"}
	get := []Step{Q(`FROM "classes" WHERE id = $1 LIMIT`, class), Q(`FROM "users" WHERE "users"."id" = $1`, owner)}
	view := func(c *model.Class) any {
		if c == nil {
			return nil
		}
		if c.Owner == nil {
			return c.Name
		}
		return c.Name + " of " + c.Owner.FullName
	}
	names := func(l []model.Class) any {
		return views(l, func(c model.Class) any { return view(&c) })
	}
	agent := Row{"id": u3, "name": "Tutor", "persona": "p", "owner_id": u2}
	runRepo(t, []repoCase{
		{"create reloads", append(Committed(X(`INSERT INTO "classes"`, 1)), get...),
			func(db *gorm.DB) (any, error) {
				c := &model.Class{ID: u1, OwnerID: u2}
				err := NewClassRepository(db).Create(bg, c)
				return view(c), err
			}, "7A of Budi", nil},
		{"owned by the teacher", []Step{Q(`FROM "classes" WHERE id = $1 AND owner_id = $2`, class).With(u1, u2, 1), get[1]},
			func(db *gorm.DB) (any, error) {
				c, err := NewClassRepository(db).GetOwnedByTeacher(bg, u1, &u2)
				return view(c), err
			}, "7A of Budi", nil},
		{"an admin's scope", get, func(db *gorm.DB) (any, error) {
			c, err := NewClassRepository(db).GetOwnedByTeacher(bg, u1, nil)
			return view(c), err
		}, "7A of Budi", nil},
		{"list a teacher's classes", []Step{Q(`FROM "classes" WHERE owner_id = $1 ORDER BY created_at DESC, number DESC LIMIT $2 OFFSET $3`, class).With(u2, 10, 5), get[1]},
			func(db *gorm.DB) (any, error) {
				l, err := NewClassRepository(db).ListByTeacher(bg, &u2, 5, 10)
				return names(l), err
			}, []any{"7A of Budi"}, nil},
		{"count", []Step{N(`SELECT count(*) FROM "classes"`, 9)},
			func(db *gorm.DB) (any, error) { return NewClassRepository(db).Count(bg) }, int64(9), nil},
		{"list by ids", []Step{Q(`FROM "classes" WHERE id IN ($1) ORDER BY start_date DESC`, class), get[1]},
			func(db *gorm.DB) (any, error) {
				l, err := NewClassRepository(db).ListByIDs(bg, []uuid.UUID{u1})
				return names(l), err
			}, []any{"7A of Budi"}, nil},
		{"list no ids, no query", nil,
			func(db *gorm.DB) (any, error) {
				l, err := NewClassRepository(db).ListByIDs(bg, nil)
				return len(l), err
			}, 0, nil},
		{"update the name", append(Committed(X(`UPDATE "classes" SET "name"=$1 WHERE id = $2`, 1).With("7B", u1)), get...),
			func(db *gorm.DB) (any, error) {
				c := &model.Class{ID: u1, OwnerID: u2}
				err := NewClassRepository(db).Update(bg, c, map[string]any{"name": "7B"})
				return view(c), err
			}, "7A of Budi", nil},
		{"a new owner gets copies of the Private agents (D-043 Q-f)", append(Committed(
			X(`UPDATE "classes" SET "owner_id"=$1`, 1),
			Q(`FROM "tutor_agents" WHERE id IN (SELECT agent_id FROM tasks WHERE class_id = $1) AND NOT is_shared AND (owner_id IS NULL OR owner_id <> $2)`, agent).With(u1, u4),
			Q(`SELECT "name" FROM "tutor_agents" WHERE id <> $1 AND (NOT is_shared AND owner_id = $2)`, Row{"name": "tutor"}),
			X(`INSERT INTO "tutor_agents"`, 1),
			X(`UPDATE "tasks" SET "agent_id"=$1,"updated_at"=$2 WHERE class_id = $3 AND agent_id = $4`, 2).With(Any, Any, u1, u3)), get...),
			func(db *gorm.DB) (any, error) {
				c := &model.Class{ID: u1, OwnerID: u2}
				err := NewClassRepository(db).Update(bg, c, map[string]any{"owner_id": u4})
				return view(c), err
			}, "7A of Budi", nil},
		{"a new owner, only Shared agents", append(Committed(X(`UPDATE "classes"`, 1), Q(`FROM "tutor_agents"`)), get...),
			func(db *gorm.DB) (any, error) {
				c := &model.Class{ID: u1, OwnerID: u2}
				err := NewClassRepository(db).Update(bg, c, map[string]any{"owner_id": u4})
				return view(c), err
			}, "7A of Budi", nil},
		{"delete", Committed(X(`DELETE FROM "classes" WHERE id = $1`, 1).With(u1)),
			func(db *gorm.DB) (any, error) { return nil, NewClassRepository(db).Delete(bg, u1) }, nil, nil},
		{"name taken by another class", []Step{N(`WHERE (owner_id = $1 AND lower(btrim(name)) = lower(btrim($2)) AND end_date >= $3) AND id <> $4`, 1).With(u2, "7A", at, u1)},
			func(db *gorm.DB) (any, error) { return NewClassRepository(db).NameTaken(bg, u2, "7A", &u1, at) }, true, nil},
	})
}

func TestClassCopyRepository(t *testing.T) {
	source := func(tasks ...Row) []Step {
		return []Step{Q(`SELECT "name" FROM "tutor_agents" WHERE id <> $1 AND (NOT is_shared AND owner_id = $2)`, Row{"name": "Mine"}).With(uuid.Nil, u4),
			Q(`FROM "tasks" WHERE class_id = $1 ORDER BY created_at, id`, tasks...),
			Q(`FROM "task_images" WHERE class_id = $1 AND task_id IS NOT NULL`, Row{"id": u2}),
			Q(`FROM "class_materials" WHERE class_id = $1`, Row{"id": u3})}
	}
	type view struct {
		Tasks, Images, Materials int
		Agents, Names            int
	}
	read := func(db *gorm.DB) (any, error) {
		s, err := NewClassCopyRepository(db).Source(bg, u1, u4)
		if err != nil {
			return nil, err
		}
		return view{len(s.Tasks), len(s.Images), len(s.Materials), len(s.Agents), len(s.OwnerNames)}, nil
	}
	full := &ClassCopy{Class: &model.Class{ID: u1}, Agents: []model.TutorAgent{{ID: u2}}, Tasks: []model.Task{{ID: u3}},
		Images: []model.TaskImage{{ID: u4}}, Materials: []model.ClassMaterial{{ID: u4}}}
	runRepo(t, []repoCase{
		{"source with tasks", append(source(Row{"id": u1, "agent_id": u2}), Q(`FROM "tutor_agents" WHERE id IN ($1)`, Row{"id": u2}).With(u2)),
			read, view{1, 1, 1, 1, 1}, nil},
		{"source without tasks", source(), read, view{0, 1, 1, 0, 1}, nil},
		{"insert all of it in one transaction", Committed(X(`INSERT INTO "classes"`, 1), X(`INSERT INTO "tutor_agents"`, 1),
			X(`INSERT INTO "tasks"`, 1), X(`INSERT INTO "task_images"`, 1), X(`INSERT INTO "class_materials"`, 1)),
			func(db *gorm.DB) (any, error) { return nil, NewClassCopyRepository(db).Insert(bg, full) }, nil, nil},
		{"insert an empty class", Committed(X(`INSERT INTO "classes"`, 1)),
			func(db *gorm.DB) (any, error) {
				return nil, NewClassCopyRepository(db).Insert(bg, &ClassCopy{Class: &model.Class{ID: u1}})
			}, nil, nil},
	})
}

func TestTaskRepository(t *testing.T) {
	task := Row{"id": u1, "class_id": u2, "title": "Essay"}
	get := Q(`FROM "tasks" WHERE id = $1 LIMIT`, task)
	titles := func(l []model.Task) any { return views(l, func(t model.Task) string { return t.Title }) }
	runRepo(t, []repoCase{
		{"create reloads", append(Committed(X(`INSERT INTO "tasks"`, 1)), get),
			func(db *gorm.DB) (any, error) {
				task := &model.Task{ID: u1}
				err := NewTaskRepository(db).Create(bg, task)
				return task.Title, err
			}, "Essay", nil},
		{"list, newest first", []Step{Q(`FROM "tasks" WHERE class_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2`, task).With(u2, 10)},
			func(db *gorm.DB) (any, error) {
				l, err := NewTaskRepository(db).ListByClass(bg, u2, 0, 10)
				return titles(l), err
			}, []string{"Essay"}, nil},
		{"count by agent", []Step{N(`FROM "tasks" WHERE agent_id = $1`, 2)},
			func(db *gorm.DB) (any, error) { return NewTaskRepository(db).CountByAgent(bg, u3) }, int64(2), nil},
		{"update reloads", append(Committed(X(`UPDATE "tasks" SET "title"=$1`, 1)), get),
			func(db *gorm.DB) (any, error) {
				task := &model.Task{ID: u1}
				err := NewTaskRepository(db).Update(bg, task, map[string]any{"title": "x"})
				return task.Title, err
			}, "Essay", nil},
		{"update if unchanged", append(Committed(X(`UPDATE "tasks" SET … WHERE id = $3 AND updated_at = $4`, 1).With("x", Any, u1, at)), get),
			func(db *gorm.DB) (any, error) {
				return NewTaskRepository(db).UpdateIfUnchanged(bg, &model.Task{ID: u1}, map[string]any{"title": "x"}, at)
			}, true, nil},
		{"changed by someone else (p.35)", Committed(X(`UPDATE "tasks"`, 0)),
			func(db *gorm.DB) (any, error) {
				return NewTaskRepository(db).UpdateIfUnchanged(bg, &model.Task{ID: u1}, map[string]any{"title": "x"}, at)
			}, false, nil},
		{"delete", Committed(X(`DELETE FROM "tasks" WHERE id = $1`, 1)),
			func(db *gorm.DB) (any, error) { return nil, NewTaskRepository(db).Delete(bg, u1) }, nil, nil},
		{"ended tasks with their class (E-1)", []Step{
			Q(`FROM "tasks" JOIN classes c … tasks.ended_processed_at IS NULL AND … (c.end_date + time '23:59') AT TIME ZONE 'Asia/Jakarta' < $2`, task).With(at, at),
			Q(`FROM "classes" WHERE id IN ($1)`, Row{"id": u2, "name": "7A"}).With(u2)},
			func(db *gorm.DB) (any, error) {
				l, err := NewTaskRepository(db).EndedUnprocessed(bg, at)
				return views(l, func(t TaskWithClass) string { return t.Task.Title + " in " + t.Class.Name }), err
			}, []string{"Essay in 7A"}, nil},
		{"no ended task", []Step{Q(`FROM "tasks" JOIN classes`)},
			func(db *gorm.DB) (any, error) {
				l, err := NewTaskRepository(db).EndedUnprocessed(bg, at)
				return len(l), err
			}, 0, nil},
		{"mark the end processed (E-4)", Committed(X(`UPDATE "tasks" SET "ended_processed_at"=$1`, 1).With(at, Any, u1)),
			func(db *gorm.DB) (any, error) { return nil, NewTaskRepository(db).SetEndProcessed(bg, u1, &at) }, nil, nil},
		{"tasks that end with the class", []Step{Q(`FROM "tasks" WHERE class_id = $1 AND due_date IS NULL`, task)},
			func(db *gorm.DB) (any, error) {
				l, err := NewTaskRepository(db).ListWithoutDueDate(bg, u2)
				return titles(l), err
			}, []string{"Essay"}, nil},
	})
}

func TestEnrollmentRepository(t *testing.T) {
	row := Row{"id": u1, "student_id": u2, "class_id": u3}
	ids := func(l []model.Enrollment) any { return views(l, func(e model.Enrollment) uuid.UUID { return e.ID }) }
	get := Q(`FROM "enrollments" WHERE id = $1`, row)
	runRepo(t, []repoCase{
		{"create reloads", append(Committed(X(`INSERT INTO "enrollments" ("id","student_id","class_id")`, 1)), get),
			func(db *gorm.DB) (any, error) {
				e := &model.Enrollment{ID: u1}
				err := NewEnrollmentRepository(db).Create(bg, e)
				return e.StudentID, err
			}, u2, nil},
		{"find by student and class", []Step{Q(`WHERE student_id = $1 AND class_id = $2`, row).With(u2, u3, 1)},
			func(db *gorm.DB) (any, error) {
				e, err := NewEnrollmentRepository(db).Find(bg, u2, u3)
				return e != nil, err
			}, true, nil},
		{"a student's page", []Step{Q(`WHERE student_id = $1 LIMIT $2`, row)},
			func(db *gorm.DB) (any, error) {
				l, err := NewEnrollmentRepository(db).ListByStudent(bg, u2, 0, 5)
				return ids(l), err
			}, []uuid.UUID{u1}, nil},
		{"all of a student's", []Step{Q(`WHERE student_id = $1`, row).With(u2)},
			func(db *gorm.DB) (any, error) {
				l, err := NewEnrollmentRepository(db).ListAllByStudent(bg, u2)
				return ids(l), err
			}, []uuid.UUID{u1}, nil},
		{"a class's page", []Step{Q(`WHERE class_id = $1 LIMIT $2`, row)},
			func(db *gorm.DB) (any, error) {
				l, err := NewEnrollmentRepository(db).ListByClass(bg, u3, 0, 5)
				return ids(l), err
			}, []uuid.UUID{u1}, nil},
		{"delete", Committed(X(`DELETE FROM "enrollments" WHERE id = $1`, 1)),
			func(db *gorm.DB) (any, error) { return nil, NewEnrollmentRepository(db).Delete(bg, u1) }, nil, nil},
	})
}

func TestMaterialRepository(t *testing.T) {
	row := Row{"id": u1, "file_name": "notes.pdf", "uploader_name": "Budi"}
	lock := Q(`SELECT 1 FROM classes WHERE id = $1 FOR UPDATE`, Row{"n": 1})
	used := func(n int64) Step { return Q(`COALESCE(sum(size_bytes), 0) FROM "class_materials"`, Row{"sum": n}) }
	create := func(db *gorm.DB) (any, error) {
		m := &model.ClassMaterial{ID: u1, ClassID: u2, FileName: "notes.pdf", SizeBytes: 10}
		err := NewMaterialRepository(db).Create(bg, m, 100)
		return m.FileName, err
	}
	runRepo(t, []repoCase{
		{"list, newest first", []Step{Q(`FROM class_materials AS m LEFT JOIN users u … WHERE m.class_id = $1 ORDER BY m.created_at DESC`, row)},
			func(db *gorm.DB) (any, error) {
				l, err := NewMaterialRepository(db).List(bg, u2)
				return views(l, func(m MaterialRow) string { return m.FileName + " by " + *m.UploaderName }), err
			}, []string{"notes.pdf by Budi"}, nil},
		{"one row", []Step{Q(`WHERE m.id = $1`, row)},
			func(db *gorm.DB) (any, error) { m, err := NewMaterialRepository(db).Row(bg, u1); return m != nil, err }, true, nil},
		{"no such row", []Step{Q(`WHERE m.id = $1`)},
			func(db *gorm.DB) (any, error) { m, err := NewMaterialRepository(db).Row(bg, u1); return m == nil, err }, true, nil},
		{"the file with its key", []Step{Q(`FROM "class_materials" WHERE id = $1`, Row{"id": u1, "object_key": "k"})},
			func(db *gorm.DB) (any, error) {
				m, err := NewMaterialRepository(db).File(bg, u1)
				if m == nil {
					return nil, err
				}
				return m.ObjectKey, err
			}, "k", nil},
		{"object keys", []Step{Q(`SELECT "object_key" FROM "class_materials" WHERE class_id = $1`, Row{"object_key": "k"})},
			func(db *gorm.DB) (any, error) { return NewMaterialRepository(db).ObjectKeys(bg, u2) }, []string{"k"}, nil},
		{"create numbers a duplicate name (p.8)", Committed(lock, used(90), Q(`SELECT "file_name" FROM "class_materials"`, Row{"file_name": "notes.pdf"}),
			X(`INSERT INTO "class_materials"`, 1)), create, "notes (2).pdf", nil},
		{"the class is full (p.8)", Undone(lock, used(91)), create, "notes.pdf", ErrClassFull},
		{"the class is gone", Undone(Q(`SELECT 1 FROM classes`)), create, "notes.pdf", ErrNotFound},
		{"delete", Committed(X(`DELETE FROM "class_materials" WHERE id = $1`, 1)),
			func(db *gorm.DB) (any, error) { return NewMaterialRepository(db).Delete(bg, u1) }, true, nil},
	})
}

func TestTutorAgentRepository(t *testing.T) {
	row := Row{"id": u1, "name": "Tutor", "owner_name": "Budi", "task_count": 2}
	names := func(l []AgentRow) any {
		return views(l, func(a AgentRow) string { return a.Name + " by " + *a.OwnerName })
	}
	agentName := func(a *model.TutorAgent, err error) (any, error) {
		if a == nil {
			return nil, err
		}
		return a.Name, err
	}
	used := func(n int64) Step { return N(`FROM "tasks" WHERE agent_id = $1`, n) }
	gone := Committed(X(`DELETE FROM "tutor_agents" WHERE id = $1 AND NOT is_default`, 0))
	remove := func(db *gorm.DB) (any, error) { return nil, NewTutorAgentRepository(db).Delete(bg, u1) }
	pin, clear := X(`UPDATE tasks SET agent_id = (SELECT id FROM tutor_agents WHERE is_default)`, 1),
		X(`UPDATE "tutor_agents" SET "is_default"=$1,"updated_at"=$2 WHERE is_default AND id <> $3`, 1).With(false, Any, u1)
	makeDefault := func(db *gorm.DB) (any, error) { return nil, NewTutorAgentRepository(db).MakeDefault(bg, u1) }
	runRepo(t, []repoCase{
		{"list, default first", []Step{Q(`FROM tutor_agents AS a LEFT JOIN users u ON u.id = a.owner_id ORDER BY a.is_default DESC, a.number DESC`, row)},
			func(db *gorm.DB) (any, error) { l, err := NewTutorAgentRepository(db).List(bg); return names(l), err }, []string{"Tutor by Budi"}, nil},
		{"usable by a teacher", []Step{Q(`WHERE a.is_shared OR a.owner_id = $1`, row).With(u2)},
			func(db *gorm.DB) (any, error) {
				l, err := NewTutorAgentRepository(db).ListUsable(bg, u2)
				return names(l), err
			}, []string{"Tutor by Budi"}, nil},
		{"the default", []Step{Q(`FROM "tutor_agents" WHERE is_default`, row)},
			func(db *gorm.DB) (any, error) { return agentName(NewTutorAgentRepository(db).Default(bg)) }, "Tutor", nil},
		{"create", Committed(X(`INSERT INTO "tutor_agents"`, 1)),
			func(db *gorm.DB) (any, error) {
				return nil, NewTutorAgentRepository(db).Create(bg, &model.TutorAgent{ID: u1})
			}, nil, nil},
		{"update", Committed(X(`UPDATE "tutor_agents" SET "name"=$1`, 1)),
			func(db *gorm.DB) (any, error) {
				return nil, NewTutorAgentRepository(db).Update(bg, u1, map[string]any{"name": "x"})
			}, nil, nil},
		{"make default", Committed(pin, clear, X(`UPDATE "tutor_agents" SET "is_default"=$1,"is_shared"=$2`, 1)), makeDefault, nil, nil},
		{"make a missing agent default", Undone(pin, clear, X(`UPDATE "tutor_agents"`, 0)), makeDefault, nil, gorm.ErrRecordNotFound},
		{"delete", append([]Step{used(0)}, Committed(X(`DELETE FROM "tutor_agents"`, 1))...), remove, nil, nil},
		{"delete the default", append(append([]Step{used(0)}, gone...), Q(`FROM "tutor_agents" WHERE id = $1`, Row{"id": u1, "is_default": true})),
			remove, nil, ErrDefaultAgent},
		{"delete a missing agent", append(append([]Step{used(0)}, gone...), Q(`FROM "tutor_agents" WHERE id = $1`)), remove, nil, gorm.ErrRecordNotFound},
		{"delete, then the lookup fails", append(append([]Step{used(0)}, gone...), Q(`FROM "tutor_agents" WHERE id = $1`).Fails(ErrDB)), remove, nil, ErrDB},
		{"shared names", []Step{Q(`SELECT "name" FROM "tutor_agents" WHERE id <> $1 AND is_shared`, Row{"name": " Tutor "})},
			func(db *gorm.DB) (any, error) {
				return NewTutorAgentRepository(db).ScopeNames(bg, true, uuid.Nil, u1)
			}, map[string]bool{model.AgentNameKey("Tutor"): true}, nil},
	})
	for _, c := range []struct {
		name  string
		steps []Step
		want  int64
	}{
		{"tasks use it", []Step{used(3)}, 3},
		{"a task took it in between", append([]Step{used(0)}, Undone(X(`DELETE FROM "tutor_agents"`, 0).Fails(ErrForeignKey))...), 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := remove(Open(t, c.steps...))
			if e, ok := err.(*AgentInUseError); !ok || e.N != c.want || e.Error() != "agent is used by tasks" {
				t.Fatalf("error = %v, want in use by %d", err, c.want)
			}
		})
	}
}

func TestTaskImageRepository(t *testing.T) {
	image, id, key := Row{"id": u1, "object_key": "k"}, Row{"id": u1}, Row{"object_key": "k"}
	usable := func(task *uuid.UUID, ids ...uuid.UUID) func(db *gorm.DB) (any, error) {
		return func(db *gorm.DB) (any, error) { return NewTaskImageRepository(db).Usable(bg, u2, task, ids) }
	}
	sync := func(ids ...uuid.UUID) func(db *gorm.DB) (any, error) {
		return func(db *gorm.DB) (any, error) { return NewTaskImageRepository(db).Sync(bg, u3, ids) }
	}
	before := func(db *gorm.DB) (any, error) { return NewTaskImageRepository(db).DeleteUnattached(bg, at) }
	runRepo(t, []repoCase{
		{"create", Committed(X(`INSERT INTO "task_images"`, 1)),
			func(db *gorm.DB) (any, error) {
				return nil, NewTaskImageRepository(db).Create(bg, &model.TaskImage{ID: u1})
			}, nil, nil},
		{"get", []Step{Q(`FROM "task_images" WHERE id = $1`, image)},
			func(db *gorm.DB) (any, error) { i, err := NewTaskImageRepository(db).Get(bg, u1); return i != nil, err }, true, nil},
		{"usable by a new task", []Step{Q(`WHERE (id IN ($1) AND class_id = $2) AND task_id IS NULL`, id).With(u1, u2)}, usable(nil, u1), map[uuid.UUID]bool{u1: true}, nil},
		{"usable by its own task", []Step{Q(`AND (task_id IS NULL OR task_id = $3)`, id).With(u1, u2, u3)}, usable(&u3, u1), map[uuid.UUID]bool{u1: true}, nil},
		{"no images, no query", nil, usable(nil), map[uuid.UUID]bool{}, nil},
		{"sync attaches and removes the others", Committed(X(`UPDATE "task_images" SET "task_id"=$1,"updated_at"=$2 WHERE id IN ($3) AND task_id IS NULL`, 1),
			Q(`FROM "task_images" WHERE task_id = $1 AND id NOT IN ($2)`, image), X(`DELETE FROM "task_images" WHERE id = $1`, 1).With(u1)),
			sync(u4), []string{"k"}, nil},
		{"sync without images clears the task", Committed(Q(`FROM "task_images" WHERE task_id = $1`)), sync(), []string(nil), nil},
		{"keys by class", []Step{Q(`SELECT "object_key" FROM "task_images" WHERE class_id = $1`, key)},
			func(db *gorm.DB) (any, error) { return NewTaskImageRepository(db).ObjectKeysByClass(bg, u2) }, []string{"k"}, nil},
		{"keys by task", []Step{Q(`SELECT "object_key" FROM "task_images" WHERE task_id = $1`, key)},
			func(db *gorm.DB) (any, error) { return NewTaskImageRepository(db).ObjectKeysByTask(bg, u3) }, []string{"k"}, nil},
		{"delete unattached", []Step{Q(`DELETE FROM task_images WHERE task_id IS NULL AND created_at < $1 RETURNING object_key`, key).With(at)}, before, []string{"k"}, nil},
	})
}

func TestDashboards(t *testing.T) {
	owner := &u2
	since := at.Add(-24 * time.Hour)
	runRepo(t, []repoCase{
		{"teacher: every class for an admin", []Step{Q(`FROM classes AS c ORDER BY c.created_at DESC NULLS LAST`, Row{"id": u1, "name": "7A"})},
			func(db *gorm.DB) (any, error) { return NewTeacherDashboardRepository(db).Classes(bg, nil) },
			[]DashboardClassRow{{ID: u1, Name: "7A"}}, nil},
		{"teacher: own classes", []Step{Q(`FROM classes AS c WHERE c.owner_id = $1`, Row{"id": u1}).With(u2)},
			func(db *gorm.DB) (any, error) { return NewTeacherDashboardRepository(db).Classes(bg, owner) }, []DashboardClassRow{{ID: u1}}, nil},
		{"teacher: distinct students", []Step{N(`SELECT COUNT(DISTINCT("e"."student_id")) … c.owner_id = $1`, 12)},
			func(db *gorm.DB) (any, error) { return NewTeacherDashboardRepository(db).Students(bg, owner) }, int64(12), nil},
		{"teacher: chats since", []Step{N(`min(h.created_at) … >= $1) AND c.owner_id = $2`, 3).With(since, u2)},
			func(db *gorm.DB) (any, error) { return NewTeacherDashboardRepository(db).ChatsSince(bg, owner, since) }, int64(3), nil},
		{"teacher: recent chats", []Step{Q(`FROM chat_sessions AS s … ORDER BY s.updated_at DESC, s.id LIMIT $2`, Row{"session_id": u1, "student_name": "Ani"})},
			func(db *gorm.DB) (any, error) { return NewTeacherDashboardRepository(db).RecentChats(bg, owner, 5) },
			[]DashboardChatRow{{SessionID: u1, StudentName: "Ani"}}, nil},
		{"teacher: literacy average", []Step{Q(`a.student_id IN (SELECT e.student_id FROM enrollments AS e … c.owner_id = $1)`, Row{"avg": 71.5, "n": 4})},
			func(db *gorm.DB) (any, error) {
				avg, n, err := NewTeacherDashboardRepository(db).LiteracyAverage(bg, owner)
				return []any{avg, n}, err
			}, []any{ptr(71.5), int64(4)}, nil},
	})
}
