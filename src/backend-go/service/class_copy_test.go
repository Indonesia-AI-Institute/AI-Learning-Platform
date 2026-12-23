package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/storage"
)

// fakeCopies serves a source per class and records inserted copies; an
// insert also stores the new class, as the real one does.
type fakeCopies struct {
	ownerNames map[string]bool
	classes    *fakeClasses
	sources    map[uuid.UUID]*repository.CopySource
	inserted   []*repository.ClassCopy
	failInsert error
}

func (f *fakeCopies) Source(_ context.Context, classID, _ uuid.UUID) (*repository.CopySource, error) {
	if s, ok := f.sources[classID]; ok {
		s.OwnerNames = f.ownerNames
		return s, nil
	}
	return &repository.CopySource{Agents: map[uuid.UUID]model.TutorAgent{}}, nil
}

func (f *fakeCopies) Insert(_ context.Context, c *repository.ClassCopy) error {
	if f.failInsert != nil {
		return f.failInsert
	}
	f.inserted = append(f.inserted, c)
	f.classes.add(c.Class)
	return nil
}

// copyWorld is a source class owned by a teacher, with two tasks (one
// with an image), a material, a shared agent and the owner's Private
// agent, ready to copy.
type copyWorld struct {
	*world
	copies   *fakeCopies
	store    *storage.Memory
	svc      *ClassCopyService
	owner    *model.User // the source's owner
	source   *model.Class
	shared   model.TutorAgent
	private  model.TutorAgent
	imageID  uuid.UUID
	imageKey string
	fileKey  string
}

func newCopyWorld(t *testing.T) *copyWorld {
	t.Helper()
	w := &copyWorld{world: newWorld(), store: storage.NewMemory()}
	w.owner = w.teacher()
	desc := "Grade 11 physics."
	w.source = w.classes.add(&model.Class{OwnerID: w.owner.ID, Name: "Physics 11-A", Description: &desc,
		StartDate: day("2026-07-13"), EndDate: day("2026-12-18")})
	code, expires := "ABCDEFGH", clock.Add(time.Hour)
	w.source.InviteCode, w.source.InviteExpiresAt = &code, &expires

	w.shared = model.TutorAgent{ID: uuid.New(), Name: "Socratic", IsShared: true}
	w.private = model.TutorAgent{ID: uuid.New(), Name: "My coach", Persona: "Coach", Approach: "Ask",
		Guardrails: "No answers", ResponseStyle: "Short", OwnerID: &w.owner.ID, WebSearch: true, WebFetch: true}

	due := day("2026-12-20")
	t1 := model.Task{ID: uuid.New(), ClassID: w.source.ID, Title: "Forces", IsActive: true, AgentID: w.private.ID,
		DueDate: &due, CreatedAt: clock.Add(-2 * time.Hour)}
	w.imageID = uuid.New()
	html := `<p>Look:</p><figure><img src="/task-images/` + w.imageID.String() + `" alt="diagram"></figure>`
	t2 := model.Task{ID: uuid.New(), ClassID: w.source.ID, Title: "Energy", Description: &html, IsActive: true,
		AgentID: w.shared.ID, CreatedAt: clock.Add(-time.Hour)}
	t3 := model.Task{ID: uuid.New(), ClassID: w.source.ID, Title: "Momentum", IsActive: true, AgentID: w.private.ID,
		CreatedAt: clock}

	w.imageKey = taskImageKey(w.source.ID, w.imageID)
	fileID := uuid.New()
	w.fileKey = materialKey(w.source.ID, fileID)
	ctx := context.Background()
	for key, body := range map[string]string{w.imageKey: "\x89PNG image", w.fileKey: "%PDF outline"} {
		if err := w.store.Put(ctx, key, strings.NewReader(body), int64(len(body)), "application/octet-stream"); err != nil {
			t.Fatal(err)
		}
	}
	w.copies = &fakeCopies{classes: w.classes, sources: map[uuid.UUID]*repository.CopySource{
		w.source.ID: {
			Tasks:     []model.Task{t1, t2, t3},
			Images:    []model.TaskImage{{ID: w.imageID, ClassID: w.source.ID, TaskID: &t2.ID, ObjectKey: w.imageKey, ContentType: "image/png", SizeBytes: 11}},
			Materials: []model.ClassMaterial{{ID: fileID, ClassID: w.source.ID, FileName: "Outline.pdf", FileType: "PDF", SizeBytes: 12, ObjectKey: w.fileKey, ContentType: "application/pdf", UploadedBy: &w.owner.ID}},
			Agents:    map[uuid.UUID]model.TutorAgent{w.shared.ID: w.shared, w.private.ID: w.private},
		},
	}}
	w.svc = NewClassCopyService(w.classSvc, w.copies, w.store)
	w.svc.now = func() time.Time { return clock }
	return w
}

