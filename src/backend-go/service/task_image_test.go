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
	*t = *stored
	return nil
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
	w := newImageWorld()
	ctx := context.Background()
	for name, data := range map[string][]byte{"png": pngBytes, "jpeg": jpegBytes, "webp": webpBytes} {
		img, err := w.svc.Upload(ctx, w.owner, w.class.ID, int64(len(data)), bytes.NewReader(data))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		want := "task-images/" + w.class.ID.String() + "/" + img.ID.String()
		if img.ObjectKey != want || img.TaskID != nil || img.ContentType != "image/"+name {
			t.Errorf("%s: %+v", name, img)
		}
	}
	refused := map[string][]byte{
		"gif":   []byte("GIF89a......"),
		"text":  []byte("hello, world"),
		"svg":   []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`),
		"empty": {},
	}
	for name, data := range refused {
		if _, err := w.svc.Upload(ctx, w.owner, w.class.ID, int64(len(data)), bytes.NewReader(data)); !isValue(err, MsgTaskImage) {
			t.Errorf("%s: %v", name, err)
		}
	}
	big := append(append([]byte{}, pngBytes...), make([]byte, MaxTaskImageSize)...)
	if _, err := w.svc.Upload(ctx, w.owner, w.class.ID, int64(len(big)), bytes.NewReader(big)); !isValue(err, MsgTaskImage) {
		t.Errorf("over 5 MB: %v", err)
	}
	if _, err := w.svc.Upload(ctx, w.teacher(), w.class.ID, int64(len(pngBytes)), bytes.NewReader(pngBytes)); !isPermission(err) {
		t.Errorf("other teacher: %v", err)
	}
	if _, err := w.svc.Upload(ctx, w.owner, uuid.New(), int64(len(pngBytes)), bytes.NewReader(pngBytes)); !isValue(err, msgNoClass) {
		t.Errorf("unknown class: %v", err)
	}
	if got := len(w.store.Keys()); got != 3 {
		t.Errorf("objects stored: %d, want 3", got)
	}
}

// An image is shown to the class's admin, owner and enrolled students,
// and to nobody else (as not found).
func TestTaskImageReaders(t *testing.T) {
	w := newImageWorld()
	ctx := context.Background()
	id := w.upload(t, w.class.ID)
	student := &model.User{ID: uuid.New(), Role: model.RoleStudent, Status: model.StatusActive}
	w.enrollments.enroll(student.ID, w.class.ID)
	stranger := &model.User{ID: uuid.New(), Role: model.RoleStudent, Status: model.StatusActive}
	for name, u := range map[string]*model.User{"admin": admin, "owner": w.owner, "student": student} {
		_, obj, err := w.svc.Open(ctx, u, id)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		obj.Body.Close()
	}
	for name, u := range map[string]*model.User{"other student": stranger, "other teacher": w.teacher()} {
		if _, _, err := w.svc.Open(ctx, u, id); !isValue(err, msgNoImage) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// D-009: saving a task attaches the images its instructions use, drops
// any it may not use, and deletes the ones an edit removed.
func TestTaskSaveAttachesAndDetachesImages(t *testing.T) {
	w := newImageWorld()
	ctx := context.Background()
	a, b := w.upload(t, w.class.ID), w.upload(t, w.class.ID)
	other := w.classes.add(&model.Class{OwnerID: w.owner.ID, Name: "Chemistry", StartDate: day("2026-12-01"), EndDate: day("2027-01-01")})
	foreign := w.upload(t, other.ID)

	desc := "<p>Look:</p>" + figure(a) + figure(b) + figure(foreign)
	task, err := w.taskSvc.Create(ctx, w.owner, w.class.ID, TaskInput{Title: "Ramp", Description: &desc, AgentID: w.agent})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(*task.Description, foreign.String()) {
		t.Fatalf("another class's image kept: %s", *task.Description)
	}
	for _, id := range []uuid.UUID{a, b} {
		if img := w.images.byID[id]; img.TaskID == nil || *img.TaskID != task.ID {
			t.Fatalf("image %s not attached: %+v", id, img)
		}
	}

	// A second task cannot take the first task's image.
	desc2 := "<p>Copy</p>" + figure(a)
	second, err := w.taskSvc.Create(ctx, w.owner, w.class.ID, TaskInput{Title: "Copy", Description: &desc2, AgentID: w.agent})
	if err != nil || strings.Contains(*second.Description, a.String()) {
		t.Fatalf("second task took the image: %v %v", second, err)
	}

	// Editing out b deletes its row and object; a stays.
	bKey := w.images.byID[b].ObjectKey
	if _, err := w.taskSvc.Update(ctx, w.owner, task.ID, map[string]any{"description": "<p>Only one</p>" + figure(a)}); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.images.byID[b]; ok {
		t.Fatal("removed image row kept")
	}
	for _, k := range w.store.Keys() {
		if k == bKey {
			t.Fatal("removed image object kept")
		}
	}
	if _, ok := w.images.byID[a]; !ok {
		t.Fatal("kept image deleted")
	}

	// Instructions are required on edit too (PRD p.7).
	for _, empty := range []any{nil, "", "<p> </p>"} {
		if _, err := w.taskSvc.Update(ctx, w.owner, task.ID, map[string]any{"description": empty}); !isValue(err, MsgNoInstructions) {
			t.Errorf("description %#v: %v", empty, err)
		}
	}

	// Deleting the task removes its image objects.
	aKey := w.images.byID[a].ObjectKey
	if err := w.taskSvc.Delete(ctx, w.owner, task.ID); err != nil {
		t.Fatal(err)
	}
	for _, k := range w.store.Keys() {
		if k == aKey {
			t.Fatal("deleted task's image object kept")
		}
	}
}

// TS-4: no task without instructions.
func TestTaskCreateNeedsInstructions(t *testing.T) {
	w := newImageWorld()
	ctx := context.Background()
	for _, d := range []*string{nil, ptr(""), ptr("<p>&nbsp;</p>"), ptr("<script>x</script>")} {
		if _, err := w.taskSvc.Create(ctx, w.owner, w.class.ID, TaskInput{Title: "Ramp", Description: d, AgentID: w.agent}); !isValue(err, MsgNoInstructions) {
			t.Errorf("%v: %v", d, err)
		}
	}
}

func ptr(s string) *string { return &s }

// A class delete takes its task images' objects with it.
func TestClassDeleteRemovesTaskImages(t *testing.T) {
	w := newImageWorld()
	ctx := context.Background()
	w.upload(t, w.class.ID)
	if err := w.classSvc.Delete(ctx, w.owner, w.class.ID); err != nil {
		t.Fatal(err)
	}
	if keys := w.store.Keys(); len(keys) != 0 {
		t.Fatalf("objects left: %v", keys)
	}
}

// D-012: unattached images older than a day are swept; newer and attached
// ones stay.
func TestSweepDeletesOnlyOldUnattachedImages(t *testing.T) {
	w := newImageWorld()
	ctx := context.Background()
	old, recent, used := w.upload(t, w.class.ID), w.upload(t, w.class.ID), w.upload(t, w.class.ID)
	w.images.byID[old].CreatedAt = clock.Add(-25 * time.Hour)
	w.images.byID[recent].CreatedAt = clock.Add(-23 * time.Hour)
	tid := uuid.New()
	w.images.byID[used].TaskID = &tid
	w.images.byID[used].CreatedAt = clock.Add(-48 * time.Hour)
	n, err := w.svc.Sweep(ctx)
	if err != nil || n != 1 {
		t.Fatalf("swept %d, %v", n, err)
	}
	if _, ok := w.images.byID[old]; ok {
		t.Fatal("old unattached image kept")
	}
	if len(w.store.Keys()) != 2 {
		t.Fatalf("objects: %v", w.store.Keys())
	}
}

// The tutor gets the images' bytes in order; a missing one is skipped.
func TestLoadImagesForTheTutor(t *testing.T) {
	w := newImageWorld()
	ctx := context.Background()
	a, b := w.upload(t, w.class.ID), w.upload(t, w.class.ID)
	_ = w.store.Delete(ctx, w.images.byID[b].ObjectKey)
	got := w.svc.Load(ctx, []uuid.UUID{a, b, uuid.New()})
	if len(got) != 1 || got[0].ContentType != "image/png" || !bytes.Equal(got[0].Data, pngBytes) {
		t.Fatalf("loaded %+v", got)
	}
}
