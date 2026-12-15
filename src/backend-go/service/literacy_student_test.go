package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

// fakeTest is the literacy test's tables in memory.
type fakeTest struct {
	required  bool
	questions []model.LiteracyQuestion
	attempts  map[uuid.UUID]*model.LiteracyAttempt
	answers   map[uuid.UUID][]model.LiteracyAnswer // by attempt
	created   int
}

func newFakeTest() *fakeTest {
	return &fakeTest{required: true, attempts: map[uuid.UUID]*model.LiteracyAttempt{},
		answers: map[uuid.UUID][]model.LiteracyAnswer{}}
}

func (f *fakeTest) live() []model.LiteracyQuestion {
	var out []model.LiteracyQuestion
	for _, q := range f.questions {
		if !q.IsDeleted {
			out = append(out, q)
		}
	}
	return out
}

func (f *fakeTest) Gate(_ context.Context, id uuid.UUID) (model.LiteracyGate, error) {
	a := f.attempts[id]
	return model.LiteracyGate{Required: f.required, Ready: len(f.live()) > 0,
		Submitted: a != nil && a.Status == model.AttemptSubmitted}, nil
}
func (f *fakeTest) Settings(context.Context) (*model.SchoolSettings, error) {
	return &model.SchoolSettings{ID: 1, RequireLiteracyTest: f.required}, nil
}
func (f *fakeTest) SetRequireLiteracy(_ context.Context, on bool, _ uuid.UUID) error {
	f.required = on
	return nil
}
func (f *fakeTest) LiveQuestions(context.Context) ([]model.LiteracyQuestion, error) {
	return f.live(), nil
}
func (f *fakeTest) StudentAttempt(_ context.Context, id uuid.UUID) (*model.LiteracyAttempt, []model.LiteracyAnswer, error) {
	a := f.attempts[id]
	if a == nil {
		return nil, nil, nil
	}
	cp := *a
	return &cp, append([]model.LiteracyAnswer(nil), f.answers[a.ID]...), nil
}
func (f *fakeTest) CreateAttempt(_ context.Context, a *model.LiteracyAttempt, answers []model.LiteracyAnswer) (bool, error) {
	if f.attempts[a.StudentID] != nil {
		return false, nil
	}
	f.created++
	cp := *a
	f.attempts[a.StudentID] = &cp
	f.answers[a.ID] = append([]model.LiteracyAnswer(nil), answers...)
	return true, nil
}
func (f *fakeTest) UpdateStudentAttempt(_ context.Context, id uuid.UUID,
	change func(a *model.LiteracyAttempt, answers []model.LiteracyAnswer) ([]int, error)) error {
	a := f.attempts[id]
	if a == nil {
		return repository.ErrNoAttempt
	}
	cp := *a
	answers := append([]model.LiteracyAnswer(nil), f.answers[a.ID]...)
	touched, err := change(&cp, answers)
	if err != nil {
		return err
	}
	stored := f.answers[a.ID]
	for _, i := range touched {
		stored[i] = answers[i]
	}
	*a = cp
	return nil
}

func ref[T any](v T) *T { return &v }

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func question(n int, typ, prompt string, correct int, max int) model.LiteracyQuestion {
	q := model.LiteracyQuestion{ID: uuid.New(), Number: n, Type: typ, Prompt: prompt, MaxScore: max}
	if typ == model.LiteracyMCQ {
		q.Options = ref(`["A","B","C","D"]`)
		q.CorrectIndex = ref(correct)
	} else {
		q.Rubric = ref("Names two checks.")
	}
	return q
}

// bank is two choices and an essay, numbered so the essay comes first by
// number: the draw still puts choices first.
func bank() []model.LiteracyQuestion {
	return []model.LiteracyQuestion{
		question(1001, model.LiteracyEssay, "<p>Essay</p>", 0, 4),
		question(1002, model.LiteracyMCQ, "<p>Second</p>", 2, 1),
		question(1003, model.LiteracyMCQ, "<p>Third</p>", 1, 1),
	}
}

