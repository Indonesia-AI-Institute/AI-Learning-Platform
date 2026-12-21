package service

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/storage"
)

// fakeTaskImages keeps image rows in memory, with the attach rules of the
// real repository.
type fakeTaskImages struct {
	byID map[uuid.UUID]*model.TaskImage
}

func (f *fakeTaskImages) Create(_ context.Context, img *model.TaskImage) error {
	cp := *img
	f.byID[img.ID] = &cp
	return nil
}

func (f *fakeTaskImages) Get(_ context.Context, id uuid.UUID) (*model.TaskImage, error) {
	if img, ok := f.byID[id]; ok {
		cp := *img
		return &cp, nil
	}
	return nil, nil
}

func (f *fakeTaskImages) Usable(_ context.Context, classID uuid.UUID, taskID *uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for _, id := range ids {
		img, ok := f.byID[id]
		if ok && img.ClassID == classID && (img.TaskID == nil || (taskID != nil && *img.TaskID == *taskID)) {
			out[id] = true
		}
	}
	return out, nil
}

func (f *fakeTaskImages) Sync(_ context.Context, taskID uuid.UUID, ids []uuid.UUID) ([]string, error) {
	keep := map[uuid.UUID]bool{}
	for _, id := range ids {
		keep[id] = true
		if img, ok := f.byID[id]; ok && img.TaskID == nil {
			tid := taskID
			img.TaskID = &tid
		}
	}
	var removed []string
	for id, img := range f.byID {
		if img.TaskID != nil && *img.TaskID == taskID && !keep[id] {
			removed = append(removed, img.ObjectKey)
			delete(f.byID, id)
		}
	}
	return removed, nil
}

func (f *fakeTaskImages) keys(match func(*model.TaskImage) bool) []string {
	var keys []string
	for _, img := range f.byID {
		if match(img) {
			keys = append(keys, img.ObjectKey)
		}
	}
	return keys
}

func (f *fakeTaskImages) ObjectKeysByClass(_ context.Context, classID uuid.UUID) ([]string, error) {
	return f.keys(func(i *model.TaskImage) bool { return i.ClassID == classID }), nil
}

func (f *fakeTaskImages) ObjectKeysByTask(_ context.Context, taskID uuid.UUID) ([]string, error) {
	return f.keys(func(i *model.TaskImage) bool { return i.TaskID != nil && *i.TaskID == taskID }), nil
}

func (f *fakeTaskImages) DeleteUnattached(_ context.Context, before time.Time) ([]string, error) {
	var keys []string
	for id, img := range f.byID {
		if img.TaskID == nil && img.CreatedAt.Before(before) {
			keys = append(keys, img.ObjectKey)
			delete(f.byID, id)
		}
	}
	return keys, nil
}

func (f *fakeTasks) Update(_ context.Context, t *model.Task, fields map[string]any) error {
	stored := f.byID[t.ID]
	if v, ok := fields["description"].(string); ok {
		stored.Description = &v
	}
	if v, ok := fields["title"].(string); ok {
		stored.Title = v
	}
	if v, ok := fields["due_date"]; ok {
		switch d := v.(type) {
		case time.Time:
			stored.DueDate = &d
		case *time.Time:
			stored.DueDate = d
		default:
			stored.DueDate = nil
		}
	}
	*t = *stored
	return nil
}

func (f *fakeTasks) UpdateIfUnchanged(ctx context.Context, t *model.Task, fields map[string]any, at time.Time) (bool, error) {
	stored := f.byID[t.ID]
	if !stored.UpdatedAt.Equal(at) {
		return false, nil
	}
	if v, ok := fields["updated_at"].(time.Time); ok {
		stored.UpdatedAt = v
	}
	return true, f.Update(ctx, t, fields)
}

func (f *fakeTasks) Delete(_ context.Context, id uuid.UUID) error {
	delete(f.byID, id)
	return nil
}

var (
	pngBytes  = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 20)...)
	jpegBytes = append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, make([]byte, 20)...)
	webpBytes = append([]byte("RIFF\x10\x00\x00\x00WEBPVP8 "), make([]byte, 20)...)
)

type imageWorld struct {
	*world
	images *fakeTaskImages
	store  *storage.Memory
	svc    *TaskImageService
	owner  *model.User
	class  *model.Class
	agent  uuid.UUID
}

func newImageWorld() *imageWorld {
	w := newWorld()
	images := &fakeTaskImages{byID: map[uuid.UUID]*model.TaskImage{}}
	store := storage.NewMemory()
	svc := NewTaskImageService(images, w.classes, w.enrollments, store)
	svc.now = func() time.Time { return clock }
	w.taskSvc.SetInstructions(svc)
	w.classSvc.AddFiles(svc)
	owner := w.teacher()
	c := w.classes.add(&model.Class{OwnerID: owner.ID, Name: "Physics", StartDate: day("2026-12-01"), EndDate: day("2027-01-01")})
	return &imageWorld{w, images, store, svc, owner, c, uuid.New()}
}

