package service

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/storage"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// UnattachedImageTTL is how long an image may wait for a task to use it
// before the sweep deletes it (D-012).
const UnattachedImageTTL = 24 * time.Hour

const msgNoImage = "Image not found."

// TaskImageService is the images in task instructions (PRD p.7, D-009):
// upload while the editor is open, show to whoever may read the task,
// attach on save, and clean up.
type TaskImageService struct {
	images      repository.TaskImageRepository
	classes     repository.ClassRepository
	enrollments repository.EnrollmentRepository
	store       storage.Store
	now         func() time.Time
}

func NewTaskImageService(images repository.TaskImageRepository, classes repository.ClassRepository,
	enrollments repository.EnrollmentRepository, store storage.Store) *TaskImageService {
	return &TaskImageService{images: images, classes: classes, enrollments: enrollments, store: store, now: utils.Now}
}

func taskImageKey(classID, id uuid.UUID) string {
	return "task-images/" + classID.String() + "/" + id.String()
}

// sniffImage is the type from the file's first bytes, never its name.
func sniffImage(head []byte) string {
	switch {
	case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg"
	case len(head) >= 12 && bytes.Equal(head[0:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WEBP")):
		return "image/webp"
	}
	return ""
}

// Upload stores an image for a class the user manages. It has no task
// until a save uses it.
func (s *TaskImageService) Upload(ctx context.Context, user *model.User, classID uuid.UUID, size int64, body io.Reader) (*model.TaskImage, error) {
	c, err := s.classes.Get(ctx, classID)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, valueErr(msgNoClass)
	}
	if !user.Manages(c) {
		return nil, permissionErr("You do not own this class.")
	}
	if err := checkEditable(user, c, s.now()); err != nil {
		return nil, err
	}
	if size > MaxTaskImageSize {
		return nil, valueErr(MsgImageSize)
	}
	if size <= 0 {
		return nil, valueErr(MsgTaskImage)
	}
	br := bufio.NewReaderSize(body, 512)
	head, _ := br.Peek(12)
	ct := sniffImage(head)
	if ct == "" {
		return nil, valueErr(MsgTaskImage)
	}
	now := s.now()
	by := user.ID
	img := &model.TaskImage{ID: uuid.New(), ClassID: classID, ContentType: ct, SizeBytes: size,
		UploadedBy: &by, CreatedAt: now, UpdatedAt: now}
	img.ObjectKey = taskImageKey(classID, img.ID)
	if err := s.store.Put(ctx, img.ObjectKey, io.LimitReader(br, size), size, ct); err != nil {
		return nil, err
	}
	if err := s.images.Create(ctx, img); err != nil {
		s.RemoveObjects(ctx, []string{img.ObjectKey})
		return nil, err
	}
	return img, nil
}

// Open is an image with its bytes, for whoever may read its class's
// tasks: an admin, the owner, or an enrolled student. Anyone else, and a
// missing object, get "Image not found." (the caller answers 404).
func (s *TaskImageService) Open(ctx context.Context, user *model.User, id uuid.UUID) (*model.TaskImage, *storage.Object, error) {
	img, err := s.images.Get(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if img == nil {
		return nil, nil, valueErr(msgNoImage)
	}
	c, err := s.classes.Get(ctx, img.ClassID)
	if err != nil {
		return nil, nil, err
	}
	if c == nil {
		return nil, nil, valueErr(msgNoImage)
	}
	if !user.Manages(c) {
		if user.Role != model.RoleStudent {
			return nil, nil, valueErr(msgNoImage)
		}
		e, err := s.enrollments.Find(ctx, user.ID, c.ID)
		if err != nil {
			return nil, nil, err
		}
		if e == nil {
			return nil, nil, valueErr(msgNoImage)
		}
	}
	obj, err := s.store.Get(ctx, img.ObjectKey)
	if errors.Is(err, storage.ErrNotFound) {
		log.Error().Str("image_id", id.String()).Str("key", img.ObjectKey).Msg("task_image.object_missing")
		return nil, nil, valueErr(msgNoImage)
	}
	if err != nil {
		return nil, nil, err
	}
	return img, obj, nil
}

// Clean sanitises a task's instructions, keeping only images of this
// class that are unattached or already this task's (taskID nil for a new
// task). It returns the HTML and the images it uses.
func (s *TaskImageService) Clean(ctx context.Context, classID uuid.UUID, taskID *uuid.UUID, raw string) (string, []uuid.UUID, error) {
	var candidates []uuid.UUID
	for _, m := range imageSrcAnywhere.FindAllStringSubmatch(raw, -1) {
		if id, err := uuid.Parse(m[1]); err == nil {
			candidates = append(candidates, id)
		}
	}
	usable, err := s.images.Usable(ctx, classID, taskID, candidates)
	if err != nil {
		return "", nil, err
	}
	return CleanInstructions(raw, func(id uuid.UUID) bool { return usable[id] })
}

// Attach makes ids the task's images and deletes the ones it no longer
// uses, rows then objects.
func (s *TaskImageService) Attach(ctx context.Context, taskID uuid.UUID, ids []uuid.UUID) error {
	removed, err := s.images.Sync(ctx, taskID, ids)
	if err != nil {
		return err
	}
	s.RemoveObjects(ctx, removed)
	return nil
}

// TaskObjectKeys are a task's image objects, read before the task is
// deleted (the rows go with it).
func (s *TaskImageService) TaskObjectKeys(ctx context.Context, taskID uuid.UUID) ([]string, error) {
	return s.images.ObjectKeysByTask(ctx, taskID)
}

// ObjectKeys are a class's image objects (ClassFiles).
func (s *TaskImageService) ObjectKeys(ctx context.Context, classID uuid.UUID) ([]string, error) {
	return s.images.ObjectKeysByClass(ctx, classID)
}

// RemoveObjects deletes objects whose rows are gone; failures are logged
// (see MaterialService.RemoveObjects).
func (s *TaskImageService) RemoveObjects(ctx context.Context, keys []string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	for _, k := range keys {
		if err := s.store.Delete(ctx, k); err != nil {
			log.Error().Err(err).Str("key", k).Msg("storage.delete_failed")
		}
	}
}

// Sweep deletes images no task used within UnattachedImageTTL: uploaded
// in an editor that was closed without saving (D-012).
func (s *TaskImageService) Sweep(ctx context.Context) (int, error) {
	keys, err := s.images.DeleteUnattached(ctx, s.now().Add(-UnattachedImageTTL))
	if err != nil {
		return 0, err
	}
	s.RemoveObjects(ctx, keys)
	return len(keys), nil
}

// TutorImage is an image sent to a multimodal model.
type TutorImage struct {
	ContentType string
	Data        []byte
}

// Load reads images for the tutor, in order. A missing one is skipped and
// logged: the chat goes on with the text form, which still names it.
func (s *TaskImageService) Load(ctx context.Context, ids []uuid.UUID) []TutorImage {
	var out []TutorImage
	for _, id := range ids {
		img, err := s.images.Get(ctx, id)
		if err != nil || img == nil {
			log.Error().Err(err).Str("image_id", id.String()).Msg("task_image.load_failed")
			continue
		}
		obj, err := s.store.Get(ctx, img.ObjectKey)
		if err != nil {
			log.Error().Err(err).Str("image_id", id.String()).Msg("task_image.load_failed")
			continue
		}
		data, err := io.ReadAll(io.LimitReader(obj.Body, MaxTaskImageSize+1))
		obj.Body.Close()
		if err != nil {
			log.Error().Err(err).Str("image_id", id.String()).Msg("task_image.load_failed")
			continue
		}
		out = append(out, TutorImage{ContentType: img.ContentType, Data: data})
	}
	return out
}

// ImageSweepers runs every editor-image sweep (task and literacy images)
// as one scheduled job, summing what they deleted.
type ImageSweepers []interface {
	Sweep(ctx context.Context) (int, error)
}

func (s ImageSweepers) Sweep(ctx context.Context) (int, error) {
	total := 0
	var errs []error
	for _, sw := range s {
		n, err := sw.Sweep(ctx)
		total += n
		errs = append(errs, err)
	}
	return total, errors.Join(errs...)
}
