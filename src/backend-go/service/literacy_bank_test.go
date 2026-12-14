package service

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/storage"
)

// fakeBank is the bank in memory, with the repository's rules: soft
// delete, images attached on save and never detached.
type fakeBank struct {
	questions map[uuid.UUID]*model.LiteracyQuestion
	images    map[uuid.UUID]*model.LiteracyImage
	next      int
}

func newFakeBank() *fakeBank {
	return &fakeBank{questions: map[uuid.UUID]*model.LiteracyQuestion{}, images: map[uuid.UUID]*model.LiteracyImage{}, next: 1001}
}

func (f *fakeBank) ListQuestions(context.Context, repository.LiteracyQuestionFilter) ([]repository.LiteracyQuestionRow, int64, error) {
	return nil, 0, nil
}

func (f *fakeBank) CountQuestions(context.Context) (int64, int64, error) { return 0, 0, nil }

func (f *fakeBank) GetQuestion(_ context.Context, id uuid.UUID) (*model.LiteracyQuestion, error) {
	q := f.questions[id]
	if q == nil || q.IsDeleted {
		return nil, nil
	}
	c := *q
	return &c, nil
}

func (f *fakeBank) SaveQuestion(_ context.Context, q *model.LiteracyQuestion, create bool, images []uuid.UUID) error {
	if create {
		q.Number = f.next
		f.next++
	}
	c := *q
	f.questions[q.ID] = &c
	for _, id := range images {
		if img := f.images[id]; img != nil && img.QuestionID == nil {
			qid := q.ID
			img.QuestionID = &qid
		}
	}
	return nil
}

func (f *fakeBank) DeleteQuestion(_ context.Context, id uuid.UUID) (bool, error) {
	q := f.questions[id]
	if q == nil || q.IsDeleted {
		return false, nil
	}
	q.IsDeleted = true
	return true, nil
}

func (f *fakeBank) CreateImage(_ context.Context, img *model.LiteracyImage) error {
	c := *img
	f.images[img.ID] = &c
	return nil
}

func (f *fakeBank) GetImage(_ context.Context, id uuid.UUID) (*model.LiteracyImage, error) {
	return f.images[id], nil
}

func (f *fakeBank) UsableImages(_ context.Context, qid *uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for _, id := range ids {
		img := f.images[id]
		if img != nil && (img.QuestionID == nil || (qid != nil && *img.QuestionID == *qid)) {
			out[id] = true
		}
	}
	return out, nil
}

func (f *fakeBank) DeleteUnattachedImages(_ context.Context, before time.Time) ([]string, error) {
	var keys []string
	for id, img := range f.images {
		if img.QuestionID == nil && img.CreatedAt.Before(before) {
			keys = append(keys, img.ObjectKey)
			delete(f.images, id)
		}
	}
	return keys, nil
}

func (f *fakeBank) Teachers(context.Context) ([]repository.LiteracyTeacherRow, error) {
	return nil, nil
}

var pngImage = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 20)...)

func newBankService() (*LiteracyBankService, *fakeBank, *storage.Memory) {
	repo, store := newFakeBank(), storage.NewMemory()
	return NewLiteracyBankService(repo, store), repo, store
}

func adminUser() *model.User {
	return &model.User{ID: uuid.New(), Role: model.RoleAdmin, Status: model.StatusActive}
}

func mcq(over func(*QuestionInput)) QuestionInput {
	c := 1
	in := QuestionInput{Title: "Main idea", Type: model.LiteracyMCQ, Prompt: "<p>What is the main idea?</p>",
		Options: []string{"A", "B", "C", "D"}, CorrectIndex: &c, MaxScore: 1}
	if over != nil {
		over(&in)
	}
	return in
}

func essay(over func(*QuestionInput)) QuestionInput {
	r := "Two checks and a conclusion."
	in := QuestionInput{Title: "Check a claim", Type: model.LiteracyEssay, Prompt: "<p>How would you check it?</p>",
		Rubric: &r, MaxScore: 5}
	if over != nil {
		over(&in)
	}
	return in
}

