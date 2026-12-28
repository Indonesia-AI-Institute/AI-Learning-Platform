package service

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/queue"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
)

// fakeEssayRepo keeps one attempt in memory. Save works as UpdateAnswer:
// it changes one answer and recomputes the attempt's score and final flag.
type fakeEssayRepo struct {
	attempt  *model.LiteracyAttempt
	answers  []model.LiteracyAnswer
	queued   []uuid.UUID
	queuedAt *time.Time
	stuck    []uuid.UUID
	before   time.Time
	err      error
}

func (f *fakeEssayRepo) find(id uuid.UUID) int {
	for i := range f.answers {
		if f.answers[i].ID == id {
			return i
		}
	}
	return -1
}

func (f *fakeEssayRepo) Source(_ context.Context, id uuid.UUID) (*repository.EssaySource, error) {
	i := f.find(id)
	if f.err != nil || f.attempt == nil || i < 0 {
		return nil, f.err
	}
	return &repository.EssaySource{Attempt: *f.attempt, Answer: f.answers[i]}, nil
}

func (f *fakeEssayRepo) MarkQueued(_ context.Context, ids []uuid.UUID, at time.Time) error {
	f.queued, f.queuedAt = append(f.queued, ids...), &at
	return f.err
}

// Save fails on an ended context, as the database does.
func (f *fakeEssayRepo) Save(ctx context.Context, attemptID, answerID uuid.UUID,
	change func(a *model.LiteracyAttempt, ans *model.LiteracyAnswer) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if f.attempt == nil || f.attempt.ID != attemptID {
		return repository.ErrAttemptNotFound
	}
	i := f.find(answerID)
	if i < 0 {
		return repository.ErrAnswerNotFound
	}
	a, ans := *f.attempt, f.answers[i]
	if err := change(&a, &ans); err != nil {
		return err
	}
	f.answers[i] = ans
	s := model.ScoreAnswers(f.answers)
	a.EssayScore, a.IsFinal = s.Essay, s.Final
	*f.attempt = a
	return nil
}

func (f *fakeEssayRepo) Stuck(_ context.Context, before time.Time) ([]uuid.UUID, error) {
	f.before = before
	return f.stuck, f.err
}

func essayTargets(err error) JobTargets {
	return func(_ context.Context, kind string) (llm.Target, string, int, error) {
		if kind != model.PromptEssay {
			panic("kind " + kind)
		}
		return llm.Target{Type: "openrouter", Model: "free/model"}, "Essay prompt", 3, err
	}
}

// essayAttempt is a submitted attempt: one right choice (1 point) and two
// essays of 4 points; the first essay is the one the job grades. edit
// changes the first essay, other the second.
func essayAttempt(edit, other func(a *model.LiteracyAnswer)) *fakeEssayRepo {
	a := &model.LiteracyAttempt{ID: uuid.New(), Status: model.AttemptSubmitted}
	pending := model.EssayPending
	graded := model.EssayAIGraded
	mc := model.LiteracyAnswer{ID: uuid.New(), AttemptID: a.ID, Position: 1, QType: model.LiteracyMCQ, QMaxScore: 1, AutoScore: ref(1)}
	e1 := model.LiteracyAnswer{ID: uuid.New(), AttemptID: a.ID, Position: 2, QType: model.LiteracyEssay,
		QPrompt: "<p>Why should you check a <strong>source</strong>?</p>", QRubric: ref("Names two checks."), QMaxScore: 4,
		EssayText: ref("Check who wrote it and when."), GradingStatus: &pending}
	// By default the other essay is graded, so grading e1 makes it final.
	e2 := model.LiteracyAnswer{ID: uuid.New(), AttemptID: a.ID, Position: 3, QType: model.LiteracyEssay, QMaxScore: 4,
		EssayText: ref("x"), GradingStatus: &graded, AIScore: ref(2), AIGradedAt: &clock}
	if edit != nil {
		edit(&e1)
	}
	if other != nil {
		other(&e2)
	}
	return &fakeEssayRepo{attempt: a, answers: []model.LiteracyAnswer{mc, e1, e2}}
}

func status(s string) *string { return &s }

