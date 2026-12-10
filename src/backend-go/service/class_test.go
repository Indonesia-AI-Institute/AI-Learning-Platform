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

// PRD p.6, A-11, T-3: a teacher creates classes for themselves; an admin
// must name an active teacher as the owner.
func TestCreateClassOwner(t *testing.T) {
	cases := []struct {
		name    string
		creator func(w *world) *model.User
		owner   func(w *world) *uuid.UUID // nil: no owner named
		wantErr func(error) bool          // nil: success
		want    func(w *world, creator *model.User, owner *uuid.UUID) uuid.UUID
	}{
		{"teacher owns their class", func(w *world) *model.User { return w.teacher() }, nil, nil,
			func(_ *world, me *model.User, _ *uuid.UUID) uuid.UUID { return me.ID }},
		{"teacher naming another owner", func(w *world) *model.User { return w.teacher() },
			func(*world) *uuid.UUID { id := uuid.New(); return &id }, isPermission, nil},
		{"admin without an owner", func(*world) *model.User { return admin }, nil,
			func(err error) bool { return isValue(err, msgNoTeacher) }, nil},
		{"admin naming a student", func(*world) *model.User { return admin },
			func(w *world) *uuid.UUID {
				return w.addUser(&model.User{Role: model.RoleStudent, Status: model.StatusActive})
			}, func(err error) bool { return isValue(err, msgNoTeacher) }, nil},
		{"admin naming a pending teacher", func(*world) *model.User { return admin },
			func(w *world) *uuid.UUID {
				return w.addUser(&model.User{Role: model.RoleTeacher, Status: model.StatusPending})
			}, func(err error) bool { return isValue(err, msgNoTeacher) }, nil},
		{"admin naming a deleted teacher", func(*world) *model.User { return admin },
			func(w *world) *uuid.UUID {
				return w.addUser(&model.User{Role: model.RoleTeacher, Status: model.StatusActive, IsDeleted: true})
			}, func(err error) bool { return isValue(err, msgNoTeacher) }, nil},
		{"admin naming an unknown user", func(*world) *model.User { return admin },
			func(*world) *uuid.UUID { id := uuid.New(); return &id }, func(err error) bool { return isValue(err, msgNoTeacher) }, nil},
		{"admin naming an active teacher", func(*world) *model.User { return admin },
			func(w *world) *uuid.UUID { return &w.teacher().ID }, nil,
			func(_ *world, _ *model.User, owner *uuid.UUID) uuid.UUID { return *owner }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			creator := c.creator(w)
			in := classIn("Physics 7A", "2026-12-01", "2027-06-30")
			if c.owner != nil {
				in.OwnerID = c.owner(w)
			}
			k, err := w.classSvc.Create(context.Background(), creator, in)
			if c.wantErr != nil {
				if !c.wantErr(err) {
					t.Fatalf("err %v", err)
				}
				return
			}
			if err != nil || k.OwnerID != c.want(w, creator, in.OwnerID) {
				t.Fatalf("class %+v err %v", k, err)
			}
		})
	}
}

// PRD p.6: the end is on or after the start; a name is unique, any case
// and spacing, among the owner's not-Ended classes.
func TestClassDatesAndUniqueName(t *testing.T) {
	cases := []struct {
		name       string
		other      bool // created by another teacher
		className  string
		start, end string
		wantErr    func(error) bool
	}{
		{"end before start", false, "Chemistry", "2026-12-10", "2026-12-09", func(err error) bool { return isValue(err, msgDateOrder) }},
		{"one-day class", false, "Chemistry", "2026-12-10", "2026-12-10", nil},
		{"same name, any case and spacing", false, "  physics ", "2027-01-01", "2027-02-01", isConflict},
		{"another teacher may use the name", true, "Physics", "2027-01-01", "2027-02-01", nil},
		{"an Ended class frees its name", false, "Biology", "2027-01-01", "2027-02-01", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			me := w.teacher()
			w.classes.add(&model.Class{OwnerID: me.ID, Name: "Physics", StartDate: day("2026-12-01"), EndDate: day("2027-06-30")})
			w.classes.add(&model.Class{OwnerID: me.ID, Name: "Biology", StartDate: day("2026-01-01"), EndDate: day("2026-12-06")})
			creator := me
			if c.other {
				creator = w.teacher()
			}
			_, err := w.classSvc.Create(context.Background(), creator, classIn(c.className, c.start, c.end))
			if c.wantErr == nil && err != nil || c.wantErr != nil && !c.wantErr(err) {
				t.Fatalf("err %v", err)
			}
		})
	}
}

