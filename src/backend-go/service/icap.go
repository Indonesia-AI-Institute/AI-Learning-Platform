package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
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

// ICAP classification (PRD p.25-29, WP-6, D-003, D-028): one level for the
// whole chat, set by the classify_chat job in the worker, never inside a
// web request (I-1).

const (
	// ICAPChunkChars is the most transcript one call gets; a longer chat is
	// classified in chunks (PRD p.35, D-028 Q-4).
	ICAPChunkChars = 60_000
	// ICAPReasonMax cuts a reason the model made too long.
	ICAPReasonMax = 1_000
	// ICAPStuckAfter is when the ended-task check queues a Pending or
	// Failed chat again (PRD p.28, D-028 Q-3).
	ICAPStuckAfter = time.Hour
	// ICAPMaxRequeues is how often the check re-runs a Failed chat.
	ICAPMaxRequeues = 3
)

// ICAPService runs the classify_chat job.
type ICAPService struct {
	events.Hook
	repo    repository.ICAPRepository
	targets JobTargets
	call    JobCaller
	now     func() time.Time
	attempt func(context.Context) int // which run of the job this is, from 1
}

func NewICAPService(repo repository.ICAPRepository, targets JobTargets, call JobCaller) *ICAPService {
	return &ICAPService{repo: repo, targets: targets, call: call, now: utils.Now, attempt: queue.Attempt}
}

// icapReply is the output schema (PRD p.28).
type icapReply struct {
	Level  string `json:"level"`
	Reason string `json:"reason"`
}

// Classify runs the job for one chat. It returns an error only when the
// job should be retried; lastTry says no retry is left, so a failure is
// stored instead. A finished job, even a failed one, returns nil so its
// task ID is free for the next time the chat is queued.
func (s *ICAPService) Classify(ctx context.Context, chatID uuid.UUID, lastTry bool) error {
	src, err := s.repo.Source(ctx, chatID)
	if err != nil {
		return err
	}
	// Gone, or reopened by an extension since it was queued (E-5): the
	// task end queues it again.
	if src == nil || src.Chat.CompletedAt == nil {
		return nil
	}
	lines, students := transcriptLines(src.Messages, src.Images)
	hash := transcriptHash(lines)
	if src.Chat.AIStatus == model.ICAPReady && src.Chat.AISourceHash != nil && *src.Chat.AISourceHash == hash {
		return nil // nothing changed since the last result (JOB re-run rule)
	}
	// Once per re-queue, not per attempt: the chat stays Failed between the
	// attempts of one job, and the limit is on re-queues (D-028 Q-3).
	if src.Chat.AIStatus == model.ICAPFailed && s.attempt(ctx) == 1 {
		if err := s.repo.StartRerun(ctx, chatID); err != nil {
			return err
		}
	}
	target, prompt, version, err := s.targets(ctx, model.PromptICAP)
	if isConfigError(err) {
		log.Warn().Str("chat_id", chatID.String()).Err(err).Msg("icap.no_model")
		return s.repo.SavePendingError(ctx, chatID, model.ICAPErrNoModel)
	}
	if err != nil {
		return err
	}
	callCtx, cancel := callContext(ctx)
	defer cancel()
	level, reason, err := s.classify(callCtx, target, prompt, &src.Task, lines, students)
	if err != nil {
		code := model.ICAPErrProvider
		if errors.Is(err, ErrInvalidOutput) {
			code = model.ICAPErrInvalidOutput
		}
		log.Warn().Str("chat_id", chatID.String()).Str("code", code).Bool("last_try", lastTry).Err(err).Msg("icap.failed")
		if !lastTry {
			return err
		}
		if err := s.repo.SaveFailure(ctx, chatID, code, s.now()); err != nil {
			return err
		}
		s.Emit(ctx, icapEvent(events.ClassificationFailed, src,
			events.Props{"attempts": queue.Attempt(ctx), "error_code": code}))
		return nil
	}
	log.Info().Str("chat_id", chatID.String()).Str("level", string(level)).Int("prompt_version", version).Msg("icap.ready")
	now := s.now()
	if err := s.repo.SaveResult(ctx, chatID, repository.ICAPResult{
		Level: level, Reason: reason, Model: target.Model, PromptVersion: version, SourceHash: hash, At: now,
	}); err != nil {
		return err
	}
	p := events.Props{"level": string(level), "prompt_version": version}
	if q := src.Chat.AIQueuedAt; q != nil {
		p["seconds_since_queued"] = int(now.Sub(*q).Seconds())
	}
	s.Emit(ctx, icapEvent(events.ClassificationReady, src, p))
	return nil
}

