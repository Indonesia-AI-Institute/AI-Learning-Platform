# Backend (Go) — AI Learning Platform

The API of the AI Learning Platform (Echo + GORM + pgx, hexa-go layout):
every route the web app calls, REST and SSE, on PostgreSQL. It was a port
of a FastAPI app that has since been retired (decision D-002, 2026-12-08);
since WP-15 (D-033) the schema is goose migrations in `migrations/`, run
by the binary's own `migrate` command. The product is
class-centric (decision D-001): a class has an owner, dates and its own
tasks and files; there are no courses. See README.md for layout and
commands.

## Critical rules

**1. The PRD and `docs/decisions.md` are the contract.** The old rule
that the Python API is the contract, proven by `make parity`, is gone with
the Python API. Request validation and error bodies keep the
pydantic shape the web app already reads (Rule 5); behaviour follows the
PRD (`/Users/Project/IAII/docs/prd/prd.txt`), and a decision there
overrides it. A rule from the PRD gets a service test that names it
(e.g. `TestClassForInviteCode`, PRD C-4).

**2. The schema belongs to `migrations/` (goose, WP-15, D-033).** Never
AutoMigrate, and DDL only in a migration file: `NNNNN_<what>.sql` with an
Up and a Down, with `model/entities.go` changed in the same commit
(`TestModelsMatchSchema` checks every model against the migrated schema;
a new model goes in its list). A released file is never edited; a fix is
a new file. `migrate` is the only command that changes the schema; the
others check the version against the newest embedded file
(`utils.CheckSchema`). The migration tests need `POSTGRES_TEST_URL`
(README, "Tests").

**3. Routes are authenticated by default.** Access rules live in the
`access` map in `transport/http/routes/routes.go`, not in routes.json
(`hexa-go add` rewrites that file). `routes_test.go` pins the public set.
Ownership is checked in services: a role check alone never decides
whose data a user may read (six analytics routes once leaked another
teacher's students that way). The teacher class detail reuses the
admin catalog handlers behind `asOwner` (`AdminCatalogService.ManagedClass`),
never a second copy of their queries.

**4. The tutor's system prompt is added only by `agent.injectSystemPrompt`,
always first.** Don't add prompts per agent: a copied prompt hook once let
a client override the tutor in one agent after the fix landed in another.
A session chat's prompt comes from the task's tutor agent (every task has
one, PRD p.7; `service.AssemblePrompt`, handed over through
`agent.Prompted`, with `{class_name}`, `{task_title}`,
`{task_instructions}` and `{student_name}`); it still goes in through
`injectSystemPrompt`. See the README's "Tutor agents" section. A long
chat's summary of its oldest turns (D-031 Q-2) is a second system
message *after* that prompt, built by `ConversationService.buildContext`,
never part of the agent's prompt. What the web tools returned (D-035,
`service/web_tools.go`) is a system message after the context too,
never folded into the prompt. There is no client system prompt and
no `/chat/direct/*` any more (D-031 Q-5).

**5. Validation and errors are pydantic-shaped.** Use `utils.Errors` and the
parsers in `handler/requests.go`; checks run path, then query, then body,
after auth, and the body is decoded before auth. Services return
`ValueError`/`PermissionError`/`ConflictError`; handlers map them per
route (`serviceError`, `notFoundOr400`). PRD limits and messages (class
name 3–80, task title 3–120, …) are checked in the parsers, with the PRD's
wording. The account fields (PRD p.4, WP-13) are `utils/account_fields.go`:
User ID up to 32 ASCII letters, digits and dashes, name 2–100 characters,
and the password rule on every new password (register, setup, Add user,
change password, the CSV import); the web app mirrors them in
`lib/accountFields.ts`. A task save may carry `expected_updated_at`; when
it no longer matches, the save is refused with 409 "This task was changed
by someone else." (`TaskService.Update`, `UpdateIfUnchanged` guards the
write too), PRD p.35 edit conflict. An email or ID number another
account has (deleted ones too, the ID ignoring case) is a
`service.FieldErrors`, which `serviceError` answers as a 422 located at
`body.<field>` with "Already used by another account" (AS-1, WP-17), so
the forms show it under the field; check with `UserRepository.AccountTaken`
first and map `gorm.ErrDuplicatedKey` the same way for the race.

**6. Configuration is the repo-root `.env.be` only**, with the variable
names the retired Python backend used. No `.env.example` here, no `EXPOSE` or build-time
`PORT` in the Dockerfile. A toggle must be read and tested in both states
(see `repository/llm/llm_test.go`).

**7. Accounts need approval, and admins see every class.** Registration
creates a PENDING account and no session; only ACTIVE accounts pass
`middleware.Auth.Require`, which re-reads the user on every request (so a
suspension takes effect at once) and answers 403 with a coded detail
(`account_pending|rejected|suspended`, `password_change_required`) that the
web app routes on — keep those codes stable. A class belongs to its owner
(`classes.owner_id`); admins get the teacher view of every class: check
ownership with `User.Manages`/`ManagesClasses` and scope queries with
`User.TeacherScope()` (nil = all), never `role == TEACHER` or
`owner_id = user.ID` directly. A teacher who owns classes cannot be
suspended (PRD R-3, `repository.OwnsClassesError`, which carries the class
names for the message). An account with data in a class (owns one, is
enrolled in one, or has a chat in one: `repository.RoleData`) cannot change
role at all (PRD FIELDS, D-043 Q-6). Status changes and
first-admin creation run under one advisory lock (`repository/user.go`)
so two admins cannot lock each other out and setup cannot create two
admins.

