// Package queue is the job queue (PRD p.9, ARCH-Q): Redis with Asynq.
// The API and the scheduler enqueue; the worker process runs the jobs.
//
// Every task carries an ID (SC-6, E-6): enqueueing an ID that is still
// queued, running or retained is ErrAlreadyQueued, which callers treat as
// success, so a job enqueued twice runs once. An archived task (its last
// attempt failed, timed out or crashed) is replaced.
package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog/log"
)

// Queues. The worker serves the first three by weight; the scheduler
// queue carries only the scheduler's own triggers and is served by the
// scheduler process.
const (
	Critical  = "critical" // ICAP classification, essay grading (WP-6, WP-7)
	Default   = "default"  // sweeps, the test job
	Low       = "low"      // analytics events (WP-11)
	Scheduler = "scheduler"
)

// WorkerQueues are the worker's queues and their weights.
var WorkerQueues = map[string]int{Critical: 6, Default: 3, Low: 1}

// Task types.
const (
	TypePing           = "system:ping"
	TypeTaskImageSweep = "task_images:sweep"
	TypeSchedulerRun   = "scheduler:run"
	// TypeTaskEnd locks one ended task's chats (E-3, E-4); payload TaskEnd.
	TypeTaskEnd = "task:end"
	// TypeClassifyChat classifies one chat on the ICAP scale (PRD p.27,
	// WP-6); payload ClassifyChat.
	TypeClassifyChat = "classify_chat"
	// TypeGradeEssay grades one literacy essay answer (PRD p.17, WP-7);
	// payload GradeEssay.
	TypeGradeEssay = "grade_essay"
	// TypeAnalyticsEvent writes one analytics event (PRD p.35, WP-11) on
	// the low queue; payload events.Event.
	TypeAnalyticsEvent = "analytics:event"
)

// Sources: who enqueued a task (PRD p.38, SC-8). Sent as the task's
// "source" header, for the events pipeline (WP-11).
const (
	SourceAPI       = "api"
	SourceScheduler = "scheduler"
	SourceSystem    = "system"
)

// ErrAlreadyQueued is returned for a task ID that is already queued.
var ErrAlreadyQueued = errors.New("queue: a task with this ID is already queued")

// ErrNoTaskID is returned for a task without an ID.
var ErrNoTaskID = errors.New("queue: every task needs an ID")

// Task is a job to enqueue.
type Task struct {
	Type    string
	ID      string
	Payload any    // encoded as JSON; nil for none
	Queue   string // Default when empty
	Source  string
	// Retention keeps a finished task (and its result) this long, so its
	// ID stays taken. Zero: removed once done.
	Retention time.Duration
}

type limits struct {
	maxRetry int
	timeout  time.Duration
}

// Retries use Asynq's exponential backoff. The scheduler's trigger is
// never retried: a failed run is tried again at the next tick (SC-5).
var typeLimits = map[string]limits{
	TypePing:           {3, 30 * time.Second},
	TypeTaskImageSweep: {3, 5 * time.Minute},
	TypeSchedulerRun:   {0, 5 * time.Minute},
	TypeTaskEnd:        {3, 5 * time.Minute},
	// Invalid output is retried up to 3 times (PRD p.27, JOB).
	TypeClassifyChat: {ClassifyChatRetries, 5 * time.Minute},
	// Invalid output is retried up to 3 times (PRD p.17, D-029).
	// The timeout outlasts one call: up to 3 x DEFAULT_TIMEOUT (180 s).
	TypeGradeEssay: {GradeEssayRetries, 5 * time.Minute},
	// One insert; a failing database gets 3 tries, then the event is
	// archived in Asynq (PRD p.36 diagram; D-040 Q-3 as amended by D-043).
	TypeAnalyticsEvent: {3, 10 * time.Second},
}

var defaultLimits = limits{3, 10 * time.Minute}

