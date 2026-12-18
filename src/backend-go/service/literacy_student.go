package service

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

// Messages of the student's literacy test (PRD p.21–22, D-019, D-020).
const (
	// MsgLiteracyRequired is the gate's message, the PRD's own words.
	MsgLiteracyRequired = "Take the literacy test to start using your classes. You can take it once."
	MsgAlreadyTaken     = "You have already taken the literacy test."
	MsgTestNotReady     = "The literacy test is not ready yet."
	MsgStartFirst       = "Start the literacy test first."
	MsgChooseAnswer     = "Choose one of the answers."
	MsgEssayTooLong     = "Write at most 5,000 characters."
	MsgAnswerType       = "Answer this question with a choice or with text, as it asks."
	msgNoQuestion       = "Question not found"
)

// EssayMaxChars is the longest essay answer (D-019 plan).
const EssayMaxChars = 5000

// IsTestInputError reports a refused answer the routes answer 422.
func IsTestInputError(msg string) bool {
	return msg == MsgChooseAnswer || msg == MsgEssayTooLong || msg == MsgAnswerType
}

// Test states.
const (
	TestNotStarted = "not_started"
	TestInProgress = "in_progress"
	TestSubmitted  = "submitted"
)

// LiteracyTestService is the student's side of the literacy test and the
// gate that holds a student at it until they submit (S-1, A-9, G-1..G-3,
// P-0).
type LiteracyTestService struct {
	events.Hook
	repo   repository.LiteracyTestRepository
	essays EssayQueuer
	now    func() time.Time
}

// EssayQueuer queues a submitted attempt's essays for AI grading (PRD p.17,
// WP-7); EssayQueue.
type EssayQueuer interface {
	QueueEssays(ctx context.Context, answerIDs []uuid.UUID) error
}

type noEssayQueue struct{}

func (noEssayQueue) QueueEssays(context.Context, []uuid.UUID) error { return nil }

func NewLiteracyTestService(repo repository.LiteracyTestRepository) *LiteracyTestService {
	return &LiteracyTestService{repo: repo, essays: noEssayQueue{}, now: time.Now}
}

// SetEssayQueuer sets what queues essays after a submit.
func (s *LiteracyTestService) SetEssayQueuer(q EssayQueuer) { s.essays = q }

// Gated reports whether the user may use only the literacy test. Only
// students are ever held (G-2), and only when the setting is on, the bank
// has a question (D-020 Q-2) and they have not submitted (G-1).
func (s *LiteracyTestService) Gated(ctx context.Context, u *model.User) (bool, error) {
	if u == nil || u.Role != model.RoleStudent {
		return false, nil
	}
	g, err := s.repo.Gate(ctx, u.ID)
	if err != nil {
		return false, err
	}
	return g.Holds(), nil
}

// LiteracySettings is the P-0 setting and whether the gate holds anyone.
type LiteracySettings struct {
	RequireLiteracyTest bool
	// GateActive is false while the setting is off or the bank is empty.
	GateActive bool
	// Reason says why the gate is not active: "off" or "no_questions".
	Reason *string
}

func (s *LiteracyTestService) Settings(ctx context.Context) (*LiteracySettings, error) {
	st, err := s.repo.Settings(ctx)
	if err != nil {
		return nil, err
	}
	qs, err := s.repo.LiveQuestions(ctx)
	if err != nil {
		return nil, err
	}
	out := &LiteracySettings{RequireLiteracyTest: st.RequireLiteracyTest}
	switch {
	case !st.RequireLiteracyTest:
		r := "off"
		out.Reason = &r
	case len(qs) == 0:
		r := "no_questions"
		out.Reason = &r
	default:
		out.GateActive = true
	}
	return out, nil
}

// SetRequire turns the gate on or off for every student at once (G-3).
func (s *LiteracyTestService) SetRequire(ctx context.Context, admin *model.User, on bool) (*LiteracySettings, error) {
	if err := s.repo.SetRequireLiteracy(ctx, on, admin.ID); err != nil {
		return nil, err
	}
	return s.Settings(ctx)
}

// TestQuestion is a question as the student sees it: never the answer key
// or the rubric.
type TestQuestion struct {
	Position    int
	Type        string
	Prompt      string
	Options     []string
	MaxScore    int
	ChosenIndex *int
	EssayText   *string
}

// TestResult is what a student sees after submitting (D-019): the choice
// score at once, the essays only when final.
type TestResult struct {
	MCScore, MCMax, EssayMax int
	EssayScore               *int
	Blank                    int
	Final                    bool
	Total                    *int
	SubmittedAt              time.Time
}

