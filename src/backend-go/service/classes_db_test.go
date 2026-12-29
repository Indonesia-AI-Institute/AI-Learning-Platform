package service

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

const (
	catalogRow = `FROM classes AS k`
	taskRows   = `FROM tasks AS t JOIN tutor_agents a`
	nameCheck  = `lower(btrim(name)) = lower(btrim($2))`
)

func term(name string) ClassInput {
	return ClassInput{Name: name, StartDate: day("2026-12-01"), EndDate: day("2027-02-28")}
}

func forTeacher(in ClassInput, owner uuid.UUID) ClassInput { in.OwnerID = &owner; return in }

// Classes and the admin catalog: a failed statement reaches the caller.
func TestClassDatabaseFailures(t *testing.T) {
	catalog := q(catalogRow, row{"id": idClass, "name": "7A", "owner_id": idTeacher})
	tasks := q(taskRows, row{"id": idTask, "agent_name": "Tutor"})
	sweep(t, []dbCase{
		{"create", nil, func(r *rig) error { return only(r.classes.Create(bg, budi, term("7B"))) }, nil},
		{"create for a teacher", []step{q(userByID, userRow)}, func(r *rig) error {
			return only(r.classes.Create(bg, admin, forTeacher(term("7B"), idTeacher)))
		}, nil},
		{"list mine", []step{q(`FROM "classes" WHERE owner_id = $1`, classRow)}, func(r *rig) error {
			got, err := r.classes.ListMine(bg, budi, 0, 10)
			if err == nil && len(got) != 1 {
				t.Errorf("classes %v", got)
			}
			return err
		}, nil},
		{"get", school(), func(r *rig) error { return only(r.classes.Get(bg, budi, idClass)) }, nil},
		{"detail of the owner", school(), func(r *rig) error { return only(r.classes.Detail(bg, budi, idClass)) }, nil},
		{"detail of a student", school(), func(r *rig) error { return only(r.classes.Detail(bg, ani, idClass)) }, nil},
		{"a new end date reopens chats", school(), func(r *rig) error { return only(r.classes.Update(bg, budi, idClass, term("7A"))) }, nil},
		{"a new owner", school(q(userByID, row{"id": idOther, "role": model.RoleTeacher, "status": model.StatusActive})), func(r *rig) error {
			return only(r.classes.Update(bg, admin, idClass, forTeacher(term("7A"), idOther)))
		}, nil},
		{"delete collects its files first", school(), func(r *rig) error { return r.classes.Delete(bg, budi, idClass) }, nil},
		{"copy", school(), func(r *rig) error {
			return only(r.copies.Copy(bg, budi, idClass, CopyInput{ClassInput: term("7A copy")}))
		}, nil},

		{"school classes", []step{catalog}, func(r *rig) error { return only(r.catalog.SchoolClasses(bg, budi, "", "7")) }, nil},
		{"managed class", []step{catalog}, func(r *rig) error { return only(r.catalog.ManagedClass(bg, budi, idClass)) }, nil},
		{"admin creates", []step{q(userByID, userRow), catalog}, func(r *rig) error {
			return only(r.catalog.CreateClass(bg, admin, forTeacher(term("7B"), idTeacher)))
		}, nil},
		{"admin updates", school(catalog), func(r *rig) error { return only(r.catalog.UpdateClass(bg, admin, idClass, term("7A"))) }, nil},
		{"admin deletes", school(), func(r *rig) error { return r.catalog.DeleteClass(bg, admin, idClass) }, nil},
		{"tasks of a class", []step{catalog, tasks}, func(r *rig) error { return only(r.catalog.Tasks(bg, idClass)) }, nil},
		{"admin deletes a task", school(), func(r *rig) error { r.tasks.agents = nil; return r.catalog.DeleteTask(bg, admin, idTask) }, nil},
		{"students of a class", []step{catalog, q(`FROM enrollments AS e JOIN users u`, row{"student_id": idStudent})},
			func(r *rig) error { return only(r.catalog.Students(bg, idClass)) }, nil},
		{"remove a student", school(catalog), func(r *rig) error { return r.catalog.RemoveStudent(bg, budi, idClass, idStudent) }, nil},
		{"invitation code", school(), func(r *rig) error { return only2(r.catalog.OwnInviteCode(bg, budi, idClass, true)) }, nil},
		{"class by code", []step{q(`WHERE invite_code = $1`, plus(classRow, "invite_expires_at", clock.Add(time.Minute)))},
			func(r *rig) error { return only(r.catalog.ClassForInviteCode(bg, "ABCD-2345")) }, nil},
	})
}