func (w *imageWorld) upload(t *testing.T, classID uuid.UUID) uuid.UUID {
	t.Helper()
	img, err := w.svc.Upload(context.Background(), w.owner, classID, int64(len(pngBytes)), bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatal(err)
	}
	return img.ID
}

func figure(id uuid.UUID) string { return `<figure><img src="` + ImageURL(id) + `"></figure>` }

// PRD p.7: PNG, JPG or WebP, up to 5 MB, told apart by their bytes.
func TestTaskImageUploadChecks(t *testing.T) {
	big := append(append([]byte{}, pngBytes...), make([]byte, MaxTaskImageSize)...)
	cases := []struct {
		name     string
		data     []byte
		by       string // "owner" or "other"
		unknown  bool
		wantType string // "" when refused
		check    func(error) bool
	}{
		{"png", pngBytes, "owner", false, "image/png", noErr},
		{"jpeg", jpegBytes, "owner", false, "image/jpeg", noErr},
		{"webp", webpBytes, "owner", false, "image/webp", noErr},
		{"gif", []byte("GIF89a......"), "owner", false, "", valueIs(MsgTaskImage)},
		{"text", []byte("hello, world"), "owner", false, "", valueIs(MsgTaskImage)},
		{"svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), "owner", false, "", valueIs(MsgTaskImage)},
		{"empty", []byte{}, "owner", false, "", valueIs(MsgTaskImage)},
		{"over 5 MB", big, "owner", false, "", valueIs(MsgImageSize)},
		{"other teacher", pngBytes, "other", false, "", isPermission},
		{"unknown class", pngBytes, "owner", true, "", valueIs(msgNoClass)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newImageWorld()
			by, classID := w.owner, w.class.ID
			if c.by == "other" {
				by = w.teacher()
			}
			if c.unknown {
				classID = uuid.New()
			}
			img, err := w.svc.Upload(context.Background(), by, classID, int64(len(c.data)), bytes.NewReader(c.data))
			if !c.check(err) {
				t.Fatalf("err %v", err)
			}
			if c.wantType == "" {
				if len(w.store.Keys()) != 0 {
					t.Fatalf("objects stored: %v", w.store.Keys())
				}
				return
			}
			want := "task-images/" + w.class.ID.String() + "/" + img.ID.String()
			if img.ObjectKey != want || img.TaskID != nil || img.ContentType != c.wantType || len(w.store.Keys()) != 1 {
				t.Fatalf("image %+v, objects %v", img, w.store.Keys())
			}
		})
	}
}