// PRD p.17 (AI essay grading), flow 8, flow 9, D-029: the grade_essay job.
func TestGradeEssay(t *testing.T) {
	const valid = `{"score": 3, "feedback": "Names one check clearly; the second is vague."}`
	for _, tc := range []struct {
		name      string
		edit      func(a *model.LiteracyAnswer)
		other     func(a *model.LiteracyAnswer)
		attempt   string // a status other than Submitted
		gone      bool
		reply     string
		modelErr  error
		targetErr error
		lastTry   bool
		wantErr   error // errors.Is; errAny for any; nil = success
		wantCalls int
		wantState string
		wantScore *int
		wantCode  string
		wantFinal bool
		check     func(t *testing.T, a *model.LiteracyAnswer, m *fakeModel)
	}{
		{name: "valid output is AI graded with model and prompt version; the attempt is final", reply: valid,
			wantCalls: 1, wantState: model.EssayAIGraded, wantScore: ref(3), wantFinal: true,
			check: func(t *testing.T, a *model.LiteracyAnswer, m *fakeModel) {
				if *a.AIModel != "free/model" || *a.AIPromptVersion != 3 || a.AIGradedAt == nil || !a.AIGradedAt.Equal(clock) {
					t.Errorf("record %v %v %v", *a.AIModel, *a.AIPromptVersion, a.AIGradedAt)
				}
				if *a.AIFeedback != "Names one check clearly; the second is vague." {
					t.Errorf("feedback %q", *a.AIFeedback)
				}
				if m.calls[0][0].Role != "system" || m.calls[0][0].Content != "Essay prompt" {
					t.Errorf("system message %+v", m.calls[0][0])
				}
				user := m.calls[0][1].Content
				for _, want := range []string{"Question:\nWhy should you check a source?", "Rubric:\nNames two checks.",
					"Maximum score: 4", "Student's answer:\nCheck who wrote it and when."} {
					if !strings.Contains(user, want) {
						t.Errorf("user message lacks %q:\n%s", want, user)
					}
				}
			}},
		{name: "the question's images and tables reach the grader as text", reply: valid,
			edit: func(a *model.LiteracyAnswer) {
				a.QPrompt = `<p>Explain the trend.</p><figure class="image"><img src="` + LiteracyImageURL(uuid.New()) +
					`" alt="Bars rising"><figcaption>Rainfall</figcaption></figure>` +
					`<figure class="table"><table><tbody><tr><td>Jan</td><td>10</td></tr></tbody></table></figure>`
			},
			wantCalls: 1, wantState: model.EssayAIGraded, wantScore: ref(3), wantFinal: true,
			check: func(t *testing.T, _ *model.LiteracyAnswer, m *fakeModel) {
				want := "Question:\nExplain the trend.\n\n[Image 1: Rainfall (Bars rising)]\n\nJan | 10\n\nRubric:"
				if user := m.calls[0][1].Content; !strings.Contains(user, want) {
					t.Errorf("user message lacks %q:\n%s", want, user)
				}
			}},
		{name: "another essay still Pending: not final yet", reply: valid,
			other: func(a *model.LiteracyAnswer) {
				a.GradingStatus, a.AIScore, a.AIGradedAt = status(model.EssayPending), nil, nil
			},
			wantCalls: 1, wantState: model.EssayAIGraded, wantScore: ref(3), wantFinal: false},
		{name: "a decimal is rounded, halves up (Q-1)", reply: `{"score": 2.5, "feedback": "Fair."}`,
			wantCalls: 1, wantState: model.EssayAIGraded, wantScore: ref(3), wantFinal: true},
		{name: "fenced JSON with text around it", reply: "Grade:\n```json\n{\"score\": 4, \"feedback\": \"Both checks.\"}\n```",
			wantCalls: 1, wantState: model.EssayAIGraded, wantScore: ref(4), wantFinal: true},
		{name: "a score above the maximum is retried", reply: `{"score": 5, "feedback": "Great."}`,
			wantErr: ErrInvalidOutput, wantCalls: 1, wantState: model.EssayPending},
		{name: "invalid output on the last try is Failed", reply: `{"score": -1, "feedback": "x"}`, lastTry: true,
			wantCalls: 1, wantState: model.EssayFailed, wantCode: model.EssayErrInvalidOutput},
		{name: "a provider error is retried", modelErr: errors.New("502"),
			wantErr: errAny, wantCalls: 1, wantState: model.EssayPending},
		{name: "a provider error on the last try is Failed", modelErr: errors.New("502"), lastTry: true,
			wantCalls: 1, wantState: model.EssayFailed, wantCode: model.EssayErrProvider},
		{name: "no essay model stays Pending without a call or retry",
			targetErr: &llm.ConfigError{Msg: "No model is set for the essay job in Admin Settings."},
			wantState: model.EssayPending, wantCode: model.EssayErrNoModel},
		{name: "a blank essay scores 0 with no call (Q-2)", edit: func(a *model.LiteracyAnswer) { a.EssayText = ref("  \n ") },
			wantState: model.EssayAIGraded, wantScore: ref(0), wantFinal: true,
			check: func(t *testing.T, a *model.LiteracyAnswer, _ *fakeModel) {
				if *a.AIFeedback != model.EssayBlankFeedback || a.AIPromptVersion != nil || a.AIModel != nil {
					t.Errorf("blank: %q %v %v", *a.AIFeedback, a.AIPromptVersion, a.AIModel)
				}
			}},
		{name: "an unanswered essay is blank too", edit: func(a *model.LiteracyAnswer) { a.EssayText = nil },
			wantState: model.EssayAIGraded, wantScore: ref(0), wantFinal: true},
		{name: "a revision made while Pending stays Revised and gains the AI grade", reply: valid,
			edit: func(a *model.LiteracyAnswer) {
				a.GradingStatus, a.RevisedScore, a.RevisionReason = status(model.EssayRevised), ref(1), ref("Only one check named.")
			},
			wantCalls: 1, wantState: model.EssayRevised, wantScore: ref(3), wantFinal: true,
			check: func(t *testing.T, a *model.LiteracyAnswer, _ *fakeModel) {
				if p, _ := a.EssayPoints(); p != 1 {
					t.Errorf("counted %d, want the revised 1", p)
				}
			}},
		{name: "a revised essay that fails stays Revised", modelErr: errors.New("502"), lastTry: true,
			edit: func(a *model.LiteracyAnswer) {
				a.GradingStatus, a.RevisedScore = status(model.EssayRevised), ref(1)
			},
			wantCalls: 1, wantState: model.EssayRevised, wantCode: model.EssayErrProvider, wantFinal: true},
		{name: "already graded: no call", edit: func(a *model.LiteracyAnswer) {
			a.GradingStatus, a.AIScore, a.AIGradedAt = status(model.EssayAIGraded), ref(2), &clock
		}, wantState: model.EssayAIGraded, wantScore: ref(2)},
		{name: "a Failed essay waits for a grader", edit: func(a *model.LiteracyAnswer) { a.GradingStatus = status(model.EssayFailed) },
			wantState: model.EssayFailed},
		{name: "an attempt not submitted is skipped", attempt: model.AttemptInProgress, wantState: model.EssayPending},
		{name: "a deleted attempt is done", gone: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := essayAttempt(tc.edit, tc.other)
			id := repo.answers[1].ID
			if tc.attempt != "" {
				repo.attempt.Status = tc.attempt
			}
			if tc.gone {
				repo.attempt = nil
			}
			m := &fakeModel{replies: []string{tc.reply}, err: tc.modelErr}
			svc := NewEssayGradingService(repo, essayTargets(tc.targetErr), m.call)
			svc.now = func() time.Time { return clock }
			err := svc.Grade(context.Background(), id, tc.lastTry)
			switch {
			case tc.wantErr == nil && err != nil, tc.wantErr != nil && err == nil,
				tc.wantErr != nil && tc.wantErr != errAny && !errors.Is(err, tc.wantErr):
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if len(m.calls) != tc.wantCalls {
				t.Fatalf("calls = %d, want %d", len(m.calls), tc.wantCalls)
			}
			if repo.attempt == nil {
				return
			}
			a := &repo.answers[1]
			if a.Status() != tc.wantState {
				t.Errorf("status %q, want %q", a.Status(), tc.wantState)
			}
			if !reflect.DeepEqual(a.AIScore, tc.wantScore) {
				t.Errorf("AI score %v, want %v", a.AIScore, tc.wantScore)
			}
			if got := deref(a.AIError); got != tc.wantCode {
				t.Errorf("error code %q, want %q", got, tc.wantCode)
			}
			if repo.attempt.IsFinal != tc.wantFinal {
				t.Errorf("final %v, want %v", repo.attempt.IsFinal, tc.wantFinal)
			}
			if tc.check != nil {
				tc.check(t, a, m)
			}
		})
	}
}

