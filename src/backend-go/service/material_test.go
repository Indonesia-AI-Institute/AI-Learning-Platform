package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/storage"
)

// memMaterials keeps files in memory, with the per-class limit and the
// numbered duplicate names the real repository applies.
type memMaterials struct {
	byID map[uuid.UUID]*model.ClassMaterial
}

func (m *memMaterials) row(x *model.ClassMaterial) repository.MaterialRow {
	return repository.MaterialRow{ID: x.ID, ClassID: x.ClassID, FileName: x.FileName, FileType: x.FileType,
		SizeBytes: x.SizeBytes, UploadedBy: x.UploadedBy, CreatedAt: x.CreatedAt}
}

func (m *memMaterials) List(_ context.Context, classID uuid.UUID) ([]repository.MaterialRow, error) {
	var out []repository.MaterialRow
	for _, x := range m.byID {
		if x.ClassID == classID {
			out = append(out, m.row(x))
		}
	}
	return out, nil
}

func (m *memMaterials) Row(_ context.Context, id uuid.UUID) (*repository.MaterialRow, error) {
	x, ok := m.byID[id]
	if !ok {
		return nil, nil
	}
	r := m.row(x)
	return &r, nil
}

func (m *memMaterials) File(_ context.Context, id uuid.UUID) (*model.ClassMaterial, error) {
	return m.byID[id], nil
}

func (m *memMaterials) Create(_ context.Context, x *model.ClassMaterial, limit int64) error {
	var used int64
	taken := map[string]bool{}
	for _, y := range m.byID {
		if y.ClassID == x.ClassID {
			used += y.SizeBytes
			taken[y.FileName] = true
		}
	}
	if used+x.SizeBytes > limit {
		return repository.ErrClassFull
	}
	x.FileName = repository.UniqueFileName(x.FileName, taken)
	m.byID[x.ID] = x
	return nil
}

func (m *memMaterials) ObjectKeys(_ context.Context, classID uuid.UUID) ([]string, error) {
	var keys []string
	for _, x := range m.byID {
		if x.ClassID == classID {
			keys = append(keys, x.ObjectKey)
		}
	}
	return keys, nil
}

func (m *memMaterials) Delete(_ context.Context, id uuid.UUID) (bool, error) {
	_, ok := m.byID[id]
	delete(m.byID, id)
	return ok, nil
}

type materialTest struct {
	svc     *MaterialService
	mats    *memMaterials
	store   *storage.Memory
	classes *fakeClasses
	class   *model.Class
	owner   *model.User
}

func newMaterialTest() (*MaterialService, *memMaterials, *model.Class, *model.User) {
	t := newMaterialWorld()
	return t.svc, t.mats, t.class, t.owner
}

func newMaterialWorld() *materialTest {
	mats := &memMaterials{byID: map[uuid.UUID]*model.ClassMaterial{}}
	classes := newFakeClasses()
	owner := teacher()
	c := classes.add(&model.Class{OwnerID: owner.ID, Name: "Physics", StartDate: day("2026-12-01"), EndDate: day("2027-01-01")})
	store := storage.NewMemory()
	return &materialTest{NewMaterialService(mats, classes, store), mats, store, classes, c, owner}
}

// up uploads data the way the handler does: its size and a reader.
func up(s *MaterialService, ctx context.Context, user *model.User, classID uuid.UUID, name string, data []byte) (*repository.MaterialRow, error) {
	return s.Upload(ctx, user, classID, name, int64(len(data)), bytes.NewReader(data))
}