func testStudent() *model.User {
	return &model.User{ID: uuid.New(), Role: model.RoleStudent, Status: model.StatusActive, FullName: "Rani"}
}

func newTestService(f *fakeTest) *LiteracyTestService {
	s := NewLiteracyTestService(f)
	s.now = func() time.Time { return clock }
	return s
}

// TestGated: G-1 (open on submit), G-3 (the setting), D-020 Q-2 (an empty
// bank holds no one), and only students are ever held.
func TestGated(t *testing.T) {
	cases := []struct {
		name      string
		user      *model.User
		required  bool
		questions bool
		submitted bool
		in        bool
		want      bool
	}{
		{"student, on, not taken", testStudent(), true, true, false, false, true},
		{"student, on, in progress", testStudent(), true, true, false, true, true},
		{"student, on, submitted (G-1)", testStudent(), true, true, true, false, false},
		{"student, off (G-3)", testStudent(), false, true, false, false, false},
		{"student, on, empty bank (D-020 Q-2)", testStudent(), true, false, false, false, false},
		{"teacher", teacher(), true, true, false, false, false},
		{"admin", admin, true, true, false, false, false},
		{"no user", nil, true, true, false, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeTest()
			f.required = c.required
			if c.questions {
				f.questions = bank()
			}
			if c.user != nil && (c.submitted || c.in) {
				st := model.AttemptInProgress
				if c.submitted {
					st = model.AttemptSubmitted
				}
				f.attempts[c.user.ID] = &model.LiteracyAttempt{ID: uuid.New(), StudentID: c.user.ID, Status: st}
			}
			got, err := newTestService(f).Gated(context.Background(), c.user)
			must(t, err)
			if got != c.want {
				t.Fatalf("gated = %v, want %v", got, c.want)
			}
		})
	}
}

// TestLiteracySettings: P-0 and why the gate holds no one.
func TestLiteracySettings(t *testing.T) {
	cases := []struct {
		name      string
		set       *bool
		required  bool
		questions bool
		active    bool
		reason    string
	}{
		{"on with questions", nil, true, true, true, ""},
		{"on, empty bank", nil, true, false, false, "no_questions"},
		{"off", nil, false, true, false, "off"},
		{"turned off", ref(false), true, true, false, "off"},
		{"turned on", ref(true), false, true, true, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeTest()
			f.required = c.required
			if c.questions {
				f.questions = bank()
			}
			s := newTestService(f)
			var got *LiteracySettings
			var err error
			if c.set != nil {
				got, err = s.SetRequire(context.Background(), admin, *c.set)
			} else {
				got, err = s.Settings(context.Background())
			}
			must(t, err)
			reason := ""
			if got.Reason != nil {
				reason = *got.Reason
			}
			if got.GateActive != c.active || reason != c.reason {
				t.Fatalf("active %v reason %q, want %v %q", got.GateActive, reason, c.active, c.reason)
			}
			if c.set != nil && got.RequireLiteracyTest != *c.set {
				t.Fatalf("setting = %v, want %v", got.RequireLiteracyTest, *c.set)
			}
		})
	}
}

