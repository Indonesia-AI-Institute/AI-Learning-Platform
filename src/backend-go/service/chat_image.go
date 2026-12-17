package service

import (
	"bufio"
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

const (
	// MaxChatImageSize is the largest image a student may attach, 5 MB
	// (PRD p.24 "Images from students").
	MaxChatImageSize = 5 << 20

	MsgChatImageSize  = "Images must be 5 MB or smaller."
	MsgChatImageType  = "Images must be PNG or JPG."
	MsgNoChatImages   = "This tutor does not accept images."
	MsgChatImagesUsed = "An image is missing or was already sent. Attach it again."
)

// IsChatImageRefusal reports a send or upload refused for its images, a
// 400 rather than a missing chat.
func IsChatImageRefusal(err error) bool {
	ve, ok := IsValueError(err)
	if !ok {
		return false
	}
	switch ve.Msg {
	case MsgChatImageSize, MsgChatImageType, MsgNoChatImages, MsgChatImagesUsed:
		return true
	}
	return false
}

// ChatImageService is the images students attach to chat messages (PRD
// p.24, D-031 Q-1): only while the Chat model accepts images, PNG or JPG
// up to 5 MB, uploaded before the send and attached by it. The bytes live
// in object storage (D-010).
type ChatImageService struct {
	images     repository.ChatImageRepository
	sessions   *SessionService
	store      storage.Store
	multimodal func(context.Context) bool
	now        func() time.Time
}

func NewChatImageService(images repository.ChatImageRepository, sessions *SessionService, store storage.Store,
	multimodal func(context.Context) bool) *ChatImageService {
	return &ChatImageService{images: images, sessions: sessions, store: store, multimodal: multimodal, now: utils.Now}
}

// ChatImageURL is where the web app loads a chat image, under the API
// prefix.
func ChatImageURL(id uuid.UUID) string { return "/chat-images/" + id.String() }

// ImageURLs turns ByMessage's IDs into URLs.
func ImageURLs(byMessage map[uuid.UUID][]uuid.UUID) map[uuid.UUID][]string {
	out := make(map[uuid.UUID][]string, len(byMessage))
	for msg, ids := range byMessage {
		for _, id := range ids {
			out[msg] = append(out[msg], ChatImageURL(id))
		}
	}
	return out
}

func chatImageKey(classID, sessionID, id uuid.UUID) string {
	return "chat-images/" + classID.String() + "/" + sessionID.String() + "/" + id.String()
}

// Accepts reports whether the Chat model takes images now (Admin
// Settings "Accepts images", D-027).
func (s *ChatImageService) Accepts(ctx context.Context) bool {
	return s.multimodal != nil && s.multimodal(ctx)
}

// Upload stores an image for the student's own chat while it takes
// messages and the Chat model accepts images. It has no message until a
// send uses it.
func (s *ChatImageService) Upload(ctx context.Context, user *model.User, sessionID uuid.UUID, size int64, body io.Reader) (*model.ChatImage, error) {
	sess, err := s.sessions.Detail(ctx, user, sessionID)
	if err != nil {
		return nil, err
	}
	if err := s.sessions.CanSend(ctx, user, sess); err != nil {
		return nil, err
	}
	if !s.Accepts(ctx) {
		return nil, valueErr(MsgNoChatImages)
	}
	if size <= 0 || size > MaxChatImageSize {
		return nil, valueErr(MsgChatImageSize)
	}
	br := bufio.NewReaderSize(body, 512)
	head, _ := br.Peek(12)
	ct := sniffImage(head)
	if ct != "image/png" && ct != "image/jpeg" {
		return nil, valueErr(MsgChatImageType)
	}
	task, err := s.sessions.tasks.Get(ctx, sess.TaskID)
	if err != nil {
		return nil, err
	}
	if task == nil {
		return nil, valueErr(msgNoTask)
	}
	now := s.now()
	img := &model.ChatImage{ID: uuid.New(), ClassID: task.ClassID, SessionID: sess.ID, ContentType: ct,
		SizeBytes: size, CreatedAt: now, UpdatedAt: now}
	img.ObjectKey = chatImageKey(task.ClassID, sess.ID, img.ID)
	if err := s.store.Put(ctx, img.ObjectKey, io.LimitReader(br, size), size, ct); err != nil {
		return nil, err
	}
	if err := s.images.Create(ctx, img); err != nil {
		s.RemoveObjects(ctx, []string{img.ObjectKey})
		return nil, err
	}
	return img, nil
}

// Open is an image with its bytes, for whoever may read its chat: the
// chat's student, the class's managers and admins. Anyone else, and a
// missing object, get "Image not found." (the caller answers 404).
func (s *ChatImageService) Open(ctx context.Context, user *model.User, id uuid.UUID) (*model.ChatImage, *storage.Object, error) {
	img, err := s.images.Get(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if img == nil {
		return nil, nil, valueErr(msgNoImage)
	}
	if _, err := s.sessions.Detail(ctx, user, img.SessionID); err != nil {
		if _, denied := IsPermissionError(err); denied {
			return nil, nil, valueErr(msgNoImage)
		}
		return nil, nil, err
	}
	obj, err := s.store.Get(ctx, img.ObjectKey)
	if errors.Is(err, storage.ErrNotFound) {
		log.Error().Str("image_id", id.String()).Str("key", img.ObjectKey).Msg("chat_image.object_missing")
		return nil, nil, valueErr(msgNoImage)
	}
	if err != nil {
		return nil, nil, err
	}
	return img, obj, nil
}

func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	seen := map[uuid.UUID]bool{}
	var out []uuid.UUID
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// Check refuses a send whose images are not all this chat's unattached
// uploads, or that carries images the Chat model cannot take.
func (s *ChatImageService) Check(ctx context.Context, sessionID uuid.UUID, ids []uuid.UUID) error {
	ids = uniqueIDs(ids)
	if len(ids) == 0 {
		return nil
	}
	if !s.Accepts(ctx) {
		return valueErr(MsgNoChatImages)
	}
	n, err := s.images.Unattached(ctx, sessionID, ids)
	if err != nil {
		return err
	}
	if int(n) != len(ids) {
		return valueErr(MsgChatImagesUsed)
	}
	return nil
}

// Attach gives the images to the stored message. Check ran first; one
// that a concurrent send took is logged and left out.
func (s *ChatImageService) Attach(ctx context.Context, sessionID, messageID uuid.UUID, ids []uuid.UUID) error {
	ids = uniqueIDs(ids)
	n, err := s.images.Attach(ctx, sessionID, messageID, ids)
	if err != nil {
		return err
	}
	if int(n) != len(ids) {
		log.Warn().Str("message_id", messageID.String()).Int64("attached", n).Int("asked", len(ids)).Msg("chat_image.attach_short")
	}
	return nil
}

// ByMessage is the IDs of each message's images in the chat, in order.
func (s *ChatImageService) ByMessage(ctx context.Context, sessionID uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	rows, err := s.images.BySession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID][]uuid.UUID{}
	for _, r := range rows {
		out[*r.MessageID] = append(out[*r.MessageID], r.ID)
	}
	return out, nil
}

// Load reads images for the tutor, in order. A missing one is skipped and
// logged: the message goes on without it.
func (s *ChatImageService) Load(ctx context.Context, ids []uuid.UUID) []TutorImage {
	var out []TutorImage
	for _, id := range ids {
		img, err := s.images.Get(ctx, id)
		if err != nil || img == nil {
			log.Error().Err(err).Str("image_id", id.String()).Msg("chat_image.load_failed")
			continue
		}
		obj, err := s.store.Get(ctx, img.ObjectKey)
		if err != nil {
			log.Error().Err(err).Str("image_id", id.String()).Msg("chat_image.load_failed")
			continue
		}
		data, err := io.ReadAll(io.LimitReader(obj.Body, MaxChatImageSize+1))
		obj.Body.Close()
		if err != nil {
			log.Error().Err(err).Str("image_id", id.String()).Msg("chat_image.load_failed")
			continue
		}
		out = append(out, TutorImage{ContentType: img.ContentType, Data: data})
	}
	return out
}

// ObjectKeys are a class's chat image objects (ClassFiles).
func (s *ChatImageService) ObjectKeys(ctx context.Context, classID uuid.UUID) ([]string, error) {
	return s.images.ObjectKeysByClass(ctx, classID)
}

// TaskObjectKeys are the chat image objects of a task's chats, read
// before the task is deleted (the rows go with it).
func (s *ChatImageService) TaskObjectKeys(ctx context.Context, taskID uuid.UUID) ([]string, error) {
	return s.images.ObjectKeysByTask(ctx, taskID)
}

// RemoveObjects deletes objects whose rows are gone; failures are logged
// (see MaterialService.RemoveObjects).
func (s *ChatImageService) RemoveObjects(ctx context.Context, keys []string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	for _, k := range keys {
		if err := s.store.Delete(ctx, k); err != nil {
			log.Error().Err(err).Str("key", k).Msg("storage.delete_failed")
		}
	}
}

// Sweep deletes images no message used within UnattachedImageTTL: uploaded
// and then removed from the composer, or a page closed before sending.
func (s *ChatImageService) Sweep(ctx context.Context) (int, error) {
	keys, err := s.images.DeleteUnattached(ctx, s.now().Add(-UnattachedImageTTL))
	if err != nil {
		return 0, err
	}
	s.RemoveObjects(ctx, keys)
	return len(keys), nil
}