// PRD p.17 Output, D-029 Q-1: what a reply must be.
func TestParseEssayReply(t *testing.T) {
	long := strings.Repeat("é", EssayFeedbackMax+50)
	for _, tc := range []struct {
		name      string
		reply     string
		wantScore int
		wantLen   int // feedback length in characters; 0 = invalid
	}{
		{"a whole number", `{"score": 4, "feedback": "Good."}`, 4, 5},
		{"zero", `{"score": 0, "feedback": "Off topic."}`, 0, 10},
		{"a decimal rounds down", `{"score": 2.4, "feedback": "Ok."}`, 2, 3},
		{"a half rounds up", `{"score": 3.5, "feedback": "Ok."}`, 4, 3},
		{"the maximum as a decimal", `{"score": 4.0, "feedback": "Ok."}`, 4, 3},
		{"feedback is trimmed", `{"score": 1, "feedback": "  Ok.  "}`, 1, 3},
		{"long feedback is cut by character", `{"score": 1, "feedback": "` + long + `"}`, 1, EssayFeedbackMax},
		{"a fenced reply", "```json\n{\"score\": 2, \"feedback\": \"Ok.\"}\n```", 2, 3},
		{"negative", `{"score": -0.5, "feedback": "x"}`, 0, 0},
		{"above the maximum", `{"score": 4.01, "feedback": "x"}`, 0, 0},
		{"a string score", `{"score": "3", "feedback": "x"}`, 0, 0},
		{"no score", `{"feedback": "x"}`, 0, 0},
		{"a null score", `{"score": null, "feedback": "x"}`, 0, 0},
		{"no feedback", `{"score": 3}`, 0, 0},
		{"blank feedback", `{"score": 3, "feedback": "   "}`, 0, 0},
		{"not JSON", "Score: 3. Good work.", 0, 0},
		{"a JSON array", `[3, "Good"]`, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, err := parseEssayReply(tc.reply, 4)
			if tc.wantLen == 0 {
				if !errors.Is(err, ErrInvalidOutput) {
					t.Fatalf("err = %v, want invalid output", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if g.score != tc.wantScore || len([]rune(g.feedback)) != tc.wantLen {
				t.Errorf("score %d feedback %d chars, want %d %d", g.score, len([]rune(g.feedback)), tc.wantScore, tc.wantLen)
			}
		})
	}
}

// PRD p.17 Trigger, ARCH-Q: one grade_essay job per essay, its ID from the
// answer, on the critical queue; the sweep re-queues Pending ones after an
// hour.
func TestEssayQueue(t *testing.T) {
	a, b := uuid.MustParse("00000000-0000-0000-0000-00000000000a"), uuid.MustParse("00000000-0000-0000-0000-00000000000b")
	for _, tc := range []struct {
		name     string
		ids      []uuid.UUID
		queueErr error
		wantErr  bool
		wantIDs  []string
	}{
		{"two essays", []uuid.UUID{a, b}, nil, false,
			[]string{"grade_essay:00000000-0000-0000-0000-00000000000a", "grade_essay:00000000-0000-0000-0000-00000000000b"}},
		{"no essays", nil, nil, false, nil},
		{"already queued is success", []uuid.UUID{a}, queue.ErrAlreadyQueued, false, nil},
		{"queue down", []uuid.UUID{a, b}, errors.New("redis down"), true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeEssayRepo{}
			enq := &recordingQueue{err: tc.queueErr}
			q := NewEssayQueue(repo, enq, queue.SourceAPI)
			q.now = func() time.Time { return clock }
			if err := q.QueueEssays(context.Background(), tc.ids); (err != nil) != tc.wantErr {
				t.Fatalf("err = %v", err)
			}
			if !reflect.DeepEqual(repo.queued, tc.ids) || repo.queuedAt == nil || !repo.queuedAt.Equal(clock) {
				t.Errorf("marked %v at %v", repo.queued, repo.queuedAt)
			}
			var ids []string
			for _, task := range enq.tasks {
				if task.Type != queue.TypeGradeEssay || task.Queue != queue.Critical || task.Source != queue.SourceAPI {
					t.Errorf("task %+v", task)
				}
				ids = append(ids, task.ID)
			}
			if tc.queueErr == nil && !reflect.DeepEqual(ids, tc.wantIDs) {
				t.Errorf("ids %v, want %v", ids, tc.wantIDs)
			}
		})
	}
	t.Run("the sweep looks an hour back", func(t *testing.T) {
		repo := &fakeEssayRepo{stuck: []uuid.UUID{a}}
		due, err := NewEssayQueue(repo, &recordingQueue{}, queue.SourceScheduler).Due(context.Background(), clock)
		must(t, err)
		if !repo.before.Equal(clock.Add(-time.Hour)) || len(due) != 1 ||
			due[0].ID != "grade_essay:00000000-0000-0000-0000-00000000000a" || due[0].Source != queue.SourceScheduler {
			t.Errorf("before %v, due %+v", repo.before, due)
		}
	})
}