// What classes and the catalog refuse.
func TestClassRefusals(t *testing.T) {
	missing := func(call func(r *rig) error) refusal {
		return refusal{"", nil, call, valueIs(msgNoClass)}
	}
	cases := []refusal{
		{"a student lists classes", nil, func(r *rig) error { return only(r.classes.ListMine(bg, ani, 0, 10)) }, deniedIs("Only teachers can access this.")},
		{"an admin gives a teacher a second class of that name", []step{q(userByID, userRow), n(nameCheck, 1)}, func(r *rig) error {
			return only(r.classes.Create(bg, admin, forTeacher(term("7A"), idTeacher)))
		}, conflictIs(msgNameTakenFor)},
		{"copy a class into a taken name", school(n(nameCheck, 1)), func(r *rig) error {
			return only(r.copies.Copy(bg, budi, idClass, CopyInput{ClassInput: term("7A")}))
		}, conflictIs(msgNameTaken)},
		{"no free invitation code in five tries", school(x(`UPDATE "classes" SET "invite_code"`, 0).Fails(dbtest.ErrDuplicate)),
			func(r *rig) error { return only2(r.catalog.InviteCode(bg, idClass, true)) },
			func(err error) bool { return err != nil && err.Error() == "could not find a free invitation code" }},
		{"a task that is not in its class's list", nil, func(r *rig) error {
			return only(r.catalog.TaskRow(bg, &model.Task{ID: idTask, ClassID: idClass}))
		}, valueIs(msgNoTask)},
		{"an admin's bad class", nil, func(r *rig) error { return only(r.catalog.CreateClass(bg, admin, term("7A"))) }, valueIs(msgNoTeacher)},
	}
	for name, call := range map[string]func(r *rig) error{
		"get":              func(r *rig) error { return only(r.classes.Get(bg, budi, idClass)) },
		"detail":           func(r *rig) error { return only(r.classes.Detail(bg, budi, idClass)) },
		"catalog update":   func(r *rig) error { return only(r.catalog.UpdateClass(bg, admin, idClass, term("7A"))) },
		"catalog tasks":    func(r *rig) error { return only(r.catalog.Tasks(bg, idClass)) },
		"catalog students": func(r *rig) error { return only(r.catalog.Students(bg, idClass)) },
		"remove student":   func(r *rig) error { return r.catalog.RemoveStudent(bg, budi, idClass, idStudent) },
		"own code":         func(r *rig) error { return only2(r.catalog.OwnInviteCode(bg, budi, idClass, false)) },
		"code":             func(r *rig) error { return only2(r.catalog.InviteCode(bg, idClass, false)) },
		"upload": func(r *rig) error {
			return only(r.materials.Upload(bg, budi, idClass, "a.pdf", 1, reader([]byte("x"))))
		},
		"materials":          func(r *rig) error { return only(r.materials.List(bg, budi, idClass)) },
		"task image":         func(r *rig) error { return only(r.taskImages.Upload(bg, budi, idClass, 1, reader(pngBytes))) },
		"tasks":              func(r *rig) error { return only(r.tasks.ListByClass(bg, budi, idClass, 0, 10)) },
		"agents for a class": func(r *rig) error { return only(r.agents.Usable(bg, budi, &idClass)) },
		"chats":              func(r *rig) error { return only2(r.reviews.Chats(bg, budi, idClass, repository.ChatFilter{})) },
	} {
		c := missing(call)
		c.name = name + " of a missing class"
		cases = append(cases, c)
	}
	refuse(t, cases)
}

// Without a random source there is no invitation code, not a weak one.
func TestInviteCodeNeedsRandom(t *testing.T) {
	withoutRandom(t)
	refuse(t, []refusal{{"no random source", school(), func(r *rig) error { return only2(r.catalog.InviteCode(bg, idClass, true)) },
		func(err error) bool { return err != nil }}})
}

// The two services with a clock other layers read.
func TestServiceClocks(t *testing.T) {
	r := newRig(t, dbtest.NewWorld().DB)
	for _, c := range []struct {
		name string
		now  func() time.Time
	}{{"classes", r.classes.Now}, {"catalog", r.catalog.Now}} {
		t.Run(c.name, func(t *testing.T) {
			if got := c.now(); !got.Equal(clock) {
				t.Fatalf("now %v", got)
			}
		})
	}
}

