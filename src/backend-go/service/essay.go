package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/queue"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// AI essay grading (PRD p.16-17, flow 8 and 9, A-8, AS-6; WP-7, D-029):
// each essay of a submitted literacy attempt is one grade_essay job in the
// worker. A grader can revise any grade; the attempt's score is final once
// no essay is Pending or Failed.

const (
	// EssayFeedbackMax cuts feedback the model made too long.
	EssayFeedbackMax = 1_000
	// EssayStuckAfter is when essay_grading_check queues a Pending essay
	// again (a lost enqueue, Redis down at submit, no essay model yet).
	EssayStuckAfter = time.Hour
)

// EssayGradingService runs the grade_essay job.
type EssayGradingService struct {
	events.Hook
	repo    repository.EssayRepository
	targets JobTargets
	call    JobCaller
	now     func() time.Time
}

func NewEssayGradingService(repo repository.EssayRepository, targets JobTargets, call JobCaller) *EssayGradingService {
	return &EssayGradingService{repo: repo, targets: targets, call: call, now: utils.Now}
}

// essayReply is the output schema (PRD p.17). The score is a number so a
// decimal can be rounded (D-029 Q-1); a string is invalid output.
type essayReply struct {
	Score    *float64 `json:"score"`
	Feedback string   `json:"feedback"`
}

// essayGrade is a valid AI grade.
type essayGrade struct {
	score    int
	feedback string
	model    *string
	version  *int
}

// Grade runs the job for one essay answer. It returns an error only when
// the job should be retried; lastTry says no retry is left, so a failure
// is stored instead. A finished job, even a failed one, returns nil so its
// task ID is free again.
func (s *EssayGradingService) Grade(ctx context.Context, answerID uuid.UUID, lastTry bool) error {
	src, err := s.repo.Source(ctx, answerID)
	if err != nil {
		return err
	}
	if src == nil || !needsAIGrade(&src.Attempt, &src.Answer) {
		return nil
	}
	ans := &src.Answer
	essay := ""
	if ans.EssayText != nil {
		essay = strings.TrimSpace(*ans.EssayText)
	}
	// A blank essay scores 0 with no AI call (D-029 Q-2).
	if essay == "" {
		log.Info().Str("answer_id", answerID.String()).Msg("essay.blank")
		return s.graded(ctx, src, essayGrade{score: 0, feedback: model.EssayBlankFeedback})
	}
	target, prompt, version, err := s.targets(ctx, model.PromptEssay)
	if isConfigError(err) {
		// No essay model yet: it stays Pending and the sweep tries again.
		log.Warn().Str("answer_id", answerID.String()).Err(err).Msg("essay.no_model")
		return s.saveError(ctx, src, model.EssayErrNoModel, false)
	}
	if err != nil {
		return err
	}
	callCtx, cancel := callContext(ctx)
	defer cancel()
	reply, err := s.call(callCtx, target, essayMessages(prompt, ans, essay))
	var grade essayGrade
	if err == nil {
		grade, err = parseEssayReply(reply, ans.QMaxScore)
	}
	if err != nil {
		code := model.EssayErrProvider
		if errors.Is(err, ErrInvalidOutput) {
			code = model.EssayErrInvalidOutput
		}
		log.Warn().Str("answer_id", answerID.String()).Str("code", code).Bool("last_try", lastTry).Err(err).Msg("essay.failed")
		if !lastTry {
			return err
		}
		if err := s.saveError(ctx, src, code, true); err != nil {
			return err
		}
		s.Emit(ctx, essayEvent(events.EssayGradingFailed, src, events.Props{"attempts": queue.Attempt(ctx)}))
		return nil
	}
	m := target.Model
	grade.model, grade.version = &m, &version
	log.Info().Str("answer_id", answerID.String()).Int("score", grade.score).Int("prompt_version", version).Msg("essay.graded")
	return s.graded(ctx, src, grade)
}

// graded saves g and records essay_graded.
func (s *EssayGradingService) graded(ctx context.Context, src *repository.EssaySource, g essayGrade) error {
	if err := s.save(ctx, src, g); err != nil {
		return err
	}
	s.Emit(ctx, essayEvent(events.EssayGraded, src, events.Props{"score": g.score, "attempts": queue.Attempt(ctx)}))
	return nil
}

// essayEvent is an essay event of the attempt's student (PRD p.38).
func essayEvent(name string, src *repository.EssaySource, p events.Props) events.Event {
	return events.Event{Name: name, UserID: events.ID(src.Attempt.StudentID), Role: model.RoleStudent.APIValue(),
		Properties: p}
}

// needsAIGrade: an essay of a submitted attempt with no AI grade yet. A
// Failed essay waits for a grader and is not graded again (PRD p.17).
func needsAIGrade(a *model.LiteracyAttempt, ans *model.LiteracyAnswer) bool {
	return a.Status == model.AttemptSubmitted && ans.QType == model.LiteracyEssay &&
		ans.AIGradedAt == nil && ans.Status() != model.EssayFailed
}