// TestView is the literacy test page.
type TestView struct {
	State string
	// Ready is whether there is a test to take (a live question).
	Ready     bool
	Questions []TestQuestion
	Result    *TestResult
}

func options(a *model.LiteracyAnswer) []string {
	out := []string{}
	if a.QOptions != nil {
		_ = json.Unmarshal([]byte(*a.QOptions), &out)
	}
	return out
}

func answered(a *model.LiteracyAnswer) bool {
	if a.QType == model.LiteracyMCQ {
		return a.ChosenIndex != nil
	}
	return a.EssayText != nil && strings.TrimSpace(*a.EssayText) != ""
}

func (s *LiteracyTestService) view(ctx context.Context, a *model.LiteracyAttempt, answers []model.LiteracyAnswer) (*TestView, error) {
	if a == nil {
		qs, err := s.repo.LiveQuestions(ctx)
		if err != nil {
			return nil, err
		}
		return &TestView{State: TestNotStarted, Ready: len(qs) > 0, Questions: []TestQuestion{}}, nil
	}
	if a.Status == model.AttemptSubmitted {
		r := &TestResult{MCScore: a.MCScore, MCMax: a.MCMax, EssayMax: a.EssayMax, Final: a.IsFinal}
		if a.SubmittedAt != nil {
			r.SubmittedAt = *a.SubmittedAt
		}
		for i := range answers {
			if !answered(&answers[i]) {
				r.Blank++
			}
		}
		if a.IsFinal {
			es := a.EssayScore
			r.EssayScore = &es
			r.Total = model.LiteracyPercent(a.MCScore+a.EssayScore, a.MCMax+a.EssayMax)
		}
		return &TestView{State: TestSubmitted, Ready: true, Questions: []TestQuestion{}, Result: r}, nil
	}
	v := &TestView{State: TestInProgress, Ready: true, Questions: make([]TestQuestion, len(answers))}
	for i := range answers {
		ans := &answers[i]
		v.Questions[i] = TestQuestion{Position: ans.Position, Type: ans.QType, Prompt: ans.QPrompt,
			Options: options(ans), MaxScore: ans.QMaxScore, ChosenIndex: ans.ChosenIndex, EssayText: ans.EssayText}
	}
	return v, nil
}