// TestStartAttempt: A-9 (one attempt; leaving and coming back is the same
// one), the snapshot, the draw order, and no answer key for the student.
func TestStartAttempt(t *testing.T) {
	cases := []struct {
		name    string
		setup   func(f *fakeTest, u *model.User, s *LiteracyTestService)
		wantErr string
		check   func(t *testing.T, f *fakeTest, v *TestView)
	}{
		{"empty bank", func(f *fakeTest, _ *model.User, _ *LiteracyTestService) { f.questions = nil },
			MsgTestNotReady, nil},
		{"deleted questions only", func(f *fakeTest, _ *model.User, _ *LiteracyTestService) {
			f.questions = bank()
			for i := range f.questions {
				f.questions[i].IsDeleted = true
			}
		}, MsgTestNotReady, nil},
		{"new attempt: choices first, by number", nil, "", func(t *testing.T, f *fakeTest, v *TestView) {
			if v.State != TestInProgress || len(v.Questions) != 3 {
				t.Fatalf("view %+v", v)
			}
			got := []string{v.Questions[0].Prompt, v.Questions[1].Prompt, v.Questions[2].Prompt}
			if strings.Join(got, ",") != "<p>Second</p>,<p>Third</p>,<p>Essay</p>" {
				t.Fatalf("order %v", got)
			}
			for i, q := range v.Questions {
				if q.Position != i+1 {
					t.Fatalf("position %d at %d", q.Position, i)
				}
			}
			if len(v.Questions[0].Options) != 4 || len(v.Questions[2].Options) != 0 {
				t.Fatalf("options %v / %v", v.Questions[0].Options, v.Questions[2].Options)
			}
		}},
		{"deleted question is not drawn", func(f *fakeTest, _ *model.User, _ *LiteracyTestService) {
			f.questions[0].IsDeleted = true
		}, "", func(t *testing.T, f *fakeTest, v *TestView) {
			if len(v.Questions) != 2 {
				t.Fatalf("%d questions", len(v.Questions))
			}
		}},
		{"start again continues the same attempt", func(f *fakeTest, u *model.User, s *LiteracyTestService) {
			_, err := s.Start(context.Background(), u)
			must(t, err)
			must(t, s.Save(context.Background(), u, 1, TestAnswer{ChosenIndex: ref(2)}))
		}, "", func(t *testing.T, f *fakeTest, v *TestView) {
			if f.created != 1 {
				t.Fatalf("created %d attempts", f.created)
			}
			if v.Questions[0].ChosenIndex == nil || *v.Questions[0].ChosenIndex != 2 {
				t.Fatalf("answer lost: %+v", v.Questions[0])
			}
		}},
		{"an edited question does not change the attempt", func(f *fakeTest, u *model.User, s *LiteracyTestService) {
			_, err := s.Start(context.Background(), u)
			must(t, err)
			f.questions[1].Prompt = "<p>Edited</p>"
		}, "", func(t *testing.T, f *fakeTest, v *TestView) {
			if v.Questions[0].Prompt != "<p>Second</p>" {
				t.Fatalf("prompt %q", v.Questions[0].Prompt)
			}
		}},
		{"submitted: no second attempt (A-9)", func(f *fakeTest, u *model.User, s *LiteracyTestService) {
			_, err := s.Start(context.Background(), u)
			must(t, err)
			_, err = s.Submit(context.Background(), u)
			must(t, err)
		}, MsgAlreadyTaken, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeTest()
			f.questions = bank()
			u := testStudent()
			s := newTestService(f)
			if c.setup != nil {
				c.setup(f, u, s)
			}
			v, err := s.Start(context.Background(), u)
			if c.wantErr != "" {
				var ce *ConflictError
				if !errors.As(err, &ce) || ce.Msg != c.wantErr {
					t.Fatalf("err = %v, want conflict %q", err, c.wantErr)
				}
				return
			}
			must(t, err)
			c.check(t, f, v)
		})
	}
}

