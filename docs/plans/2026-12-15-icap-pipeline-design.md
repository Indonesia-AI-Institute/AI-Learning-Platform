# WP-6: ICAP pipeline, Chats tab, chat review modal and teacher revision — design and plan

**Date:** 2026-12-15
**Status:** approved 2026-12-15 (D-028, every question = A)
**WP:** WP-6 (`/Users/Project/IAII/docs/roadmap.md`, schedule days E5 and E6)
**Sources:**
- PRD pages: p.6–8 (roles: who sees and revises ICAP; ICAP record in the
  data table), p.13 (task end queues chats), p.14 (flow 6, flow 7),
  p.15 (prompt version stored with each classification), p.17–18 (DASH
  Needs attention: failing classification jobs), p.20 (T-9, T-12..T-14),
  p.22 (TS-6), p.24 (SS-4), p.25–29 (levels and colours, I-1..I-10,
  classification job, ended-task check E-1..E-6, output schema, stored
  record, revision rules, Chats tab filters), p.31–32 (P-5, the ICAP
  prompt version), p.33 (NFR async jobs, auditability, privacy), p.35
  (very long chats), p.37 (ICAP events: WP-11).
- Design prototypes (layout only): `Teacher-ClassDetail.dc.html`
  (2026-12-10: Chats tab and chat review modal, as described in D-017;
  the file is not on this machine, so the layout follows D-017 and the
  admin `ClassChatsTab` that was built from the admin designs).
- Decisions: D-003 (A: whole-chat ICAP replaces the per-prompt
  classifier), D-016 (Redis, Asynq, Scheduler), D-017 (A: PRD wins over
  the design's per-prompt labels and optional reason), D-024 (one chat
  per task, Complete task, task end), D-027 (ICAP connection, model and
  versioned prompt in Settings; `JobTarget`), D-021 (Dashboard items
  shown "Not available yet" until their WP).