// PRD data p.7 (questions with rubrics and maximum scores) and D-026: the
// field rules, with the design's messages.
func TestQuestionInput(t *testing.T) {
	cases := []struct {
		name  string
		in    QuestionInput
		check func(error) bool
	}{
		{"multiple choice", mcq(nil), noErr},
		{"essay", essay(nil), noErr},
		{"no title", mcq(func(q *QuestionInput) { q.Title = "  " }), valueIs(MsgQuestionTitle)},
		{"title too short", mcq(func(q *QuestionInput) { q.Title = "ab" }), valueIs(MsgQuestionTitleLen)},
		{"title too long", mcq(func(q *QuestionInput) { q.Title = strings.Repeat("a", 121) }), valueIs(MsgQuestionTitleLen)},
		{"title 120", mcq(func(q *QuestionInput) { q.Title = strings.Repeat("é", 120) }), noErr},
		{"no points", mcq(func(q *QuestionInput) { q.MaxScore = 0 }), valueIs(MsgQuestionPoints)},
		{"101 points", essay(func(q *QuestionInput) { q.MaxScore = 101 }), valueIs(MsgQuestionPoints)},
		{"100 points", essay(func(q *QuestionInput) { q.MaxScore = 100 }), noErr},
		{"three options", mcq(func(q *QuestionInput) { q.Options = q.Options[:3] }), valueIs(MsgQuestionOptions)},
		{"blank option", mcq(func(q *QuestionInput) { q.Options = []string{"A", " ", "C", "D"} }), valueIs(MsgQuestionOptions)},
		{"long option", mcq(func(q *QuestionInput) { q.Options[2] = strings.Repeat("x", 301) }), valueIs(MsgOptionLen)},
		{"no correct answer", mcq(func(q *QuestionInput) { q.CorrectIndex = nil }), valueIs(MsgQuestionCorrect)},
		{"correct past D", mcq(func(q *QuestionInput) { q.CorrectIndex = intp(4) }), valueIs(MsgQuestionCorrect)},
		{"no rubric", essay(func(q *QuestionInput) { q.Rubric = nil }), valueIs(MsgQuestionRubric)},
		{"blank rubric", essay(func(q *QuestionInput) { q.Rubric = ptr("  ") }), valueIs(MsgQuestionRubric)},
		{"long rubric", essay(func(q *QuestionInput) { q.Rubric = ptr(strings.Repeat("r", 2001)) }), valueIs(MsgRubricLen)},
		{"no text", mcq(func(q *QuestionInput) { q.Prompt = "<p> </p>" }), valueIs(MsgNoQuestionText)},
		{"only a script", mcq(func(q *QuestionInput) { q.Prompt = "<script>x()</script>" }), valueIs(MsgNoQuestionText)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc, _, _ := newBankService()
			_, err := svc.Create(context.Background(), adminUser(), c.in)
			if !c.check(err) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

// What a saved question stores: trimmed fields, options as JSON, no rubric
// on a choice question and no options on an essay.
func TestQuestionStored(t *testing.T) {
	svc, _, _ := newBankService()
	ctx := context.Background()
	a, err := svc.Create(ctx, adminUser(), mcq(func(q *QuestionInput) { q.Title = "  Main idea  "; q.Options[0] = " A " }))
	if err != nil {
		t.Fatal(err)
	}
	e, err := svc.Create(ctx, adminUser(), essay(nil))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		ok   bool
	}{
		{"numbered from 1001", a.Number == 1001 && e.Number == 1002},
		{"title trimmed", a.Title == "Main idea"},
		{"options as JSON", a.Options != nil && *a.Options == `["A","B","C","D"]`},
		{"choice has no rubric", a.Rubric == nil && a.CorrectIndex != nil && *a.CorrectIndex == 1},
		{"essay has no options", e.Options == nil && e.CorrectIndex == nil && *e.Rubric == "Two checks and a conclusion."},
		{"created by the admin", a.CreatedBy != nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if !c.ok {
				t.Fatalf("a = %+v, e = %+v", a, e)
			}
		})
	}
}

// Edit and delete (D-026): the type stays, a deleted question is gone from
// the bank, and a missing one is "Question not found.".
func TestQuestionEditDelete(t *testing.T) {
	type step struct {
		name  string
		run   func(s *LiteracyBankService, id uuid.UUID) error
		check func(error) bool
	}
	ctx := context.Background()
	cases := []struct {
		name  string
		steps []step
	}{
		{"edit keeps the number", []step{{"edit", func(s *LiteracyBankService, id uuid.UUID) error {
			q, err := s.Update(ctx, id, mcq(func(q *QuestionInput) { q.Title = "New title"; q.CorrectIndex = intp(3) }))
			if err == nil && (q.Number != 1001 || q.Title != "New title" || *q.CorrectIndex != 3) {
				t.Fatalf("q = %+v", q)
			}
			return err
		}, noErr}}},
		{"type is fixed", []step{{"to essay", func(s *LiteracyBankService, id uuid.UUID) error {
			_, err := s.Update(ctx, id, essay(nil))
			return err
		}, valueIs(MsgQuestionType)}}},
		{"edit checks fields", []step{{"no options", func(s *LiteracyBankService, id uuid.UUID) error {
			_, err := s.Update(ctx, id, mcq(func(q *QuestionInput) { q.Options = nil }))
			return err
		}, valueIs(MsgQuestionOptions)}}},
		{"delete then gone", []step{
			{"delete", func(s *LiteracyBankService, id uuid.UUID) error { return s.Delete(ctx, id) }, noErr},
			{"delete again", func(s *LiteracyBankService, id uuid.UUID) error { return s.Delete(ctx, id) }, valueIs(MsgNoQuestion)},
			{"get", func(s *LiteracyBankService, id uuid.UUID) error { _, err := s.Get(ctx, id); return err }, valueIs(MsgNoQuestion)},
			{"edit", func(s *LiteracyBankService, id uuid.UUID) error { _, err := s.Update(ctx, id, mcq(nil)); return err }, valueIs(MsgNoQuestion)},
		}},
		{"unknown question", []step{{"edit", func(s *LiteracyBankService, _ uuid.UUID) error {
			_, err := s.Update(ctx, uuid.New(), mcq(nil))
			return err
		}, valueIs(MsgNoQuestion)}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc, _, _ := newBankService()
			q, err := svc.Create(ctx, adminUser(), mcq(nil))
			if err != nil {
				t.Fatal(err)
			}
			for _, st := range c.steps {
				if err := st.run(svc, q.ID); !st.check(err) {
					t.Fatalf("%s: err = %v", st.name, err)
				}
			}
		})
	}
}

// D-019 point 6, D-026 Q-4: the question allowlist adds block quotes and
// tables to the task one; images only as /literacy-images/<id>, with alt
// text.
func TestCleanQuestion(t *testing.T) {
	img := uuid.New()
	src := LiteracyImageURL(img)
	known := func(id uuid.UUID) bool { return id == img }
	cases := []struct {
		name  string
		raw   string
		want  string
		check func(error) bool
	}{
		{"quote and table kept", "<blockquote><p>A river</p></blockquote><table><tbody><tr><th>Year</th><td>40</td></tr></tbody></table>",
			"<blockquote><p>A river</p></blockquote><table><tbody><tr><th>Year</th><td>40</td></tr></tbody></table>", noErr},
		{"CKEditor table figure kept", `<figure class="table"><table><thead><tr><th>Year</th></tr></thead><tbody><tr><td colspan="2">40</td></tr></tbody></table></figure>`,
			`<figure><table><thead><tr><th>Year</th></tr></thead><tbody><tr><td colspan="2">40</td></tr></tbody></table></figure>`, noErr},
		{"styles and scripts dropped", `<p style="color:red" onclick="x()">Hi<script>x()</script></p>`, "<p>Hi</p>", noErr},
		{"image with alt", `<figure class="image"><img src="` + src + `" alt="Chart"><figcaption>Fig 1</figcaption></figure>`,
			`<figure><img src="` + src + `" alt="Chart"/><figcaption>Fig 1</figcaption></figure>`, noErr},
		{"alt with a colon, quotes and accents", `<figure><img src="` + src + `" alt="Chart: sites with fish, &quot;upstream&quot; · Sungai Ciliwung é"></figure>`,
			`<figure><img src="` + src + `" alt="Chart: sites with fish, &#34;upstream&#34; · Sungai Ciliwung é"/></figure>`, noErr},
		{"image without alt", `<p>See</p><figure><img src="` + src + `"></figure>`, "", valueIs(MsgImageAlt)},
		{"image only is a question", `<figure><img src="` + src + `" alt="Map"></figure>`, `<figure><img src="` + src + `" alt="Map"/></figure>`, noErr},
		{"unknown image dropped", `<p>Hi</p><figure><img src="` + LiteracyImageURL(uuid.New()) + `" alt="x"></figure>`, "<p>Hi</p>", noErr},
		{"task image refused", `<p>Hi</p><img src="` + ImageURL(img) + `" alt="x">`, "<p>Hi</p>", noErr},
		{"outside image refused", `<p>Hi</p><img src="https://evil.example/x.png" alt="x">`, "<p>Hi</p>", noErr},
		{"empty", "<p></p>", "", valueIs(MsgNoQuestionText)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, _, err := CleanQuestion(c.raw, known)
			if !c.check(err) {
				t.Fatalf("err = %v", err)
			}
			if err == nil && got != c.want {
				t.Fatalf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}

// Images (D-026 Q-4): uploaded unattached, attached on save, usable only by
// their question, never detached, and swept when nobody saved them.
func TestLiteracyImages(t *testing.T) {
	ctx := context.Background()
	type world struct {
		svc   *LiteracyBankService
		repo  *fakeBank
		store *storage.Memory
	}
	upload := func(w world) uuid.UUID {
		img, err := w.svc.UploadImage(ctx, adminUser(), int64(len(pngImage)), bytes.NewReader(pngImage))
		if err != nil {
			t.Fatal(err)
		}
		return img.ID
	}
	withImage := func(id uuid.UUID) func(*QuestionInput) {
		return func(q *QuestionInput) {
			q.Prompt = `<p>Look</p><figure><img src="` + LiteracyImageURL(id) + `" alt="Chart"></figure>`
		}
	}
	cases := []struct {
		name string
		run  func(w world) error
	}{
		{"not an image", func(w world) error {
			_, err := w.svc.UploadImage(ctx, adminUser(), 4, strings.NewReader("GIF8"))
			if !isValue(err, MsgLiteracyImage) {
				t.Fatalf("err = %v", err)
			}
			return nil
		}},
		{"too big", func(w world) error {
			_, err := w.svc.UploadImage(ctx, adminUser(), MaxTaskImageSize+1, bytes.NewReader(pngImage))
			if !isValue(err, MsgLiteracyImage) {
				t.Fatalf("err = %v", err)
			}
			return nil
		}},
		{"stored and opened", func(w world) error {
			id := upload(w)
			if keys := w.store.Keys(); len(keys) != 1 || keys[0] != "literacy-images/"+id.String() {
				t.Fatalf("keys = %v", keys)
			}
			img, obj, err := w.svc.OpenImage(ctx, id)
			if err != nil || img.ContentType != "image/png" {
				t.Fatalf("img = %+v, err = %v", img, err)
			}
			obj.Body.Close()
			_, _, err = w.svc.OpenImage(ctx, uuid.New())
			if !isValue(err, msgNoImage) {
				t.Fatalf("missing image: %v", err)
			}
			return nil
		}},
		{"attached on save, not usable by another question", func(w world) error {
			id := upload(w)
			q, err := w.svc.Create(ctx, adminUser(), mcq(withImage(id)))
			if err != nil {
				return err
			}
			if got := w.repo.images[id].QuestionID; got == nil || *got != q.ID {
				t.Fatalf("question_id = %v", got)
			}
			other, err := w.svc.Create(ctx, adminUser(), mcq(withImage(id)))
			if err != nil {
				return err
			}
			if strings.Contains(other.Prompt, id.String()) {
				t.Fatalf("another question kept the image: %s", other.Prompt)
			}
			// Its own question keeps it on edit.
			again, err := w.svc.Update(ctx, q.ID, mcq(withImage(id)))
			if err != nil || !strings.Contains(again.Prompt, id.String()) {
				t.Fatalf("edit lost the image: %v %s", err, again.Prompt)
			}
			return nil
		}},
		{"kept after delete, unattached ones swept", func(w world) error {
			kept, stale, fresh := upload(w), upload(w), upload(w)
			q, err := w.svc.Create(ctx, adminUser(), mcq(withImage(kept)))
			if err != nil {
				return err
			}
			if err := w.svc.Delete(ctx, q.ID); err != nil {
				return err
			}
			w.repo.images[stale].CreatedAt = time.Now().Add(-25 * time.Hour)
			n, err := w.svc.Sweep(ctx)
			if err != nil || n != 1 {
				t.Fatalf("swept %d, err %v", n, err)
			}
			if w.repo.images[stale] != nil || w.repo.images[kept] == nil || w.repo.images[fresh] == nil {
				t.Fatalf("images = %v", w.repo.images)
			}
			if len(w.store.Keys()) != 2 {
				t.Fatalf("objects = %v", w.store.Keys())
			}
			return nil
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc, repo, store := newBankService()
			if err := c.run(world{svc, repo, store}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// The handler maps these refusals to 422 and the rest to 404.
func TestQuestionInputErrors(t *testing.T) {
	cases := []struct {
		msg  string
		want bool
	}{
		{MsgQuestionTitle, true}, {MsgQuestionPoints, true}, {MsgImageAlt, true}, {MsgQuestionType, true},
		{MsgLiteracyImage, true}, {MsgNoQuestion, false}, {msgNoImage, false},
	}
	for _, c := range cases {
		t.Run(c.msg, func(t *testing.T) {
			if IsQuestionInputError(c.msg) != c.want {
				t.Fatalf("got %v", !c.want)
			}
		})
	}
}

func TestImageSweepers(t *testing.T) {
	svc, repo, _ := newBankService()
	img, err := svc.UploadImage(context.Background(), adminUser(), int64(len(pngImage)), bytes.NewReader(pngImage))
	if err != nil {
		t.Fatal(err)
	}
	repo.images[img.ID].CreatedAt = time.Now().Add(-48 * time.Hour)
	cases := []struct {
		name string
		s    ImageSweepers
		want int
	}{
		{"literacy only", ImageSweepers{svc}, 1},
		{"nothing left", ImageSweepers{svc, svc}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			n, err := c.s.Sweep(context.Background())
			if err != nil || n != c.want {
				t.Fatalf("n = %d, err = %v", n, err)
			}
		})
	}
}