// TestSaveAnswer: choices within the options, essays up to 5,000
// characters, empty clears, and nothing after submit.
func TestSaveAnswer(t *testing.T) {
	long := strings.Repeat("a", EssayMaxChars)
	cases := []struct {
		name      string
		submitted bool
		started   bool
		position  int
		in        TestAnswer
		wantErr   func(error) bool
		check     func(t *testing.T, v *TestView)
	}{
		{"choice", false, true, 1, TestAnswer{ChosenIndex: ref(3)}, nil, func(t *testing.T, v *TestView) {
			if *v.Questions[0].ChosenIndex != 3 {
				t.Fatalf("%+v", v.Questions[0])
			}
		}},
		{"choice cleared", false, true, 1, TestAnswer{}, nil, func(t *testing.T, v *TestView) {
			if v.Questions[0].ChosenIndex != nil {
				t.Fatalf("%+v", v.Questions[0])
			}
		}},
		{"choice past the options", false, true, 1, TestAnswer{ChosenIndex: ref(4)},
			func(err error) bool { return isValue(err, MsgChooseAnswer) }, nil},
		{"negative choice", false, true, 1, TestAnswer{ChosenIndex: ref(-1)},
			func(err error) bool { return isValue(err, MsgChooseAnswer) }, nil},
		{"text for a choice", false, true, 1, TestAnswer{EssayText: ref("B")},
			func(err error) bool { return isValue(err, MsgAnswerType) }, nil},
		{"choice for an essay", false, true, 3, TestAnswer{ChosenIndex: ref(0)},
			func(err error) bool { return isValue(err, MsgAnswerType) }, nil},
		{"essay, trimmed", false, true, 3, TestAnswer{EssayText: ref("  I would check two sources.  ")}, nil,
			func(t *testing.T, v *TestView) {
				if *v.Questions[2].EssayText != "I would check two sources." {
					t.Fatalf("%q", *v.Questions[2].EssayText)
				}
			}},
		{"essay of 5,000 characters", false, true, 3, TestAnswer{EssayText: &long}, nil, nil},
		{"essay of 5,001 characters", false, true, 3, TestAnswer{EssayText: ref(long + "b")},
			func(err error) bool { return isValue(err, MsgEssayTooLong) }, nil},
		{"blank essay clears", false, true, 3, TestAnswer{EssayText: ref("   ")}, nil, func(t *testing.T, v *TestView) {
			if v.Questions[2].EssayText != nil {
				t.Fatalf("%q", *v.Questions[2].EssayText)
			}
		}},
		{"unknown position", false, true, 9, TestAnswer{ChosenIndex: ref(0)},
			func(err error) bool { return isValue(err, msgNoQuestion) }, nil},
		{"not started", false, false, 1, TestAnswer{ChosenIndex: ref(0)},
			func(err error) bool { return isConflict(err) && err.Error() == MsgStartFirst }, nil},
		{"after submit", true, true, 1, TestAnswer{ChosenIndex: ref(0)},
			func(err error) bool { return isConflict(err) && err.Error() == MsgAlreadyTaken }, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeTest()
			f.questions = bank()
			u := testStudent()
			s := newTestService(f)
			ctx := context.Background()
			if c.started {
				_, err := s.Start(ctx, u)
				must(t, err)
				must(t, s.Save(ctx, u, 1, TestAnswer{ChosenIndex: ref(0)}))
			}
			if c.submitted {
				_, err := s.Submit(ctx, u)
				must(t, err)
			}
			err := s.Save(ctx, u, c.position, c.in)
			if c.wantErr != nil {
				if !c.wantErr(err) {
					t.Fatalf("err = %v", err)
				}
				return
			}
			must(t, err)
			if c.check != nil {
				v, err := s.Test(ctx, u)
				must(t, err)
				c.check(t, v)
			}
		})
	}
}

