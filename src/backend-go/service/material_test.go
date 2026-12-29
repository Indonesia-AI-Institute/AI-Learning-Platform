package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"unicode/utf8"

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
	enrolls *fakeEnrollments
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
	enrolls := &fakeEnrollments{}
	return &materialTest{enrolls, NewMaterialService(mats, classes, enrolls, store), mats, store, classes, c, owner}
}

// up uploads data the way the handler does: its size and a reader.
func up(s *MaterialService, ctx context.Context, user *model.User, classID uuid.UUID, name string, data []byte) (*repository.MaterialRow, error) {
	return s.Upload(ctx, user, classID, name, int64(len(data)), bytes.NewReader(data))
}

// PRD p.6: PDF, DOCX, PPTX, XLSX, TXT, PNG, JPG up to 25 MB, by the class
// owner (or an admin), into a class that exists.
func TestUploadValidation(t *testing.T) {
	cases := []struct {
		name, file string
		size       int
		by         string // "owner" or "other"
		unknown    bool   // into a class that does not exist
		check      func(error) bool
	}{
		{"no extension", "notes", 10, "owner", false, valueIs(msgMaterialType)},
		{"unsupported", "virus.exe", 10, "owner", false, valueIs(msgMaterialType)},
		{"old word", "notes.doc", 10, "owner", false, valueIs(msgMaterialType)},
		{"empty", "notes.txt", 0, "owner", false, valueIs("The file is empty.")},
		{"too large", "big.pdf", MaxMaterialSize + 1, "owner", false, valueIs(MsgMaterialTooBig)},
		{"pdf", "a.pdf", 1, "owner", false, noErr},
		{"docx", "a.docx", 1, "owner", false, noErr},
		{"pptx", "a.pptx", 1, "owner", false, noErr},
		{"xlsx", "a.xlsx", 1, "owner", false, noErr},
		{"txt", "a.txt", 1, "owner", false, noErr},
		{"png", "a.png", 1, "owner", false, noErr},
		{"JPG upper case", "a.JPG", 1, "owner", false, noErr},
		{"jpeg", "a.jpeg", 1, "owner", false, noErr},
		{"unknown class", "a.txt", 1, "owner", true, valueIs(msgNoClass)},
		{"other teacher", "a.txt", 1, "other", false, isPermission},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, _, k, owner := newMaterialTest()
			by, classID := owner, k.ID
			if c.by == "other" {
				by = teacher()
			}
			if c.unknown {
				classID = uuid.New()
			}
			if _, err := up(s, context.Background(), by, classID, c.file, make([]byte, c.size)); !c.check(err) {
				t.Fatalf("err %v", err)
			}
		})
	}
}

// A file name is cleaned (no path, no quotes), a duplicate is numbered,
// and the stored type is the canonical extension.
func TestUploadNamesAndTypes(t *testing.T) {
	cases := []struct {
		name     string
		existing []string // uploaded first
		file     string
		wantName string
		wantType string
	}{
		{"path and quotes removed", nil, `C:\Users\me\..\Week 1 "notes".TXT`, "Week 1 notes.TXT", "txt"},
		{"duplicate numbered", []string{"Week 1 notes.TXT"}, "Week 1 notes.TXT", "Week 1 notes (2).TXT", "txt"},
		{"jpeg stored as jpg", nil, "photo.jpeg", "photo.jpeg", "jpg"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, _, k, owner := newMaterialTest()
			ctx := context.Background()
			for _, e := range c.existing {
				if _, err := up(s, ctx, owner, k.ID, e, []byte("x")); err != nil {
					t.Fatal(err)
				}
			}
			r, err := up(s, ctx, owner, k.ID, c.file, []byte("hello"))
			if err != nil || r.FileName != c.wantName || r.FileType != c.wantType || *r.UploadedBy != owner.ID {
				t.Fatalf("row %+v err %v", r, err)
			}
		})
	}
}

