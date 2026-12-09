package scheduler

import (
	"context"
	"encoding/json"
	"time"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/queue"
)

// LeaseKey is the leader lock's key.
const LeaseKey = "scheduler:leader"

// Timing (SC-2): the lease lasts 60 s and the leader extends it every
// 30 s; a follower tries every 15 s, so it takes over within about 75 s of
// a leader dying, and at once after a clean stop (the lease is released).
type Timing struct {
	LeaseTTL   time.Duration
	RenewEvery time.Duration
	RetryEvery time.Duration
}

var DefaultTiming = Timing{LeaseTTL: 60 * time.Second, RenewEvery: 30 * time.Second, RetryEvery: 15 * time.Second}

// Service is one scheduler instance. Every instance serves the trigger
// queue; only the lease holder runs the Asynq Scheduler that fills it.
type Service struct {
	rdb    redis.UniversalClient
	jobs   []Job
	loc    *time.Location
	lease  *Lease
	runner *Runner
	timing Timing
}

func NewService(rdb redis.UniversalClient, jobs []Job, loc *time.Location, owner string, runner *Runner, timing Timing) *Service {
	return &Service{
		rdb: rdb, jobs: jobs, loc: loc, runner: runner, timing: timing,
		lease: NewLease(rdb, LeaseKey, owner, timing.LeaseTTL),
	}
}

// Run serves until ctx ends.
func (s *Service) Run(ctx context.Context) error {
	srv := asynq.NewServerFromRedisClient(s.rdb, asynq.Config{
		Concurrency: 2,
		Queues:      map[string]int{queue.Scheduler: 1},
		Logger:      queue.NewLogger("scheduler"),
	})
	mux := asynq.NewServeMux()
	mux.HandleFunc(queue.TypeSchedulerRun, s.runner.Handle)
	if err := srv.Start(mux); err != nil {
		return err
	}
	defer srv.Shutdown()

	for {
		held, err := s.lease.Acquire(ctx)
		if err != nil && ctx.Err() == nil {
			log.Warn().Err(err).Msg("scheduler.lease_error")
		}
		if held {
			s.lead(ctx)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(s.timing.RetryEvery):
		}
	}
}

// lead runs the Asynq Scheduler while this instance holds the lease. It
// stops the scheduler the moment a renewal fails, so two leaders never
// schedule at once, and releases the lease on a clean stop.
func (s *Service) lead(ctx context.Context) {
	sch := asynq.NewSchedulerFromRedisClient(s.rdb, &asynq.SchedulerOpts{
		Location: s.loc,
		Logger:   queue.NewLogger("scheduler"),
	})
	for _, j := range s.jobs {
		body, _ := json.Marshal(trigger{Job: j.Name})
		task := asynq.NewTaskWithHeaders(queue.TypeSchedulerRun, body, map[string]string{"source": queue.SourceScheduler})
		if _, err := sch.Register(j.Cron, task, queue.Options(queue.TypeSchedulerRun, queue.Scheduler, "")...); err != nil {
			log.Error().Err(err).Str("job", j.Name).Msg("scheduler.register_failed")
			return
		}
	}
	if err := sch.Start(); err != nil {
		log.Error().Err(err).Msg("scheduler.start_failed")
		return
	}
	log.Info().Int("jobs", len(s.jobs)).Str("location", s.loc.String()).Msg("scheduler.leader")

	t := time.NewTicker(s.timing.RenewEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			sch.Shutdown()
			release, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if err := s.lease.Release(release); err != nil {
				log.Warn().Err(err).Msg("scheduler.release_failed")
			}
			cancel()
			log.Info().Msg("scheduler.stepped_down")
			return
		case <-t.C:
			ok, err := s.lease.Renew(ctx)
			if ok {
				continue
			}
			sch.Shutdown()
			log.Warn().Err(err).Msg("scheduler.lease_lost")
			return
		}
	}
}
