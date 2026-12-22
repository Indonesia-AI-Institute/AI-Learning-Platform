package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// PRD p.6 class states, D-043 Q-g: in an Ended class the teacher can only
// read, review ICAP and extend the end date; every other write is refused
// with MsgClassEndedEdit. An admin keeps full access, and an Active class
// is open to its teacher.
func TestCheckEditable(t *testing.T) {
	type act func(w *world, user *model.User, c *model.Class) error
	desc := "d"
	createTask := func(w *world, u *model.User, c *model.Class) error {
		_, err := w.taskSvc.Create(context.Background(), u, c.ID, TaskInput{Title: "New task", AgentID: uuid.New()})
		return err
	}
	withTask := func(f func(w *world, u *model.User, id uuid.UUID) error) act {
		return func(w *world, u *model.User, c *model.Class) error {
			id := uuid.New()
			w.tasks.byID[id] = &model.Task{ID: id, ClassID: c.ID, Title: "T", AgentID: uuid.New()}
			return f(w, u, id)
		}
	}
	updateTask := withTask(func(w *world, u *model.User, id uuid.UUID) error {
		_, err := w.taskSvc.Update(context.Background(), u, id, map[string]any{"title": "X"})
		return err
	})
	deleteTask := withTask(func(w *world, u *model.User, id uuid.UUID) error {
		return w.taskSvc.Delete(context.Background(), u, id)
	})
	update := func(change func(in *ClassInput)) act {
		return func(w *world, u *model.User, c *model.Class) error {
			in := ClassInput{Name: c.Name, Description: c.Description, StartDate: c.StartDate, EndDate: c.EndDate}
			change(&in)
			_, err := w.classSvc.Update(context.Background(), u, c.ID, in)
			return err
		}
	}
	extend := update(func(in *ClassInput) { in.EndDate = day("2027-03-31") })
	earlier := update(func(in *ClassInput) { in.EndDate = day("2026-11-15") })
	rename := update(func(in *ClassInput) { in.Name = "Renamed"; in.EndDate = day("2027-03-31") })
	redescribe := update(func(in *ClassInput) { in.Description = &desc; in.EndDate = day("2027-03-31") })
	deleteClass := func(w *world, u *model.User, c *model.Class) error {
		return w.classSvc.Delete(context.Background(), u, c.ID)
	}
	removeStudent := func(w *world, u *model.User, c *model.Class) error {
		return w.adminSvc.RemoveStudent(context.Background(), u, c.ID, uuid.New())
	}

	cases := []struct {
		name    string
		act     act
		ended   bool
		byAdmin bool
		refused bool
	}{
		{"teacher creates a task, ended", createTask, true, false, true},
		{"teacher edits a task, ended", updateTask, true, false, true},
		{"teacher deletes a task, ended", deleteTask, true, false, true},
		{"teacher deletes the class, ended", deleteClass, true, false, true},
		{"teacher removes a student, ended", removeStudent, true, false, true},
		{"teacher renames, ended", rename, true, false, true},
		{"teacher changes the description, ended", redescribe, true, false, true},
		{"teacher moves the end earlier, ended", earlier, true, false, true},
		{"teacher extends the end date, ended", extend, true, false, false},
		{"teacher creates a task, active", createTask, false, false, false},
		{"teacher renames, active", rename, false, false, false},
		{"teacher removes a student, active", removeStudent, false, false, false},
		{"admin creates a task, ended", createTask, true, true, false},
		{"admin renames, ended", rename, true, true, false},
		{"admin removes a student, ended", removeStudent, true, true, false},
		{"admin deletes the class, ended", deleteClass, true, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			owner := teacher()
			w.users.byID[owner.ID] = owner
			start, end := day("2026-12-01"), day("2027-02-28")
			if c.ended {
				start, end = day("2026-09-01"), day("2026-11-30")
			}
			k := w.classes.add(&model.Class{OwnerID: owner.ID, Name: "Physics", StartDate: start, EndDate: end})
			user := owner
			if c.byAdmin {
				user = admin
			}
			err := c.act(w, user, k)
			pe, isRefusal := IsPermissionError(err)
			refused := isRefusal && pe.Msg == MsgClassEndedEdit
			if refused != c.refused {
				t.Fatalf("err = %v, want refused %v", err, c.refused)
			}
		})
	}
}

// D-043 Q-g: files in an Ended class: the teacher can neither upload nor
// delete; an admin can.
func TestEndedClassFiles(t *testing.T) {
	cases := []struct {
		name    string
		byAdmin bool
		del     bool
		refused bool
	}{
		{"teacher uploads", false, false, true},
		{"teacher deletes", false, true, true},
		{"admin uploads", true, false, false},
		{"admin deletes", true, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newMaterialWorld()
			ctx := context.Background()
			r, err := up(w.svc, ctx, w.owner, w.class.ID, "notes.txt", []byte("hello"))
			if err != nil {
				t.Fatal(err)
			}
			w.class.StartDate, w.class.EndDate = day("2020-01-01"), day("2020-02-01")
			user := w.owner
			if c.byAdmin {
				user = admin
			}
			if c.del {
				err = w.svc.Delete(ctx, user, r.ID)
			} else {
				_, err = up(w.svc, ctx, user, w.class.ID, "more.txt", []byte("hi"))
			}
			pe, ok := IsPermissionError(err)
			if refused := ok && pe.Msg == MsgClassEndedEdit; refused != c.refused {
				t.Fatalf("err = %v, want refused %v", err, c.refused)
			}
		})
	}
}