What exists (v3.2.0): `SessionService.finish` calls a do-nothing
`ChatQueuer` on Complete task and on task end (`service/session.go`);
`TaskEndService.Process` locks ended tasks' chats; the scheduler's
`ended_task_check` enqueues `task:end`; queue `critical` is reserved for
ICAP and essays (`queue/queue.go`); `AISettingsService.JobTarget("icap")`
returns the ICAP connection, model, prompt text and version; the admin
class detail has a hidden `ClassChatsTab` and the
`/admin/classes/:id/chats*` routes; the per-prompt classifier
(`repository/agent/classifier.go`) still runs on every student message
and feeds `/analytics/*/classifications`.

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| I-1 | Never inside a web request; queued from Complete task or the ended-task check; Pending and no level until done | `classify_chat` job on queue `critical`; `finish()` enqueues it; the API only reads | — |
| I-2 | Whole chat → JSON `level` + `reason` (two or three sentences citing what the student did) | One call with the ICAP prompt, task title, instructions as text and the full transcript with roles and timestamps; output validated against the PRD schema | — |
| I-3 | Prompt editable in Settings; changes apply to chats classified after saving | Reads `JobTarget("icap")` per job; stores the version used. No automatic re-run of Ready chats after a prompt change | — |
| I-4 | A pending chat counts as AI under the classifier filter | Classifier = Teacher only when `teacher_level` is set; Pending and Failed rows are AI | — |
| I-5 | Header: avatar, name, ID; meta: Task, Last active, Prompts | `ChatReviewModal` header and meta row | — |
| I-6 | Left: tabs Prompts first (student messages only), then Chats (full) | Same | — |
| I-7 | Right panel 320 px: AI classification (status, level, reason) and Teacher revision, separate | Same | — |
| I-8 | "Not revised. The AI classification stands." + Revise classification | Same text and button | — |
| I-9 | Four level radios, reason box, Cancel, Save revision; then Edit revision | Same; reason required 10–500 (D-017 point 4) | — |
| I-10 | Saving sets Classifier to Teacher; no revert to AI; AI result stays visible | Same; no delete route | — |
| JOB | Input, model from Settings, JSON validated, invalid output retried up to 3 times; Pending while queued or running, Ready, Failed after retries (shown as Pending with an Admin alert); re-run replaces the AI level only when the chat changed; a revision is never overwritten | Same. Failed is stored as `failed`, shown to teachers as Pending; the Admin alert is the Dashboard's "Failing classification jobs" count. A transcript hash decides "changed" | Q-3 |
| REC | `ai_status`, `ai_level`, `ai_reason`, `ai_model`, `ai_prompt_version`, `ai_at`, `teacher_level`, `teacher_reason`, `revised_by`, `revised_at`, `effective_level`, `classifier` | Columns on `chat_sessions`; `effective_level` a stored generated column; `classifier` derived | — |
| REV | Only the class owner and the Admin; reason 10–500 required; editable any number of times, each save kept in a history; can be saved while Pending; students never see ICAP | Same; `chat_classification_revisions` holds every save; student routes never return ICAP fields (tested) | — |
| E-1..E-6 | Ended-task check locks chats, enqueues each chat not Ready; task ID from the chat ID; re-queues chats stuck in Pending over 1 hour | `TaskEndService.Process` → `finish()` enqueues `classify_chat:<chat id>`; `ended_task_check` also re-queues Pending > 1 h | Q-3 |
| SS-4 | After Complete task, AI classification is queued | `SessionService.Complete` → `finish()` (exists) → the real queuer | — |
| T-9, TS-6 | "Chats (n)" on each task opens the Chats tab filtered to it; n counts students who started | Button in the Tasks tab (admin, and teacher per Q-1); `?tab=chats&task=<id>` | Q-1 |
| T-12 | Search (name or ID), searchable task dropdown with All tasks, classifier All / AI / Teacher, Search and Reset | Same; filters apply on Search; Reset clears all three and goes to page 1 | — |
| T-13 | Columns: Student, Task, Total prompts, ICAP classification (level only), Classifier, AI status (Pending or Ready), Show chat | Same; level badge in the PRD colours | — |
| T-14 | Show chat opens the review modal | Same | — |
| A-13 | Admin class detail has the teacher's tabs | Chats tab and Chats (n) unhidden in the admin class detail | — |
| SAVE, P-5 | ICAP prompt version stored with every classification; ICAP connection and model from Settings | `ai_prompt_version`, `ai_model` from `JobTarget` | — |
| DASH, A-1 | Needs attention: failing classification jobs | `GET /admin/dashboard` counts chats with `ai_status = failed` (today null, "Not available yet") | — |
| NFR | Async jobs: failed job stays Pending and is retried; auditability: revisions keep the AI result, who and when; privacy | Same; Q-3 settles when a Failed chat is retried | Q-3 |
| EDGE | Very long chats: the classifier receives the full transcript in chunks | Transcripts over a character budget are split into chunks; see Q-4 | Q-4 |
| D-003 | Retire the per-prompt classifier | Stop classifying each message; remove its routes and screens | Q-2 |

**Out of scope here** (with the WP that takes it):
- ICAP mix on the admin Dashboard (DASH, "Share of chats per level
  school-wide, last 30 days"): WP-10. This plan only makes the data exist.
- ICAP analytics events (`classification_queued`, `_ready`, `_failed`,
  `_revised`): WP-11.
- The teacher class detail redesign (Students, Tasks, Materials): WP-8,
  unless Q-1 pulls it in front of this WP's screens.
- AI essay grading: WP-7, its own plan
  (`docs/plans/2026-12-15-essay-grading-design.md`). It reuses the job
  helper built here (step 2).
- An admin "re-classify after a prompt change" action: not in the PRD
  (I-3 says changes apply to chats classified after saving).

## Decisions needed from the user

**Q-1. Where the teacher gets the Chats tab.** The teacher class detail
today is the old view (`app/(dashboard)/classes/[classId]/page.tsx`);
the redesign with the admin's tabs is WP-8 (draft plan
`2026-12-11-teacher-screens-design.md`, schedule E8).
- **A. (recommended)** Build WP-8's teacher class detail (sharing the
  admin Students, Tasks and Materials tabs, as its draft plan says)
  right after this WP's backend, then put the Chats tab, Chats (n) and the
  review modal into the shared tabs once, for admin and teacher together.
  Order: E5 backend (this plan, steps 1–5), then WP-8 class detail (E8
  pulled forward), then this plan's screens (step 6). Nothing is built
  twice; the WP-8 plan needs your approval too.
- B. Add a Chats tab to today's old teacher page now, and move it into
  the redesign in WP-8. Faster today, but that page is rebuilt a few days
  later.