// Test is the student's test as it stands.
func (s *LiteracyTestService) Test(ctx context.Context, u *model.User) (*TestView, error) {
	a, answers, err := s.repo.StudentAttempt(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	return s.view(ctx, a, answers)
}

// drawOrder puts choices first, then essays, each by question number (the
// design's order).
func drawOrder(qs []model.LiteracyQuestion) []model.LiteracyQuestion {
	out := append([]model.LiteracyQuestion(nil), qs...)
	sort.SliceStable(out, func(i, j int) bool {
		mi, mj := out[i].Type == model.LiteracyMCQ, out[j].Type == model.LiteracyMCQ
		if mi != mj {
			return mi
		}
		return out[i].Number < out[j].Number
	})
	return out
}

// Start begins the student's one attempt, or returns the one in progress
// (A-9: leaving and coming back is the same attempt). Each answer keeps a
// snapshot of its question, so a later edit never changes it.
func (s *LiteracyTestService) Start(ctx context.Context, u *model.User) (*TestView, error) {
	a, answers, err := s.repo.StudentAttempt(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	if a != nil {
		if a.Status == model.AttemptSubmitted {
			return nil, conflictErr(MsgAlreadyTaken)
		}
		return s.view(ctx, a, answers)
	}
	qs, err := s.repo.LiveQuestions(ctx)
	if err != nil {
		return nil, err
	}
	if len(qs) == 0 {
		return nil, conflictErr(MsgTestNotReady)
	}
	now := s.now().UTC()
	attempt := &model.LiteracyAttempt{ID: uuid.New(), StudentID: u.ID, StartedAt: now,
		Status: model.AttemptInProgress, CreatedAt: now, UpdatedAt: now}
	drawn := drawOrder(qs)
	rows := make([]model.LiteracyAnswer, len(drawn))
	for i := range drawn {
		q := &drawn[i]
		qid := q.ID
		rows[i] = model.LiteracyAnswer{ID: uuid.New(), AttemptID: attempt.ID, Position: i + 1, QuestionID: &qid,
			QType: q.Type, QPrompt: q.Prompt, QOptions: q.Options, QCorrectIndex: q.CorrectIndex,
			QRubric: q.Rubric, QMaxScore: q.MaxScore, CreatedAt: now, UpdatedAt: now}
	}
	created, err := s.repo.CreateAttempt(ctx, attempt, rows)
	if err != nil {
		return nil, err
	}
	if created {
		s.Emit(ctx, events.Event{Name: events.LiteracyStarted})
	}
	// Re-read: a second tab may have started it first; either way it is
	// the student's one attempt.
	return s.Test(ctx, u)
}

// TestAnswer is a saved answer: a choice index or essay text, nil to clear.
type TestAnswer struct {
	ChosenIndex *int
	EssayText   *string
}

// Save stores one answer while the attempt is in progress.
func (s *LiteracyTestService) Save(ctx context.Context, u *model.User, position int, in TestAnswer) error {
	err := s.repo.UpdateStudentAttempt(ctx, u.ID, func(a *model.LiteracyAttempt, answers []model.LiteracyAnswer) ([]int, error) {
		if a.Status == model.AttemptSubmitted {
			return nil, conflictErr(MsgAlreadyTaken)
		}
		idx := -1
		for i := range answers {
			if answers[i].Position == position {
				idx = i
			}
		}
		if idx < 0 {
			return nil, valueErr(msgNoQuestion)
		}
		ans := &answers[idx]
		if ans.QType == model.LiteracyMCQ {
			if in.EssayText != nil {
				return nil, valueErr(MsgAnswerType)
			}
			if in.ChosenIndex != nil && (*in.ChosenIndex < 0 || *in.ChosenIndex >= len(options(ans))) {
				return nil, valueErr(MsgChooseAnswer)
			}
			ans.ChosenIndex = in.ChosenIndex
			return []int{idx}, nil
		}
		if in.ChosenIndex != nil {
			return nil, valueErr(MsgAnswerType)
		}
		ans.EssayText = nil
		if in.EssayText != nil {
			text := strings.TrimSpace(*in.EssayText)
			if utf8.RuneCountInString(text) > EssayMaxChars {
				return nil, valueErr(MsgEssayTooLong)
			}
			if text != "" {
				ans.EssayText = &text
			}
		}
		return []int{idx}, nil
	})
	return testError(err)
}

// Submit ends the attempt (flow 8): choices are scored now, every essay
// waits for grading as Pending and is queued for the AI grader once the
// attempt is saved (WP-7), and the gate opens at once (G-1). Unanswered
// questions score zero.
func (s *LiteracyTestService) Submit(ctx context.Context, u *model.User) (*TestView, error) {
	var essays []uuid.UUID
	minutes := 0
	err := s.repo.UpdateStudentAttempt(ctx, u.ID, func(a *model.LiteracyAttempt, answers []model.LiteracyAnswer) ([]int, error) {
		if a.Status == model.AttemptSubmitted {
			return nil, conflictErr(MsgAlreadyTaken)
		}
		essays = essays[:0]
		touched := make([]int, len(answers))
		for i := range answers {
			touched[i] = i
			ans := &answers[i]
			if ans.QType == model.LiteracyMCQ {
				score := 0
				if ans.ChosenIndex != nil && ans.QCorrectIndex != nil && *ans.ChosenIndex == *ans.QCorrectIndex {
					score = ans.QMaxScore
				}
				ans.AutoScore = &score
				continue
			}
			// A blank essay is queued too: the job scores it 0 without an
			// AI call (D-029 Q-2), and the grader has the final say.
			st := model.EssayPending
			ans.GradingStatus = &st
			essays = append(essays, ans.ID)
		}
		now := s.now().UTC()
		score := model.ScoreAnswers(answers)
		a.Status, a.SubmittedAt = model.AttemptSubmitted, &now
		minutes = events.Minutes(now.Sub(a.StartedAt).Seconds())
		a.MCScore, a.MCMax, a.EssayScore, a.EssayMax = score.MC, score.MCMax, score.Essay, score.EssayMax
		a.IsFinal, a.FinalAt = score.Final, nil
		if score.Final {
			a.FinalAt = &now
		}
		return touched, nil
	})
	if err := testError(err); err != nil {
		return nil, err
	}
	s.Emit(ctx, events.Event{Name: events.LiteracySubmitted, Properties: events.Props{"minutes": minutes}})
	// After the commit, so the job reads the submitted attempt. A failure
	// does not fail the submit: essay_grading_check queues it later.
	if err := s.essays.QueueEssays(ctx, essays); err != nil {
		log.Warn().Err(err).Str("student_id", u.ID.String()).Int("essays", len(essays)).Msg("essay.enqueue_failed")
	}
	return s.Test(ctx, u)
}

func testError(err error) error {
	if errors.Is(err, repository.ErrNoAttempt) {
		return conflictErr(MsgStartFirst)
	}
	return err
}