// Enrolling, joining by code and leaving.
func TestEnrollmentDatabaseFailures(t *testing.T) {
	open := []step{q(classByID, classRow), q(enrolment)}
	mine := row{"id": idOther, "student_id": idStudent, "class_id": idClass}
	sweep(t, []dbCase{
		{"enroll", open, func(r *rig) error { return only(r.enrollments.Enroll(bg, ani, idClass)) }, nil},
		{"join", open, func(r *rig) error {
			_, joined, err := r.enrollments.Join(bg, ani, idClass)
			if err == nil && !joined {
				t.Error("not joined")
			}
			return err
		}, nil},
		{"join again", school(), func(r *rig) error {
			_, joined, err := r.enrollments.Join(bg, ani, idClass)
			if joined {
				t.Error("joined twice")
			}
			return err
		}, nil},
		{"a second tab joined first", []step{q(classByID, classRow), q(enrolment).Once(), q(enrolment).Once(), q(enrolment, mine),
			x(`INSERT INTO "enrollments"`, 0).Fails(dbtest.ErrDuplicate)}, func(r *rig) error {
			e, joined, err := r.enrollments.Join(bg, ani, idClass)
			if err == nil && (joined || e.ID != idOther) {
				t.Errorf("joined %v as %v", joined, e)
			}
			return err
		}, nil},
		{"unenroll", []step{q(`FROM "enrollments" WHERE id = $1`, mine)}, func(r *rig) error { return r.enrollments.Unenroll(bg, ani, idOther) }, nil},
		{"mine", nil, func(r *rig) error { return only(r.enrollments.ListMine(bg, ani, 0, 10)) }, nil},
		{"of a class", []step{q(classByID, classRow)}, func(r *rig) error { return only(r.enrollments.ListByClass(bg, budi, idClass, 0, 10)) }, nil},
	})
}

func TestEnrollmentRefusals(t *testing.T) {
	enroll := func(u *model.User) func(r *rig) error {
		return func(r *rig) error { return only(r.enrollments.Enroll(bg, u, idClass)) }
	}
	leave := func(u *model.User) func(r *rig) error {
		return func(r *rig) error { return r.enrollments.Unenroll(bg, u, idOther) }
	}
	const already = "Already enrolled in this class."
	taken := x(`INSERT INTO "enrollments"`, 0).Fails(dbtest.ErrDuplicate)
	refuse(t, []refusal{
		{"a teacher enrolls", nil, enroll(budi), deniedIs("Only students can enroll in class.")},
		{"a teacher joins", nil, func(r *rig) error { return only2(r.enrollments.Join(bg, budi, idClass)) }, deniedIs("Only students can enroll in class.")},
		{"a missing class", nil, enroll(ani), valueIs("Class not found.")},
		{"an ended class", []step{q(classByID, endedRow)}, enroll(ani), valueIs("Class is not active.")},
		{"twice", school(), enroll(ani), valueIs(already)},
		{"twice at once", []step{q(classByID, classRow), taken}, enroll(ani), valueIs(already)},
		{"joined and removed at once", []step{q(classByID, classRow), taken},
			func(r *rig) error { return only2(r.enrollments.Join(bg, ani, idClass)) }, valueIs(already)},
		{"a teacher leaves", nil, leave(budi), deniedIs("Only students can unenroll.")},
		{"leave nothing", nil, leave(ani), valueIs("Enrollment not found.")},
		{"another student's enrollment", []step{q(`FROM "enrollments" WHERE id = $1`, row{"id": idOther, "student_id": idTeacher})},
			leave(ani), deniedIs("You do not own this enrollment.")},
		{"a teacher's own enrollments", nil, func(r *rig) error { return only(r.enrollments.ListMine(bg, budi, 0, 10)) }, deniedIs("Only students can view enrollments.")},
		{"a student lists a class", nil, func(r *rig) error { return only(r.enrollments.ListByClass(bg, ani, idClass, 0, 10)) }, deniedIs("Only teachers can view class enrollments.")},
		{"another teacher's class", nil, func(r *rig) error { return only(r.enrollments.ListByClass(bg, someone, idClass, 0, 10)) },
			deniedIs("You do not own this class or class not found.")},
	})
}

