# AI Learning Platform API (Go)

The API of the AI Learning Platform, built on the
[hexa-go](https://github.com/erwinhermantodev/hexa-go) layout (Echo, GORM,
zerolog, viper): every route under `/api/v1`, REST and the SSE chat stream,
on PostgreSQL. It began as a port of a FastAPI backend, which was retired
on 2026-12-08 (decision D-002); its request validation and error bodies
(pydantic-style 422s) and cookies are kept, because the web app reads them.
Behaviour follows the PRD (`/Users/Project/IAII/docs/prd/prd.txt`) and the
decisions in `docs/decisions.md`.

The product is **class-centric** (decision D-001): a class has one owning
teacher, a start and an end date, and its own tasks and files. There are no
courses.

## Layout

```
main.go                      the commands (api, worker, scheduler, ping) and their wiring
queue/                       the job queue: Asynq over Redis, queues, task IDs, retries
worker/                      the worker command: one handler per task type
scheduler/                   the scheduler command: leader lease, job registry, run log
transport/http/routes/       routes.json (route table) + routes.go (access rules)
transport/http/handler/      one file per resource; request parsing in requests.go
transport/http/middleware/   auth, body decoding, CORS, trailing-slash redirects
service/                     business rules (PRD) and ownership checks
repository/                  GORM queries
repository/storage/          file bytes in an S3 bucket (MinIO); storage.Memory for tests
repository/llm/              every AI call, over github.com/voocel/litellm (PRD p.9, D-023): Chat
                             Completions via its compat provider (openai, gemini, custom), openrouter,
                             anthropic; task images as inline image blocks (D-012)
repository/agent/            direct and socratic tutors; prompts/ embeds their YAML
events/                      analytics events (WP-11): the PRD's catalog, the envelope, Emit
model/                       entities (the migrated schema) and response bodies
migrations/                  the schema: goose SQL files embedded in the binary, run by `migrate`
utils/                       config, DB, JWT, passwords, pydantic-compatible validation and JSON
utils/guardrail/             keyword banlist
dbtest/                      tests only: a mocked PostgreSQL (WP-20, see "Tests")
```

## Running it

The schema is created and migrated only by `backend-go migrate` (the
`migrate` service in Compose), which applies the goose files in
`migrations/` (WP-15, D-033); the other commands never change it. At
start they read the version from `goose_db_version` and log a warning if
it is not the newest file embedded in the binary.

### The schema and its migrations

`migrations/00001_baseline.sql` is the schema at the last Alembic
revision (`c8f3a1d7e5b2`, v3.7.0..v3.8.x), taken once with `pg_dump`;
`00002` drops `alembic_version`. `migrate` holds a Postgres advisory lock
while it runs (two at once: the second waits, then finds nothing to do)
and decides from what it finds:

| The database has | `migrate` does |
|---|---|
| `goose_db_version` | applies the pending files |
| `alembic_version` at `c8f3a1d7e5b2` | records the baseline as applied without running it (no row changes), then the rest |
| `alembic_version` at an older revision | refuses and changes nothing: upgrade it with a v3.7.0..v3.8.x `-migrate` image first |
| no tables | applies every file |
| tables but neither version table | refuses and changes nothing |

A migration that changes data says what it changed with `RAISE NOTICE`;
`migrate` opens its connection with `migrations.Open`, which logs each one
as `WRN migration notice` (a plain `sql.Open("pgx")` drops them). `00003`
logs one line per ID number it suffixed: `duplicate ID number 123456 on
user <id>: now 123456-2`. Keep that log from a production run.

A new migration is `migrations/NNNNN_<what>.sql` with `-- +goose Up` and
`-- +goose Down`, and `model/entities.go` changes in the same commit
(`TestModelsMatchSchema` checks every model against the migrated
schema; a new model goes in its list). A released file is never edited:
a fix is a new file. The baseline cannot be rolled back.

Configuration is the repo-root `.env.be` (`DATABASE_URL`, `SECRET_KEY`,
`ENCRYPTION_KEY`, `LLM_INTERNAL_HOSTS`, `CORS_ORIGINS`,
`ENABLE_BANLIST_FILTER`, ...). The LLM provider variables
(`DEFAULT_LLM_PROVIDER`, the provider keys, ...) are read only for the
one-time import into Admin Settings (D-027); `DEFAULT_TIMEOUT` and the
OpenRouter routing still apply to every call. Variables set in the environment win over
the file.

```bash
# from src/backend-go, with the dev stack's database and storage up
# (docker compose up -d db migrate minio). MinIO's S3 port is not
# published by default: add "127.0.0.1:9000:9000" to the minio service's
# ports in your local docker-compose.yml first.
DATABASE_URL=postgresql+asyncpg://USER:PASSWORD@localhost:5432/ai_learning \
  S3_ENDPOINT=localhost:9000 REDIS_URL=redis://localhost:6390/0 PORT=8001 go run .
```

`DATABASE_URL`, `S3_ENDPOINT` and `REDIS_URL` (any local Redis, e.g. the
test one below) are overridden here only because
`.env.be` points at the `db` and `minio` hosts, which resolve inside
Docker Compose only. The API refuses to start without storage
(`S3_ENDPOINT`, `MINIO_ROOT_USER`, `MINIO_ROOT_PASSWORD`; decision D-011:
it uses MinIO's root user from the same `.env.be` the `minio` container
reads), creates the bucket (`S3_BUCKET`, default `ailearning`) if it is
missing, and `GET /api/v1/health/ready` answers 503 while the bucket
cannot be reached, or Redis (`checks.redis`, D-016 Q-5: the API still
serves).

### With the dev stack and the frontend