// A class keeps its own name on update; only an admin reassigns it, and
// the former owner loses it.
func TestUpdateKeepsOwnNameAndOnlyAdminReassigns(t *testing.T) {
	cases := []struct {
		name      string
		steps     []string // who updates, in order: "owner", "admin"
		reassign  bool
		wantErr   func(error) bool
		wantOwner string // "owner" or "other"
	}{
		{"same name on itself", []string{"owner"}, false, nil, "owner"},
		{"teacher reassigning", []string{"owner"}, true, isPermission, "owner"},
		{"admin reassigning", []string{"admin"}, true, nil, "other"},
		{"former owner after reassignment", []string{"admin", "owner"}, true, isPermission, "other"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			ctx := context.Background()
			me, other := w.teacher(), w.teacher()
			k, _ := w.classSvc.Create(ctx, me, classIn("Physics", "2026-12-01", "2027-06-30"))
			in := classIn("Physics", "2026-12-01", "2027-07-31")
			if c.reassign {
				in.OwnerID = &other.ID
			}
			var err error
			for _, who := range c.steps {
				by := me
				if who == "admin" {
					by = admin
				}
				_, err = w.classSvc.Update(ctx, by, k.ID, in)
			}
			if c.wantErr == nil && err != nil || c.wantErr != nil && !c.wantErr(err) {
				t.Fatalf("err %v", err)
			}
			want := me.ID
			if c.wantOwner == "other" {
				want = other.ID
			}
			if got := w.classes.byID[k.ID].OwnerID; got != want {
				t.Fatalf("owner %v, want %s", got, c.wantOwner)
			}
		})
	}
}

// A student sees a class's detail only when enrolled; another teacher
// never does.
func TestClassDetailForEnrolledStudentOnly(t *testing.T) {
	cases := []struct {
		name    string
		viewer  func(w *world, k *model.Class) *model.User
		wantErr bool
	}{
		{"enrolled student", func(w *world, k *model.Class) *model.User {
			s := &model.User{ID: uuid.New(), Role: model.RoleStudent}
			w.enrollments.enroll(s.ID, k.ID)
			return s
		}, false},
		{"student not enrolled", func(*world, *model.Class) *model.User {
			return &model.User{ID: uuid.New(), Role: model.RoleStudent}
		}, true},
		{"other teacher", func(w *world, _ *model.Class) *model.User { return w.teacher() }, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			k := w.classes.add(&model.Class{OwnerID: uuid.New(), Name: "X", StartDate: day("2026-12-01"), EndDate: day("2027-01-01")})
			_, err := w.classSvc.Detail(context.Background(), c.viewer(w, k), k.ID)
			if c.wantErr && !isPermission(err) || !c.wantErr && err != nil {
				t.Fatalf("err %v", err)
			}
		})
	}
}

// A task is created only in a class the user manages.
func TestTaskNeedsClassOwnership(t *testing.T) {
	cases := []struct {
		name    string
		by      func(w *world, owner *model.User) *model.User
		unknown bool
		wantErr func(error) bool
	}{
		{"own class", func(_ *world, owner *model.User) *model.User { return owner }, false, nil},
		{"other teacher", func(w *world, _ *model.User) *model.User { return w.teacher() }, false, isPermission},
		{"admin", func(*world, *model.User) *model.User { return admin }, false, nil},
		{"unknown class", func(_ *world, owner *model.User) *model.User { return owner }, true,
			func(err error) bool { return isValue(err, msgNoClass) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			me := w.teacher()
			k := w.classes.add(&model.Class{OwnerID: me.ID, Name: "X", StartDate: day("2026-12-01"), EndDate: day("2027-01-01")})
			desc := "<p>Drop the ball.</p>"
			in := TaskInput{Title: "Free fall", Description: &desc, AgentID: uuid.New()}
			classID := k.ID
			if c.unknown {
				classID = uuid.New()
			}
			task, err := w.taskSvc.Create(context.Background(), c.by(w, me), classID, in)
			if c.wantErr != nil {
				if !c.wantErr(err) {
					t.Fatalf("err %v", err)
				}
				return
			}
			if err != nil || task.ClassID != k.ID || task.AgentID != in.AgentID {
				t.Fatalf("task %+v err %v", task, err)
			}
		})
	}
}
