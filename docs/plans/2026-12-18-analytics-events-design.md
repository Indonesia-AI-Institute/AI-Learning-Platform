# WP-11: Analytics events pipeline and catalog — design and plan

**Date:** 2026-12-18
**Status:** approved 2026-12-18 (D-040, all questions A)
**WP:** WP-11 (`/Users/Project/IAII/docs/roadmap.md`)
**Sources:**
- PRD pages: p.35–38 ("Analytics events": pipeline, event envelope,
  event catalog; "Success metrics"), p.9–10 (architecture: Redis queue,
  Go worker), p.33 (data retention: events kept indefinitely), SC-8
  (scheduler events carry `source: scheduler`)
- Design prototypes: none (no screen)
- Decisions: D-016 (one Go binary: api, worker, scheduler; Redis +
  Asynq), D-033 (WP-15: goose replaces Alembic), Q-1..Q-5 below

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| EVT (pipeline) | Every event goes on a low-priority Redis queue and a Go worker writes it to PostgreSQL; tracking never slows a request; if enqueueing fails, the API logs and carries on | `events.Emit` enqueues one Asynq task on the existing `low` queue (weight 1) with a short timeout; any error is logged (event name only) and swallowed; the worker's `analytics:event` handler inserts the row | — |
| EVT (envelope) | `event_id` (producer UUID, primary key, retries never double count), `name`, `occurred_at` (time of the action), `user_id`, `role` (empty for an unknown-email failed sign-in), `class_id`, `task_id`, `session_id` (one sign-in), `source` (api, worker, scheduler), `properties` (JSON; never message text, answers or passwords) | Table `analytics_events` with exactly these columns; the Asynq task ID is the `event_id` and the insert is `ON CONFLICT (event_id) DO NOTHING`; `occurred_at` set by the producer; `properties` built only from a typed allow-list per event (below) | Q-1 (session_id) |
| EVT (catalog) | 43 events in 8 areas (Auth, Accounts, Classes, Tasks, Materials, ICAP, Literacy, Settings), each with its key properties | Every catalog event emitted at the service call that does the action, after it succeeds (failure events where the failure happens); names and properties as the PRD spells them | — |
| SC-8 | Scheduler events carry `source: scheduler` | `task_ended` (from the ended-task check) and `classification_queued` with `trigger: ended_task_check` carry `scheduler`; worker events (`classification_*`, `essay_graded`, `essay_grading_failed`) carry `worker` | — |
| METRICS | Five success metrics; formulas and targets set after the pilot | The events hold what each metric needs; this WP writes the five as reference SQL in the Go README, no screen | Q-2 |
| Retention (p.33) | Events kept indefinitely, never purged | No purge job | — |

**Out of scope here:**
- The old per-session analytics (`/analytics/me`, `/analytics/class/:id`,
  `/analytics/task/:id`, `/analytics/sessions/:id`, `session_analytics`,
  `service/analytics.go`): a Python-era feature, unchanged. The new code
  is named `events` so the two are not confused.
- A metrics screen or dashboard (no design; formulas after the pilot).
- Client-side (browser) tracking: every catalog event is observable on
  the server, so nothing is sent from the web app.

## Decisions needed from the user

- **Q-1. `session_id` ("groups events from one sign-in").** Today's token
  has no sign-in ID (claims: `sub`, `role`, `iat`, `exp`).
  - **A (recommended):** add a `sid` claim (a new UUID per sign-in) to
    the access token; every event of that token carries it;
    `user_logged_out.session_minutes` = logout time − `iat`. Tokens issued
    before the release have no `sid`: their events have an empty
    `session_id` until the next sign-in (tokens last 60 minutes).
  - B: no `session_id` (always empty).
- **Q-2. Success metrics.** The PRD sets formulas and targets after the
  pilot.
  - **A (recommended):** events only, plus the five metrics as reference
    SQL in `src/backend-go/README.md` (share of enrolled students who
    start each task; share of started chats completed; share of chats
    Constructive or Interactive per class; share of AI levels and essay
    grades left unrevised; time from task end to AI status Ready).
  - B: also an admin API (`GET /admin/metrics`) with those five; a screen
    later with a design.
- **Q-3. One queue task per event, or batches.**
  - **A (recommended):** one Asynq task per event on `low`, ID = event_id,
    retention 10 minutes (dedupe window), 5 retries, 10-second timeout.
    Simple, and the PRD's retry rule falls out of the task ID. A school's
    volume (a message is 2–3 events) is far below Redis/Asynq limits.
  - B: a buffered writer that batches inserts (fewer rows written per
    second, more code, events can sit in memory).
