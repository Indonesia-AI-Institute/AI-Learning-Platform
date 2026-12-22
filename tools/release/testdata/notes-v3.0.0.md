# 🎓 AI Learning Platform v3.0.0
## v3.0.0 (2026-12-10)

### Chores

- **schema**: Sync uv.lock with version 2.0.0 ([`639e1a5`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/639e1a56acda862234b6f1062ed0355ff70b8b74))

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

### Features

- Redis job queue, Asynq worker and scheduler service ([`a540c92`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/a540c929222dbea7f15763414e4bcd5d09313568))

WP-4's queue and scheduler slice (D-016). The Go image now runs three commands: api, worker and scheduler, plus `ping` to check the queue.

- queue: Asynq over Redis, queues critical/default/low (6/3/1), a task ID on every task (a duplicate is ErrAlreadyQueued, i.e. success), retries with backoff and timeouts per type, a "source" header. - worker: handlers for system:ping and task_images:sweep; the API's sweep goroutine is gone. - scheduler: a Redis leader lease (60 s, renewed every 30 s), each tick claimed once with SET NX, every run recorded in scheduler_runs (revision e5b8c2d94f17), no Asynq retry (the next tick is the retry), three failures in a row log scheduler.alert. Jobs: ended_task_check (stub, every 15 min) and task_image_sweep (hourly), in SCHOOL_TIMEZONE (Asia/Jakarta). SCHEDULER_PAUSED_JOBS pauses a job. - /health/ready reports checks.redis; the API still serves without Redis. - Compose (dev and prod): redis (password on stdin, AOF volume, no host port), worker and scheduler services. CI: test-queue-integration. - Unit tests are table-driven, the literacy ones included.

BREAKING CHANGE: every command needs REDIS_URL, and the compose files' redis service needs REDIS_PASSWORD in .env.be (see .env.be.example).

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- Teacher dashboard and literacy results with grading ([`e73fa1c`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/e73fa1cfe52d47b64b91459a3cd7b9de66b83f84))

The teacher dashboard (GET /teacher/dashboard: tiles, my classes, recent student chats) and the teacher literacy screens: results with filters, an attempt's answers, Revise and Restore AI grade for graders and admins, and the admin graders list. PRD rules over the designs (D-013, D-014): no "Reviewed" status, non-graders see scores only for their own classes.

Schema revision d7e3f1a95b20 adds the literacy tables; answers keep a snapshot of their question. The admin Students tab shows real literacy scores.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

### Breaking Changes

- Every command needs REDIS_URL, and the compose files' redis service needs REDIS_PASSWORD in .env.be (see .env.be.example).

---

**Full diff**: [v2.0.0...v3.0.0](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/compare/v2.0.0...v3.0.0)

---

**Getting started**: see the [README](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform#-quick-start) for Docker setup instructions.
