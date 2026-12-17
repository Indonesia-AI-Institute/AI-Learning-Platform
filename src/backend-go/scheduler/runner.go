package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// RunStore is the run log (repository.SchedulerRunRepository).
type RunStore interface {
	Start(ctx context.Context, job string, at time.Time) (uuid.UUID, error)
	Finish(ctx context.Context, id uuid.UUID, status string, found, enqueued int, errText *string, at time.Time) error
	Paused(ctx context.Context, job string, at time.Time) error
	ConsecutiveFailures(ctx context.Context, job string) (int, error)
}

// TickClaimer makes a tick run once (SC-6). The Asynq Scheduler enqueues
// the same trigger every tick, so the trigger cannot carry a per-tick ID;
// the run claims its tick instead.
type TickClaimer interface {
	Claim(ctx context.Context, job string, tick time.Time) (bool, error)
}

// RedisTicks claims a tick with SET NX, kept an hour.
type RedisTicks struct{ rdb redis.UniversalClient }

func NewRedisTicks(rdb redis.UniversalClient) RedisTicks { return RedisTicks{rdb: rdb} }

func (t RedisTicks) Claim(ctx context.Context, job string, tick time.Time) (bool, error) {
	key := "scheduler:tick:" + job + ":" + strconv.FormatInt(tick.Unix(), 10)
	err := t.rdb.SetArgs(ctx, key, "1", redis.SetArgs{Mode: "NX", TTL: time.Hour}).Err()
	if err == redis.Nil {
		return false, nil
	}
	return err == nil, err
}

// trigger is the scheduler:run payload.
type trigger struct {
	Job string `json:"job"`
}

// Runner handles the scheduler's triggers: one run of one job.
type Runner struct {
	jobs   map[string]Job
	paused map[string]bool
	runs   RunStore
	ticks  TickClaimer
	now    func() time.Time
}

func NewRunner(jobs []Job, paused []string, runs RunStore, ticks TickClaimer, now func() time.Time) *Runner {
	r := &Runner{jobs: map[string]Job{}, paused: map[string]bool{}, runs: runs, ticks: ticks, now: now}
	for _, j := range jobs {
		r.jobs[j.Name] = j
	}
	for _, p := range paused {
		r.paused[p] = true
	}
	return r
}

// Handle runs the job a trigger names. It never asks Asynq to retry: a
// failed run is recorded, and the next tick is the retry (SC-5).
func (r *Runner) Handle(ctx context.Context, t *asynq.Task) error {
	var p trigger
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		log.Error().Err(err).Msg("scheduler.bad_trigger")
		return nil
	}
	job, ok := r.jobs[p.Job]
	if !ok {
		log.Error().Str("job", p.Job).Msg("scheduler.unknown_job")
		return nil
	}
	started := r.now()
	tick := started.Truncate(time.Minute)
	claimed, err := r.ticks.Claim(ctx, job.Name, tick)
	if err != nil {
		log.Error().Err(err).Str("job", job.Name).Msg("scheduler.claim_failed")
		return nil
	}
	if !claimed {
		log.Debug().Str("job", job.Name).Time("tick", tick).Msg("scheduler.tick_already_run")
		return nil
	}
	return r.run(ctx, job, tick, started)
}

func (r *Runner) run(ctx context.Context, job Job, tick, started time.Time) error {
	logger := log.With().Str("job", job.Name).Time("tick", tick).Logger()
	if r.paused[job.Name] {
		if err := r.runs.Paused(ctx, job.Name, started); err != nil {
			logger.Error().Err(err).Msg("scheduler.record_failed")
		}
		logger.Info().Msg("scheduler.paused")
		return nil
	}
	id, err := r.runs.Start(ctx, job.Name, started)
	if err != nil {
		// Without its row the run is not recorded, so it does not run;
		// the next tick tries again.
		logger.Error().Err(err).Msg("scheduler.record_failed")
		return nil
	}
	found, enqueued, findErr := safeFind(ctx, job, tick)
	status, errText := model.RunSucceeded, (*string)(nil)
	if findErr != nil {
		msg := findErr.Error()
		status, errText = model.RunFailed, &msg
	}
	if err := r.runs.Finish(ctx, id, status, found, enqueued, errText, r.now()); err != nil {
		logger.Error().Err(err).Msg("scheduler.record_failed")
	}
	if findErr == nil {
		logger.Info().Int("found", found).Int("enqueued", enqueued).Msg("scheduler.run")
		return nil
	}
	logger.Error().Err(findErr).Int("found", found).Int("enqueued", enqueued).Msg("scheduler.run_failed")
	if n, err := r.runs.ConsecutiveFailures(ctx, job.Name); err == nil && n >= model.SchedulerAlertAfter {
		// SC-5. GET /admin/dashboard counts the same runs
		// (failing_scheduler_jobs, D-032) but the screen does not show it
		// (D-034), so this log line is the alert people see.
		logger.Warn().Int("failures_in_a_row", n).Msg("scheduler.alert")
	}
	return nil
}

// safeFind turns a panic in a job into a failed run.
func safeFind(ctx context.Context, job Job, tick time.Time) (found, enqueued int, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	return job.Find(ctx, tick)
}