- **Q-4. Order with WP-15.** WP-11 adds a table, so a schema revision.
  - **A (recommended):** WP-11 adds an Alembic revision now (Alembic is
    still the schema tool on `main`); WP-15's baseline is then built from
    whatever the Alembic head is when WP-15 starts (its plan names the
    head; it would move from `b6e2f9c4d8a1` to this revision).
  - B: wait for WP-15 and add WP-11's table as the first goose migration.
- **Q-5. `message_sent.length_bucket` and `material_*.size_bucket`.** The
  PRD names buckets but not their edges.
  - **A (recommended):** `length_bucket`: `1-49`, `50-199`, `200-999`,
    `1000+` characters; `size_bucket`: `<100KB`, `100KB-1MB`, `1-10MB`,
    `10MB+`. Edges in one Go table, so they can change after the pilot.
  - B: other edges (say which).

**Answered 2026-12-18 (D-040): every question A.**

## Data

Alembic revision (Q-4 A) after `b6e2f9c4d8a1`, `analytics_events`:

| Column | Type | Notes |
|---|---|---|
| `event_id` | `uuid` PK | from the producer |
| `name` | `varchar(64)` not null | catalog name; a `CHECK` is not used, so a new event needs no migration; the Go catalog rejects unknown names |
| `occurred_at` | `timestamptz` not null | time of the action |
| `user_id` | `uuid` null, FK `users(id)` `ON DELETE SET NULL` | users are never hard deleted, so the FK only guards typos |
| `role` | `varchar(16)` null | `admin`, `teacher`, `student`; null for unknown email |
| `class_id` | `uuid` null | no FK: a deleted class keeps its events |
| `task_id` | `uuid` null | no FK, same reason |
| `session_id` | `uuid` null | Q-1 |
| `source` | `varchar(16)` not null | `api`, `worker`, `scheduler` |
| `properties` | `jsonb` not null default `'{}'` | |
| `inserted_at` | `timestamptz` not null default `now()` | when the worker wrote it |

Indexes: `(name, occurred_at)`, `(class_id, occurred_at)`,
`(user_id, occurred_at)`. Downgrade drops the table. The Go entity goes in
`model/entities.go`; `utils.SchemaRevision` moves to the new revision.

## Rules

- **Never slows or fails a request.** `Emit` runs after the action
  succeeded, enqueues with a 500 ms context, and on any error logs
  `analytics event not queued` with the event name (never properties) and
  returns. A Redis outage loses those events, as the PRD accepts.
- **No content.** Properties come from a typed struct per event; there is
  no free-form map. A test walks the catalog and fails on any property
  named or typed like text content (`content`, `message`, `answer`,
  `password`, `prompt`, `text`, `reason`).
- **One source of truth.** `events/catalog.go` lists every PRD event with
  its allowed property keys; `Emit` refuses (logs, drops) an unknown name
  or key. A test checks the catalog against the PRD's list (43 names).
- **IDs.** `event_id` = `uuid.New()` at the call; the worker inserts with
  `ON CONFLICT DO NOTHING`, so an Asynq retry or a duplicate never counts
  twice.
- **Actor fields.** From the signed-in user (`user_id`, `role`) and the
  token's `sid` (`session_id`); worker and scheduler events have the
  chat's or answer's student as `user_id` where the PRD event is about
  that user (classification, essay), else empty.

### Catalog: where each event is emitted

