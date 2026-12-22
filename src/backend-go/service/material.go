package service

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/storage"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// MaterialService is a class's files (PRD p.7, T-10, T-11): upload,
// download, delete. Download only: the tutor does not read them and there
// is no indexing in this release. The bytes live in object storage
// (D-010); a row is written only after its object is stored. The class's
// managers upload and delete; its enrolled students list and download
// (PRD S-7, SS-5; WP-9).
type MaterialService struct {
	events.Hook
	materials   repository.MaterialRepository
	classes     repository.ClassRepository
	enrollments repository.EnrollmentRepository
	store       storage.Store
	now         func() time.Time
}

const (
	// MaxMaterialSize is the largest file accepted, 25 MB.
	MaxMaterialSize = 25 << 20
	// MaxClassMaterials is the most a class's files may take, 500 MB.
	MaxClassMaterials = 500 << 20

	MsgMaterialTooBig = "Files must be 25 MB or smaller."
	msgMaterialType   = "Files must be PDF, DOCX, PPTX, XLSX, TXT, PNG or JPG."
	msgClassFull      = "This class has reached its 500 MB limit."
	msgNoMaterial     = "Material not found."
	msgNotEnrolled    = "You are not enrolled in this class."
)

// MaterialTypes are the accepted extensions (PRD: PDF, DOCX, PPTX, XLSX,
// TXT, PNG, JPG). jpeg is the same JPG.
var MaterialTypes = map[string]bool{
	"pdf": true, "docx": true, "pptx": true, "xlsx": true, "txt": true, "png": true, "jpg": true, "jpeg": true,
}

// MaterialMIME is the Content-Type stored with, and sent back for, each
// accepted type.
var MaterialMIME = map[string]string{
	"pdf":  "application/pdf",
	"docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	"pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	"xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	"txt":  "text/plain; charset=utf-8",
	"png":  "image/png",
	"jpg":  "image/jpeg",
}

func NewMaterialService(materials repository.MaterialRepository, classes repository.ClassRepository,
	enrollments repository.EnrollmentRepository, store storage.Store) *MaterialService {
	return &MaterialService{materials: materials, classes: classes, enrollments: enrollments, store: store, now: utils.Now}
}

// materialKey is where a material's bytes are stored.
func materialKey(classID, id uuid.UUID) string {
	return "materials/" + classID.String() + "/" + id.String()
}

// MaterialType is the lower-case extension of a file name.
func MaterialType(name string) string {
	return strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
}

// cleanFileName keeps the last path element of an uploaded name, at most
// 200 bytes (room for a " (n)" suffix in the 255-byte column), so a name
// cannot carry a path into a download header.
func cleanFileName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '"' {
			return -1
		}
		return r
	}, strings.TrimSpace(name))
	const max = 200
	if len(name) > max {
		ext := filepath.Ext(name)
		if len(ext) > 16 {
			ext = ""
		}
		base := name[:max-len(ext)]
		for !utf8.ValidString(base) {
			base = base[:len(base)-1]
		}
		name = base + ext
	}
	return name
}

// class is a class the user manages.
func (s *MaterialService) class(ctx context.Context, user *model.User, id uuid.UUID) (*model.Class, error) {
	c, err := s.classes.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, valueErr(msgNoClass)
	}
	if !user.Manages(c) {
		return nil, permissionErr("You do not own this class.")
	}
	return c, nil
}

// readable checks the user may read the class's files: a manager, or a
// student enrolled in it, whatever the class's state (an ended class keeps
// its files readable).
func (s *MaterialService) readable(ctx context.Context, user *model.User, id uuid.UUID) error {
	c, err := s.classes.Get(ctx, id)
	if err != nil {
		return err
	}
	if c == nil {
		return valueErr(msgNoClass)
	}
	if user.Manages(c) {
		return nil
	}
	if user.Role != model.RoleStudent {
		return permissionErr("You do not own this class.")
	}
	e, err := s.enrollments.Find(ctx, user.ID, c.ID)
	if err != nil {
		return err
	}
	if e == nil {
		return permissionErr(msgNotEnrolled)
	}
	return nil
}

func (s *MaterialService) List(ctx context.Context, user *model.User, classID uuid.UUID) ([]repository.MaterialRow, error) {
	if err := s.readable(ctx, user, classID); err != nil {
		return nil, err
	}
	return s.materials.List(ctx, classID)
}