// PRD p.6: a class holds at most MaxClassMaterials bytes of files, and a
// refused row leaves no object behind.
func TestClassLimit(t *testing.T) {
	cases := []struct {
		name    string
		used    int64
		data    string
		wantErr bool
	}{
		{"exactly at the limit", MaxClassMaterials - 5, "12345", false},
		{"one byte past the limit", MaxClassMaterials - 5, "123456", true},
		{"full class", MaxClassMaterials, "1", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newMaterialWorld()
			w.mats.byID[uuid.New()] = &model.ClassMaterial{ClassID: w.class.ID, FileName: "big.pdf", SizeBytes: c.used, ObjectKey: "x"}
			_, err := up(w.svc, context.Background(), w.owner, w.class.ID, "a.txt", []byte(c.data))
			if c.wantErr {
				if !isValue(err, msgClassFull) || len(w.store.Keys()) != 0 {
					t.Fatalf("err %v, objects %v", err, w.store.Keys())
				}
				return
			}
			if err != nil || len(w.store.Keys()) != 1 {
				t.Fatalf("err %v, objects %v", err, w.store.Keys())
			}
		})
	}
}

// A long name is cut to 200 bytes on a character boundary, keeping its
// extension.
func TestCleanFileNameKeepsUTF8(t *testing.T) {
	cases := []struct {
		name, in, prefix, suffix string
	}{
		{"two-byte characters", strings.Repeat("é", 150) + ".pdf", "é", ".pdf"},
		{"three-byte characters", strings.Repeat("中", 100) + ".docx", "中", ".docx"},
		{"the cut falls inside a character", "a" + strings.Repeat("中", 100) + ".docx", "a中", "中.docx"},
		{"an ending too long to be an extension", strings.Repeat("a", 190) + "." + strings.Repeat("b", 30), "aaa", ".bbbbbbbbb"},
		{"short name kept", "notes.txt", "notes", ".txt"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := cleanFileName(c.in)
			if len(got) > 200 || !utf8.ValidString(got) || !strings.HasPrefix(got, c.prefix) || !strings.HasSuffix(got, c.suffix) {
				t.Fatalf("got %d bytes: %q", len(got), got)
			}
		})
	}
}

// D-010: the bytes go to object storage under materials/<class>/<id>, with
// the type's Content-Type, and come back on download to the owner only.
func TestUploadStoresTheObjectAndDownloadStreamsIt(t *testing.T) {
	cases := []struct {
		name, file, data, contentType string
	}{
		{"pdf", "notes.pdf", "%PDF-1.4", "application/pdf"},
		{"txt", "notes.txt", "hello", "text/plain"},
		{"png", "diagram.png", "png!", "image/png"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newMaterialWorld()
			ctx := context.Background()
			r, err := up(w.svc, ctx, w.owner, w.class.ID, c.file, []byte(c.data))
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
			if string(body) != c.data || obj.Size != int64(len(c.data)) ||
				!strings.HasPrefix(m.ContentType, c.contentType) || !strings.HasPrefix(obj.ContentType, c.contentType) {
				t.Fatalf("download: %q size %d, row type %q, object type %q", body, obj.Size, m.ContentType, obj.ContentType)
			}
			if _, _, err := w.svc.Open(ctx, teacher(), r.ID); !isPermission(err) {
				t.Fatalf("other teacher: %v", err)
			}
		})
	}
}