// Options are the Asynq options for a task of type typ.
func Options(typ, queueName, id string) []asynq.Option {
	l, ok := typeLimits[typ]
	if !ok {
		l = defaultLimits
	}
	if queueName == "" {
		queueName = Default
	}
	opts := []asynq.Option{asynq.Queue(queueName), asynq.MaxRetry(l.maxRetry), asynq.Timeout(l.timeout)}
	if id != "" {
		opts = append(opts, asynq.TaskID(id))
	}
	return opts
}

// NewTask builds the Asynq task for t, without its options.
func NewTask(typ string, payload any, source string) (*asynq.Task, error) {
	var body []byte
	if payload != nil {
		var err error
		if body, err = json.Marshal(payload); err != nil {
			return nil, fmt.Errorf("queue: encode %s payload: %w", typ, err)
		}
	}
	var headers map[string]string
	if source != "" {
		headers = map[string]string{"source": source}
	}
	return asynq.NewTaskWithHeaders(typ, body, headers), nil
}

// Enqueuer puts tasks on the queue.
type Enqueuer interface {
	Enqueue(ctx context.Context, t Task) error
}

// Client is the Enqueuer over Asynq.
type Client struct {
	c    *asynq.Client
	insp *asynq.Inspector
}

// NewClient enqueues through rdb, which the caller keeps and closes.
func NewClient(rdb redis.UniversalClient) *Client {
	return &Client{c: asynq.NewClientFromRedisClient(rdb), insp: asynq.NewInspectorFromRedisClient(rdb)}
}

func (c *Client) Enqueue(ctx context.Context, t Task) error {
	if t.ID == "" {
		return ErrNoTaskID
	}
	task, err := NewTask(t.Type, t.Payload, t.Source)
	if err != nil {
		return err
	}
	opts := Options(t.Type, t.Queue, t.ID)
	if t.Retention > 0 {
		opts = append(opts, asynq.Retention(t.Retention))
	}
	_, err = c.c.EnqueueContext(ctx, task, opts...)
	if errors.Is(err, asynq.ErrTaskIDConflict) && c.dropArchived(t) {
		_, err = c.c.EnqueueContext(ctx, task, opts...)
	}
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		return ErrAlreadyQueued
	}
	return err
}

// dropArchived deletes the task holding t's ID if Asynq archived it. Such a
// task never runs again, but it keeps its ID for up to 90 days. If another
// enqueue replaced it meanwhile, the next enqueue still leaves one task.
func (c *Client) dropArchived(t Task) bool {
	queueName := t.Queue
	if queueName == "" {
		queueName = Default
	}
	info, err := c.insp.GetTaskInfo(queueName, t.ID)
	if err != nil || info.State != asynq.TaskStateArchived {
		return false
	}
	if err := c.insp.DeleteTask(queueName, t.ID); err != nil && !errors.Is(err, asynq.ErrTaskNotFound) {
		log.Warn().Err(err).Str("id", t.ID).Msg("queue.archived_not_dropped")
		return false
	}
	log.Warn().Str("id", t.ID).Str("last_error", info.LastErr).Msg("queue.archived_replaced")
	return true
}

// OpenRedis makes a client for REDIS_URL. It does not connect yet: the
// API serves without Redis (D-016 Q-5), and the first command connects.
func OpenRedis(url string) (redis.UniversalClient, error) {
	opt, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("REDIS_URL: %w", err)
	}
	return redis.NewClient(opt), nil
}

// WaitForRedis pings until Redis answers or ctx ends, backing off from one
// second to thirty and logging each failure.
func WaitForRedis(ctx context.Context, rdb redis.UniversalClient) error {
	wait := time.Second
	for {
		err := rdb.Ping(ctx).Err()
		if err == nil {
			return nil
		}
		log.Warn().Err(err).Dur("retry_in", wait).Msg("redis.unavailable")
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		wait = min(wait*2, 30*time.Second)
	}
}

// Attempt is which run of its task this is, from 1: retries done plus
// one. Outside a worker it is 1.
func Attempt(ctx context.Context) int {
	n, ok := asynq.GetRetryCount(ctx)
	if !ok {
		return 1
	}
	return n + 1
}