**Q-2. How far to retire the per-prompt classifier (D-003 = A).**
- **A. (recommended)** Stop classifying each student message; remove
  `repository/agent/classifier.go`, `AnalyticsService.SaveClassification`
  and the classification queries, the five `/analytics/*/classifications`
  routes, and the classification parts of the frontend `/analytics`
  pages (reached by URL only, D-025). Keep the `prompt_classifications`
  table and its rows (the PRD keeps data with no retention policy);
  dropping it is a later clean-up.
- B. Same, and drop the table in this WP's migration.
- C. Stop classifying, but keep the routes reading the old rows.

**Q-3. When a Failed classification is tried again.** JOB says Failed
after 3 retries, shown as Pending with an Admin alert; the NFR says "a
failed job stays Pending and is retried". Re-running without a limit
would spend calls on a chat the model cannot classify.
- **A. (recommended)** The ended-task check (every 15 minutes) re-queues
  chats Pending for over 1 hour (E-1 row) and Failed chats whose last run
  ended over 1 hour ago, at most 3 re-queues per chat; saving a change to
  the ICAP connection, model or prompt in Settings re-queues every Failed
  chat and resets that count (a failure is usually the configuration).
- B. PRD JOB only: Failed stays Failed until the chat changes; only
  Pending > 1 h is re-queued.

