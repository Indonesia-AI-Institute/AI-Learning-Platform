package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

func classIn(name, start, end string) ClassInput {
	return ClassInput{Name: name, StartDate: day(start), EndDate: day(end)}
}

func TestTeacherCreatesOwnClass(t *testing.T) {
	w := newWorld()
	me := w.teacher()
	c, err := w.classSvc.Create(context.Background(), me, classIn("Physics 7A", "2026-12-01", "2027-06-30"))
	if err != nil {
		t.Fatal(err)
	}
	if c.OwnerID != me.ID {
		t.Fatalf("owner %v, want the teacher", c.OwnerID)
	}
	other := uuid.New()
	in := classIn("Physics 7B", "2026-12-01", "2027-06-30")
	in.OwnerID = &other
	if _, err := w.classSvc.Create(context.Background(), me, in); !isPermission(err) {
		t.Fatalf("teacher naming another owner: %v", err)
	}
}

func TestAdminMustNameAnActiveTeacher(t *testing.T) {
	w := newWorld()
	student := &model.User{ID: uuid.New(), Role: model.RoleStudent, Status: model.StatusActive}
	pending := &model.User{ID: uuid.New(), Role: model.RoleTeacher, Status: model.StatusPending}
	deleted := &model.User{ID: uuid.New(), Role: model.RoleTeacher, Status: model.StatusActive, IsDeleted: true}
	for _, u := range []*model.User{student, pending, deleted} {
		w.users.byID[u.ID] = u
	}
	in := classIn("Physics 7A", "2026-12-01", "2027-06-30")
	if _, err := w.classSvc.Create(context.Background(), admin, in); !isValue(err, msgNoTeacher) {
		t.Fatalf("no owner: %v", err)
	}
	for name, id := range map[string]uuid.UUID{"student": student.ID, "pending": pending.ID, "deleted": deleted.ID, "unknown": uuid.New()} {
		in.OwnerID = &id
		if _, err := w.classSvc.Create(context.Background(), admin, in); !isValue(err, msgNoTeacher) {
			t.Errorf("%s: %v", name, err)
		}
	}
	tch := w.teacher()
	in.OwnerID = &tch.ID
	c, err := w.classSvc.Create(context.Background(), admin, in)
	if err != nil || c.OwnerID != tch.ID {
		t.Fatalf("active teacher: %v %v", c, err)
	}
}

func TestClassDatesAndUniqueName(t *testing.T) {
	w := newWorld()
	me := w.teacher()
	ctx := context.Background()
	if _, err := w.classSvc.Create(ctx, me, classIn("Physics", "2026-12-10", "2026-12-09")); !isValue(err, msgDateOrder) {
		t.Fatalf("end before start: %v", err)
	}
	if _, err := w.classSvc.Create(ctx, me, classIn("Physics", "2026-12-10", "2026-12-10")); err != nil {
		t.Fatalf("one-day class: %v", err)
	}
	// Same name, any case and spacing, among the owner's not-Ended classes.
	if _, err := w.classSvc.Create(ctx, me, classIn("  physics ", "2027-01-01", "2027-02-01")); !isConflict(err) {
		t.Fatalf("duplicate name: %v", err)
	}
	// Another teacher may use it.
	if _, err := w.classSvc.Create(ctx, w.teacher(), classIn("Physics", "2027-01-01", "2027-02-01")); err != nil {
		t.Fatalf("other teacher: %v", err)
	}
	// An Ended class frees its name.
	w.classes.add(&model.Class{OwnerID: me.ID, Name: "Biology", StartDate: day("2026-01-01"), EndDate: day("2026-12-06")})
	if _, err := w.classSvc.Create(ctx, me, classIn("Biology", "2027-01-01", "2027-02-01")); err != nil {
		t.Fatalf("name of an Ended class: %v", err)
	}
}

func TestUpdateKeepsOwnNameAndOnlyAdminReassigns(t *testing.T) {
	w := newWorld()
	ctx := context.Background()
	me := w.teacher()
	c, _ := w.classSvc.Create(ctx, me, classIn("Physics", "2026-12-01", "2027-06-30"))
	if _, err := w.classSvc.Update(ctx, me, c.ID, classIn("Physics", "2026-12-01", "2027-07-31")); err != nil {
		t.Fatalf("same name on itself: %v", err)
	}
	other := w.teacher()
	in := classIn("Physics", "2026-12-01", "2027-07-31")
	in.OwnerID = &other.ID
	if _, err := w.classSvc.Update(ctx, me, c.ID, in); !isPermission(err) {
		t.Fatalf("teacher reassigning: %v", err)
	}
	got, err := w.classSvc.Update(ctx, admin, c.ID, in)
	if err != nil || got.OwnerID != other.ID {
		t.Fatalf("admin reassigning: %v %v", got, err)
	}
	if _, err := w.classSvc.Update(ctx, me, c.ID, in); !isPermission(err) {
		t.Fatalf("former owner still edits: %v", err)
	}
}

func TestClassDetailForEnrolledStudentOnly(t *testing.T) {
	w := newWorld()
	ctx := context.Background()
	c := w.classes.add(&model.Class{OwnerID: uuid.New(), Name: "X", StartDate: day("2026-12-01"), EndDate: day("2027-01-01")})
	in := &model.User{ID: uuid.New(), Role: model.RoleStudent}
	out := &model.User{ID: uuid.New(), Role: model.RoleStudent}
	w.enrollments.enroll(in.ID, c.ID)
	if _, err := w.classSvc.Detail(ctx, in, c.ID); err != nil {
		t.Fatalf("enrolled: %v", err)
	}
	if _, err := w.classSvc.Detail(ctx, out, c.ID); !isPermission(err) {
		t.Fatalf("not enrolled: %v", err)
	}
	if _, err := w.classSvc.Detail(ctx, w.teacher(), c.ID); !isPermission(err) {
		t.Fatalf("other teacher: %v", err)
	}
}

func TestTaskNeedsClassOwnership(t *testing.T) {
	w := newWorld()
	ctx := context.Background()
	me := w.teacher()
	c := w.classes.add(&model.Class{OwnerID: me.ID, Name: "X", StartDate: day("2026-12-01"), EndDate: day("2027-01-01")})
	desc := "<p>Drop the ball.</p>"
	in := TaskInput{Title: "Free fall", Description: &desc, AgentID: uuid.New()}
	task, err := w.taskSvc.Create(ctx, me, c.ID, in)
	if err != nil || task.ClassID != c.ID || task.AgentID != in.AgentID {
		t.Fatalf("own class: %+v %v", task, err)
	}
	if _, err := w.taskSvc.Create(ctx, w.teacher(), c.ID, in); !isPermission(err) {
		t.Fatalf("other teacher: %v", err)
	}
	if _, err := w.taskSvc.Create(ctx, admin, c.ID, in); err != nil {
		t.Fatalf("admin: %v", err)
	}
	if _, err := w.taskSvc.Create(ctx, me, uuid.New(), in); !isValue(err, msgNoClass) {
		t.Fatalf("unknown class: %v", err)
	}
}
