# WP-4: Redis, Asynq workers and the Scheduler service — design and plan

**Date:** 2026-12-09
**Status:** approved 2026-12-09 (Q-1..Q-5 = A, image `redis:8-alpine`; D-016). Built on branch `feat/teacher-dashboard-literacy`
**WP:** WP-4 (`/Users/Project/IAII/docs/roadmap.md`), the queue and
scheduler slice (schedule days D6–D7). The storage slice shipped in
v2.0.0 (PR #13). The LiteLLM-style client (D8) stays in WP-4 but is not
part of this plan.
**Sources:**
- PRD pages: p.9 (architecture: Job queue, Workers, Scheduler), p.27–28
  (Scheduler service SC-1..SC-8, Registered jobs, Ended-task check
  E-1..E-6), p.37–38 (analytics events: low-priority queue, `source`).
- Design prototypes: none (no screens).
- Decisions: D-002 (Go only), D-010/D-011 (MinIO, same pattern for a
  bundled service), D-012 E-4 (the task image sweep moves to the
  scheduler).

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| ARCH-Q | Redis with Asynq: queues for ICAP, essays, analytics; retries with backoff; unique task IDs | Redis in both compose files. `queue` package: one Asynq client, three queues (`critical`, `default`, `low`), every enqueue needs a task ID, retries with Asynq's exponential backoff, max retry per task type | Q-1, Q-2 |
| ARCH-W | Go workers run queued jobs | A `worker` process (same image, own compose service) with a handler registry. First handlers: `system:ping` (test job) and `task_images:sweep` | Q-1 |
| ARCH-SCH | Scheduler: separate Go process on the Asynq Scheduler; only enqueues | A `scheduler` process (same image, own compose service). It never calls a provider or deletes files: it only finds due work and enqueues it | Q-1 |
| SC-1 | Asynq Scheduler; each job registered in code with name, cron, handler | `scheduler.Job{Name, Cron, Find}` registered in one list. Asynq's Scheduler fires a trigger task per tick; the scheduler's own small Asynq server runs `Find`, which enqueues the real work | — |
| SC-2 | One active scheduler; Redis lease renewed every 30 s; takeover within about a minute | Lease key `scheduler:leader`, `SET NX PX 60000`, renewed every 30 s with a compare-and-extend script; followers retry every 15 s. Only the leader runs the Asynq Scheduler. Worst-case takeover is about 75 s; typical is under 60 s | — |
| SC-3 | Asia/Jakarta by default | `SCHOOL_TIMEZONE` (default `Asia/Jakarta`) passed as the Asynq Scheduler's `Location`. The image ships `tzdata` | — |
| SC-4 | `scheduler_runs`: job, started, finished, found, enqueued, status, error | New table (migration below), one row per run, written by the scheduler | — |
| SC-5 | Failed run retried at next tick; 3 failures in a row → Scheduler alert | No in-run retry; the next tick runs it again. `SchedulerRunRepository.ConsecutiveFailures(job)` exists and is tested. The alert card itself is WP-10 (Admin dashboard) | — |
| SC-6 | Idempotent; every enqueued task has a unique ID | Trigger task ID = `job:<name>:<tick time>`. Work task IDs come from the item (e.g. `classify_chat:<chat id>`, E-6). Asynq rejects a duplicate ID (`ErrTaskIDConflict`), which counts as "already enqueued", not as an error | — |
| SC-7 | Pause a job by a configuration flag, no redeploy; adding a job = register it | Pause flag per job | Q-3 |
| SC-8 | Scheduler events carry `source: scheduler` | The `queue` client takes a `source` value now. The events pipeline is WP-11 | — |
| E-1..E-6 | Ended-task check | Registered as `ended_task_check`, every 15 minutes, as a stub that finds 0 items and records its run. The real body needs `ended_processed_at`, chat lock and `classify_chat`, which come with WP-3 (end lock, D12) and WP-6 | — (as scheduled) |
| D-012 E-4 | Unattached task images swept hourly, in the API until the scheduler takes it | New job `task_image_sweep`, hourly: the scheduler enqueues one `task_images:sweep` task; the worker deletes. The API's in-process ticker goes away | Q-4 |

**Out of scope here** (with the WP that takes it):
- The real ended-task check body, chat lock and `classify_chat`: WP-3 (end
  lock) and WP-6.
- Moving today's per-prompt classifier (a goroutine in
  `ConversationService`) onto the queue: D-003 is still OPEN, so WP-6.
- Essay grading jobs: WP-7. Analytics events on the `low` queue: WP-11.
- The Scheduler alert card in Needs attention: WP-10.
- The LiteLLM-style client: WP-4, D8, its own plan.