**Q-4. Very long chats (EDGE: "the classifier receives the full
transcript in chunks").**
- **A. (recommended)** Over 60,000 characters of transcript, split it at
  message boundaries into chunks of up to 60,000 characters; classify
  each chunk with the same prompt and a "Part i of n" note; the chat's
  level is the level of the chunks weighted by their student-prompt count
  (a tie goes to the higher level), and its reason is that chunk's
  reason. n calls, deterministic, no extra merge call.
- B. Same split, plus one more call that gets every chunk's level and
  reason and returns the final JSON (n + 1 calls, the model merges).

## Data

Alembic revision `<new>` after `d4a7e1b9c2f6` (in `src/backend`).

`chat_sessions` gains:
- `ai_status varchar(10) not null default 'pending'` check in
  (`pending`, `ready`, `failed`). Existing rows: `pending` (they are
  classified when completed or ended; already completed chats are
  re-queued by the Pending > 1 h rule once the worker runs).
- `ai_level varchar(12)`, `ai_reason text`, `ai_model varchar(200)`,
  `ai_prompt_version int`, `ai_at timestamptz`.
- `ai_source_hash char(64)`: SHA-256 of the transcript the result came
  from ("re-run only when the chat changed").
- `ai_queued_at timestamptz`, `ai_runs int not null default 0`,
  `ai_error varchar(40)` (a code such as `invalid_output`,
  `provider_error`, `no_model`; never message text).
- `teacher_level varchar(12)`, `teacher_reason text`, `revised_by uuid`
  FK `users` ON DELETE SET NULL, `revised_at timestamptz`.
- `effective_level varchar(12) GENERATED ALWAYS AS (coalesce(teacher_level, ai_level)) STORED`.
- Checks: both levels in (`INTERACTIVE`, `CONSTRUCTIVE`, `ACTIVE`,
  `PASSIVE`); `char_length(teacher_reason) between 10 and 500`.
- Index `(ai_status, ai_queued_at)` for the re-queue sweep.

New table `chat_classification_revisions`: `id uuid pk`, `chat_id` FK
`chat_sessions` ON DELETE CASCADE, `level`, `reason`, `revised_by` FK
`users` ON DELETE SET NULL, `created_at`; index `(chat_id, created_at)`.

Downgrade drops the table and the columns. Q-2 B would also drop
`prompt_classifications` (its downgrade cannot bring the rows back).

Go `model.ChatSession` gains the fields; `model.ICAPLevel` with the four
values, their labels and the PRD badge colours live in one place.

## Rules

- **Enqueue (I-1, E-6).** `queue.TypeClassifyChat = "classify_chat"`,
  payload `{chat_id}`, ID `classify_chat:<chat id>`, queue `critical`,
  `MaxRetry 3`, timeout 5 min, no retention (a later change can enqueue
  it again). The real `ChatQueuer` sets `ai_status = pending`,
  `ai_queued_at = now` and enqueues; `ErrAlreadyQueued` is success; Redis
  down is logged and the sweep picks the chat up later.
- **Job.** Load the chat. Skip (success, no call) when the chat is no
  longer Completed (reopened by an extension). Build the transcript:
  completed messages in order, `[time] Student:` / `[time] Tutor:`
  (Asia/Jakarta). Hash it; if `ai_status = ready` and the hash equals
  `ai_source_hash`, stop (nothing changed). Call `JobTarget("icap")`:
  system = the ICAP prompt; user = task title, instructions as text
  (`InstructionsText`) and the transcript.
- **Validation.** The reply may sit in a ```json fence; it must be an
  object with `level` (one of the four, any case) and a non-empty
  `reason` (trimmed, cut at 1,000 characters). Anything else is invalid
  output: the job returns an error and Asynq retries with backoff.
- **Outcome.** Valid: `ai_status = ready`, `ai_level`, `ai_reason`,
  `ai_model`, `ai_prompt_version`, `ai_at`, `ai_source_hash`,
  `ai_error = null`. Never touches `teacher_*`. On the last retry
  (`retried == MaxRetry`): `ai_status = failed`, `ai_error`, `ai_runs + 1`.
  No ICAP model or connection in Settings (`llm.ConfigError`): stays
  `pending` with `ai_error = no_model`, no retry (`SkipRetry`); the sweep
  tries again.
- **Sweep (E-1 row, Q-3).** Inside `ended_task_check`, after the task
  ends: re-queue Completed chats with `ai_status = pending` and
  `ai_queued_at` (or `completed_at`) over 1 hour ago, and (Q-3 A) Failed
  chats under the limit. Counted in `scheduler_runs.items_enqueued`.
- **Visibility.** Teachers see Failed as Pending ("Pending"), with no
  level. The Admin sees the count on the Dashboard. Students never get
  any ICAP field: the student chat, task and dashboard responses are
  checked by a test.
- **Revision (REV).** `PUT` by the class owner or an Admin; others
  `403 "Only the class owner or an Admin can revise this classification."`;
  a student or an unknown chat `404 "Chat not found."`. Level must be one
  of four (`400 "Choose a level."`); reason trimmed, 10–500 characters
  (`400 "Reason must be 10 to 500 characters."`). Allowed while Pending
  or Failed. Each save updates `teacher_*`, `revised_by`, `revised_at`
  and adds a history row, in one transaction.
- **Chats list.** Owner or Admin. One row per chat (students who
  started). Search matches student name or ID (case-insensitive); task
  filter; classifier `all` / `ai` / `teacher`. Total prompts = the
  chat's student messages. Newest activity first, 20 per page.

## API

```
GET  /classes/:class_id/chats?search=&task_id=&classifier=all|ai|teacher&page=   owner, admin
     → { items: [{ chat_id, student_id, student_name, id_number, task_id, task_title,
                   prompts, level, classifier: "AI"|"Teacher", ai_status: "Pending"|"Ready",
                   last_active }], total, page, page_size }
GET  /chats/:chat_id/review                                                         owner, admin
     → { chat_id, student: { id, name, id_number, avatar }, task: { id, title }, last_active, prompts,
         messages: [{ role, content, created_at }],
         ai: { status, level, reason, at }, revision: { level, reason, revised_by_name, revised_at } | null,
         classifier }
PUT  /chats/:chat_id/revision   { level, reason }                                   owner, admin
     → the review body
```

- `GET /admin/classes/:class_id/tasks` already returns `chats_count`
  (students who started; `model/admin_catalog.go`): used for Chats (n).
  The teacher's Tasks tab gets the same count from WP-8's shared task
  list (Q-1 A), or `GET /tasks/class/:class_id` gains `chats_count`
  (Q-1 B).
- Removed: `GET /admin/classes/:class_id/chats` and
  `GET /admin/classes/:class_id/chats/:student_id/:task_id` (replaced by
  the two above; only the hidden tab used them).
- Removed with Q-2 A: `GET /analytics/me/classifications`,
  `/analytics/class/:class_id/classifications`,
  `/analytics/task/:task_id/classifications`,
  `/analytics/student/:student_id/classifications`, and the handler for
  the admin variant.
- `GET /admin/dashboard`: `failing_classification_jobs` becomes a number.
- `routes.json` regenerated; `SchemaRevision` bumped.

## Frontend

- `components/classes/ClassChatsTab.tsx` (moved out of
  `AdminClassDetailScreen.tsx`, shared by admin and teacher): Search box
  ("Search by student name or ID"), task dropdown with search and "All
  tasks", Classifier select (All, AI, Teacher), Search and Reset buttons;
  the table of T-13 with a `IcapLevelBadge` (Interactive `#F3E6F2` /
  `#5A1B57`, Constructive `#E6ECDA` / `#4A5A30`, Active `#F6E7BF` /
  `#6B4A00`, Passive `#EDE8ED` / `#55505A`), "—" with AI status Pending
  when there is no level; pagination; empty states "No chats yet. Chats
  appear here once students start a task." and "No chats match your
  filters."; error "Chats could not be loaded."