func copyIn(name string, owner *uuid.UUID) CopyInput {
	in := CopyInput{ClassInput: classIn(name, "2027-01-11", "2027-06-25"), KeepDescription: true}
	in.OwnerID = owner
	return in
}

func (w *copyWorld) read(t *testing.T, key string) string {
	t.Helper()
	obj, err := w.store.Get(context.Background(), key)
	if err != nil {
		t.Fatalf("object %s: %v", key, err)
	}
	defer obj.Body.Close()
	b, _ := io.ReadAll(obj.Body)
	return string(b)
}

// TestCopyClass checks PRD p.6 "Copying a class", TS-2 and AS-5: a new
// class owned by the copier (or the admin's teacher), with the source's
// description, tasks (due dates cleared, created now, same order) and
// files; no students or code; the source untouched.
func TestCopyClass(t *testing.T) {
	cases := []struct {
		name      string
		by        func(w *copyWorld) *model.User
		owner     func(w *copyWorld) *uuid.UUID
		keepDesc  bool
		desc      *string
		wantOwner func(w *copyWorld, by *model.User) uuid.UUID
		wantDesc  string
	}{
		{"teacher copies a colleague's class", func(w *copyWorld) *model.User { return w.teacher() },
			func(*copyWorld) *uuid.UUID { return nil }, true, nil,
			func(_ *copyWorld, by *model.User) uuid.UUID { return by.ID }, "Grade 11 physics."},
		{"teacher copies their own class", func(w *copyWorld) *model.User { return w.owner },
			func(*copyWorld) *uuid.UUID { return nil }, true, nil,
			func(w *copyWorld, _ *model.User) uuid.UUID { return w.owner.ID }, "Grade 11 physics."},
		{"admin copies for a teacher with a new description", func(*copyWorld) *model.User { return admin },
			func(w *copyWorld) *uuid.UUID { id := w.teacher().ID; return &id }, false, ptr("For the new term."),
			nil, "For the new term."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newCopyWorld(t)
			by := c.by(w)
			in := copyIn("Copy of Physics 11-A", c.owner(w))
			in.KeepDescription, in.Description = c.keepDesc, c.desc
			before := *w.source
			got, err := w.svc.Copy(context.Background(), by, w.source.ID, in)
			if err != nil {
				t.Fatal(err)
			}
			want := by.ID
			if c.wantOwner != nil {
				want = c.wantOwner(w, by)
			} else {
				want = *in.OwnerID
			}
			if got.OwnerID != want || got.Name != "Copy of Physics 11-A" || got.ID == w.source.ID {
				t.Fatalf("class %+v, want owner %v", got, want)
			}
			if got.Description == nil || *got.Description != c.wantDesc {
				t.Fatalf("description %v, want %q", got.Description, c.wantDesc)
			}
			if model.FormatDate(got.StartDate) != "2027-01-11" || model.FormatDate(got.EndDate) != "2027-06-25" {
				t.Fatalf("dates %v %v", got.StartDate, got.EndDate)
			}
			if got.InviteCode != nil || got.InviteExpiresAt != nil {
				t.Fatal("the invitation code must not be copied")
			}
			ins := w.copies.inserted[0]
			titles := []string{}
			for i, task := range ins.Tasks {
				titles = append(titles, task.Title)
				if task.ClassID != got.ID || task.DueDate != nil || !task.IsActive {
					t.Errorf("task %q: class %v due %v active %v", task.Title, task.ClassID, task.DueDate, task.IsActive)
				}
				if i > 0 && !task.CreatedAt.After(ins.Tasks[i-1].CreatedAt) {
					t.Errorf("task %q not created after the one before it", task.Title)
				}
				if task.CreatedAt.Before(clock) {
					t.Errorf("task %q created %v, before the copy", task.Title, task.CreatedAt)
				}
			}
			if strings.Join(titles, ",") != "Forces,Energy,Momentum" {
				t.Fatalf("tasks %v", titles)
			}
			if len(ins.Materials) != 1 || ins.Materials[0].FileName != "Outline.pdf" || *ins.Materials[0].UploadedBy != by.ID {
				t.Fatalf("materials %+v", ins.Materials)
			}
			if after := w.classes.byID[w.source.ID]; after.Name != before.Name || after.OwnerID != before.OwnerID ||
				*after.InviteCode != *before.InviteCode {
				t.Fatal("the source class changed")
			}
		})
	}
}