// Tasks: writes with their images, and what they refuse.
func TestTaskDatabaseFailures(t *testing.T) {
	html := "<p>Write</p>"
	due := clock.Add(48 * time.Hour)
	in := TaskInput{Title: "Essay", Description: &html, DueDate: &due, AgentID: idAgent}
	// The last lookup of the agent only names its visibility in the event,
	// so these run without agents; the agent check has its own cases below.
	alone := func(call func(r *rig) error) func(r *rig) error {
		return func(r *rig) error { r.tasks.agents = nil; return call(r) }
	}
	sweep(t, []dbCase{
		{"create", school(), alone(func(r *rig) error { return only(r.tasks.Create(bg, budi, idClass, in)) }), nil},
		{"update", school(), alone(func(r *rig) error {
			return only(r.tasks.Update(bg, budi, idTask, map[string]any{"title": "Essay 2", "description": html, "due_date": &due}))
		}), nil},
		{"update if unchanged", school(), alone(func(r *rig) error {
			return only(r.tasks.Update(bg, budi, idTask, map[string]any{"title": "Essay 2", ExpectedUpdatedAt: clock}))
		}), nil},
		{"delete", school(), alone(func(r *rig) error { return r.tasks.Delete(bg, budi, idTask) }), nil},
		{"an admin's create", school(q(taskRows, row{"id": idTask})), alone(func(r *rig) error {
			if err := only(r.catalog.CreateTask(bg, admin, idClass, in)); !isValue(err, msgNoTask) {
				return err
			}
			return nil // the new task's random id is not in the mocked list
		}), nil},
		{"an admin's update", school(q(taskRows, row{"id": idTask})), alone(func(r *rig) error {
			return only(r.catalog.UpdateTask(bg, admin, idTask, map[string]any{"title": "Essay 2"}))
		}), nil},
	})
	agentGone := q(agentByID).Fails(errDB)
	other := row{"id": idTask, "class_id": idClass, "agent_id": idOther, "updated_at": clock}
	refuse(t, []refusal{
		{"a student creates", nil, func(r *rig) error { return only(r.tasks.Create(bg, ani, idClass, in)) }, deniedIs("Only teachers can create tasks.")},
		{"the agent lookup fails on create", school(agentGone), func(r *rig) error { return only(r.tasks.Create(bg, budi, idClass, in)) }, errIs(errDB)},
		{"the agent lookup fails on update", school(agentGone, q(taskByID, other)), func(r *rig) error {
			return only(r.tasks.Update(bg, budi, idTask, map[string]any{"agent_id": idAgent}))
		}, errIs(errDB)},
		{"update without instructions", school(), func(r *rig) error {
			return only(r.tasks.Update(bg, budi, idTask, map[string]any{"description": " "}))
		}, valueIs(MsgNoInstructions)},
		{"saved by someone else in between", school(x(`UPDATE "tasks" SET`, 0)), func(r *rig) error {
			return only(r.tasks.Update(bg, budi, idTask, map[string]any{"title": "x", ExpectedUpdatedAt: clock}))
		}, conflictIs(MsgTaskChanged)},
		{"a missing task", nil, func(r *rig) error { return only(r.tasks.Detail(bg, budi, idTask)) }, valueIs(msgNoTask)},
		{"a missing task's owner", nil, func(r *rig) error { return only2(r.tasks.Owned(bg, budi, idTask)) }, valueIs(msgNoTask)},
		{"a task whose class is gone", []step{q(taskByID, taskRow)}, func(r *rig) error { return only(r.tasks.Detail(bg, budi, idTask)) }, valueIs(msgNoClass)},
		{"another teacher opens a task", school(), func(r *rig) error { return only(r.tasks.Detail(bg, someone, idTask)) }, deniedIs("Access denied.")},
	})
}