// icapEvent is a classification event of the chat's student (PRD p.38).
func icapEvent(name string, src *repository.ICAPSource, p events.Props) events.Event {
	return events.Event{Name: name, UserID: events.ID(src.Chat.StudentID), Role: model.RoleStudent.APIValue(),
		ClassID: events.ID(src.Task.ClassID), TaskID: events.ID(src.Chat.TaskID), Properties: p}
}

// classify sends the transcript in one call, or in chunks for a long chat,
// and combines the chunks' levels (D-028 Q-4).
func (s *ICAPService) classify(ctx context.Context, t llm.Target, prompt string, task *model.Task,
	lines []string, students []bool) (model.ICAPLevel, string, error) {
	chunks := chunkTranscript(lines, students, ICAPChunkChars)
	results := make([]chunkResult, len(chunks))
	for i, c := range chunks {
		reply, err := s.call(ctx, t, []llm.Message{
			{Role: "system", Content: prompt},
			{Role: "user", Content: icapUserMessage(task, c.text, i+1, len(chunks))},
		})
		if err != nil {
			return "", "", err
		}
		level, reason, err := parseICAPReply(reply)
		if err != nil {
			return "", "", err
		}
		results[i] = chunkResult{level: level, reason: reason, prompts: c.prompts}
	}
	level, reason := combineChunks(results)
	return level, reason, nil
}

func parseICAPReply(reply string) (model.ICAPLevel, string, error) {
	var r icapReply
	if err := decodeJobJSON(reply, &r); err != nil {
		return "", "", err
	}
	level, ok := model.ParseICAPLevel(r.Level)
	if !ok {
		return "", "", invalidOutput("level %q", r.Level)
	}
	reason := cutText(r.Reason, ICAPReasonMax)
	if reason == "" {
		return "", "", invalidOutput("no reason")
	}
	return level, reason, nil
}

// transcriptLines is the chat with roles and timestamps (PRD p.27), one
// entry per message, and which entries are the student's. A student's
// image is written "[Image]" (D-031 Q-1).
func transcriptLines(msgs []model.ChatHistory, images map[uuid.UUID]int) ([]string, []bool) {
	lines := make([]string, 0, len(msgs))
	students := make([]bool, 0, len(msgs))
	for i := range msgs {
		m := &msgs[i]
		who := "Tutor"
		switch m.Role {
		case model.MessageRoleUser:
			who = "Student"
		case model.MessageRoleSystem:
			continue
		}
		at := m.CreatedAt.In(model.SchoolZone).Format("2006-01-02 15:04")
		text := withImageNotes(strings.TrimSpace(m.Content), images[m.ID])
		lines = append(lines, fmt.Sprintf("[%s] %s: %s", at, who, text))
		students = append(students, m.Role == model.MessageRoleUser)
	}
	return lines, students
}

func transcriptHash(lines []string) string {
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}

type transcriptChunk struct {
	text    string
	prompts int // student messages in it
}

// chunkTranscript splits at message boundaries so that each chunk holds at
// most max characters; a single longer message is a chunk of its own.
func chunkTranscript(lines []string, students []bool, max int) []transcriptChunk {
	var out []transcriptChunk
	var cur []string
	size, prompts := 0, 0
	flush := func() {
		if len(cur) > 0 {
			out = append(out, transcriptChunk{text: strings.Join(cur, "\n"), prompts: prompts})
		}
		cur, size, prompts = nil, 0, 0
	}
	for i, l := range lines {
		n := len([]rune(l)) + 1
		if size > 0 && size+n > max {
			flush()
		}
		cur = append(cur, l)
		size += n
		if students[i] {
			prompts++
		}
	}
	flush()
	if len(out) == 0 {
		out = []transcriptChunk{{}}
	}
	return out
}