func TestUploadValidation(t *testing.T) {
	s, _, c, owner := newMaterialTest()
	ctx := context.Background()
	cases := []struct {
		name, file string
		size       int
		want       string
	}{
		{"no extension", "notes", 10, msgMaterialType},
		{"unsupported", "virus.exe", 10, msgMaterialType},
		{"old word", "notes.doc", 10, msgMaterialType},
		{"empty", "notes.txt", 0, "The file is empty."},
		{"too large", "big.pdf", MaxMaterialSize + 1, MsgMaterialTooBig},
	}
	for _, tc := range cases {
		if _, err := up(s, ctx, owner, c.ID, tc.file, make([]byte, tc.size)); !isValue(err, tc.want) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	for _, ok := range []string{"a.pdf", "a.docx", "a.pptx", "a.xlsx", "a.txt", "a.png", "a.JPG", "a.jpeg"} {
		if _, err := up(s, ctx, owner, c.ID, ok, []byte("x")); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	if _, err := up(s, ctx, owner, uuid.New(), "a.txt", []byte("x")); !isValue(err, msgNoClass) {
		t.Errorf("unknown class: %v", err)
	}
	if _, err := up(s, ctx, teacher(), c.ID, "a.txt", []byte("x")); !isPermission(err) {
		t.Errorf("other teacher: %v", err)
	}
}

func TestUploadNamesAndTypes(t *testing.T) {
	s, _, c, owner := newMaterialTest()
	ctx := context.Background()
	r, err := up(s, ctx, owner, c.ID, `C:\Users\me\..\Week 1 "notes".TXT`, []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if r.FileName != "Week 1 notes.TXT" || r.FileType != "txt" || *r.UploadedBy != owner.ID {
		t.Fatalf("row %+v", r)
	}
	again, _ := up(s, ctx, owner, c.ID, "Week 1 notes.TXT", []byte("hello"))
	if again.FileName != "Week 1 notes (2).TXT" {
		t.Fatalf("duplicate stored as %q", again.FileName)
	}
	jpeg, _ := up(s, ctx, owner, c.ID, "photo.jpeg", []byte("x"))
	if jpeg.FileType != "jpg" {
		t.Fatalf("jpeg stored as %q", jpeg.FileType)
	}
}

func TestClassLimit(t *testing.T) {
	s, mats, c, owner := newMaterialTest()
	mats.byID[uuid.New()] = &model.ClassMaterial{ClassID: c.ID, FileName: "big.pdf", SizeBytes: MaxClassMaterials - 5}
	if _, err := up(s, context.Background(), owner, c.ID, "a.txt", []byte("12345")); err != nil {
		t.Fatalf("exactly at the limit: %v", err)
	}
	if _, err := up(s, context.Background(), owner, c.ID, "b.txt", []byte("1")); !isValue(err, msgClassFull) {
		t.Fatalf("past the limit: %v", err)
	}
}

func TestCleanFileNameKeepsUTF8(t *testing.T) {
	name := cleanFileName(strings.Repeat("é", 150) + ".pdf")
	if len(name) > 200 || !strings.HasSuffix(name, ".pdf") || !strings.HasPrefix(name, "é") {
		t.Fatalf("got %d bytes: %q", len(name), name)
	}
}

// D-010: the bytes go to object storage under materials/<class>/<id>, with
// the type's Content-Type, and come back on download.
func TestUploadStoresTheObjectAndDownloadStreamsIt(t *testing.T) {
	w := newMaterialWorld()
	ctx := context.Background()
	r, err := up(w.svc, ctx, w.owner, w.class.ID, "notes.pdf", []byte("%PDF-1.4"))
	if err != nil {
		t.Fatal(err)
	}
	key := "materials/" + w.class.ID.String() + "/" + r.ID.String()
	if got := w.store.Keys(); len(got) != 1 || got[0] != key {
		t.Fatalf("stored keys %v, want [%s]", got, key)
	}
	m, obj, err := w.svc.Open(ctx, w.owner, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer obj.Body.Close()
	body, _ := io.ReadAll(obj.Body)
	if string(body) != "%PDF-1.4" || obj.Size != 8 || m.ContentType != "application/pdf" || obj.ContentType != "application/pdf" {
		t.Fatalf("download: %q size %d, row type %q, object type %q", body, obj.Size, m.ContentType, obj.ContentType)
	}
	if _, _, err := w.svc.Open(ctx, teacher(), r.ID); !isPermission(err) {
		t.Fatalf("other teacher: %v", err)
	}
}

// A refused row (class full) must not leave its object behind, and a
// failed write must not leave a row.
func TestUploadLeavesNothingWhenRefused(t *testing.T) {
	w := newMaterialWorld()
	ctx := context.Background()
	w.mats.byID[uuid.New()] = &model.ClassMaterial{ClassID: w.class.ID, FileName: "big.pdf", SizeBytes: MaxClassMaterials, ObjectKey: "x"}
	if _, err := up(w.svc, ctx, w.owner, w.class.ID, "a.txt", []byte("1")); !isValue(err, msgClassFull) {
		t.Fatalf("past the limit: %v", err)
	}
	if keys := w.store.Keys(); len(keys) != 0 {
		t.Fatalf("objects left after a refused upload: %v", keys)
	}

	w = newMaterialWorld()
	w.store.FailPut = errors.New("bucket down")
	if _, err := up(w.svc, ctx, w.owner, w.class.ID, "a.txt", []byte("1")); err == nil {
		t.Fatal("a failed write must fail the upload")
	}
	if len(w.mats.byID) != 0 {
		t.Fatal("a row was saved without its object")
	}
}

func TestDeleteRemovesTheObject(t *testing.T) {
	w := newMaterialWorld()
	ctx := context.Background()
	r, _ := up(w.svc, ctx, w.owner, w.class.ID, "notes.txt", []byte("hi"))
	keep, _ := up(w.svc, ctx, w.owner, w.class.ID, "keep.txt", []byte("hi"))
	if err := w.svc.Delete(ctx, w.owner, r.ID); err != nil {
		t.Fatal(err)
	}
	want := "materials/" + w.class.ID.String() + "/" + keep.ID.String()
	if keys := w.store.Keys(); len(keys) != 1 || keys[0] != want {
		t.Fatalf("keys after delete: %v", keys)
	}
}

// A row whose object is gone answers "Material not found." rather than an
// empty or broken download.
func TestOpenMissingObject(t *testing.T) {
	w := newMaterialWorld()
	ctx := context.Background()
	r, _ := up(w.svc, ctx, w.owner, w.class.ID, "notes.txt", []byte("hi"))
	_ = w.store.Delete(ctx, w.store.Keys()[0])
	if _, _, err := w.svc.Open(ctx, w.owner, r.ID); !isValue(err, msgNoMaterial) {
		t.Fatalf("missing object: %v", err)
	}
}

// Deleting a class removes its files' objects, and only its own (PRD: a
// class owns its materials; D-008: the class delete takes everything).
func TestClassDeleteRemovesItsObjects(t *testing.T) {
	w := newMaterialWorld()
	ctx := context.Background()
	other := w.classes.add(&model.Class{OwnerID: w.owner.ID, Name: "Chemistry", StartDate: day("2026-12-01"), EndDate: day("2027-01-01")})
	_, _ = up(w.svc, ctx, w.owner, w.class.ID, "a.txt", []byte("a"))
	_, _ = up(w.svc, ctx, w.owner, w.class.ID, "b.txt", []byte("b"))
	kept, _ := up(w.svc, ctx, w.owner, other.ID, "c.txt", []byte("c"))

	classes := NewClassService(w.classes, &fakeUsers{byID: map[uuid.UUID]*model.User{}}, &fakeEnrollments{})
	classes.AddFiles(w.svc)
	if err := classes.Delete(ctx, w.owner, w.class.ID); err != nil {
		t.Fatal(err)
	}
	want := "materials/" + other.ID.String() + "/" + kept.ID.String()
	if keys := w.store.Keys(); len(keys) != 1 || keys[0] != want {
		t.Fatalf("keys after class delete: %v, want [%s]", keys, want)
	}
}