## Decisions needed from the user

**Q-1. How the three processes ship.**
- **A (recommended):** one Go binary and one image with three commands:
  `api` (the default, as today), `worker` and `scheduler`. Compose runs
  the same image three times. CI still builds three images (migrate,
  api-go, frontend) and nothing in `release.yml` changes.
- B: separate `-worker` and `-scheduler` images. That means two more
  Dockerfiles, two more CI builds and two more GHCR packages, with nothing
  gained, since all three share the code.

**Q-2. Redis in production.**
- **A (recommended):** bundle Redis in `docker-compose.prod.yml` the way
  MinIO is bundled: no host port, append-only file on a named volume,
  a password from `.env.be`. A managed Redis can still be used by
  changing `REDIS_URL`.
- B: assume an external, managed Redis, like Postgres. The prod compose
  then only reads `REDIS_URL`.
- Image: the official `redis:8-alpine`, pinned by digest. Valkey is a
  drop-in alternative if the Redis licence is a concern. Say so if you
  prefer it.

**Q-3. The pause flag (SC-7).**
- **A (recommended):** `SCHEDULER_PAUSED_JOBS=ended_task_check,...` in
  `.env.be`. Changing it needs a restart of the `scheduler` container
  only, not a new image. A paused tick writes a `scheduler_runs` row with
  status `paused`.
- B: a Redis key per job (`scheduler:paused:<job>`), read every tick.
  This takes effect with no restart, but it is invisible in config and
  needs `redis-cli` until an admin screen exists.

**Q-4. The task image sweep.**
- **A (recommended):** move it to the scheduler now (hourly job, the
  worker deletes), and remove the API's ticker. This is what D-012 E-4
  promised.
- B: leave it in the API for now.

**Q-5. When Redis is down.**
- **A (recommended):** the API still starts and serves. `/health/ready`
  reports `redis: down` with a 503, like MinIO. Enqueue calls fail with
  a logged error, which nothing in the API calls yet in this slice. The
  worker and the scheduler retry their connection with backoff and log it.
- B: the API refuses to start without Redis.

## Data

Alembic revision (new head after `d7e3f1a95b20`, the literacy revision), in `src/backend`:

```
scheduler_runs
  id               uuid PK
  job_name         varchar(64)  not null
  started_at       timestamptz  not null
  finished_at      timestamptz  null
  items_found      integer      not null default 0
  items_enqueued   integer      not null default 0
  status           varchar(16)  not null   -- running | succeeded | failed | paused
  error            text         null
  index (job_name, started_at desc)
```

- No backfill. Downgrade drops the table.
- `utils.SchemaRevision` moves to the new revision.
- Retention: not in the PRD. With 96 + 24 rows a day it stays small; no
  pruning in this slice.

## Rules

- **Queues:** `critical` (weight 6: `classify_chat`, essay grading later),
  `default` (3: sweeps, test job), `low` (1: analytics events, WP-11).
- **Enqueue:** `queue.Client.Enqueue(ctx, type, payload, opts)` requires
  a task ID. A conflict with an existing ID returns
  `queue.ErrAlreadyQueued`, which callers treat as success (SC-6, E-6).
  Default `MaxRetry` 3 with Asynq's exponential backoff, and a timeout
  per task type.
- **Scheduler loop:**
  1. Every instance tries the lease. The leader starts the Asynq
     Scheduler with every registered job; a follower waits.
  2. If it loses the lease (renew fails), it stops the Asynq Scheduler at
     once, so two leaders never schedule together.
  3. Each tick enqueues a trigger `scheduler:run` `{job, tick}` with ID
     `job:<name>:<tick RFC3339>` on the `scheduler` queue, consumed only
     by the scheduler process.
  4. The trigger handler checks the pause flag, writes a `running` row,
     calls `Find(ctx)`, which returns found and enqueued counts, then sets
     `succeeded` or `failed` with the error. The trigger itself has
     `MaxRetry 0` (SC-5: retry at the next tick).
- **Worker:** graceful stop on SIGTERM (Asynq's `Shutdown` waits up to
  `WORKER_SHUTDOWN_TIMEOUT`, 30 s), concurrency `WORKER_CONCURRENCY`
  (default 10).
- **Config** (new, in `.env.be.example`): `REDIS_URL`
  (`redis://:password@redis:6379/0`), `REDIS_PASSWORD` (used by the Redis
  container), `WORKER_CONCURRENCY`, `SCHOOL_TIMEZONE`,
  `SCHEDULER_PAUSED_JOBS` (if Q-3 = A).

## API

No new routes.

```
GET /health/ready   public   → adds "redis": "up" | "down" (503 when down)
```