| Event | Where (Go) | Properties |
|---|---|---|
| `user_logged_in` | `AuthService.Login` success | `role` |
| `user_login_failed` | `AuthService.Login` failure | `reason`: `wrong_password`, `deactivated` (the `SUSPENDED` state), `pending`, `rejected`, `unknown_email` |
| `user_logged_out` | `AuthService.Logout` | `session_minutes` |
| `password_changed` | `AuthService.ChangePassword` | `forced` true/false (from `must_change_password` before the change) |
| `registration_submitted` | `AuthService.Register` | `requested_role` |
| `registration_approved` / `registration_rejected` | `UserAdminService.ApproveAs` / `Reject` | `final_role`, `by_admin` |
| `user_created` | `UserAdminService.Create` (`form`), `Import` per created row (`csv`) | `role`, `source`, `by_admin` |
| `user_deactivated` / `user_reactivated` | `UserAdminService.Suspend` / `Reactivate` | `by_admin` |
| `password_reset_by_admin` | `UserAdminService.ResetPassword` | `target_user_id` |
| `class_created` / `class_copied` | `ClassService.Create` / `ClassCopyService.Copy` | `source_class_id` (copy only), `by_role` |
| `invitation_code_generated` | class create and code regenerate | `by_role` |
| `class_joined` | `EnrollmentService.Join` success | `class_state`: `upcoming` or `active` |
| `class_join_failed` | join by code refused | `reason`: `invalid_code`, `expired_code`, `class_ended` |
| `student_removed` | `AdminCatalogService.RemoveStudent` and the teacher's remove | `by_role` |
| `task_created` / `task_updated` / `task_deleted` | `TaskService.Create` / `Update` / `Delete` | `has_image`, `has_due_date`, `agent_visibility` |
| `task_opened` | a student's task detail read | `status` at open |
| `chat_started` | `SessionService.Start` when it creates a chat | `task_id` |
| `message_sent` | the session stream, once the message is stored | `length_bucket`, `has_image` |
| `tutor_reply_completed` | the session stream, reply stored | `first_token_ms`, `total_ms` |
| `tutor_reply_failed` / `tutor_reply_stopped` | the session stream: provider error or timeout / client gone (context cancelled) | `provider_type`, `error_code` |
| `task_completed` | `SessionService.Complete` | `prompts`, `minutes_active` |
| `task_ended` | the ended-task check (`task:end` handler), per task | `chats_locked` |
| `material_uploaded` / `material_downloaded` | `MaterialService.Upload` / `Open` | `file_type`, `size_bucket` |
| `classification_queued` | where `classify_chat` is enqueued | `trigger`: `complete_task` or `ended_task_check` |
| `classification_ready` / `classification_failed` | `ICAPService.Classify` success / last try failed | `level`, `seconds_since_queued`, `prompt_version` / `attempts`, `error_code` |
| `classification_revised` | `ChatReviewService.Revise` | `from_level`, `to_level` |
| `literacy_started` / `literacy_submitted` | `LiteracyTestService.Start` / `Submit` | `minutes` (submit) |
| `essay_graded` / `essay_grading_failed` | `EssayGradingService.Grade` | `score`, `attempts` |
| `essay_revised` | `LiteracyService.Revise` | `from_score`, `to_score` |
| `provider_added` / `provider_tested` | `AISettingsService.CreateConnection` / `TestConnection` | `provider_type`, `result` (test) |
| `settings_saved` | `AISettingsService.Save` | `fields_changed` (names, as the audit row has them) |
| `prompt_updated` | `AISettingsService.Save` when a prompt version is added | `prompt`: `icap` or `essay`, `version` |

## API

No route changes. The access token gains a `sid` claim (Q-1 A); the web
app does not read it.

## Frontend

None.

## Tests

- **Go (table-driven, `t.Run` cases):**
  - `events`: catalog matches the PRD's 43 names; unknown name or key
    dropped; content-like keys refused; `Emit` never returns an error and
    never blocks past its timeout (a stub queue that hangs or fails);
    bucket edges (Q-5).
  - Worker handler: inserts a row; the same `event_id` twice → one row;
    a bad payload is dropped, not retried forever.
  - Per area, the service emits the right event with the right properties
    on success, and none on a refused action (a recording emitter
    injected into each service).
  - Redis integration (`redistest`): an event enqueued by the API side is
    written by a worker to a throwaway Postgres.
  - `gofmt`, `go vet`, `go test -race ./...`.
- **Schema:** pytest for the revision (upgrade, downgrade, columns,
  indexes); `alembic check`.
- **Frontend:** unchanged; lint, build and tests run to show nothing
  moved.
- **E2E (Playwright, `evidence/<date>-analytics-events/`):** a short run
  as admin, teacher and student (sign in with a wrong password, sign in,
  create a class, join it, open a task, start a chat, send a message,
  complete the task, sign out), then a SQL query listing the events
  written, saved as the evidence (names, sources, properties; no content).
  It needs three temporary accounts (asked first, deleted after,
  `left_over = 0`) and one real tutor reply on the free model (asked
  first).

## Order of work

1. Branch `feat/analytics-events` off `main`.
2. Alembic revision, entity, `SchemaRevision`; pytest.
3. `events` package: catalog, envelope, `Emit`, buckets; tests.
4. Queue type `analytics:event` and the worker handler; tests.
5. `sid` claim (Q-1) and the actor helper.
6. Emit calls area by area (Auth, Accounts, Classes, Tasks, Materials,
   ICAP, Literacy, Settings) with their tests.
7. Reference SQL for the metrics (Q-2 A) in the Go README.
8. Full checks, dev stack rebuild, E2E.
9. Docs.

## Docs to update

- Repo: root `CLAUDE.md` (known gaps: events now recorded), Go `CLAUDE.md`
  (the `events` package and its rules) and README (catalog, metrics SQL),
  `src/backend/CLAUDE.md` (the new revision); the WP-15 plan's baseline
  head (Q-4 A).
- Workspace: `docs/status.md` EVT, METRICS, ARCH-Q, ARCH-W, SC-8;
  `docs/roadmap.md` WP-11; `docs/schedule.md` (E11 pulled forward);
  `docs/worklog.md`; the Claude Sheet.
