package service

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/storage"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// The literacy question bank (PRD A-7, data p.7: questions with rubrics and
// maximum scores; D-026). Only an admin authors it (route access). Every
// student answers every live question (D-026 Q-2), and an attempt keeps a
// snapshot of each question from its start, so edits and deletes apply to
// tests started afterwards only (Go CLAUDE.md rule 11).
const (
	// QuestionOptions is how many answer options a multiple-choice
	// question has (the design's A–D).
	QuestionOptions   = 4
	MaxOptionLen      = 300
	MaxRubricLen      = 2000
	MinTitleLen       = 3
	MaxTitleLen       = 120
	MaxQuestionPoints = 100

	MsgQuestionTitle    = "Add a title so you can find this question in the bank."
	MsgQuestionTitleLen = "The title must be 3 to 120 characters."
	MsgQuestionPoints   = "Points must be a whole number from 1 to 100."
	MsgQuestionOptions  = "Fill in all four options."
	MsgOptionLen        = "An option can be at most 300 characters."
	MsgQuestionCorrect  = "Choose the correct answer."
	MsgQuestionRubric   = "Write a grading prompt so the AI can grade fairly."
	MsgRubricLen        = "The grading prompt can be at most 2,000 characters."
	MsgQuestionType     = "The question type cannot be changed."
	MsgNoQuestion       = "Question not found."
	MsgLiteracyImage    = MsgTaskImage
)

// questionInputMsgs are the refusals of what an admin wrote (422); any
// other value error is a missing question or image (404).
var questionInputMsgs = map[string]bool{
	MsgQuestionTitle: true, MsgQuestionTitleLen: true, MsgQuestionPoints: true, MsgQuestionOptions: true,
	MsgOptionLen: true, MsgQuestionCorrect: true, MsgQuestionRubric: true, MsgRubricLen: true,
	MsgQuestionType: true, MsgNoQuestionText: true, MsgImageAlt: true, MsgQuestionImages: true,
	MsgLiteracyImage: true, MsgImageSize: true,
}

// IsQuestionInputError reports whether msg refuses the admin's input.
func IsQuestionInputError(msg string) bool { return questionInputMsgs[msg] }

// QuestionInput is a question as the editor sends it.
type QuestionInput struct {
	Title        string
	Type         string
	Prompt       string
	Options      []string
	CorrectIndex *int
	Rubric       *string
	MaxScore     int
}

// LiteracyBankService authors the question bank and its images.
type LiteracyBankService struct {
	repo  repository.LiteracyBankRepository
	store storage.Store
	now   func() time.Time
}

func NewLiteracyBankService(repo repository.LiteracyBankRepository, store storage.Store) *LiteracyBankService {
	return &LiteracyBankService{repo: repo, store: store, now: utils.Now}
}

// checkQuestion applies the field rules to in (text is cleaned apart).
// It returns the trimmed fields to store.
func checkQuestion(in QuestionInput) (title string, options *string, correct *int, rubric *string, err error) {
	title = strings.TrimSpace(in.Title)
	switch n := utf8.RuneCountInString(title); {
	case n == 0:
		return "", nil, nil, nil, valueErr(MsgQuestionTitle)
	case n < MinTitleLen || n > MaxTitleLen:
		return "", nil, nil, nil, valueErr(MsgQuestionTitleLen)
	}
	if in.MaxScore < 1 || in.MaxScore > MaxQuestionPoints {
		return "", nil, nil, nil, valueErr(MsgQuestionPoints)
	}
	if in.Type == model.LiteracyMCQ {
		if len(in.Options) != QuestionOptions {
			return "", nil, nil, nil, valueErr(MsgQuestionOptions)
		}
		opts := make([]string, QuestionOptions)
		for i, o := range in.Options {
			o = strings.TrimSpace(o)
			if o == "" {
				return "", nil, nil, nil, valueErr(MsgQuestionOptions)
			}
			if utf8.RuneCountInString(o) > MaxOptionLen {
				return "", nil, nil, nil, valueErr(MsgOptionLen)
			}
			opts[i] = o
		}
		if in.CorrectIndex == nil || *in.CorrectIndex < 0 || *in.CorrectIndex >= QuestionOptions {
			return "", nil, nil, nil, valueErr(MsgQuestionCorrect)
		}
		raw, _ := json.Marshal(opts)
		s, c := string(raw), *in.CorrectIndex
		return title, &s, &c, nil, nil
	}
	r := ""
	if in.Rubric != nil {
		r = strings.TrimSpace(*in.Rubric)
	}
	if r == "" {
		return "", nil, nil, nil, valueErr(MsgQuestionRubric)
	}
	if utf8.RuneCountInString(r) > MaxRubricLen {
		return "", nil, nil, nil, valueErr(MsgRubricLen)
	}
	return title, nil, nil, &r, nil
}

// cleanText sanitises the question's text, keeping only images that are
// unattached or already this question's (nil for a new one).
func (s *LiteracyBankService) cleanText(ctx context.Context, questionID *uuid.UUID, raw string) (string, []uuid.UUID, error) {
	usable, err := s.repo.UsableImages(ctx, questionID, questionImageIDs(raw))
	if err != nil {
		return "", nil, err
	}
	return CleanQuestion(raw, func(id uuid.UUID) bool { return usable[id] })
}

// LiteracyBank is one page of the bank with the live counts by type.
type LiteracyBank struct {
	Items      []repository.LiteracyQuestionRow
	Total      int64
	MCQCount   int64
	EssayCount int64
}