// TestCopyClassAgents checks TS-2: a shared agent, or one the new owner
// already owns, stays linked; a Private agent of someone else is copied
// once, Private to the new owner, and every task that used it links the
// copy.
func TestCopyClassAgents(t *testing.T) {
	cases := []struct {
		name       string
		by         func(w *copyWorld) *model.User
		owner      func(w *copyWorld) *uuid.UUID
		wantCopies int
		ownerHas   []string // the new owner's Private agent names
		wantSuffix string
	}{
		{"colleague gets a copy of the Private agent", func(w *copyWorld) *model.User { return w.teacher() },
			func(*copyWorld) *uuid.UUID { return nil }, 1, nil, ""},
		{"admin copying for another teacher copies it too", func(*copyWorld) *model.User { return admin },
			func(w *copyWorld) *uuid.UUID { id := w.teacher().ID; return &id }, 1, nil, ""},
		{"admin copying for the same owner keeps it", func(*copyWorld) *model.User { return admin },
			func(w *copyWorld) *uuid.UUID { return &w.owner.ID }, 0, nil, ""},
		{"the owner copying their class keeps it", func(w *copyWorld) *model.User { return w.owner },
			func(*copyWorld) *uuid.UUID { return nil }, 0, nil, ""},
		{"a name the new owner has gets (2)", func(w *copyWorld) *model.User { return w.teacher() },
			func(*copyWorld) *uuid.UUID { return nil }, 1, []string{"PRIVATE"}, " (2)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newCopyWorld(t)
			if c.ownerHas != nil {
				w.copies.ownerNames = map[string]bool{}
				for _, n := range c.ownerHas {
					w.copies.ownerNames[model.AgentNameKey(n)] = true
				}
				w.copies.ownerNames[model.AgentNameKey(w.private.Name)] = true
			}
			got, err := w.svc.Copy(context.Background(), c.by(w), w.source.ID, copyIn("Copy of Physics 11-A", c.owner(w)))
			if err != nil {
				t.Fatal(err)
			}
			ins := w.copies.inserted[0]
			if len(ins.Agents) != c.wantCopies {
				t.Fatalf("%d agent copies, want %d", len(ins.Agents), c.wantCopies)
			}
			privateFor := w.private.ID
			if c.wantCopies == 1 {
				a := ins.Agents[0]
				if a.IsShared || a.IsDefault || a.OwnerID == nil || *a.OwnerID != got.OwnerID || a.ID == w.private.ID ||
					a.Name != w.private.Name+c.wantSuffix || a.Persona != w.private.Persona || a.Guardrails != w.private.Guardrails ||
					!a.WebSearch || !a.WebFetch {
					t.Fatalf("agent copy %+v", a)
				}
				privateFor = a.ID
			}
			for _, task := range ins.Tasks {
				want := privateFor
				if task.Title == "Energy" {
					want = w.shared.ID
				}
				if task.AgentID != want {
					t.Errorf("task %q links %v, want %v", task.Title, task.AgentID, want)
				}
			}
		})
	}
}

// TestCopyClassFiles checks PRD p.36: the copy's files and task images are
// its own objects, so deleting the source's leaves them; the instructions
// point at the copied image.
func TestCopyClassFiles(t *testing.T) {
	cases := []struct {
		name   string
		delete func(w *copyWorld) string
	}{
		{"source material deleted", func(w *copyWorld) string { return w.fileKey }},
		{"source task image deleted", func(w *copyWorld) string { return w.imageKey }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newCopyWorld(t)
			ctx := context.Background()
			got, err := w.svc.Copy(ctx, w.teacher(), w.source.ID, copyIn("Copy of Physics 11-A", nil))
			if err != nil {
				t.Fatal(err)
			}
			ins := w.copies.inserted[0]
			img, mat := ins.Images[0], ins.Materials[0]
			if img.ID == w.imageID || img.ClassID != got.ID || img.ObjectKey != taskImageKey(got.ID, img.ID) {
				t.Fatalf("image %+v", img)
			}
			if mat.ClassID != got.ID || mat.ObjectKey != materialKey(got.ID, mat.ID) {
				t.Fatalf("material %+v", mat)
			}
			var energy model.Task
			for _, task := range ins.Tasks {
				if task.Title == "Energy" {
					energy = task
				}
			}
			if img.TaskID == nil || *img.TaskID != energy.ID {
				t.Fatalf("image attached to %v, want the copied task %v", img.TaskID, energy.ID)
			}
			if !strings.Contains(*energy.Description, ImageURL(img.ID)) || strings.Contains(*energy.Description, w.imageID.String()) {
				t.Fatalf("instructions %q", *energy.Description)
			}
			if err := w.store.Delete(ctx, c.delete(w)); err != nil {
				t.Fatal(err)
			}
			if w.read(t, img.ObjectKey) != "\x89PNG image" || w.read(t, mat.ObjectKey) != "%PDF outline" {
				t.Fatal("copied objects changed")
			}
		})
	}
}