`docker compose up -d --build` from the repo root runs `migrate` (this
image's `migrate` command), then this API as the `api` service on port 8000, the `worker` and the
`scheduler` (the same image, see below), then the frontend.

### Commands: api, worker, scheduler, migrate (D-016, D-033)

One binary and one image, three long-running commands and two one-shot
ones (the image's `ENTRYPOINT` is the binary, Compose passes the
command):

| Command | Does | Needs |
|---|---|---|
| `api` (default) | the HTTP API | Postgres, MinIO; Redis only for `/health/ready` (it serves without it) |
| `worker` | runs queued jobs: queues `critical` (6), `default` (3), `low` (1); `WORKER_CONCURRENCY` (default 10); on SIGTERM running jobs get 30 s | Postgres, MinIO, Redis |
| `scheduler` | one leader at a time runs the Asynq Scheduler; each tick enqueues a `scheduler:run` trigger that a scheduler process handles: it records a `scheduler_runs` row, calls the job's `Find`, which only enqueues work | Postgres, Redis |
| `migrate` | applies the schema migrations and exits (see "The schema and its migrations"); reads only `DATABASE_URL` | Postgres |
| `ping` | enqueues `system:ping` and waits up to 30 s for a worker to run it: a check that the queue works (`docker exec ailearning-worker ./backend-go ping`) | Redis |

The worker and the scheduler answer `/api/v1/health/live` and `/ready`
(Redis, database, and storage for the worker) on `PORT` inside their
container, so the image's `HEALTHCHECK` works for all three.

**Rules** (PRD p.9, p.27–28):
- Every task has an ID (`queue.Task.ID`, SC-6, E-6). An ID that is still
  queued, running or retained is `queue.ErrAlreadyQueued`: treat it as
  success, so a job enqueued twice runs once. Retries use Asynq's
  exponential backoff (3 by default; per type in `queue.typeLimits`). An
  archived task (its last attempt failed, timed out or crashed) is
  replaced by the next enqueue of its ID, with a `queue.archived_replaced`
  warning (WP-18).
- **AI jobs save before their timeout** (WP-18): the provider call ends
  15 s before the job does (`callContext`), so a provider that hangs on
  the last attempt is stored as Failed instead of leaving the item Pending.
- **Leader lease** (SC-2): key `scheduler:leader`, 60 s, extended every
  30 s; followers try every 15 s. A stopped leader releases it (handover
  in seconds); a dead one is replaced within about 75 s. A leader that
  fails to extend stops scheduling at once.
- **A tick runs once** (SC-6): the Asynq Scheduler sends the same trigger
  every tick, so the run claims `scheduler:tick:<job>:<minute>` with
  `SET NX` before it starts. A failed run is not retried; the next tick
  is the retry (SC-5). Three failures in a row log `scheduler.alert`
  (the Admin dashboard card is WP-10).
- Times are in `SCHOOL_TIMEZONE` (default `Asia/Jakarta`, SC-3). It moves
  only the scheduler's clock: class days, due dates and task ends are
  always Asia/Jakarta (UTC+7, `model.SchoolDay`) until a school outside
  WIB needs it (WP-17, D-043 Q-4).
- **Pause** a job with `SCHEDULER_PAUSED_JOBS=name,name` and a restart of
  the scheduler container (SC-7): its ticks are recorded as `paused`.
  `SCHEDULER_CRON_OVERRIDES=name=spec;name=spec` changes a spec (for
  testing). An unknown name in either stops the scheduler at start.

| Job | Cron | Does |
|---|---|---|
| `ended_task_check` | `*/15 * * * *` | E-1..E-6 (D-024): enqueues `task:end` (ID `task_end:<task>:<end unix>`) for each task whose end (due date, else class end 23:59 WIB) has passed and is not processed; the worker completes its open chats as `TASK_END` and marks the task (each completed chat is queued for ICAP). Then it re-queues stuck ICAP chats: Pending for over 1 h, and Failed for over 1 h with fewer than 3 re-runs (WP-6) |
| `essay_grading_check` | `*/15 * * * *` | WP-7 (D-029): re-queues `grade_essay` for essays of submitted attempts still Pending with no AI grade an hour after they were queued (a lost enqueue, Redis down at submit, no essay model yet); Failed essays wait for a grader |
| `task_image_sweep` | `0 * * * *` | enqueues `task_images:sweep` (ID per tick); the worker deletes task images no save used within 24 h (D-012 E-4) |

Adding a job: add it to `scheduler.Jobs`; adding a task type: a constant
in `queue`, its limits in `queue.typeLimits`, its handler in `worker.NewMux`.

### Docker

```bash
make docker-build        # ai-learning-platform-api-go:dev, ~40 MB
```

No `EXPOSE`; `HOST`/`PORT` are runtime-only (default `0.0.0.0:8000`), and a
`HEALTHCHECK` on `/api/v1/health/live`. It runs no migrations. Give it the
settings through Compose's `env_file: .env.be` rather than
`docker run --env-file`: `.env.be` builds `DATABASE_URL` from
`${POSTGRES_*}`, which Compose expands and `docker run` does not.

## Tests

```bash
make test                  # unit and service tests, no database
go test -race ./...
go vet ./...
go test -coverprofile=cover.out ./... && go tool cover -func=cover.out | grep -v 100.0%
```

Every package's own tests cover all of its statements (WP-20), with no
service running; the last command prints only what is not covered. CI
does not check the figure.

The database is mocked by `dbtest`, which compares SQL text and never
runs it, so 100% here does not say that a query is right: that is for the
tests on `POSTGRES_TEST_URL`.

| Use | For | How it answers |
|---|---|---|
| `dbtest.Open(t, steps...)` | a repository | exactly these statements, in this order; `Faults` gives one failing variant per statement |
| `dbtest.NewWorld(steps...)`, `Sweep` | a service or a route | each statement by the first step it matches, in any order; `Sweep` runs the call again with each statement failing |
| `dbtest.Server(t, steps...)` | code that opens its own connection (`utils.InitDB`, `migrate`, `main.go`) | the same, over the PostgreSQL protocol |

`transport/http/handler/routes_test.go` has one line per route in
`routes.json` (`TestEveryRouteIsCalled` fails without it): its good
request, its answer without rows, with a bad ID, with a bad body and with
each statement failing. `main_test.go` starts every command on the fakes
and stops it with SIGTERM.

The PRD's rules are tested in `service/` against in-memory repositories
(`service/fakes_test.go`): class names, dates and states, invitation codes,
joining, chats in Upcoming/Ended classes, files, R-3. The request limits
are tested in `transport/http/handler/class_requests_test.go`, the route
table in `transport/http/routes/routes_test.go`.

The schema's tests are in `migrations/`, against a real Postgres, skipped
unless `POSTGRES_TEST_URL` is set (CI's `test-schema-migrations` job runs
them). They drop every table, so the database's name must contain
"test": `migrate`'s decision table, two runs at once, the schema rules
(limits, uniques, cascades, generated columns) and every model against
the schema:

```bash
docker run -d --rm --name pg-test -p 5433:5432 -e POSTGRES_USER=test \
  -e POSTGRES_PASSWORD=test -e POSTGRES_DB=test postgres:15-alpine
POSTGRES_TEST_URL='postgresql://test:test@localhost:5433/test?ssl=disable' \
  go test -race -count=1 ./migrations/
docker stop pg-test
```

File storage is tested against `storage.Memory`; the MinIO adapter has
its own test against a real server, skipped unless `S3_TEST_ENDPOINT` is
set (CI's `test-storage-integration` job runs it):

```bash
docker run -d --name minio-test -p 9100:9000 -e MINIO_ROOT_USER=test -e MINIO_ROOT_PASSWORD=testtest \
  cgr.dev/chainguard/minio@sha256:d55f7d1f66811a6c43e045dcbda56809e1d7517af3e873db801970799a4a30b1 server /data
S3_TEST_ENDPOINT=localhost:9100 S3_TEST_ACCESS_KEY=test S3_TEST_SECRET_KEY=testtest \
  go test ./repository/storage/ -run TestMinIO -v
docker rm -f minio-test
```

The queue, worker and scheduler are unit-tested against an in-memory
Redis (`miniredis`). Three tests need a real Redis and are skipped unless
`REDIS_TEST_URL` is set (CI's `test-queue-integration` job runs them): a
ping run end to end, the same ID twice runs once, and leader failover.
Each package empties its own database (`queue.TestDB*`), so never point
`REDIS_TEST_URL` at a Redis whose data matters:

```bash
docker run -d --name redis-test -p 6390:6379 redis:8-alpine
REDIS_TEST_URL=redis://localhost:6390/0 go test -race ./queue/ ./worker/ ./scheduler/ -run Redis -v
docker rm -f redis-test
```

### Behaviour worth knowing

| Case | Behaviour |
|---|---|
| Error before a chat reply starts (session not found/ended, class not Active, banned word, provider down) | an HTTP error (`404`/`403`/`400`, provider failure `502`, no first word in 30 s `504`), never a stream that breaks; the student's message is already stored, so `POST /chat/sessions/{id}/retry` asks again |
| Stream format | one JSON event per `data:` line: `{"t":"token"}`, then `{"done":true}`, or `{"error":"The tutor could not reply. Try again."}` when the provider fails or a token takes over 30 s mid-reply |
| Stream fails or client disconnects mid-reply | reply marked `aborted` and left out of later context; Retry gives a new reply to the same message (D-031 Q-3) |
| Long chats | every turn is kept; once the history passes the context budget the oldest turns are summarised by the Chat model into `chat_sessions.context_summary`, reused until more turns fall out (D-031 Q-2) |
| Logout | revokes the cookie's token as well as a Bearer token; logging out twice is `200` |
| Negative `skip`/`limit` where unbounded | treated as `0` |
| `null` for `title`, `is_active` or `agent_id` in a task update | ignored (a task always has an agent) |
| Anthropic provider, several system messages | joined into one |
| Provider answers 429 or 5xx | retried twice with backoff (0.5 s doubling, `Retry-After` honoured up to 60 s) |
| Provider answers 409, or the connection drops mid-request | not retried: the request may have reached the provider, and a repeat could bill twice (D-023) |
| `DEFAULT_MAX_TOKENS=0` | `max_tokens` is left out, so the provider's default applies |

The banlist checks every user message in the session's context, so after
one banned message every later message in that session is refused too.

## Accounts and approval

Accounts have a role (`student`, `teacher`, `admin`) and a status
(`pending`, `active`, `rejected`, `suspended`). The schema comes from
Alembic revision `0b4656e6c1bd`, which backfilled every existing account as
`active`.

- **Registration** (`POST /auth/register`) takes `id_number` (the school
  ID, required) besides name, email and password, accepts only `student` or
  `teacher`, and creates a **pending** account: `201` with the user, no
  token, no cookie.
- **Sign-in** checks the password first, then the status. A pending,
  rejected or suspended account gets `403` with
  `{"detail": {"code": "account_pending", "message": "..."}}` (likewise
  `account_rejected`, `account_suspended`). The token response adds
  `role` and `must_change_password`.
- **Every authenticated request** re-checks the status, so suspending an
  account locks out its open sessions at once. An account with
  `must_change_password` (created or reset by an admin) gets `403`
  `password_change_required` everywhere except `GET /auth/me` and
  `POST /auth/change-password`.
- **First-run setup.** While no admin exists, `POST /setup/admin` creates
  one for whoever holds the setup code: `SETUP_CODE` from `.env.be`, or a
  code generated at start and logged at WARN (`docker logs
  ailearning-api-go`); it changes on every restart. Case, spaces and
  hyphens don't matter. Once an admin exists, setup answers `409` for
  good.
- **Admins** manage accounts under `/admin/users` and also get the teacher
  view of **every** class, task, enrollment list and analytics page.
  Creating a class as an admin requires `owner_id`, naming an active
  teacher. A teacher who still owns classes cannot be suspended (`409`,
  PRD R-3): reassign the classes first.

| Route | Access | Does |
|---|---|---|
| `GET /setup/status` | public | `{"setup_required": bool}` |
| `POST /setup/verify` | public | checks `setup_code` (`403` wrong, `409` done) |
| `POST /setup/admin` | public | creates the first admin (`setup_code`, `full_name`, `email`, `id_number`, `password`) |
| `POST /auth/change-password` | signed in | `current_password`, `new_password`; clears `must_change_password` |
| `GET /admin/users` | admin | filters `status`, `role`, `q` (name, email, ID), `skip`, `limit` |
| `GET /admin/users/summary` | admin | counts by status, active counts by role, classes |
| `GET /admin/dashboard` | admin | PRD A-1/DASH (D-021): `people` (`total`: every account not rejected; active by role, pending), `literacy` (the design's cards, D-034: `attempts_7d` submitted in the last 7 school days, `average_score` the mean final score in whole percents, `null` with none), `classes` (active, upcoming, ended from dates), `activity.chats_started_7d` and `chats_completed_7d` (`completed_at`, by the student or the task end; last 7 school days), `icap_mix` (chats completed in the last 30 school days by `effective_level`: `classified`, `not_classified`, `levels` and whole `percent` that add up to 100, largest remainder; D-032), `needs_attention` (pending registrations, attempts waiting for grading, `unreachable_providers`, `failing_classification_jobs`: chats whose ICAP job failed after its retries, `failing_scheduler_jobs`: jobs that ran in the last 24 hours whose last 3 finished runs failed, SC-5), the 4 newest `pending_registrations` and `recent_attempts` (score only when final). Only `average_score` may be `null`. The screen shows the design's cards and panels only (D-034); `activity`, `icap_mix` and `needs_attention` are kept for the PRD |
| `GET /admin/users/{id}` | admin | one account with its classes, last status change (and who made it), session and prompt totals; for students `literacy` (`status` not_taken, in_progress, grading or final; `score`, `max_score`, `percent` only when final) and the 3 newest `recent_chats`; for everyone `role_options` (each role `allowed` or blocked with the `reason` ChangeRole would give) |
| `POST /admin/users` | admin | creates an active account of any role; `id_number` required, optional `password` (8+ characters, letters and digits) or a generated one; returns it once as `temporary_password` |
| `POST /admin/users/{id}/approve` | admin | pending or rejected → active; optional body `role` (`teacher` or `student`) changes the requested role in the same transaction (PRD R-7) |
| `POST /admin/users/{id}/reject` | admin | pending → rejected |
| `POST /admin/users/{id}/suspend` | admin | active → suspended |
| `POST /admin/users/{id}/reactivate` | admin | suspended → active |
| `POST /admin/users/{id}/reset-password` | admin | new one-time `temporary_password`; the user must change it |
| `PATCH /admin/users/{id}` | admin | `full_name`, `email`, `id_number` with the Add user rules (A-3, D-043 Q-b); `422` at `body.email` / `body.id_number` "Already used by another account"; nothing else changes |
| `PATCH /admin/users/{id}/role` | admin | `role`; guarded (see below), no status change and no audit columns |
| `POST /admin/users/import/validate` | admin | dry run of a CSV import (`csv`, columns `full_name,email,id,role` and an optional `password`): the verdict on every row (`password_from_file`, never the password), nothing created |
| `POST /admin/users/import` | admin | creates the rows that pass; `created`, `skipped`, one-time `passwords`, and the same per-row verdicts |

An admin cannot reject, suspend or reset themselves, and the last active
admin cannot be suspended (`409`). A transition from the wrong status is a
`409`, an unknown user a `404`.

A bulk import takes the CSV as a string in the JSON body (`csv`), not as
a file upload: the browser reads the file with `File.text()` and posts it,
so an import is validated by the same body pipeline, and reports the same
pydantic-shaped errors, as every other route. The columns are
`full_name,email,id,role` (case and surrounding spaces in the header do
not matter, a UTF-8 BOM and CRLF endings are tolerated) and the role is
`teacher` or `student` — bulk creation of admins is not offered. At most
500 data rows, enforced on the server; a longer file is rejected whole,
never truncated. A file that cannot be read at all (no rows, a missing
column, over the cap) is a `400`; anything else is one row's `problem`
and leaves the other rows importable. Each created account is active with
a generated password it must change at first sign-in, exactly as
`POST /admin/users` makes one; those passwords are in the import response
and nowhere else — no route re-serves them. An email or ID number that
another account takes while the import runs is that row's `problem` too,
in the preview's words. Nothing is rolled back: if the database fails
partway, the accounts already created stand, the import stops there, and
every row says what became of it (`created + skipped` is always the number
of rows).

A role change runs under the same advisory lock as a status change and is
refused with a `409` when it would demote the caller themselves, take the
last active admin out of the admin role, or change the role of an account
with data in a class (PRD FIELDS, D-043 Q-6): one that owns a class, is
enrolled in one, or has a chat in one; the message says which and how many
("The role cannot change: this user has data in a class (2 classes
owned)."). Asking for the role the account already has writes nothing and
answers `200`.

An email or ID number is used once across every account, deleted ones
included: register, setup, Add user, the import and the edit compare the
email exactly and the ID ignoring case, and answer `422` located at the
field (`service.FieldErrors`; the import names it on the row instead).
Migration `00003` made the ID unique (`uq_users_id_number` on
`lower(id_number)`), suffixing older duplicates.
Suspending a teacher who owns classes is refused with the class names (up
to five, then "and N more").

## Tutor agents

A tutor agent is a named set of instructions that decides how the AI tutor
behaves in a task's chats: a persona (required) and an optional teaching
approach, guardrails and response style. The schema is Alembic revision
`31b79c141d01`, which seeds **Default assistant** with the `direct_tutor`
prompt word for word.

- **The prompt** a session chat sends is `service.AssemblePrompt`: a
  context paragraph (class, task title, task instructions), then each
  non-empty section under a `## Persona` / `## Teaching approach` /
  `## Guardrails` / `## Response style` heading. `{class_name}`,
  `{task_title}`, `{task_instructions}` and `{student_name}` in a section
  are filled in. It goes in through `injectSystemPrompt`, first, like
  every agent prompt (Critical Rule 4). The `/chat/direct/*` routes and a
  client `system_prompt` are gone (D-031 Q-5): the only chat is a task's.
- **Every task has an agent** (PRD p.7; `tasks.agent_id` is NOT NULL since
  revision `5d2c7a91e4b3`, which gave the default agent to tasks that had
  none).
- **Make default** shares the agent. **Delete** refuses the default, and
  an agent tasks still use (`409`, with the count: give those tasks
  another agent first).
- A task may name a shared agent or a private one of the **class's owner**,
  whoever edits it (an admin included); otherwise `404 "Tutor agent not
  found."` (T-8, WP-17).
- **Names are unique per scope** (WP-17, migration `00004`, ignoring case
  and outer spaces): among Shared agents `409` "An agent with this name
  already exists.", among one teacher's Private agents `409` "You already
  have an agent with this name." A duplicate is `"<name> (copy)"`, then
  `" (2)"`, `" (3)"`; a class copy names its agents the same way.
- **Teachers** write only their own **Private** agents under `/agents`
  (PRD T-15, D-025); an admin calling those routes gets `403` and uses
  `/admin/agents`. Admin agents are always Shared.

| Route | Access | Does |
|---|---|---|
| `GET /admin/agents` | admin | every agent with owner and `tasks_count`, default first |
| `POST /admin/agents` | admin | `name`, `description`, `persona`, `approach`, `guardrails`, `response_style`; shared, owned by the admin |
| `PUT /admin/agents/{id}` | admin | same body, replaces the agent's text |
| `DELETE /admin/agents/{id}` | admin | `204`; `409` for the default or an agent in use |
| `POST /admin/agents/{id}/default` | admin | makes it the default (and shared); returns the list |
| `POST /admin/agents/{id}/duplicate` | admin | `"<name> (copy)"`, shared, owned by the admin |
| `GET /agents?class_id=` | teacher, admin | what the user may attach to a task: shared and own (every agent for an admin); with `class_id`, shared and the class owner's private ones (`403` for a class the user does not manage) |
| `POST /agents` | teacher | same body as the admin form; a **Private** agent owned by the teacher (PRD T-15, D-025) |
| `PUT /agents/{id}` | teacher | edits the teacher's own Private agent; another teacher's is `404`, a Shared one `403` "Only an admin can change a Shared agent." |
| `DELETE /agents/{id}` | teacher | `204`; same `404` / `403`, `409` while a task uses it |
| `POST /agents/{id}/duplicate` | teacher | any agent the teacher can see (Shared or own) into a new Private agent of theirs, `"<name> (copy)"` |

## Classes

Alembic revision `5d2c7a91e4b3` made the schema class-centric (D-001,
D-006): courses are gone; each class got an owner (its course's teacher),
dates, and its own copy of its course's tasks and files; chats moved to
the copy in the student's class.

- **Fields** (PRD p.6): name 3–80, unique among the owner's classes that
  have not ended (any case); description up to 300; `start_date` and
  `end_date` as `YYYY-MM-DD`, end on or after start. An admin names the
  owner (`owner_id`, an active teacher) and may reassign it; a teacher's
  classes are their own.
- **State** is derived, never stored: **Upcoming** before the start date,
  **Active** from the start to the end date (inclusive), **Ended** after,
  on the school day in Asia/Jakarta.
- **Ended is read only for its teacher** (CLS-STATE, WP-17,
  `ClassService.checkEditable`): tasks, task images, files, student removal
  and the class delete answer `403` "This class has ended. You can only
  extend its end date."; an update may only move the end date later.
  Reading, the Chats tab and ICAP revision stay open. Admins are exempt.
- **Reassigning a class** to another teacher copies the Private agents of
  other owners its tasks use into the new owner's Private agents, and
  relinks the tasks (WP-17), so every task's agent stays Shared or the
  owner's.
- **Invitation codes** (PRD C-1–C-4): 8 characters from `A–Z` and `2–9`
  without `O` and `I`; valid 10 minutes; asking again returns the same
  code while it is valid, `renew` replaces it; an Ended class gets none
  (`409`). A student joins with `POST /enrollments/join` while the class
  is Upcoming or Active. An unknown or expired code answers `404` "This
  code is not valid. Ask your teacher for a new one." (SS-1); joining a
  class again returns the same enrollment with `200`.
- **Chats** open only while the class is Active: in an Upcoming class
  starting a chat is `403` "Chats open on <date>.", in an Ended class
  sending is `403` (read-only).
- **One chat per task** (D-024, PRD S-4..S-6, E-1..E-6): `POST
  /chat/sessions` returns the student's chat for the task (`201` new,
  `200` existing); `POST /chat/sessions/{id}/complete` (student, at
  least one message) makes it read-only. A task ends at its due date,
  else at the class end day 23:59 WIB; after that a new chat or a send is
  `403` "This task ended on <day>.", and `ended_task_check` locks open
  chats (`completed_by` `task_end`). Extending the due date or the class
  end reopens them; a student's own Complete stays. Tasks carry
  `ends_at`, `ended` and, for a student, `my_status` (`not_started`,
  `in_progress`, `completed`) and `my_chat_id`.
- **Messages** (PRD p.24, D-031): up to 4,000 characters (`422` "Messages
  can be up to 4,000 characters."), and up to 3 images (`image_ids`) when
  the Chat model accepts images: PNG or JPG, 5 MB each, uploaded first to
  `POST /chat/sessions/{id}/images` and read back from
  `GET /chat-images/{id}` by the student and the class's managers. They
  are stored under `chat-images/<class>/<chat>/<id>`; unattached ones are
  swept with the task images. A text-only model and the ICAP classifier
  see `[Image]`. A chat's session carries `prompts_count` and
  `accepts_images`; the history returns every message with its images.
- **Tasks** (PRD p.7): title 3–120, instructions (required), optional
  due date (the web app saves 23:59 Asia/Jakarta, D-012), an agent;
  newest first. Deleting a task deletes its chats and images; deleting a
  class deletes its tasks, files, images, enrollments and chats.
- **Instructions** are sanitised HTML (D-009): paragraphs, headings 2–4,
  bold, italic, lists, line breaks, `http(s)`/`mailto` links (given
  `rel="noreferrer noopener" target="_blank"`) and images with captions.
  Anything else is dropped, keeping its text. Empty instructions (no text
  and no image) are `422` "Enter the instructions for students."; more
  than 10 images `422` "A task can have up to 10 images." Plain text
  written before the editor was converted to `<p>` blocks by revision
  `c4a9e2d17f58`.
- **Task images** (PRD p.7): PNG, JPG or WebP by their bytes, up to 5 MB,
  stored under `task-images/<class_id>/<id>`. An upload has no task until
  a save uses it (`<img src="/task-images/<id>">`); an image of another
  class or task is stripped on save; one an edit removes is deleted; one
  no save used is swept after 24 hours. Readers: the class's admin and
  owner and its enrolled students; anyone else gets `404`.
- **The tutor** gets the title and the instructions as text, images named
  `[Image n: caption]`. When the Chat model accepts images (Admin
  Settings, D-027) the images go too, on the first student turn of every request
  (OpenAI-style `image_url` parts or Anthropic `image` blocks, base64:
  the providers cannot reach the private bucket).
- **Files** (PRD T-10, T-11): PDF, DOCX, PPTX, XLSX, TXT, PNG, JPG; up to
  25 MB each and 500 MB per class; a name already in the class gets a
  numbered suffix (`notes (2).pdf`). The bytes are in the storage bucket
  under `materials/<class_id>/<id>` (D-010), streamed through the API on
  download; deleting a file or its class removes the objects.
  Download only: nothing indexes them and the tutor does not read them.
  Enrolled students list and download them in any class state (S-7, SS-5);
  upload and delete stay the managers'.
- **Copying a class** (PRD p.6, TS-2, AS-5; D-018): a teacher copies any
  school class to themselves, an admin any class to an active teacher it
  names. The body has the class fields (name, dates; `owner_id` for an
  admin); without `description` the copy keeps the source's. Copied:
  description, tasks (created now in the source's order, due dates
  cleared) with the images in their instructions, the class's files
  (added by whoever copied, now), and agent links. A shared agent, or one
  the new owner owns, stays linked; any other (a Private agent of the
  source owner) is copied once as a Private agent of the new owner. Not
  copied: students, the invitation code, chats, ICAP results. Every file
  and image gets its own object, copied inside the bucket, so the copy
  keeps them when the source's are deleted (PRD p.36). Objects are copied
  first and the rows inserted in one transaction; a failure removes what
  was copied (`503` "The class could not be copied. Try again." when the
  bucket fails).
- **ICAP** is not on the Students tab: each chat's level is on the
  Chats tab (WP-6, D-030; the always-null `icap` field went with D-032). A
  student's **Literacy Score** (Students tab, T-5) is their final
  literacy percentage, `literacy_grading: true` while an essay still
  waits for a grade, and `null` if they have not taken the test.

| Route | Access | Does |
|---|---|---|
| `GET /admin/classes?state=&q=` | admin | class cards: owner, dates, state, task/student/file counts |
| `POST /admin/classes`, `GET/PUT/DELETE /admin/classes/{id}` | admin | body `name`, `description`, `owner_id`, `start_date`, `end_date` |
| `POST /admin/classes/{id}/invite-code` | admin | `{"renew": bool}` optional; `{code, expires_at}` |
| `GET/POST /admin/classes/{id}/tasks`, `PUT/DELETE /admin/tasks/{id}` | admin | tasks newest first with `agent_name` and `chats_count`; body `title`, `description`, `due_date`, `agent_id` |
| `GET/POST /admin/classes/{id}/materials` | admin | list; upload one multipart `file` (`201`) |
| `GET /admin/materials/{id}/download`, `DELETE /admin/materials/{id}` | admin | the stored file; delete it |
| `GET /admin/classes/{id}/students`, `DELETE …/students/{student_id}` | admin | enrolled students with their account `status` and `chats_count`; remove one |
| `POST /classes/`, `GET /classes/`, `GET/PUT/DELETE /classes/{id}` | teacher (own), admin | the same class fields; a teacher is the owner |
| `GET /classes/school?state=&q=` | teacher, admin | every school class as a card (PRD T-1), with `mine` when the viewer manages it (T-2) |
| `POST /classes/{id}/copy` | teacher, admin | copy any class (above); `201` with the new class's card; `404` unknown class, `409` name taken, `403` a teacher naming another owner |
| `POST /classes/{id}/invite-code` | teacher (own), admin | the admin route's rules for a class the user manages (D-018) |
| `GET /classes/{id}/card`, `GET /classes/{id}/students`, `DELETE …/students/{student_id}`, `GET/POST /classes/{id}/tasks` | teacher (own), admin | the teacher class detail (WP-8, D-030): the admin routes' handlers behind an owner check (`AdminCatalogService.ManagedClass`: `403` "Access denied." for another teacher, `404` "Class not found."); a teacher edits and deletes tasks with `PUT/DELETE /tasks/{id}` |
| `GET/POST /classes/{id}/materials`, `GET /materials/{id}/download`, `DELETE /materials/{id}` | teacher (own), admin; GET also enrolled students | the Materials tab; `MaterialService` checks `Manages`, or the enrollment for a read |
| `POST /tasks/class/{class_id}`, `GET /tasks/class/{class_id}` | teacher (own) / enrolled student | create / list a class's tasks |
| `POST /enrollments/join` | student | `{"code": "..."}`; the only way into a class (D-007: there is no enrol-by-class-ID route) |
| `POST /classes/{class_id}/task-images` | teacher (own), admin | one multipart `file`; `201 {id, url}`. Under `/classes`, not `/admin`, so the owning teacher's editor can use it too |
| `GET /task-images/{id}` | class admin, owner, enrolled student | the image, `Cache-Control: private, immutable`, `nosniff` |

A chat counts as **started** once its student has sent a message (S-8,
T-9, WP-17): "Chats (n)", the class Chats tab, the student's My chats and
dashboard, the teacher and admin dashboards and the admin catalog counts
all skip a chat with no student message (`repository.hasMessage`);
"started in the last 7 days" dates a chat by its first student message.

## ICAP classification (PRD I-1..I-10, JOB, REV; WP-6, D-028)

One ICAP level per completed chat (Interactive, Constructive, Active,
Passive; sent in lower case), never per prompt: the per-prompt
classifier and its `/analytics/*/classifications` routes are gone
(D-028 Q-2). Students never see a level, a reason or a revision.

- **The job.** A chat that completes (the student's Complete task, or
  the task end) is queued as `classify_chat` (ID `classify_chat:<chat>`,
  queue `critical`, 3 retries; `ICAPQueue`). The worker
  (`ICAPService.Classify`) sends the transcript (completed messages,
  `[YYYY-MM-DD HH:MM] Student|Tutor: …` in WIB) with the task's title
  and instructions to the ICAP classifier model and prompt from Admin
  Settings (`JobTarget("icap")`) and expects `{"level", "reason"}`.
  Over 60,000 characters it sends parts and keeps the level that covers
  most student prompts (a tie goes to the higher level).
- **States.** `ai_status` is `pending`, `ready` or `failed`; teachers see
  Failed as Pending (p.27). A failed job keeps a Ready result. With no
  model set, the chat stays Pending (`ai_error = no_model`). A re-run
  replaces the AI level only if the transcript changed
  (`ai_source_hash`).
- **Re-runs.** `ended_task_check` re-queues chats Pending for over 1 h
  and chats Failed for over 1 h with fewer than 3 re-queues
  (`ai_requeues`, counted once per job, not per attempt); a Settings
  save that changes any `icap.*` field re-queues every Failed chat.
- **Revision.** The class owner or an Admin sets a level and a reason of
  10–500 characters, while Pending too. The AI result is kept; the
  teacher's level wins (`effective_level`, a generated column), and
  every save is kept in `chat_classification_revisions`.

| Route | Access | Does |
|---|---|---|
| `GET /classes/{class_id}/chats?search=&task_id=&classifier=&skip=&limit=` | class owner, admin | the Chats tab: one row per chat with student, ID, task, `prompts`, `level` (effective), `classifier` (`AI` or `Teacher`), `ai_status` (`Pending` or `Ready`), `last_active`; `classifier` is `all`, `ai` or `teacher`; 20 a page |
| `GET /chats/{chat_id}/review` | class owner, admin | the review modal: student, task, messages, `ai` (status, level, reason, at), `revision` (level, reason, who, when) or `null`, `classifier` |
| `PUT /chats/{chat_id}/revision` | class owner, admin | `level`, `reason` (10–500 characters); `400` "Choose a level." or "Enter a reason of 10 to 500 characters.", `403` another teacher, `404` "Chat not found."; returns the review |

## Admin Settings: AI providers (PRD P-1..P-5, D-027)

| Route | Who | Body and answer |
|---|---|---|
| `GET /admin/settings` | admin | `general` (the literacy gate, read only: it is saved through `PUT /admin/settings/literacy`, D-035), `web` (below), `chat` (`connection_id`, `model`, `temperature`, `max_tokens`, `multimodal`), `icap` and `essay` (`connection_id`, `model`, `prompt`, `version`, `default_prompt`) |
| `PUT /admin/settings` | admin | any of `chat`, `icap`, `essay`, `web`; a section left out stays. Temperature 0–1, max tokens 256–8,192, a connection needs a model ID (≤ 200) and the other way round, a prompt 1–20,000 characters; `422` with the PRD's message. A changed prompt becomes its next version; one `settings_audit` row lists the changed fields |
| `GET /admin/ai-connections` | admin | `connections`: `id`, `name`, `type` (`openai`, `gemini`, `claude`, `openrouter`, `compatible`), `base_url`, `key_mask`, `status` (`connected`, `unreachable`, `not_tested`), `status_message`, `tested_at`, `used_by` |
| `POST /admin/ai-connections`, `PUT /admin/ai-connections/{id}` | admin | `type`, `name` (unique ignoring case, ≤ 60), `api_key` (required on create except `compatible`; blank on edit keeps it), `base_url` (blank = the type's default; `https://` unless the host is in `LLM_INTERNAL_HOSTS`). A new type, key or address is Not tested again; on a connection a job uses it is tested on save (PRD flow 9, D-043 Q-3): a failed test saves nothing (`409` with the reason and the jobs it still serves) |
| `DELETE /admin/ai-connections/{id}` | admin | `204`; `409 {"detail": {"message", "used_by"}}` while a job uses it |
| `POST /admin/ai-connections/{id}/test` | admin | lists the provider's models (OpenRouter: `/models/user`, which checks the key) and stores `Responded in N ms` or why it failed |

Only a tested connection serves models (PRD flow 9, D-043 Q-c): `PUT
/admin/settings` refuses a newly chosen connection that is not `connected`
(`422` "Test this connection first. Only a connection that passed its test
can serve models."); a job keeps a connection it already had.

The tutor reads the Chat model on every reply (`AISettingsService.ChatTarget`);
with none set the reply fails with `502` (the chat shows its send-failed
note) and the log says `No chat model is set in Admin Settings.` The Admin
Dashboard's `unreachable_providers` counts connections whose last test
failed.

## Web search and fetch (PRD P-6, P-7, AGENT-FIELDS; WP-5b, D-035)

Settings' second tab, on the `school_settings` row (revision
`b6e2f9c4d8a1`). Keys are sealed like a connection's and shown only as
`key_mask`; a blank key keeps the stored one, and changing the provider
or reader clears it.

| Route | Who | Body and answer |
|---|---|---|
| `PUT /admin/settings` `web.search` | admin | `enabled`, `provider` (`tavily`, `brave`, `serpapi`, `google`, `searxng`), `api_key` (needed while on, except SearXNG), `engine_id` (Google), `url` (SearXNG; `http://` only for `LLM_INTERNAL_HOSTS`), `results` 1–10, `safe_search`, `blocked_domains` (≤ 200) |
| `PUT /admin/settings` `web.fetch` | admin | `enabled`, `mode` (`direct`, `reader`), `reader` (`jina`, `firecrawl`), `api_key` (reader mode), `timeout` 1–30 s, `max_page_mb` 1–5, `respect_robots`, `allowed_domains` (≤ 200; empty = any public site) |
| `POST /admin/settings/web/test-search` | admin | `{search, query?}`, the draft as the tab has it: `{ok, message, count, ms}` ("5 results in 380 ms.") |
| `POST /admin/settings/web/test-fetch` | admin | `{fetch, url}`: `{ok, message, bytes, ms}` ("Fetched 38 KB in 520 ms.") or why not |
| `GET`/`PUT /admin/settings/literacy` | admin | `{require_literacy_test}` (P-0, on the Literacy test page); a change writes a `settings_audit` row |
| `GET /agents/web-tools` | teacher, admin | `{search, fetch}`: whether Settings has each tool on, for the agent form's switches |

An agent has `web_search` and `web_fetch` (default off; a class copy
keeps them). A reply uses a tool only when Settings **and** the task's
agent have it on (`service/web_tools.go`): up to 3 rounds and 5 calls
through `GenerateTools`; what the tools returned goes in as a system
message after the context ("You used web tools…"), and the reply then
streams without tools, so every provider takes it. A provider that
refuses tools on the first round falls back to a plain reply
(`web_tools.unsupported` in the log). Up to 8 sources (fetched pages
first, then the top 3 results of each search, deduplicated by URL; D-036) are saved in `chat_histories.sources` and
sent as `{"sources": [...]}` just before `{"done": true}`; the history
and the chat review return them.

Fetching (`repository/web`) takes http(s) only; it resolves the host and
refuses loopback, private, link-local (cloud metadata), ULA, multicast and
reserved addresses, dials the checked IP, re-checks each of at most 3
redirects, uses no proxy, reads only HTML or plain text up to the size
limit, honours robots.txt (`AILearningPlatformBot`) when on, and gives the
tutor at most 20,000 characters. A reader service gets the URL only after
the same check.

## Analytics events (PRD p.35–38, EVT, METRICS; WP-11, D-040)

Every event in the PRD's catalog (43 names, `events/catalog.go`) is
recorded on the server; the web app sends nothing. A service embeds
`events.Hook` and calls `Emit` after the action succeeded; `main.go` gives
the API's services an emitter with source `api` and the worker's (task
end, ICAP, essays) one with source `worker`. The task end's events are the
scheduler's (`events.WithSource`, SC-8). Without an emitter `Emit` does
nothing, so tests need no wiring.

- **Never in the way.** `Emit` validates, then enqueues in a goroutine with
  a 500 ms limit and a context that outlives the request. A refused or
  unqueued event is logged by name only (`analytics.event_dropped`,
  `analytics.event_not_queued`) and lost; the action is never failed or
  slowed.
- **One row per event.** Each event is its own `analytics:event` task on
  the `low` queue (ID `analytics_event:<event_id>`, kept 10 minutes,
  3 retries as the PRD's diagram says (p.36, D-043), 10 s). The worker
  re-validates it and inserts it with `ON CONFLICT (event_id) DO
  NOTHING`; a bad payload is dropped, not retried, and a write that fails
  on the last try is archived in Asynq.
- **No content.** A property must be in the event's catalog entry with
  its type; a property named like content (`reason`, `prompt`) must have a
  closed set of codes (`events.Codes`). Message text, answers, reasons,
  passwords, names and file names are never recorded
  (`TestNoContentProperties`).
- **Envelope.** `user_id`, `role` and `session_id` come from the signed-in
  user (the auth middleware puts them on the request's context); a job's
  events name the chat's or attempt's student. `session_id` is the access
  token's `sid` claim, new at each sign-in; a token from before WP-11 has
  none. A failed sign-in with an unknown email has no user.
- **Buckets** (`events/buckets.go`, D-040 Q-5): `length_bucket` 1-49,
  50-199, 200-999, 1000+ characters; `size_bucket` <100KB, 100KB-1MB,
  1-10MB, 10MB+.
- **Not recorded:** a stuck chat re-queued by the ended-task check's sweep
  or after the ICAP settings change (the PRD's `trigger` has no code for
  them); the `.env.be` provider import at start-up.

Rows are kept indefinitely (PRD p.33). Reference SQL for the PRD's success
metrics; formulas and targets are set after the pilot (D-040 Q-2):

```sql
-- 1. Share of enrolled students who start each task.
SELECT t.id, t.title,
       count(DISTINCT e.user_id)::float
         / NULLIF((SELECT count(*) FROM enrollments n WHERE n.class_id = t.class_id), 0) AS start_rate
FROM tasks t
LEFT JOIN analytics_events e ON e.task_id = t.id AND e.name = 'chat_started'
GROUP BY t.id;

-- 2. Share of started chats that are completed (by the student).
SELECT task_id,
       count(DISTINCT user_id) FILTER (WHERE name = 'task_completed')::float
         / NULLIF(count(DISTINCT user_id) FILTER (WHERE name = 'chat_started'), 0) AS completion_rate
FROM analytics_events
WHERE name IN ('chat_started', 'task_completed')
GROUP BY task_id;

-- 3. Share of chats Constructive or Interactive, per class (the level
--    teachers see, from the chats themselves).
SELECT t.class_id,
       avg((s.effective_level IN ('constructive', 'interactive'))::int) AS ci_share
FROM chat_sessions s JOIN tasks t ON t.id = s.task_id
WHERE s.effective_level IS NOT NULL
GROUP BY t.class_id;

-- 4. Share of AI classifications and essay grades left unrevised. A
--    revision event names the teacher, not the chat, so this reads the
--    records.
SELECT avg((teacher_level IS NULL)::int) AS icap_unrevised
FROM chat_sessions WHERE ai_level IS NOT NULL;
SELECT avg((revised_score IS NULL)::int) AS essays_unrevised
FROM literacy_answers WHERE q_type = 'ESSAY' AND ai_score IS NOT NULL;

-- 5. Time from task end to AI status Ready, for chats the end locked.
SELECT r.task_id, avg(r.occurred_at - e.occurred_at) AS to_ready
FROM analytics_events e
JOIN analytics_events r ON r.task_id = e.task_id AND r.name = 'classification_ready'
                       AND r.occurred_at >= e.occurred_at
WHERE e.name = 'task_ended'
GROUP BY r.task_id;
```

## Adding a route

1. Add the entry to `transport/http/routes/routes.json` and the handler method.
2. In `routes.go`, give it an access rule in `access` unless it is for any
   signed-in user (the default; nothing is public by accident), and list it
   in `withBody` if it takes a JSON body.
3. Test its rules in `service/` and its parser in `handler/`; add it to
   `routes_test.go` if its path could match another route.

`hexa-go add ...` can scaffold a model/service/handler, but its output uses
hexa-go's own response envelope and validator, so adapt it to the patterns
here.

## Literacy test and teacher dashboard (D-013, D-014)

Students take the test in the app (D-019 = A, D-020); an admin writes
the bank (A-7, D-026), and each essay is graded by AI in the background
(WP-7, D-029).

- **The job.** Submit scores the choices and, after its transaction,
  queues every essay as `grade_essay` (ID `grade_essay:<answer>`, queue
  `critical`, 3 retries, 5 min; `EssayQueue`, which sets `ai_queued_at`).
  A queue that is down does not fail the submit. The worker
  (`EssayGradingService.Grade`) sends the Essay grader prompt from Admin
  Settings (`JobTarget("essay")`) with the question as text
  (`QuestionText`: tables as `a | b` lines, images as
  `[Image n: caption (alt text)]`, never the picture itself), its rubric,
  the maximum score and the answer, and expects `{"score", "feedback"}`:
  a number from 0 to the maximum, rounded to a whole number with halves
  up (Q-1), and non-empty feedback (cut at 1,000 characters). Anything
  else is retried.
- **Outcome.** Saved through `UpdateAnswer`, so the attempt's score and
  final flag move in the same transaction: `AI_GRADED` with `ai_score`,
  `ai_feedback`, `ai_model`, `ai_prompt_version`; a grader's revision
  made while Pending stays `REVISED` and the AI grade fills in beside it.
  After the last retry: `FAILED` ("Needs manual grading", `ai_error`
  `invalid_output` or `provider_error`). With no essay model set it stays
  Pending (`ai_error = no_model`) and `essay_grading_check` tries again.
  A blank essay gets no AI call: score 0, feedback "No answer was given."
  (Q-2). A Failed or already graded essay is never graded again.

| Route | Access | Does |
|---|---|---|
| `GET /teacher/dashboard` | teacher, admin | the caller's classes by state (top 5 listed), students, chats since 00:00 WIB, recent chats, literacy average of final attempts |
| `GET /literacy/results?class=&status=&q=&skip=&limit=` | teacher, admin | `can_grade`, tiles, class options and one row per submitted attempt. `class` is `mine` (default), `all` (graders and admins only, else `403`) or a class id in scope; `status` is `needs_manual_grading`, `grading`, `ai_graded` or `revised` |
| `GET /literacy/attempts/{id}` | grader, admin | every answer with the student's choice or essay, AI grade, feedback and revision |
| `PUT /literacy/attempts/{id}/answers/{answer_id}/revision` | grader, admin | `score` (whole number, 0..max), `reason` (10–500 characters); essays only |
| `DELETE /literacy/attempts/{id}/answers/{answer_id}/revision` | grader, admin | back to the AI grade (`409` if none, or not revised) |
| `GET/PUT /admin/literacy/graders` | admin | the graders; body `user_ids`, active teachers only (`422`) |
| `GET /admin/literacy/teachers` | admin | every active teacher for the Graders tab: `classes` (names), `revisions` (essay grades they revised), `is_grader` |
| `GET /admin/literacy/questions?q=&type=&skip=&limit=` | admin | the live bank, newest first: `items` (`code` Q-1001, `title`, `type`, `max_score`, `image_count`, `updated_at`), `total`, `mcq_count`, `essay_count`; `q` searches title, text and code (A-7, D-026) |
| `POST /admin/literacy/questions`, `GET/PUT/DELETE /admin/literacy/questions/{id}` | admin | `title` (3–120), `type` (`MCQ`, `ESSAY`; fixed after creation, `422`), `prompt` (rich text, `service.CleanQuestion`: text or an image, alt text on every image), `max_score` (1–100); MCQ: `options` (exactly 4, 1–300 characters) and `correct_index` (0–3); essay: `rubric` (1–2,000). `422` with the design's message. Delete is soft (`204`): attempts keep their snapshot, and an empty bank stops the gate |
| `POST /admin/literacy/images` | admin | multipart `file` (PNG, JPG or WebP, at most 5 MB): `201 {id, url}`; the image attaches to the question whose save uses it, unattached ones are swept after a day |
| `GET /literacy-images/{id}` | signed in (also a student held at the test) | the image's bytes, `Cache-Control: private, max-age=86400, immutable` |
| `GET /literacy/test` | student | `state` (`not_started`, `in_progress`, `submitted`), `ready` (the bank has a question), the questions with the saved answers while in progress, and after submit the result: the choice score, and the essay score and total only once final |
| `POST /literacy/test/start` | student | starts the one attempt, or returns the one in progress; `409` if submitted or the bank is empty |
| `PUT /literacy/test/answers/{position}` | student | exactly one of `chosen_index` (0..options−1) or `essay_text` (at most 5000 characters, `null` or blank clears); `422` for the wrong kind |
| `POST /literacy/test/submit` | student | scores the choices, essays go Pending and are queued for AI grading; `409` if not started or already submitted |
| `GET /student/dashboard` | student | active classes, ongoing tasks, upcoming tasks (top 5 by due date), recent chats (5) and the literacy view |
| `GET/PUT /admin/settings/literacy` | admin | `require_literacy_test` (body, boolean), `gate_active`, `reason` (`off`, `no_questions` or `null`); the Settings page now uses `/admin/settings` |

A student who has not submitted is refused every other route with
`403 {"detail": {"code": "literacy_test_required", ...}}`, and
`GET /auth/me` carries `literacy_test_required`, while the setting is on
and the bank has a question (PRD p.21–22, G-1..G-3).

The total is `(mc + essay) / (mc_max + essay_max)` rounded to a whole
percent, and only once no essay is Pending or Failed. A Failed essay is
"Needs manual grading": a revision grades it by hand.