// TestSubmitAttempt: flow 8 (choices scored on submit, essays Pending,
// final only without essays), unanswered score zero, one submit.
func TestSubmitAttempt(t *testing.T) {
	cases := []struct {
		name    string
		bank    func() []model.LiteracyQuestion
		answers map[int]TestAnswer
		twice   bool
		mc      int
		blank   int
		final   bool
		total   *int
	}{
		{"both choices right, essay written", bank, map[int]TestAnswer{
			1: {ChosenIndex: ref(2)}, 2: {ChosenIndex: ref(1)}, 3: {EssayText: ref("Two checks.")},
		}, false, 2, 0, false, nil},
		{"one wrong, one blank, essay blank", bank, map[int]TestAnswer{1: {ChosenIndex: ref(0)}},
			false, 0, 2, false, nil},
		{"choices only: final at once", func() []model.LiteracyQuestion { return bank()[1:] }, map[int]TestAnswer{
			1: {ChosenIndex: ref(2)},
		}, false, 1, 1, true, ref(50)},
		{"second submit", bank, nil, true, 0, 0, false, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeTest()
			f.questions = c.bank()
			u := testStudent()
			s := newTestService(f)
			ctx := context.Background()
			_, err := s.Start(ctx, u)
			must(t, err)
			for pos, in := range c.answers {
				must(t, s.Save(ctx, u, pos, in))
			}
			v, err := s.Submit(ctx, u)
			must(t, err)
			if c.twice {
				if _, err := s.Submit(ctx, u); !isConflict(err) || err.Error() != MsgAlreadyTaken {
					t.Fatalf("second submit: %v", err)
				}
				return
			}
			r := v.Result
			if v.State != TestSubmitted || r == nil || len(v.Questions) != 0 {
				t.Fatalf("view %+v", v)
			}
			if r.MCScore != c.mc || r.Blank != c.blank || r.Final != c.final {
				t.Fatalf("result %+v", r)
			}
			if (r.Total == nil) != (c.total == nil) || (r.Total != nil && *r.Total != *c.total) {
				t.Fatalf("total %v, want %v", r.Total, c.total)
			}
			if !c.final && r.EssayScore != nil {
				t.Fatal("essay score shown before final (D-019)")
			}
			a := f.attempts[u.ID]
			for _, ans := range f.answers[a.ID] {
				if ans.QType == model.LiteracyEssay && ans.Status() != model.EssayPending {
					t.Fatalf("essay status %s", ans.Status())
				}
				if ans.QType == model.LiteracyMCQ && ans.AutoScore == nil {
					t.Fatal("choice not scored")
				}
			}
			if a.SubmittedAt == nil || !a.SubmittedAt.Equal(clock) {
				t.Fatalf("submitted_at %v", a.SubmittedAt)
			}
			gated, err := s.Gated(ctx, u)
			must(t, err)
			if gated {
				t.Fatal("gate still holds after submit (G-1)")
			}
		})
	}
	t.Run("not started", func(t *testing.T) {
		f := newFakeTest()
		f.questions = bank()
		if _, err := newTestService(f).Submit(context.Background(), testStudent()); !isConflict(err) || err.Error() != MsgStartFirst {
			t.Fatalf("err = %v", err)
		}
	})
}

type fakeEssayQueuer struct {
	ids   []uuid.UUID
	calls int
	err   error
}

func (q *fakeEssayQueuer) QueueEssays(_ context.Context, ids []uuid.UUID) error {
	q.calls++
	q.ids = append(q.ids, ids...)
	return q.err
}

// PRD p.17 Trigger (WP-7): Submit queues one grading job per essay, blank
// ones too (D-029 Q-2), none for choices; a queue that is down does not
// fail the submit (essay_grading_check queues it later).
func TestSubmitQueuesEssays(t *testing.T) {
	twoEssays := func() []model.LiteracyQuestion {
		return append(bank(), question(1004, model.LiteracyEssay, "<p>Another</p>", 0, 4))
	}
	for _, tc := range []struct {
		name      string
		bank      func() []model.LiteracyQuestion
		queueErr  error
		wantCount int
	}{
		{"one essay", bank, nil, 1},
		{"two essays, one left blank", twoEssays, nil, 2},
		{"choices only", func() []model.LiteracyQuestion { return bank()[1:] }, nil, 0},
		{"queue down: the submit still succeeds", bank, errors.New("redis down"), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeTest()
			f.questions = tc.bank()
			u := testStudent()
			s := newTestService(f)
			q := &fakeEssayQueuer{err: tc.queueErr}
			s.SetEssayQueuer(q)
			ctx := context.Background()
			_, err := s.Start(ctx, u)
			must(t, err)
			if len(f.questions) > 2 { // the first essay comes after the two choices
				must(t, s.Save(ctx, u, 3, TestAnswer{EssayText: ref("Check the author.")}))
			}
			v, err := s.Submit(ctx, u)
			must(t, err)
			if v.State != TestSubmitted || q.calls != 1 || len(q.ids) != tc.wantCount {
				t.Fatalf("state %s, calls %d, queued %v", v.State, q.calls, q.ids)
			}
			a := f.attempts[u.ID]
			essays := map[uuid.UUID]bool{}
			for _, ans := range f.answers[a.ID] {
				if ans.QType == model.LiteracyEssay {
					essays[ans.ID] = true
				}
			}
			for _, id := range q.ids {
				if !essays[id] {
					t.Errorf("queued %v, which is not an essay of the attempt", id)
				}
			}
		})
	}
}