// TestCopyClassRefused: who may copy, and the class rules a copy shares
// with a new class. A refused copy writes nothing.
func TestCopyClassRefused(t *testing.T) {
	student := &model.User{ID: uuid.New(), Role: model.RoleStudent, Status: model.StatusActive}
	cases := []struct {
		name  string
		by    func(w *copyWorld) *model.User
		src   func(w *copyWorld) uuid.UUID
		in    func(w *copyWorld) CopyInput
		check func(err error) bool
	}{
		{"student", func(*copyWorld) *model.User { return student }, func(w *copyWorld) uuid.UUID { return w.source.ID },
			func(*copyWorld) CopyInput { return copyIn("Copy", nil) }, isPermission},
		{"teacher naming another owner", func(w *copyWorld) *model.User { return w.teacher() },
			func(w *copyWorld) uuid.UUID { return w.source.ID },
			func(w *copyWorld) CopyInput { return copyIn("Copy", &w.owner.ID) }, isPermission},
		{"admin without a teacher", func(*copyWorld) *model.User { return admin },
			func(w *copyWorld) uuid.UUID { return w.source.ID },
			func(*copyWorld) CopyInput { return copyIn("Copy", nil) },
			func(err error) bool { return isValue(err, msgNoTeacher) }},
		{"missing source", func(w *copyWorld) *model.User { return w.teacher() },
			func(*copyWorld) uuid.UUID { return uuid.New() },
			func(*copyWorld) CopyInput { return copyIn("Copy", nil) },
			func(err error) bool { return isValue(err, msgNoClass) }},
		{"name the owner already uses", func(w *copyWorld) *model.User { return w.owner },
			func(w *copyWorld) uuid.UUID { return w.source.ID },
			func(*copyWorld) CopyInput { return copyIn(" physics 11-a ", nil) }, isConflict},
		{"end before start", func(w *copyWorld) *model.User { return w.teacher() },
			func(w *copyWorld) uuid.UUID { return w.source.ID },
			func(*copyWorld) CopyInput {
				in := copyIn("Copy", nil)
				in.EndDate = day("2027-01-01")
				return in
			},
			func(err error) bool { return isValue(err, msgDateOrder) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newCopyWorld(t)
			keys := len(w.store.Keys())
			_, err := w.svc.Copy(context.Background(), c.by(w), c.src(w), c.in(w))
			if !c.check(err) {
				t.Fatalf("err %v", err)
			}
			if len(w.copies.inserted) != 0 || len(w.store.Keys()) != keys {
				t.Fatal("a refused copy wrote something")
			}
		})
	}
}

// TestCopyClassRollsBack: when an object copy or the insert fails, the
// objects already copied are removed and no class is made (repo rule 9).
func TestCopyClassRollsBack(t *testing.T) {
	insertErr := errors.New("insert failed")
	cases := []struct {
		name  string
		setup func(w *copyWorld)
		check func(err error) bool
	}{
		{"second object copy fails", func(w *copyWorld) { w.store.FailCopyAfter = 1 },
			func(err error) bool { var u *UnavailableError; return errors.As(err, &u) && u.Msg == msgCopyFailed }},
		{"insert fails", func(w *copyWorld) { w.copies.failInsert = insertErr },
			func(err error) bool { return errors.Is(err, insertErr) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newCopyWorld(t)
			c.setup(w)
			_, err := w.svc.Copy(context.Background(), w.teacher(), w.source.ID, copyIn("Copy of Physics 11-A", nil))
			if !c.check(err) {
				t.Fatalf("err %v", err)
			}
			if keys := w.store.Keys(); len(keys) != 2 || !bytes.Contains([]byte(strings.Join(keys, " ")), []byte(w.source.ID.String())) {
				t.Fatalf("objects left: %v", keys)
			}
			if len(w.copies.inserted) != 0 || len(w.classes.byID) != 1 {
				t.Fatal("a failed copy made a class")
			}
		})
	}
}

// TestRewriteImages: only known image ids change; nil stays nil.
func TestRewriteImages(t *testing.T) {
	old, unknown, fresh := uuid.New(), uuid.New(), uuid.New()
	ids := map[uuid.UUID]uuid.UUID{old: fresh}
	cases := []struct {
		name string
		in   *string
		want *string
	}{
		{"nil", nil, nil},
		{"no images", ptr("<p>Hi</p>"), ptr("<p>Hi</p>")},
		{"known image", ptr(`<img src="/task-images/` + old.String() + `">`), ptr(`<img src="/task-images/` + fresh.String() + `">`)},
		{"unknown image kept", ptr(`<img src="/task-images/` + unknown.String() + `">`), ptr(`<img src="/task-images/` + unknown.String() + `">`)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := rewriteImages(c.in, ids)
			if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}