type chunkResult struct {
	level   model.ICAPLevel
	reason  string
	prompts int
}

// combineChunks gives the chat the level with the most student prompts
// across its chunks; a tie goes to the higher level. The reason is the one
// of that level's chunk with the most prompts (D-028 Q-4).
func combineChunks(rs []chunkResult) (model.ICAPLevel, string) {
	weight := map[model.ICAPLevel]int{}
	for _, r := range rs {
		weight[r.level] += r.prompts
	}
	var best model.ICAPLevel
	bestWeight := 0
	for _, l := range model.ICAPLevels { // highest first, so a tie keeps it
		if weight[l] > bestWeight {
			best, bestWeight = l, weight[l]
		}
	}
	if best == "" { // no student prompt at all
		best = rs[0].level
	}
	reason, most := "", -1
	for _, r := range rs {
		if r.level == best && r.prompts > most {
			reason, most = r.reason, r.prompts
		}
	}
	return best, reason
}

func icapUserMessage(task *model.Task, transcript string, part, parts int) string {
	instructions := "(none)"
	if task.Description != nil {
		if t, _ := InstructionsText(*task.Description); t != "" {
			instructions = t
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Task title: %s\n\nTask instructions:\n%s\n\n", task.Title, instructions)
	if parts > 1 {
		fmt.Fprintf(&b, "This chat is too long for one message. This is part %d of %d; classify the student's engagement in this part.\n\n", part, parts)
		fmt.Fprintf(&b, "Transcript, part %d of %d:\n%s", part, parts, transcript)
	} else {
		fmt.Fprintf(&b, "Transcript:\n%s", transcript)
	}
	return b.String()
}

// ICAPQueue puts chats on the queue for classification: the ChatQueuer of
// Complete task and the task end, the ended-task check's sweep, and the
// re-run after the ICAP settings change.
type ICAPQueue struct {
	repo   repository.ICAPRepository
	enq    queue.Enqueuer
	source string
	now    func() time.Time
}

func NewICAPQueue(repo repository.ICAPRepository, enq queue.Enqueuer, source string) *ICAPQueue {
	return &ICAPQueue{repo: repo, enq: enq, source: source, now: utils.Now}
}

// QueueChat queues one completed chat (I-1, SS-4, E-3).
func (q *ICAPQueue) QueueChat(ctx context.Context, chatID uuid.UUID) error {
	if err := q.repo.MarkQueued(ctx, chatID, q.now()); err != nil {
		return err
	}
	err := q.enq.Enqueue(ctx, queue.ClassifyChat{ChatID: chatID}.Task(q.source))
	if errors.Is(err, queue.ErrAlreadyQueued) {
		return nil
	}
	return err
}

// Due is the chats the ended-task check queues again: Pending for over an
// hour, and Failed ones under the re-run limit (D-028 Q-3). It only reads.
func (q *ICAPQueue) Due(ctx context.Context, now time.Time) ([]queue.Task, error) {
	before := now.Add(-ICAPStuckAfter)
	ids, err := q.repo.Stuck(ctx, before, before, ICAPMaxRequeues)
	if err != nil {
		return nil, err
	}
	out := make([]queue.Task, len(ids))
	for i, id := range ids {
		out[i] = queue.ClassifyChat{ChatID: id}.Task(queue.SourceScheduler)
	}
	return out, nil
}

// RequeueFailed queues every Failed chat again after an Admin changed the
// ICAP connection, model or prompt (D-028 Q-3).
func (q *ICAPQueue) RequeueFailed(ctx context.Context) (int, error) {
	ids, err := q.repo.ResetFailed(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range ids {
		if err := q.QueueChat(ctx, id); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