## Frontend

None.

## Tests

- **Go unit:**
  - Job registry: names are unique, and each cron parses.
  - Trigger handler: writes the run row (succeeded, failed with the
    error, paused), with a fake `Find`.
  - Duplicate task ID counts as already queued.
  - `ConsecutiveFailures`.
  - Lease logic against an in-memory Redis
    (`github.com/alicebob/miniredis/v2`): acquire, renew, lose, takeover.
  - The race detector over all of it.
- **Go integration, real Redis** (new CI job, the same pattern as the
  MinIO storage job):
  - A test job runs end to end: enqueue `system:ping`, a worker runs it,
    and the result is seen.
  - The same ID enqueued twice runs once.
  - Leader failover: two schedulers, stop the leader, and the other
    schedules within 75 s.
- **Schema:** the migration test (upgrade and downgrade) gains
  `scheduler_runs`.
- **Frontend:** unchanged; lint, build and test run anyway.
- **E2E:** no UI. The proof is a run of the dev stack recorded in
  `evidence/2026-12-09-redis-asynq-scheduler/`:
  - `docker compose ps`, all healthy.
  - Worker log showing `system:ping` and `task_images:sweep`.
  - `scheduler_runs` rows after a tick. For the demo,
    `ended_task_check` gets a 1-minute cron via an env override.
  - A failover log: two scheduler containers, the leader is stopped, the
    other takes over.
  - No accounts are created and no LLM calls are made.

## Order of work

1. Migration `scheduler_runs`, the schema test, `SchemaRevision`.
2. `queue` package (client, queues, ID rule, errors) + unit tests.
3. `cmd` switch in `main.go` (`api` | `worker` | `scheduler`), config.
4. Worker process + `system:ping` + `task_images:sweep` handler; API
   ticker removed (Q-4).
5. Scheduler process: lease, job registry, trigger handler,
   `scheduler_runs` repository, `ended_task_check` stub,
   `task_image_sweep` job.
6. `/health/ready` reports Redis.
7. Compose: `redis`, `worker`, `scheduler` in both files
   (`docker-compose.yml` builds, prod pulls `-api-go` with a `command`).
8. CI: Redis integration job in `test-integration.yml`, listed in
   `pr-validate.yml` and `release.yml` like the storage job.
9. Repo checks (full-stack-check), dev stack run and evidence.

## Changes found while building

- **Per-tick IDs live in the run, not the trigger.** The Asynq Scheduler
  enqueues the same task every tick, so a trigger cannot carry
  `job:<name>:<tick>` as its task ID. The trigger has a generated ID; the
  run claims `scheduler:tick:<job>:<minute>` with `SET NX` (kept an hour)
  before it starts, and a second trigger for the same tick does nothing.
- **`/health/ready`** keeps its existing shape: `checks.redis` is `true` or
  `false` (not `"up"`/`"down"`), next to `checks.storage`.
- **Worker and scheduler health:** both serve `/api/v1/health/live` and
  `/ready` on `PORT` inside their container, so the image's `HEALTHCHECK`
  works unchanged for all three commands.
- **A fourth command, `ping`:** enqueues `system:ping` and waits for a
  worker to run it. It is the dev-stack proof and an ops check.
- **`SCHEDULER_CRON_OVERRIDES`** (`name=spec;name=spec`) was added for the
  demo cron; an unknown job name in it or in `SCHEDULER_PAUSED_JOBS` stops
  the scheduler at start.
- **Redis password** is fed to `redis-server` on stdin, so it is in
  neither the process list nor `docker inspect`; the healthcheck uses
  `REDISCLI_AUTH`. `REDIS_URL` is required by all commands.
- **Real-Redis tests** use one Redis database per package (`go test` runs
  packages in parallel and each test empties its database).
- **Takeover measured:** a killed leader was replaced after 55 s, a
  stopped one after 6 s (`evidence/2026-12-09-redis-asynq-scheduler/`).
- **Unit tests are table-driven** (the user's request, 2026-12-09), and
  the literacy slice's tests were converted too.

## Docs to update

- Repo: root `CLAUDE.md` (layout: the three processes, Redis), Go
  `CLAUDE.md` (queue rules: task IDs required, the scheduler only
  enqueues) and README (commands, env, jobs table), root `README.md`
  (compose services), `.env.be.example`.
- Workspace: `docs/status.md` rows ARCH-Q, ARCH-W, ARCH-SCH, SC-1..SC-8
  (E-1..E-6 stay Todo apart from the registration), `docs/roadmap.md`
  WP-4, `docs/schedule.md` D6–D7, `docs/worklog.md`.