// Tutor agents: the admin's page and the teacher's Private ones.
func TestAgentDatabaseFailures(t *testing.T) {
	mine := row{"id": idAgent, "name": "Mine", "owner_id": idTeacher, "is_shared": false}
	in := AgentInput{Name: "Socrates", Persona: "p", Approach: "a", Guardrails: "g", ResponseStyle: "r", WebSearch: ptr(true), WebFetch: ptr(true)}
	private := []step{q(agentByID, mine)}
	sweep(t, []dbCase{
		{"list", nil, func(r *rig) error { return only(r.agents.List(bg)) }, nil},
		{"usable by an admin", nil, func(r *rig) error { return only(r.agents.Usable(bg, admin, nil)) }, nil},
		{"usable by a teacher", nil, func(r *rig) error { return only(r.agents.Usable(bg, budi, nil)) }, nil},
		{"usable in a class", school(), func(r *rig) error { return only(r.agents.Usable(bg, admin, &idClass)) }, nil},
		{"create", school(), func(r *rig) error { return only(r.agents.Create(bg, admin, in)) }, nil},
		{"update", private, func(r *rig) error { return only(r.agents.Update(bg, idAgent, in)) }, nil},
		{"duplicate", school(), func(r *rig) error { return only(r.agents.Duplicate(bg, admin, idAgent)) }, nil},
		{"make default", nil, func(r *rig) error { return r.agents.MakeDefault(bg, idAgent) }, nil},
		{"delete", nil, func(r *rig) error { return r.agents.Delete(bg, idAgent) }, nil},
		{"update mine", private, func(r *rig) error { return only(r.agents.UpdateMine(bg, budi, idAgent, in)) }, nil},
		{"delete mine", private, func(r *rig) error { return r.agents.DeleteMine(bg, budi, idAgent) }, nil},
		{"duplicate mine", private, func(r *rig) error { return only(r.agents.DuplicateMine(bg, budi, idAgent)) }, nil},
		{"check", school(), func(r *rig) error { return r.agents.CheckUsable(bg, idTeacher, idAgent) }, nil},
	})
	insertTaken, updateTaken := x(`INSERT INTO "tutor_agents"`, 0).Fails(dbtest.ErrDuplicate), x(`UPDATE "tutor_agents" SET`, 0).Fails(dbtest.ErrDuplicate)
	refuse(t, []refusal{
		{"another teacher's class", school(), func(r *rig) error { return only(r.agents.Usable(bg, someone, &idClass)) }, deniedIs("You do not own this class.")},
		{"two admins create the same name at once", []step{insertTaken}, func(r *rig) error { return only(r.agents.Create(bg, admin, in)) }, conflictIs(msgSharedNameTaken)},
		{"a name taken while it is saved", append(private, updateTaken), func(r *rig) error { return only(r.agents.Update(bg, idAgent, in)) }, conflictIs(msgPrivateNameTaken)},
		{"a default whose name another Shared agent has", []step{updateTaken}, func(r *rig) error { return r.agents.MakeDefault(bg, idAgent) }, conflictIs(msgSharedNameTaken)},
		{"an admin duplicates a Private agent", private, func(r *rig) error { return only(r.agents.DuplicateMine(bg, admin, idAgent)) }, deniedIs(msgTeachersOnly)},
		{"update a missing agent", nil, func(r *rig) error { return only(r.agents.Update(bg, idAgent, in)) }, valueIs(msgNoAgent)},
	})
	for _, c := range []struct {
		name  string
		steps []step
		want  string
	}{
		{"shared", school(), "shared"},
		{"private", private, "private"},
		{"missing", nil, ""},
		{"unknown when the lookup fails", []step{q(agentByID).Fails(errDB)}, ""},
	} {
		t.Run("visibility "+c.name, func(t *testing.T) {
			if got := newRig(t, dbtest.NewWorld(c.steps...).DB).agents.Visibility(bg, idAgent); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

// Class files and task images: rows, objects and what is refused.
func TestFileDatabaseFailures(t *testing.T) {
	file := row{"id": idImage, "class_id": idClass, "file_name": "a.pdf", "file_type": "pdf", "size_bytes": 1, "object_key": "k"}
	image := row{"id": idImage, "class_id": idClass, "object_key": "k", "content_type": "image/png"}
	stored := func(call func(r *rig) error) func(r *rig) error {
		return func(r *rig) error {
			_ = r.store.Put(bg, "k", reader(pngBytes), int64(len(pngBytes)), "image/png")
			return call(r)
		}
	}
	upload := func(r *rig) error {
		return only(r.materials.Upload(bg, budi, idClass, "a.pdf", 1, reader([]byte("x"))))
	}
	openFile := func(r *rig) error { return only2(r.materials.Open(bg, ani, idImage)) }
	openImage := func(u *model.User) func(r *rig) error {
		return stored(func(r *rig) error { return only2(r.taskImages.Open(bg, u, idImage)) })
	}
	picture := func(r *rig) error {
		return only(r.taskImages.Upload(bg, budi, idClass, int64(len(pngBytes)), reader(pngBytes)))
	}
	remove := func(r *rig) error { return r.materials.Delete(bg, budi, idImage) }
	lock := q(`SELECT 1 FROM classes`, row{"n": 1})
	one, full := q(`WHERE m.id = $1`, file), q(`FROM "class_materials" WHERE id = $1`, file)
	img := q(`FROM "task_images" WHERE id = $1`, image)
	keys := q(`SELECT "object_key" FROM "task_images"`, row{"object_key": "k"})

	sweep(t, []dbCase{
		{"list files", school(), func(r *rig) error { return only(r.materials.List(bg, ani, idClass)) }, nil},
		{"upload a file", school(lock, one), upload, nil},
		{"open a file", school(one, full), stored(openFile), nil},
		{"delete a file", school(one, full), remove, nil},
		{"file keys", nil, func(r *rig) error { return only(r.materials.ObjectKeys(bg, idClass)) }, nil},
		{"upload an image", school(), picture, nil},
		{"open an image as a student", school(img), openImage(ani), nil},
		{"attach images", []step{q(`FROM "task_images" WHERE task_id = $1`, image)}, func(r *rig) error { return r.taskImages.Attach(bg, idTask, nil) }, nil},
		{"image keys of a class", []step{keys}, func(r *rig) error { return only(r.taskImages.ObjectKeys(bg, idClass)) }, nil},
		{"image keys of a task", []step{keys}, func(r *rig) error { return only(r.taskImages.TaskObjectKeys(bg, idTask)) }, nil},
		{"clean instructions", []step{q(`SELECT "id" FROM "task_images"`, row{"id": idImage})}, func(r *rig) error {
			return only2(r.taskImages.Clean(bg, idClass, nil, `<p>Look</p><img src="`+ImageURL(idImage)+`">`))
		}, nil},
		{"sweep images", []step{q(`DELETE FROM task_images`, row{"object_key": "k"})}, func(r *rig) error { return only(r.taskImages.Sweep(bg)) }, nil},
	})
	refuse(t, []refusal{
		{"a class deleted during an upload", school(q(`SELECT 1 FROM classes`)), upload, valueIs(msgNoClass)},
		{"a missing file", nil, openFile, valueIs(msgNoMaterial)},
		{"a file deleted while it is opened", school(one), openFile, valueIs(msgNoMaterial)},
		{"a file deleted before its delete", school(one), remove, valueIs(msgNoMaterial)},
		{"a file deleted twice at once", school(one, full, x(`DELETE FROM "class_materials"`, 0)), remove, valueIs(msgNoMaterial)},
		{"a file while storage is down", school(one, full), func(r *rig) error { r.store.getErr = errStorage; return openFile(r) }, errIs(errStorage)},
		{"an image upload while storage is down", school(), func(r *rig) error { r.store.FailPut = errStorage; return picture(r) }, errIs(errStorage)},
		{"a missing image", nil, openImage(ani), valueIs(msgNoImage)},
		{"an image whose class is gone", []step{img}, openImage(ani), valueIs(msgNoImage)},
		{"an image whose object is gone", school(img), func(r *rig) error { return only2(r.taskImages.Open(bg, ani, idImage)) }, valueIs(msgNoImage)},
		{"an image while storage is down", school(img), func(r *rig) error { r.store.getErr = errStorage; return openImage(ani)(r) }, errIs(errStorage)},
		{"an image in another teacher's class", school(img), openImage(someone), valueIs(msgNoImage)},
	})
}

// The Chats tab and the review of one chat.
func TestReviewDatabaseFailures(t *testing.T) {
	review := []step{q(`FROM chat_sessions s … WHERE s.id = $1`, row{"class_id": idClass, "owner_id": idTeacher, "task_title": "Essay"}),
		q(chatByID, chatRow)}
	revise := func(r *rig) error {
		return only(r.reviews.Revise(bg, budi, idChat, "Active", "They asked good questions."))
	}
	sweep(t, []dbCase{
		{"chats", school(), func(r *rig) error { return only2(r.reviews.Chats(bg, budi, idClass, repository.ChatFilter{Limit: 10})) }, nil},
		{"review", review, func(r *rig) error { return only(r.reviews.Review(bg, budi, idChat)) }, nil},
		{"revise", review, revise, nil},
	})
}