// Upload stores one file of size bytes read from body. A name already in
// the class gets a numbered suffix. The object is written first; if the
// row is then refused (class full, class gone) the object is removed.
func (s *MaterialService) Upload(ctx context.Context, user *model.User, classID uuid.UUID, name string,
	size int64, body io.Reader) (*repository.MaterialRow, error) {
	c, err := s.class(ctx, user, classID)
	if err != nil {
		return nil, err
	}
	if err := checkEditable(user, c, s.now()); err != nil {
		return nil, err
	}
	name = cleanFileName(name)
	ext := MaterialType(name)
	switch {
	case name == "" || ext == "" || !MaterialTypes[ext]:
		return nil, valueErr(msgMaterialType)
	case size <= 0:
		return nil, valueErr("The file is empty.")
	case size > MaxMaterialSize:
		return nil, valueErr(MsgMaterialTooBig)
	}
	if ext == "jpeg" {
		ext = "jpg"
	}
	now := s.now()
	by := user.ID
	id := uuid.New()
	m := &model.ClassMaterial{ID: id, ClassID: classID, FileName: name, FileType: ext, SizeBytes: size,
		ObjectKey: materialKey(classID, id), ContentType: MaterialMIME[ext], UploadedBy: &by, CreatedAt: now, UpdatedAt: now}
	if err := s.store.Put(ctx, m.ObjectKey, io.LimitReader(body, size), size, m.ContentType); err != nil {
		return nil, err
	}
	err = s.materials.Create(ctx, m, MaxClassMaterials)
	if err != nil {
		s.RemoveObjects(ctx, []string{m.ObjectKey})
	}
	switch {
	case errors.Is(err, repository.ErrClassFull):
		return nil, valueErr(msgClassFull)
	case errors.Is(err, repository.ErrNotFound):
		return nil, valueErr(msgNoClass)
	case err != nil:
		return nil, err
	}
	s.fileEvent(ctx, events.MaterialUploaded, m)
	return s.row(ctx, m.ID)
}

// fileEvent records an upload or download: the file's type and size
// bucket, never its name.
func (s *MaterialService) fileEvent(ctx context.Context, name string, m *model.ClassMaterial) {
	s.Emit(ctx, events.Event{Name: name, ClassID: events.ID(m.ClassID),
		Properties: events.Props{"file_type": m.FileType, "size_bucket": events.SizeBucket(m.SizeBytes)}})
}

func (s *MaterialService) row(ctx context.Context, id uuid.UUID) (*repository.MaterialRow, error) {
	r, err := s.materials.Row(ctx, id)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, valueErr(msgNoMaterial)
	}
	return r, nil
}

// owned is a material of a class the user manages.
func (s *MaterialService) owned(ctx context.Context, user *model.User, id uuid.UUID) (*repository.MaterialRow, error) {
	r, err := s.row(ctx, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.class(ctx, user, r.ClassID); err != nil {
		return nil, err
	}
	return r, nil
}

func (s *MaterialService) file(ctx context.Context, user *model.User, id uuid.UUID) (*model.ClassMaterial, error) {
	if _, err := s.owned(ctx, user, id); err != nil {
		return nil, err
	}
	m, err := s.materials.File(ctx, id)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, valueErr(msgNoMaterial)
	}
	return m, nil
}

// Open is a material with its bytes opened for a download; the caller
// closes the object's Body. A row whose object is missing answers like a
// missing material, and is logged: it means the bucket lost a file.
func (s *MaterialService) Open(ctx context.Context, user *model.User, id uuid.UUID) (*model.ClassMaterial, *storage.Object, error) {
	r, err := s.row(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if err := s.readable(ctx, user, r.ClassID); err != nil {
		return nil, nil, err
	}
	m, err := s.materials.File(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if m == nil {
		return nil, nil, valueErr(msgNoMaterial)
	}
	obj, err := s.store.Get(ctx, m.ObjectKey)
	if errors.Is(err, storage.ErrNotFound) {
		log.Error().Str("material_id", id.String()).Str("key", m.ObjectKey).Msg("material.object_missing")
		return nil, nil, valueErr(msgNoMaterial)
	}
	if err != nil {
		return nil, nil, err
	}
	s.fileEvent(ctx, events.MaterialDownloaded, m)
	return m, obj, nil
}

// Delete removes the row, then its object.
func (s *MaterialService) Delete(ctx context.Context, user *model.User, id uuid.UUID) error {
	m, err := s.file(ctx, user, id)
	if err != nil {
		return err
	}
	c, err := s.class(ctx, user, m.ClassID)
	if err != nil {
		return err
	}
	if err := checkEditable(user, c, s.now()); err != nil {
		return err
	}
	ok, err := s.materials.Delete(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return valueErr(msgNoMaterial)
	}
	s.RemoveObjects(ctx, []string{m.ObjectKey})
	return nil
}

// ObjectKeys are the stored objects of a class's files (ClassFiles).
func (s *MaterialService) ObjectKeys(ctx context.Context, classID uuid.UUID) ([]string, error) {
	return s.materials.ObjectKeys(ctx, classID)
}

// RemoveObjects deletes objects whose rows are already gone. It runs after
// the database change has committed, so a failure cannot be reported to
// the user any more: it is logged, and the object stays as an orphan.
func (s *MaterialService) RemoveObjects(ctx context.Context, keys []string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	for _, k := range keys {
		if err := s.store.Delete(ctx, k); err != nil {
			log.Error().Err(err).Str("key", k).Msg("storage.delete_failed")
		}
	}
}