// save stores the grade through UpdateAnswer, which recomputes the
// attempt's score and final flag. A grade made while a grader's revision
// stands keeps the status Revised: the revision still counts, and the AI
// grade shows beside it (Restore puts it back).
func (s *EssayGradingService) save(ctx context.Context, src *repository.EssaySource, g essayGrade) error {
	err := s.repo.Save(ctx, src.Attempt.ID, src.Answer.ID, func(a *model.LiteracyAttempt, ans *model.LiteracyAnswer) error {
		if !needsAIGrade(a, ans) {
			return nil // graded or failed meanwhile
		}
		now := s.now()
		score, feedback := g.score, g.feedback
		ans.AIScore, ans.AIFeedback, ans.AIGradedAt = &score, &feedback, &now
		ans.AIModel, ans.AIPromptVersion, ans.AIError = g.model, g.version, nil
		if ans.Status() != model.EssayRevised {
			st := model.EssayAIGraded
			ans.GradingStatus = &st
		}
		return nil
	})
	return ignoreGone(err)
}

// saveError stores an error code. failed marks the essay Failed (shown as
// Needs manual grading) unless a grader already revised it; otherwise it
// stays Pending.
func (s *EssayGradingService) saveError(ctx context.Context, src *repository.EssaySource, code string, failed bool) error {
	err := s.repo.Save(ctx, src.Attempt.ID, src.Answer.ID, func(a *model.LiteracyAttempt, ans *model.LiteracyAnswer) error {
		if !needsAIGrade(a, ans) {
			return nil
		}
		c := code
		ans.AIError = &c
		if failed && ans.Status() != model.EssayRevised {
			st := model.EssayFailed
			ans.GradingStatus = &st
		}
		return nil
	})
	return ignoreGone(err)
}

// ignoreGone: an attempt or answer deleted since it was queued is done.
func ignoreGone(err error) error {
	if errors.Is(err, repository.ErrAttemptNotFound) || errors.Is(err, repository.ErrAnswerNotFound) {
		return nil
	}
	return err
}

// parseEssayReply validates the reply: a JSON object with a numeric score
// from 0 to max, rounded to a whole number with halves up (D-029 Q-1), and
// non-empty feedback cut at EssayFeedbackMax characters.
func parseEssayReply(reply string, max int) (essayGrade, error) {
	var r essayReply
	if err := decodeJobJSON(reply, &r); err != nil {
		return essayGrade{}, err
	}
	if r.Score == nil {
		return essayGrade{}, invalidOutput("no score")
	}
	if *r.Score < 0 || *r.Score > float64(max) {
		return essayGrade{}, invalidOutput("score %v outside 0..%d", *r.Score, max)
	}
	feedback := cutText(r.Feedback, EssayFeedbackMax)
	if feedback == "" {
		return essayGrade{}, invalidOutput("no feedback")
	}
	return essayGrade{score: int(math.Floor(*r.Score + 0.5)), feedback: feedback}, nil
}

// essayMessages are the job's call (PRD p.17 Input): the Essay grader
// prompt from Settings, then the question as text, its rubric, the
// maximum score and the student's answer.
func essayMessages(prompt string, ans *model.LiteracyAnswer, essay string) []llm.Message {
	question := QuestionText(ans.QPrompt)
	if question == "" {
		question = "(none)"
	}
	rubric := "(none)"
	if ans.QRubric != nil && strings.TrimSpace(*ans.QRubric) != "" {
		rubric = strings.TrimSpace(*ans.QRubric)
	}
	user := fmt.Sprintf("Question:\n%s\n\nRubric:\n%s\n\nMaximum score: %d\n\nStudent's answer:\n%s",
		question, rubric, ans.QMaxScore, essay)
	return []llm.Message{{Role: "system", Content: prompt}, {Role: "user", Content: user}}
}

// EssayQueue puts essays on the queue for grading: the EssayQueuer of
// Submit, and the essay_grading_check sweep.
type EssayQueue struct {
	repo   repository.EssayRepository
	enq    queue.Enqueuer
	source string
	now    func() time.Time
}

func NewEssayQueue(repo repository.EssayRepository, enq queue.Enqueuer, source string) *EssayQueue {
	return &EssayQueue{repo: repo, enq: enq, source: source, now: utils.Now}
}

// QueueEssays queues each essay of a submitted attempt (PRD p.17 Trigger).
// It tries every one and returns the first error.
func (q *EssayQueue) QueueEssays(ctx context.Context, answerIDs []uuid.UUID) error {
	if err := q.repo.MarkQueued(ctx, answerIDs, q.now()); err != nil {
		return err
	}
	var first error
	for _, id := range answerIDs {
		err := q.enq.Enqueue(ctx, queue.GradeEssay{AnswerID: id}.Task(q.source))
		if err != nil && !errors.Is(err, queue.ErrAlreadyQueued) && first == nil {
			first = err
		}
	}
	return first
}

// Due is the essays essay_grading_check queues again: Pending with no AI
// grade for over an hour. It only reads.
func (q *EssayQueue) Due(ctx context.Context, now time.Time) ([]queue.Task, error) {
	ids, err := q.repo.Stuck(ctx, now.Add(-EssayStuckAfter))
	if err != nil {
		return nil, err
	}
	out := make([]queue.Task, len(ids))
	for i, id := range ids {
		out[i] = queue.GradeEssay{AnswerID: id}.Task(queue.SourceScheduler)
	}
	return out, nil
}