// An image is shown to the class's admin, owner and enrolled students,
// and to nobody else (as not found).
func TestTaskImageReaders(t *testing.T) {
	cases := []struct {
		name    string
		reader  func(w *imageWorld) *model.User
		allowed bool
	}{
		{"admin", func(*imageWorld) *model.User { return admin }, true},
		{"owner", func(w *imageWorld) *model.User { return w.owner }, true},
		{"enrolled student", func(w *imageWorld) *model.User {
			s := &model.User{ID: uuid.New(), Role: model.RoleStudent, Status: model.StatusActive}
			w.enrollments.enroll(s.ID, w.class.ID)
			return s
		}, true},
		{"other student", func(*imageWorld) *model.User {
			return &model.User{ID: uuid.New(), Role: model.RoleStudent, Status: model.StatusActive}
		}, false},
		{"other teacher", func(w *imageWorld) *model.User { return w.teacher() }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newImageWorld()
			id := w.upload(t, w.class.ID)
			_, obj, err := w.svc.Open(context.Background(), c.reader(w), id)
			if !c.allowed {
				if !isValue(err, msgNoImage) {
					t.Fatalf("err %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			obj.Body.Close()
		})
	}
}

// D-009: saving a task attaches the images its instructions use, drops
// any it may not use, and deletes the ones an edit or a delete removed.
func TestTaskSaveAttachesAndDetachesImages(t *testing.T) {
	type fixture struct {
		w             *imageWorld
		task          *model.Task
		a, b, foreign uuid.UUID
		aKey, bKey    string
	}
	has := func(w *imageWorld, key string) bool {
		for _, k := range w.store.Keys() {
			if k == key {
				return true
			}
		}
		return false
	}
	cases := []struct {
		name string
		run  func(t *testing.T, f fixture)
	}{
		{"another class's image dropped", func(t *testing.T, f fixture) {
			if strings.Contains(*f.task.Description, f.foreign.String()) {
				t.Fatalf("kept: %s", *f.task.Description)
			}
		}},
		{"own images attached", func(t *testing.T, f fixture) {
			for _, id := range []uuid.UUID{f.a, f.b} {
				if img := f.w.images.byID[id]; img.TaskID == nil || *img.TaskID != f.task.ID {
					t.Fatalf("image %s not attached: %+v", id, img)
				}
			}
		}},
		{"a second task cannot take the image", func(t *testing.T, f fixture) {
			desc := "<p>Copy</p>" + figure(f.a)
			second, err := f.w.taskSvc.Create(context.Background(), f.w.owner, f.w.class.ID, TaskInput{Title: "Copy", Description: &desc, AgentID: f.w.agent})
			if err != nil || strings.Contains(*second.Description, f.a.String()) {
				t.Fatalf("second task took the image: %v %v", second, err)
			}
		}},
		{"editing an image out deletes it", func(t *testing.T, f fixture) {
			if _, err := f.w.taskSvc.Update(context.Background(), f.w.owner, f.task.ID, map[string]any{"description": "<p>Only one</p>" + figure(f.a)}); err != nil {
				t.Fatal(err)
			}
			if _, ok := f.w.images.byID[f.b]; ok || has(f.w, f.bKey) {
				t.Fatal("removed image kept")
			}
			if _, ok := f.w.images.byID[f.a]; !ok || !has(f.w, f.aKey) {
				t.Fatal("kept image deleted")
			}
		}},
		{"deleting the task removes its images", func(t *testing.T, f fixture) {
			if err := f.w.taskSvc.Delete(context.Background(), f.w.owner, f.task.ID); err != nil {
				t.Fatal(err)
			}
			if has(f.w, f.aKey) || has(f.w, f.bKey) {
				t.Fatalf("objects kept: %v", f.w.store.Keys())
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newImageWorld()
			a, b := w.upload(t, w.class.ID), w.upload(t, w.class.ID)
			other := w.classes.add(&model.Class{OwnerID: w.owner.ID, Name: "Chemistry", StartDate: day("2026-12-01"), EndDate: day("2027-01-01")})
			foreign := w.upload(t, other.ID)
			desc := "<p>Look:</p>" + figure(a) + figure(b) + figure(foreign)
			task, err := w.taskSvc.Create(context.Background(), w.owner, w.class.ID, TaskInput{Title: "Ramp", Description: &desc, AgentID: w.agent})
			if err != nil {
				t.Fatal(err)
			}
			c.run(t, fixture{w, task, a, b, foreign, w.images.byID[a].ObjectKey, w.images.byID[b].ObjectKey})
		})
	}
}

// PRD p.7, TS-4: no task without instructions, on create or edit.
func TestTaskNeedsInstructions(t *testing.T) {
	cases := []struct {
		name   string
		desc   *string
		update bool
	}{
		{"create, none", nil, false},
		{"create, empty", ptr(""), false},
		{"create, non-breaking space", ptr("<p>&nbsp;</p>"), false},
		{"create, only a script", ptr("<script>x</script>"), false},
		{"edit, null", nil, true},
		{"edit, empty", ptr(""), true},
		{"edit, blank paragraph", ptr("<p> </p>"), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newImageWorld()
			ctx := context.Background()
			var err error
			if c.update {
				desc := "<p>Ramp</p>"
				task, cerr := w.taskSvc.Create(ctx, w.owner, w.class.ID, TaskInput{Title: "Ramp", Description: &desc, AgentID: w.agent})
				if cerr != nil {
					t.Fatal(cerr)
				}
				var v any
				if c.desc != nil {
					v = *c.desc
				}
				_, err = w.taskSvc.Update(ctx, w.owner, task.ID, map[string]any{"description": v})
			} else {
				_, err = w.taskSvc.Create(ctx, w.owner, w.class.ID, TaskInput{Title: "Ramp", Description: c.desc, AgentID: w.agent})
			}
			if !isValue(err, MsgNoInstructions) {
				t.Fatalf("err %v", err)
			}
		})
	}
}

func ptr(s string) *string { return &s }

// A class delete takes its task images' objects with it, and only its own.
func TestClassDeleteRemovesTaskImages(t *testing.T) {
	cases := []struct {
		name       string
		own, other int
	}{
		{"one image", 1, 0},
		{"several images, another class kept", 3, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newImageWorld()
			other := w.classes.add(&model.Class{OwnerID: w.owner.ID, Name: "Chemistry", StartDate: day("2026-12-01"), EndDate: day("2027-01-01")})
			for range c.own {
				w.upload(t, w.class.ID)
			}
			for range c.other {
				w.upload(t, other.ID)
			}
			if err := w.classSvc.Delete(context.Background(), w.owner, w.class.ID); err != nil {
				t.Fatal(err)
			}
			if keys := w.store.Keys(); len(keys) != c.other {
				t.Fatalf("objects left: %v", keys)
			}
		})
	}
}

// D-012: unattached images older than a day are swept; newer and attached
// ones stay.
func TestSweepDeletesOnlyOldUnattachedImages(t *testing.T) {
	cases := []struct {
		name     string
		age      time.Duration
		attached bool
		swept    bool
	}{
		{"unattached, 25 hours", 25 * time.Hour, false, true},
		{"unattached, 23 hours", 23 * time.Hour, false, false},
		{"attached, 48 hours", 48 * time.Hour, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newImageWorld()
			id := w.upload(t, w.class.ID)
			w.images.byID[id].CreatedAt = clock.Add(-c.age)
			if c.attached {
				tid := uuid.New()
				w.images.byID[id].TaskID = &tid
			}
			n, err := w.svc.Sweep(context.Background())
			_, kept := w.images.byID[id]
			if err != nil || (n == 1) != c.swept || kept == c.swept || (len(w.store.Keys()) == 0) != c.swept {
				t.Fatalf("swept %d, kept %v, objects %v, err %v", n, kept, w.store.Keys(), err)
			}
		})
	}
}