func (s *LiteracyBankService) List(ctx context.Context, f repository.LiteracyQuestionFilter) (*LiteracyBank, error) {
	rows, total, err := s.repo.ListQuestions(ctx, f)
	if err != nil {
		return nil, err
	}
	mcq, essay, err := s.repo.CountQuestions(ctx)
	if err != nil {
		return nil, err
	}
	return &LiteracyBank{Items: rows, Total: total, MCQCount: mcq, EssayCount: essay}, nil
}

func (s *LiteracyBankService) Get(ctx context.Context, id uuid.UUID) (*model.LiteracyQuestion, error) {
	q, err := s.repo.GetQuestion(ctx, id)
	if err != nil {
		return nil, err
	}
	if q == nil {
		return nil, valueErr(MsgNoQuestion)
	}
	return q, nil
}

func (s *LiteracyBankService) Create(ctx context.Context, admin *model.User, in QuestionInput) (*model.LiteracyQuestion, error) {
	title, options, correct, rubric, err := checkQuestion(in)
	if err != nil {
		return nil, err
	}
	text, images, err := s.cleanText(ctx, nil, in.Prompt)
	if err != nil {
		return nil, err
	}
	now := s.now()
	by := admin.ID
	q := &model.LiteracyQuestion{ID: uuid.New(), Title: title, Type: in.Type, Prompt: text, Options: options,
		CorrectIndex: correct, Rubric: rubric, MaxScore: in.MaxScore, CreatedBy: &by, CreatedAt: now, UpdatedAt: now}
	if err := s.repo.SaveQuestion(ctx, q, true, images); err != nil {
		return nil, err
	}
	return q, nil
}

// Update changes a live question for tests started from now; its type
// stays what it was.
func (s *LiteracyBankService) Update(ctx context.Context, id uuid.UUID, in QuestionInput) (*model.LiteracyQuestion, error) {
	q, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.Type != q.Type {
		return nil, valueErr(MsgQuestionType)
	}
	title, options, correct, rubric, err := checkQuestion(in)
	if err != nil {
		return nil, err
	}
	text, images, err := s.cleanText(ctx, &q.ID, in.Prompt)
	if err != nil {
		return nil, err
	}
	q.Title, q.Prompt, q.Options, q.CorrectIndex, q.Rubric, q.MaxScore = title, text, options, correct, rubric, in.MaxScore
	q.UpdatedAt = s.now()
	if err := s.repo.SaveQuestion(ctx, q, false, images); err != nil {
		return nil, err
	}
	return q, nil
}

// Delete takes a question out of the bank. Attempts keep their snapshot;
// with no live question left the gate stops holding (D-020 Q-2).
func (s *LiteracyBankService) Delete(ctx context.Context, id uuid.UUID) error {
	ok, err := s.repo.DeleteQuestion(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return valueErr(MsgNoQuestion)
	}
	return nil
}

func literacyImageKey(id uuid.UUID) string { return "literacy-images/" + id.String() }

// UploadImage stores an image for a question being edited. It has no
// question until a save uses it.
func (s *LiteracyBankService) UploadImage(ctx context.Context, admin *model.User, size int64, body io.Reader) (*model.LiteracyImage, error) {
	if size > MaxTaskImageSize {
		return nil, valueErr(MsgImageSize)
	}
	if size <= 0 {
		return nil, valueErr(MsgLiteracyImage)
	}
	br := bufio.NewReaderSize(body, 512)
	head, _ := br.Peek(12)
	ct := sniffImage(head)
	if ct == "" {
		return nil, valueErr(MsgLiteracyImage)
	}
	now := s.now()
	by := admin.ID
	img := &model.LiteracyImage{ID: uuid.New(), ContentType: ct, SizeBytes: size, UploadedBy: &by,
		CreatedAt: now, UpdatedAt: now}
	img.ObjectKey = literacyImageKey(img.ID)
	if err := s.store.Put(ctx, img.ObjectKey, io.LimitReader(br, size), size, ct); err != nil {
		return nil, err
	}
	if err := s.repo.CreateImage(ctx, img); err != nil {
		s.removeObjects(ctx, []string{img.ObjectKey})
		return nil, err
	}
	return img, nil
}

// OpenImage is an image with its bytes. Any signed-in user may load one:
// it shows in a student's test, a grader's attempt page and the bank.
func (s *LiteracyBankService) OpenImage(ctx context.Context, id uuid.UUID) (*model.LiteracyImage, *storage.Object, error) {
	img, err := s.repo.GetImage(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if img == nil {
		return nil, nil, valueErr(msgNoImage)
	}
	obj, err := s.store.Get(ctx, img.ObjectKey)
	if errors.Is(err, storage.ErrNotFound) {
		log.Error().Str("image_id", id.String()).Str("key", img.ObjectKey).Msg("literacy_image.object_missing")
		return nil, nil, valueErr(msgNoImage)
	}
	if err != nil {
		return nil, nil, err
	}
	return img, obj, nil
}

func (s *LiteracyBankService) removeObjects(ctx context.Context, keys []string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	for _, k := range keys {
		if err := s.store.Delete(ctx, k); err != nil {
			log.Error().Err(err).Str("key", k).Msg("storage.delete_failed")
		}
	}
}

// Sweep deletes images no question used within UnattachedImageTTL:
// uploaded in an editor that was closed without saving.
func (s *LiteracyBankService) Sweep(ctx context.Context) (int, error) {
	keys, err := s.repo.DeleteUnattachedImages(ctx, s.now().Add(-UnattachedImageTTL))
	if err != nil {
		return 0, err
	}
	s.removeObjects(ctx, keys)
	return len(keys), nil
}

// Teachers is every active teacher with their classes, revisions and
// whether they grade (the Graders tab, A-8).
func (s *LiteracyBankService) Teachers(ctx context.Context) ([]repository.LiteracyTeacherRow, error) {
	return s.repo.Teachers(ctx)
}