- Tasks tab: a "Chats (n)" button per task opens the Chats tab with the
  task filter set (URL `?tab=chats&task=<id>`).
- `components/classes/ChatReviewModal.tsx`: header (avatar, name, ID),
  meta row (Task, Last active, Prompts); left tabs Prompts (student
  messages only) and Chats (full, markdown as in the chat page); right
  panel 320 px: "AI classification" (status, level badge, reason;
  Pending shows "Classification pending.") and "Teacher revision"
  ("Not revised. The AI classification stands." + Revise classification;
  the form with four radios, a reason box with a 10–500 counter, Cancel,
  Save revision; afterwards the level, reason, who and when, and Edit
  revision). Errors from the API shown inline.
- Admin class detail: the Chats tab and Chats (n) unhidden.
- Teacher class detail: per Q-1.
- Admin Dashboard: the failing classification jobs item shows its count.
- Q-2 A: the classification sections of `/analytics`,
  `/analytics/student/[id]` and `/analytics/me` and their service calls
  are removed.
- `lib/icap.ts` (levels, labels, colours, classifier text), hooks
  `useClassChats`, `useChatReview`, `useReviseClassification`, service
  `chatReview.service.ts`.

## Tests

- **Schema (pytest):** the revision applies and downgrades; the
  generated `effective_level`; the level and reason checks.
- **Go (table-driven, `-race`):**
  - job: valid JSON, fenced JSON, lower-case level, unknown level,
    missing reason, not JSON → retry; last retry → `failed`; ConfigError
    → pending, no retry; unchanged transcript → no call; changed
    transcript → new result; reopened chat → skipped; teacher revision
    kept across a re-run; stored model and prompt version.
  - transcript and chunking (Q-4): roles, times, chunk split at message
    boundaries, the weighted level and the tie rule.
  - queuer: sets pending and `ai_queued_at`; duplicate is success.
  - sweep: Pending > 1 h re-queued, < 1 h not; Failed per Q-3.
  - revision: owner, other teacher 403, admin, student 404, reason 9 /
    10 / 500 / 501, level invalid, while Pending, history rows, classifier
    Teacher.
  - chats list: search by name and ID, task filter, classifier filter
    (Pending counts as AI), prompts count, pagination.
  - privacy: no ICAP field in any student response.
  - routes: `TestICAPRoutes` (guards, codes); dashboard count.
- **Frontend (`bun test`, MSW):** `ClassChatsTab` (filters apply on
  Search, Reset, task preset from Chats (n), badges, empty and error
  states), `ChatReviewModal` (tabs, Pending, Not revised text, form
  validation 10–500, Save, Edit revision), the dashboard count.
- **E2E (Playwright)** into `evidence/2026-12-1x-icap-pipeline/`:
  1. Admin sets the ICAP connection and model (the OpenRouter free
     model) if not set.
  2. Student joins, starts a task, sends two messages (one real tutor
     reply), clicks Complete task.
  3. Worker classifies it (one real ICAP call); the student's screens
     show no ICAP.
  4. Teacher (owner) opens the class, Chats (n) → Chats tab filtered;
     AI status Ready, level shown, Classifier AI; search by ID; filter
     Teacher → empty; Reset.
  5. Show chat: Prompts tab first, Chats tab, AI section; Revise with a
     9-character reason (error), then a valid reason → Classifier
     Teacher; Edit revision.
  6. Second teacher (not owner): the chats API answers 403.
  7. Admin opens the same class's Chats tab and the modal; Dashboard
     failing jobs shows a number.
  8. A second chat ended by the task end (the due date set in the past,
     the check run once) is classified too.
  Accounts (only after your OK): `e2e-icap-admin`, `e2e-icap-teacher`,
  `e2e-icap-teacher-b`, `e2e-icap-student`, `e2e-icap-student-b`;
  deleted after, `left_over = 0`. Real LLM calls: about 2 tutor replies
  and 2 classifications per run (free model).