// The tutor gets the images' bytes in order; a missing one is skipped.
func TestLoadImagesForTheTutor(t *testing.T) {
	cases := []struct {
		name     string
		ids      func(w *imageWorld, a, b uuid.UUID) []uuid.UUID
		wantData [][]byte
	}{
		{"both, in order", func(_ *imageWorld, a, b uuid.UUID) []uuid.UUID { return []uuid.UUID{a, b} }, [][]byte{pngBytes, jpegBytes}},
		{"object gone and unknown id skipped", func(w *imageWorld, a, b uuid.UUID) []uuid.UUID {
			_ = w.store.Delete(context.Background(), w.images.byID[b].ObjectKey)
			return []uuid.UUID{a, b, uuid.New()}
		}, [][]byte{pngBytes}},
		{"none", func(*imageWorld, uuid.UUID, uuid.UUID) []uuid.UUID { return nil }, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newImageWorld()
			ctx := context.Background()
			a := w.upload(t, w.class.ID)
			bImg, err := w.svc.Upload(ctx, w.owner, w.class.ID, int64(len(jpegBytes)), bytes.NewReader(jpegBytes))
			if err != nil {
				t.Fatal(err)
			}
			got := w.svc.Load(ctx, c.ids(w, a, bImg.ID))
			if len(got) != len(c.wantData) {
				t.Fatalf("loaded %d images, want %d", len(got), len(c.wantData))
			}
			for i := range got {
				if !bytes.Equal(got[i].Data, c.wantData[i]) {
					t.Fatalf("image %d: wrong bytes (%s)", i, got[i].ContentType)
				}
			}
		})
	}
}

// PRD p.35 edit conflict (WP-13, D-041 Q-4): two people edit one task;
// the later save that says when its form loaded the task is refused.
func TestTaskUpdateConflict(t *testing.T) {
	cases := []struct {
		name      string
		steps     []string // "a" or "b": who saves, each with the updated_at their form loaded
		guard     bool
		wantErrs  []bool
		wantTitle string
	}{
		{"one editor, guarded", []string{"a"}, true, []bool{false}, "Title a"},
		{"two editors, the later is warned", []string{"a", "b"}, true, []bool{false, true}, "Title a"},
		{"two editors, no guard: the later wins (older clients)", []string{"a", "b"}, false, []bool{false, false}, "Title b"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newImageWorld()
			ctx := context.Background()
			tick := clock
			w.taskSvc.now = func() time.Time { tick = tick.Add(time.Second); return tick }
			desc := "<p>Ramp</p>"
			task, err := w.taskSvc.Create(ctx, w.owner, w.class.ID, TaskInput{Title: "Ramp", Description: &desc, AgentID: w.agent})
			if err != nil {
				t.Fatal(err)
			}
			loaded := w.tasks.byID[task.ID].UpdatedAt
			for i, who := range c.steps {
				fields := map[string]any{"title": "Title " + who}
				if c.guard {
					fields[ExpectedUpdatedAt] = loaded
				}
				_, err := w.taskSvc.Update(ctx, w.owner, task.ID, fields)
				conflict := false
				if ce, ok := IsConflictError(err); ok && ce.Msg == MsgTaskChanged {
					conflict = true
				} else if err != nil {
					t.Fatalf("step %d: %v", i, err)
				}
				if conflict != c.wantErrs[i] {
					t.Fatalf("step %d (%s): conflict %v, want %v", i, who, conflict, c.wantErrs[i])
				}
			}
			if got := w.tasks.byID[task.ID].Title; got != c.wantTitle {
				t.Fatalf("title %q, want %q", got, c.wantTitle)
			}
		})
	}
}