**8. Class state comes from its dates in Asia/Jakarta.** `start_date` and
`end_date` are plain dates; `model.ClassState` makes Upcoming, Active or
Ended from them on the school day (`model.SchoolDay`, UTC+7). Never store
a state, and never compare a date with `time.Now()` directly.
`SCHOOL_TIMEZONE` moves only the scheduler's clock, not this (D-043 Q-4).
An Ended class is read only for its teacher: every write to it goes
through `ClassService.checkEditable` (403 "This class has ended. You can
only extend its end date."), and an update may only move the end date
later (`onlyExtends`); reads, the Chats tab and ICAP revision stay open,
and admins are exempt (CLS-STATE, WP-17). A new write path on a class's
content must call it too. Chats open
only while Active and until the task ends (`SessionService.ChatOpen`,
checked on start and on every message); students join with a code while
Upcoming or Active. A task ends at its due date, else at the class end
day's 23:59 WIB (`model.TaskEnd`). A student has one chat per task
(D-024, unique `uq_chat_sessions_student_task`): `SessionService.Start`
returns the existing one. Only the chat's student writes, and a chat is
read-only once completed by the student or locked by the task end
(`model.ReadOnly`, `SessionService.CanSend`); extending the due date or
the class end reopens TASK_END chats (`TaskEndService.Reopen`). Enrolled
students read a class's files in any state (`MaterialService.readable`).

**9. File bytes live in object storage, never in Postgres (D-010).**
`repository/storage.Store` is the bucket (MinIO over S3, `storage.Memory`
in tests); a `class_materials` row holds only metadata and its
`object_key` (`materials/<class_id>/<id>`). Write the object first, then
the row, and remove the object if the row is refused; after a delete
commits, remove the objects (`RemoveObjects` logs a failure, the user
already got their answer). A class delete collects its keys *before* the
cascade through `ClassService.AddFiles`, so every new kind of stored file
must register there (materials, task images and chat images do); a task
delete does the same through `TaskService.AddTaskFiles` (chat images). A class copy
(`ClassCopyService`) gives every file and image its own object
(`Store.Copy`, inside the bucket), never a shared key: a copy keeps its
files when the source's are deleted (PRD p.36). Files are download
only: nothing indexes them and the tutor does not read them (PRD T-11).

**10. Task instructions are sanitised HTML (D-009, D-012).** Every write
goes through `service.CleanInstructions` (bluemonday allowlist: p, h2–h4,
strong/b, em/i, lists, br, http(s)/mailto links, figure/figcaption, and
`img` only as `/task-images/<uuid>` of this class, unattached or this
task's). Never store or return description text that skipped it. The
web app renders it through its own allowlist (`lib/richText.ts`), never
as raw HTML. The tutor gets `InstructionsText` (plain text, images as
`[Image n: caption]`), and the images themselves only when the
Chat model accepts images (Admin Settings, D-027; `llm.Message.Images`,
base64 parts in each provider's format). Unattached images older than a day are swept
hourly by the scheduler's `task_image_sweep` job, run in the worker
(`TaskImageService.Sweep`, rule 12).

**11. Literacy grading follows the PRD, not the designs (D-013, D-014).**
One attempt per student; answers keep a snapshot of their question, so
editing or deleting a question never changes a submitted attempt. An
essay is `PENDING`, `AI_GRADED`, `REVISED` or `FAILED`; the score is final
only when no essay is Pending or Failed, and the stored score is always
recomputed inside the revision's transaction (`repository.UpdateAnswer`,
`FOR UPDATE`). Only graders (`literacy_graders`, set by an admin) and
admins revise; a non-grader teacher sees scores and status for their own
classes, and reads an attempt of a student in one of them, read only
(`LiteracyService.View`, `can_revise` false, D-037); anyone else gets
403 "You don't have access to this page." A revision is a whole number
from 0 to the question's maximum and a reason of 10–500 characters. There is no
"Reviewed" status.

The bank (A-7, D-026) is the admin's alone. A question's text goes
through `service.CleanQuestion`: the instructions allowlist plus block
quotes and tables, and `img` only as `/literacy-images/<uuid>`, unattached
or this question's, with alt text. A question's type never changes, a
delete is soft, and a literacy image is never detached (snapshots may
still show it); unattached ones go in the same hourly sweep as task
images (`service.ImageSweepers`).

The student side (D-019, D-020): a student who has not submitted is held
at the test by `Auth.Require` itself (`admit`: status, then the password
change, then the literacy gate, then the role), read on every request
(G-3), so the only routes open to them are the `literacyTest` set in
`routes.go`; anything else is `403 literacy_test_required`. The gate holds
only while `school_settings.require_literacy_test` is on **and** the bank
has a live question, so an empty bank never locks students out. Start
snapshots the bank (choice questions first), answers save one at a time,
and submit scores the choices, leaves every essay Pending, blank ones
too, and queues each for AI grading (rule 12). A student sees the essay
score and the total only once final, never feedback or revisions.

**12. Background work goes through the queue, and the scheduler only
enqueues (D-016).** One binary, three commands: `api`, `worker`,
`scheduler`. Every task needs an ID derived from its item or tick
(`queue.Task.ID`); `queue.ErrAlreadyQueued` means it is already there,
which is success. A scheduled job's `Find` looks for due work and enqueues
it; it never calls a provider or deletes files itself, the worker does.
Only the lease holder schedules (`scheduler:leader`); a run claims its
tick before starting, is recorded in `scheduler_runs`, and is never
retried by Asynq (the next tick is the retry). Do not start goroutine
tickers in the API for periodic work: register a job in
`scheduler.Jobs` and a handler in `worker.NewMux` (e.g. `ended_task_check`
enqueues one `task:end` per ended task, `task_end:<id>:<end unix>`, and
the worker completes its open chats). ICAP runs the same way: a
completed chat is queued as `classify_chat:<chat>` (`ICAPQueue`), the
worker classifies it (`ICAPService`), and `ended_task_check` re-queues
stuck ones. Essays the same: Submit queues `grade_essay:<answer>`
(`EssayQueue`), the worker grades it (`EssayGradingService`, saved
through `UpdateAnswer`), and `essay_grading_check` re-queues Pending
ones. A job that fails for good saves Failed and returns nil, so
Asynq does not archive it. Give its provider call `callContext(ctx)`, not
`ctx`, so time is left to save when the provider hangs. A task that is
archived anyway (a crash, the database down on the last attempt) is
replaced by the next enqueue of its ID (`queue.Client.Enqueue`). There is
no per-prompt classifier any more (D-028).

**13. Unit tests are table-driven.** A slice of named cases looped with
`t.Run(c.name, ...)`, one subtest per case, never one hand-written test
per scenario; a multi-step flow is a table of steps over a fresh fixture
each. Helpers for tables live in `service/fakes_test.go` (`valueIs`,
`noErr`, `addUser`). Tests against a real Redis or MinIO
(`REDIS_TEST_URL`, `S3_TEST_ENDPOINT`) may stay scenario-style.
`go test ./...` covers every statement with no service running (WP-20):
keep it so. New SQL gets a case with its exact statements
(`dbtest.Open`, `runRepo`), a service method a `sweep` and a `refuse` row
(`service/db_test.go`), a route its line in `calls`
(`handler/routes_test.go`). A branch that cannot be reached is not
written: ignore the error with a comment that says why it cannot happen.
`dbtest` compares SQL text only, so a query that must be right also needs
a test on `POSTGRES_TEST_URL`.

**14. AI providers come from Admin Settings, read on every call (D-027).**
A connection's key is sealed with `ENCRYPTION_KEY` (`utils.SecretBox`,
AES-256-GCM) and never returned or logged: responses carry only
`key_mask`. The tutor's provider, model, temperature and max tokens are
`AISettingsService.ChatTarget`, handed to `llm.NewService`; the agent
YAMLs carry no `model_config`. ICAP and essay jobs take theirs from
`JobTarget` with the current prompt and its version. The `.env.be`
provider is imported once (`AISettingsService.Start`, an advisory lock,
only into an empty table). Every save and connection change writes a
`settings_audit` row with field names only. Only a tested connection serves
models (PRD flow 9, D-043 Q-c): Settings refuses a newly chosen
connection that is not Connected, and an edit of the type, key or address
of one in use is tested before it is saved (409 and nothing saved when the
test fails). A connection a job uses
cannot be removed (409 with `used_by`); http:// is allowed only for
`LLM_INTERNAL_HOSTS`. Web search and fetch keys (D-035) are sealed the
same way. Every page the tutor fetches goes through `repository/web`'s
guard (public addresses only, checked on every redirect): never fetch a
user- or model-supplied URL with a plain `http.Client`.

**15. Analytics events go through `events`, never anywhere else (WP-11,
D-040).** Every PRD catalog event is listed in `events/catalog.go` with
its properties and their types; a service embeds `events.Hook` and calls
`Emit` only after the action succeeded, and never on a refused one.
`Emit` never fails or blocks the caller (a goroutine, 500 ms), and an
event the catalog refuses is dropped and logged by name. Never put message
text, answers, reasons, passwords, names or file names in a property: a
property named like content needs a closed set of codes in `events.Codes`
(`TestNoContentProperties` fails otherwise). The worker writes each event
once (`analytics:event` on the `low` queue, `ON CONFLICT (event_id) DO
NOTHING`). A new event or property starts in the PRD or a decision, then
the catalog, then a service test with the recorder in
`service/events_test.go`. Not to be confused with `AnalyticsService`, the
older per-chat aggregates behind `/analytics/*`.