// A failed write must not leave a row; a missing object answers "Material
// not found." rather than a broken download.
func TestStorageFailures(t *testing.T) {
	cases := []struct {
		name string
		run  func(t *testing.T, w *materialTest)
	}{
		{"failed write leaves no row", func(t *testing.T, w *materialTest) {
			w.store.FailPut = errors.New("bucket down")
			if _, err := up(w.svc, context.Background(), w.owner, w.class.ID, "a.txt", []byte("1")); err == nil {
				t.Fatal("a failed write must fail the upload")
			}
			if len(w.mats.byID) != 0 {
				t.Fatal("a row was saved without its object")
			}
		}},
		{"missing object", func(t *testing.T, w *materialTest) {
			ctx := context.Background()
			r, _ := up(w.svc, ctx, w.owner, w.class.ID, "notes.txt", []byte("hi"))
			_ = w.store.Delete(ctx, w.store.Keys()[0])
			if _, _, err := w.svc.Open(ctx, w.owner, r.ID); !isValue(err, msgNoMaterial) {
				t.Fatalf("missing object: %v", err)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { c.run(t, newMaterialWorld()) })
	}
}

// Deleting a file removes its object; deleting a class removes its files'
// objects, and only its own (D-008: the class delete takes everything).
func TestDeleteRemovesObjects(t *testing.T) {
	cases := []struct {
		name  string
		class bool // delete the class rather than one file
	}{
		{"one file", false},
		{"whole class", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newMaterialWorld()
			ctx := context.Background()
			other := w.classes.add(&model.Class{OwnerID: w.owner.ID, Name: "Chemistry", StartDate: day("2026-12-01"), EndDate: day("2027-01-01")})
			gone, _ := up(w.svc, ctx, w.owner, w.class.ID, "a.txt", []byte("a"))
			var kept *repository.MaterialRow
			if c.class {
				_, _ = up(w.svc, ctx, w.owner, w.class.ID, "b.txt", []byte("b"))
				kept, _ = up(w.svc, ctx, w.owner, other.ID, "c.txt", []byte("c"))
				classes := NewClassService(w.classes, &fakeUsers{byID: map[uuid.UUID]*model.User{}}, &fakeEnrollments{})
				classes.AddFiles(w.svc)
				if err := classes.Delete(ctx, w.owner, w.class.ID); err != nil {
					t.Fatal(err)
				}
			} else {
				kept, _ = up(w.svc, ctx, w.owner, w.class.ID, "keep.txt", []byte("hi"))
				if err := w.svc.Delete(ctx, w.owner, gone.ID); err != nil {
					t.Fatal(err)
				}
			}
			want := "materials/" + kept.ClassID.String() + "/" + kept.ID.String()
			if keys := w.store.Keys(); len(keys) != 1 || keys[0] != want {
				t.Fatalf("keys after delete: %v, want [%s]", keys, want)
			}
		})
	}
}

// Who may list and download a class's files (PRD S-7, SS-5): its managers
// and its enrolled students, also once the class has ended; upload and
// delete stay with the managers.
func TestMaterialAccess(t *testing.T) {
	enrolled := &model.User{ID: uuid.New(), Role: model.RoleStudent, Status: model.StatusActive}
	stranger := &model.User{ID: uuid.New(), Role: model.RoleStudent, Status: model.StatusActive}
	cases := []struct {
		name   string
		user   func(w *materialTest) *model.User
		ended  bool
		read   bool
		notice string
	}{
		{"owner", func(w *materialTest) *model.User { return w.owner }, false, true, ""},
		{"admin", func(*materialTest) *model.User { return admin }, false, true, ""},
		{"enrolled student", func(*materialTest) *model.User { return enrolled }, false, true, ""},
		{"enrolled student, ended class", func(*materialTest) *model.User { return enrolled }, true, true, ""},
		{"student not enrolled", func(*materialTest) *model.User { return stranger }, false, false, msgNotEnrolled},
		{"other teacher", func(*materialTest) *model.User { return teacher() }, false, false, "You do not own this class."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newMaterialWorld()
			ctx := context.Background()
			w.enrolls.rows = append(w.enrolls.rows, model.Enrollment{ID: uuid.New(), StudentID: enrolled.ID, ClassID: w.class.ID})
			// Uploaded while open: an Ended class takes no new file from
			// its teacher (D-043 Q-g).
			r, err := up(w.svc, ctx, w.owner, w.class.ID, "notes.txt", []byte("hello"))
			if err != nil {
				t.Fatal(err)
			}
			if c.ended {
				w.class.StartDate, w.class.EndDate = day("2020-01-01"), day("2020-02-01")
			}
			u := c.user(w)
			rows, listErr := w.svc.List(ctx, u, w.class.ID)
			_, obj, openErr := w.svc.Open(ctx, u, r.ID)
			if obj != nil {
				obj.Body.Close()
			}
			if c.read {
				if listErr != nil || openErr != nil || len(rows) != 1 {
					t.Fatalf("list %v (%d rows), open %v", listErr, len(rows), openErr)
				}
			} else {
				for _, err := range []error{listErr, openErr} {
					pe, ok := IsPermissionError(err)
					if !ok || pe.Msg != c.notice {
						t.Fatalf("got %v, want permission %q", err, c.notice)
					}
				}
			}
			if u.Role == model.RoleStudent {
				if _, err := up(w.svc, ctx, u, w.class.ID, "mine.txt", []byte("x")); !isPermission(err) {
					t.Fatalf("student upload: %v", err)
				}
				if err := w.svc.Delete(ctx, u, r.ID); !isPermission(err) {
					t.Fatalf("student delete: %v", err)
				}
			}
		})
	}
}