## Order of work

1. Migration, model fields, `model.ICAPLevel`; schema tests; Go builds.
2. Job helper shared with WP-7 (`service/aijob.go`: call a `JobTarget`
   with system and user text, strip a JSON fence, decode into a struct,
   tell invalid output from provider errors, last-retry detection), then
   `ICAPService` (transcript, hash, chunks, validate, save) and the
   `classify_chat` handler in the worker; the real `ChatQueuer` wired in
   `main.go` for the API and the worker. Tests with a stub model.
3. Retire the per-prompt classifier (Q-2): Go code, routes, frontend
   sections; tests updated.
4. Sweep in `ended_task_check` (Pending > 1 h, Failed per Q-3); the
   Settings save re-queue (Q-3 A). Tests.
5. API: chats list, review, revision; dashboard count; remove the old
   admin chat routes; route tests; `routes.json`.
6. Frontend (after Q-1's order): `lib/icap.ts`, `ClassChatsTab`,
   `ChatReviewModal`, Chats (n), admin unhide, teacher tab, dashboard
   count, analytics clean-up; tests, lint, build.
7. `full-stack-check`; dev stack rebuilt; E2E after your OK on accounts
   and calls; docs; `/log-work`.

## Docs to update

- Repo: root `CLAUDE.md` ("Known, deliberately deferred gaps": the Chats
  tab is no longer hidden, the per-prompt classifier is gone, the ICAP
  classifier model is used), Go `CLAUDE.md` (the job, its rules) and
  README (route table), frontend `CLAUDE.md` (shared class tabs).
- Workspace: `docs/status.md` rows I-1..I-4, I-5..I-10, JOB, REC, REV,
  T-12..T-14, T-7..T-9 (Chats (n)), TS-6, A-13, E-1..E-6, SAVE, P-1..P-5,
  DASH, A-1, NFR; `docs/roadmap.md` WP-6; `docs/worklog.md`;
  `docs/schedule.md` E5, E6; `docs/decisions.md` D-028 with the answers.

## As built (steps 1–5, 2026-12-15)

Where the build differs from the text above:

- Re-run counter: the column is `ai_requeues` (not `ai_runs`), with
  `ai_failed_at`, `ai_queued_at` and `ai_error`; the sweep re-queues a
  Failed chat after 1 h while `ai_requeues < 3`. A successful run resets
  `ai_requeues` to 0.
- Revision history table: `chat_classification_revisions`; `revised_by`
  is `SET NULL` when the user is deleted.
- Retired routes: 4, not 5. The admin variant had no route of its own,
  only an access entry; `me`, `class`, `task` and `student`
  `/classifications` are gone with their handlers and the frontend
  sections. The `prompt_classifications` table is kept (no data loss).
- `GET /analytics/student/:id` gained `student_name`, so the student page
  no longer reads it from the removed classification response.
- Revision errors are `400` (as the literacy revision), `404` "Chat not
  found.", `403` per route: "Only the class owner or an Admin can see this
  class's chats." / "… see this chat." / "… revise this classification."
  An unknown level is "Choose a level."; the reason message is the
  literacy one, "Enter a reason of 10 to 500 characters."
- `GET /admin/classes/:class_id/chats*` are removed in step 6, with the
  hidden `ClassChatsTab` that is their only caller, so the tree never
  holds a tab that calls a missing route.
- Checked against a real Postgres at `e5b8c3d1f7a2`: list filters
  (name, ID, task, classifier), paging, prompt count, effective level,
  two revisions → two history rows with the AI level kept, the failing
  count.

## As built (step 6, 2026-12-15)

The Chats tab and the review modal were built with WP-8's teacher class
detail (D-030), see `2026-12-11-teacher-screens-design.md` "As built".
E2E `evidence/2026-12-15-wp6-wp8/` 27/27 with a real classification
(free model on OpenRouter).

