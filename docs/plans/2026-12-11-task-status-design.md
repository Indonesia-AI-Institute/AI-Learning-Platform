# WP-3: Task status per student, Complete task, task end lock — design and plan

**Date:** 2026-12-11
**Status:** approved 2026-12-11 (D-024); built and verified 2026-12-11 (E2E 24/24, `evidence/2026-12-11-task-status/`)
**WP:** WP-3 (`/Users/Project/IAII/docs/roadmap.md`), the slice after the editor (v2.0.0)
**Sources:**
- PRD p.6 (Chat entity: "One chat per student per task"), p.7 (task status per
  student, task end, extending a due date), p.12–13 (flows 4 and 5), p.23
  (S-4..S-6), p.25 (SS-2..SS-4), p.26 (chat: Read-only), p.28 (edge cases),
  p.31 (ended-task check, E-1..E-6).
- Design prototypes: none for this slice; the student screens are restyled in
  WP-9.
- Decisions: D-001 (class-centric), D-003 = A (whole-chat ICAP, WP-6), D-016
  (queue; the scheduler only enqueues), D-023 (LiteLLM).

## What the code does today (differs from the PRD)

A student opens any number of **sessions** per task (New session, a title,
End, Resume, an `auto-end` on page leave, Delete). Nothing tracks Not
started / In progress / Completed, nothing completes a task, and a task with
a past due date stays open while its class is Active. The ended-task check is
registered every 15 minutes but finds nothing.

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| Chat entity | One chat per student per task | Unique `(student_id, task_id)` on `chat_sessions`; Start chat opens the student's chat, creating it the first time | Q-1, Q-4 |
| TASK-STATUS | Not started: no messages. In progress: at least one message. Completed: confirmed, or the task ended | Derived on read: `completed_at` set → Completed; else task ended and a message exists → Completed; else a user message → In progress; else Not started | — |
| TASK-STATUS | A task the student completed can never be reopened | `completed_by = STUDENT` is final: no route clears it, extending the due date leaves it | — |
| E-1 | A task ends at its due date (23:59 WIB), or the class end date when it has none | `model.TaskEnd(task, class)`, as written (Q-2: follow the PRD) | D-024 |
| Flow 5, edge case | The server re-checks access on every send; a task that ended a minute ago locks before the check runs | `SessionService.ChatOpen` also refuses a completed chat and an ended task, on start and on every message | — |
| S-4 | Tasks tab: title and a status chip, newest first, paginated | Existing student class page: a chip per task from the API's `my_status` | Q-6 |
| S-5 | Not started: Start chat; In progress: Complete task, Continue chat; Completed: View chat | Same actions on the class page and the task page | Q-6 |
| S-6, SS-4 | Complete task asks for confirmation; only on In progress; the chat stays readable, takes no new messages; classification queued | `POST /chat/sessions/:id/complete`; confirmation dialog with the PRD's sentence; the classify enqueue is a hook WP-6 fills | — |
| SS-2 | Start chat opens the chat with an empty composer; the tutor replies only after the student's first message; In progress after it | Start chat = get-or-create, no message sent | — |
| SS-3 | Continue chat opens the full history at the latest message | Already so in the chat page | — |
| Read-only (p.26) | Completed tasks and ended classes show the history without a composer, with a note explaining why | Chat page hides the composer and shows a note | Q-5 |
| E-2..E-4 | The check selects ended tasks with `ended_processed_at` empty, locks every chat, sets Completed on chats with messages, enqueues each chat not Ready, sets `ended_processed_at` | `ended_task_check` finds them and enqueues one `task:end` job per task; the worker locks and completes (`completed_by = TASK_END`), finalises analytics and sets `ended_processed_at` | — |
| E-5 | Extending the due date clears `ended_processed_at`; chats locked by the end reopen as In progress | On a task update (and a class end date change, Q-3) whose new end is in the future: clear `ended_processed_at` and `completed_at` where `completed_by = TASK_END` | Q-3 |
| E-6 | `classify_chat` ID from the chat ID | WP-6 (no ICAP record yet); the hook takes the chat ID | — |

**Out of scope here:**
- `classify_chat`, AI status Pending/Ready, re-queuing chats stuck in Pending: WP-6
  (D-003 = A). WP-3 calls a `ChatClassifier` hook that does nothing until WP-6.
- The student screens' redesign (class page tabs, My chats, task info panel),
  `CHAT` details (4,000 characters, Retry, maths, disclaimer): WP-9.
- The teacher's Chats tab with status per student: WP-6 / WP-8 (the API
  returns `status` on every chat so they can use it).
- Analytics events (`task_completed`, `task_ended`): WP-11.
- `/chat/direct/*` (a tutor chat without a task): not in the PRD; left as is for
  WP-9 to retire.

## Decisions needed from the user

**Q-1. Existing tasks where a student has several sessions.** The unique
rule needs one chat per student and task.
- **A (recommended):** merge them. Messages move into the most recently
  active session, in time order, renumbered; classifications move with
  them; the others are removed. No message is lost.
- B: keep the most recently active session and delete the others with their
  messages.

**Q-2. A task whose due date is after its class end date.** E-1 read
literally, its chats close with the class (class Ended) but the task has not
"ended", so they stay In progress and are never classified.
- **A (recommended):** a task ends at the earlier of its due date and the
  class end date. Every chat in an Ended class is Completed and queued.
- B: E-1 as written; such chats wait for the due date.

**Q-3. Extending the class end date.** E-5 speaks of the due date only.
- **A (recommended):** the same rule for any change that moves a task's end
  into the future (due date, or class end date for tasks without one): chats locked by the end reopen.
- B: only a due date change reopens.

**Q-4. The old session features.** New session, titles, End, Resume,
`auto-end` and Delete have no place in the PRD.
- **A (recommended):** remove them (routes, service, buttons). Start chat
  opens the one chat; the student cannot delete a chat.
- B: keep them for admins only.

**Q-5. The read-only notes.** The PRD asks for "a note explaining why",
without wording. Proposed:
- Completed by the student: "You completed this task. Your chat stays
  readable but takes no new messages."
- Task ended: "This task ended on Thu 17 Dec. Your chat stays readable but
  takes no new messages."
- Class ended (exists today): the current class-ended message.
- **A (recommended):** these texts. B: your own wording.

**Q-6. Where the behaviour shows before WP-9.**
- **A (recommended):** on today's student pages: the class page lists tasks
  with a status chip and the S-5 action; the task page shows Start chat /
  Continue chat / Complete task / View chat instead of the session list; the
  chat page goes read-only. WP-9 restyles them to the designs.
- B: API only; the UI waits for WP-9.

## Data

Alembic revision (in `src/backend`), on top of the head at branch time:
`e5b8c2d94f17` on `main` today, or PR #16's `a3f6c1d8e2b4` once it is merged
(the branch is rebased onto it before any push):
- `tasks.ended_processed_at timestamptz NULL`.
- `chat_sessions.completed_at timestamptz NULL`,
  `chat_sessions.completed_by` enum `chat_completed_by` (`STUDENT`,
  `TASK_END`) NULL, with a check that both are set or both are null.
- Merge duplicates per Q-1, then a unique index
  `uq_chat_sessions_student_task (student_id, task_id)`.
- `title`, `is_active`, `ended_at` stay (nullable, no longer written);
  dropped in a later clean-up once nothing reads them.
- Downgrade: drop the index, the columns and the enum (the merge is not
  undone; the downgrade says so).
- `model/entities.go` and `utils.SchemaRevision` updated together (Go rule 2).

## Rules

- `model.TaskEnd(task, class) time.Time`: the due date as stored (23:59 WIB),
  else the class end date at 23:59 WIB (E-1 as written, D-024 Q-2). Ended
  means `now > end`, compared in Asia/Jakarta (Go rule 8). A task due after
  its class end: the class rule closes its chats first (class Ended note),
  and the task end completes them later.
- Status (one function, used by every response): see the PRD trace.
- **Start chat** (`POST /chat/sessions/task/:task_id`, student): `ChatOpen`
  (enrolled, class Active, task not ended); returns the existing chat (200)
  or a new empty one (201). Refused after the task ended when the student
  has no chat (PRD: they stay Not started and get no chat).
- **Send** (`POST /chat/sessions/:id/stream`): `ChatOpen` plus "not
  completed"; a refused send keeps nothing and answers 403 with the Q-5 text.
- **Complete** (`POST /chat/sessions/:id/complete`, the chat's student):
  only In progress (400 "Only a task in progress can be completed." for Not
  started; 400 "This task is already completed." for Completed); sets
  `completed_at`, `completed_by = STUDENT`; finalises session analytics;
  calls the classify hook. Inside one transaction with the row locked, so a
  double click completes once.
- **Task end** (`task:end` worker job, ID `task_end:<task_id>:<end unix>`, so
  a later end after an extension is a new job): in one transaction, every
  chat of the task with a user message and no `completed_at` gets
  `completed_at = end`, `completed_by = TASK_END`; analytics finalised; the
  hook called per chat; `ended_processed_at` set. Chats without messages
  stay Not started. Running twice changes nothing.
- **Extend** (task update, and class update for tasks without a due date, Q-3 = A): if the new end is
  in the future, clear `ended_processed_at` and reopen chats with
  `completed_by = TASK_END`. `STUDENT` stays.
- Teachers and admins read status only; nobody reopens a student-completed
  chat (no route does).

## API

```
POST /chat/sessions/task/:task_id     student   → 201 new chat | 200 existing chat   (title ignored)
POST /chat/sessions/:id/complete      student   → 200 chat with status "completed"
GET  /tasks/class/:class_id           any member → tasks; for a student each has
                                                   my_status: not_started|in_progress|completed,
                                                   my_chat_id (nullable), ends_at, ended
GET  /chat/sessions/:id               owner/teacher/admin → + status, completed_by, read_only_reason
removed (Q-4 = A): POST …/end, POST …/resume, POST …/auto-end, DELETE /chat/sessions/:id,
                   GET /chat/sessions/task/:task_id (list) → the one chat via my_chat_id
```

`routes.go` access map and `withBody` updated; `routes_test.go` covers the
removed routes (404) and the new one.

## Frontend

- `lib/taskStatus.ts`: chip label and colour per status, the S-5 action per
  status, the read-only note (Q-5).
- Student class page: each task row shows the chip and its one action
  (Start chat / Continue chat / View chat; Complete task on In progress).
- Task page: the session list, New session and delete go; Start chat /
  Continue chat / View chat and Complete task in their place.
- `CompleteTaskDialog`: "Complete this task? Your chat stays readable but
  takes no new messages." with Cancel / Complete task.
- Chat page: when `read_only_reason` is set, no composer; the note instead.
  A send refused with 403 locks the composer and shows the note (the
  "ended a minute ago" case). `useChat` loses the `auto-end` call.

## Tests

- **Go (table-driven):** `TaskEnd` (due date, no due date, Q-2 cases, WIB
  midnight); status derivation (each row of the PRD table, ended without
  messages); Start chat (new, existing, ended task without chat, Upcoming
  class); send refused when completed / ended / removed; Complete (Not
  started, In progress, Completed, another student's chat, concurrent
  double complete); task end job (idempotent, skips empty chats, keeps
  STUDENT); extend (reopens TASK_END only; a due date still in the past
  reopens nothing); class end date change (Q-3); the check's `Find`
  (selects ended and unprocessed only, job IDs). `routes_test.go`.
- **Schema (pytest, real Postgres):** the revision merges duplicates per Q-1
  (messages kept, renumbered), the unique index, the check constraint,
  downgrade.
- **Frontend:** `taskStatus` table tests; MSW integration for the class page
  rows, the task page actions, the Complete dialog, and the read-only chat
  (both notes, and the 403 on send).
- **E2E (Playwright), after asking:** accounts `e2e-ts-teacher-a`,
  `e2e-ts-student`; a class with two tasks seeded by SQL. Student: Not
  started → Start chat → one message (In progress) → Complete task (dialog)
  → View chat read-only; second task: one message, then its due date set to
  yesterday in SQL → the next send is refused with the note; the scheduler's
  next tick (≤ 15 min) completes it (`completed_by = TASK_END`,
  `ended_processed_at`); the teacher extends the due date → the chat is In
  progress again, the first task stays Completed. Real LLM calls: 2–3
  messages to the free model. Evidence `evidence/2026-12-11-task-status/`.

## Order of work

1. Q-1..Q-6 answered, recorded as D-024 (Q-1 merge, Q-2 E-1 as written, Q-3..Q-6 = A).
2. Branch `feat/task-status` from `main`.
3. Alembic revision + pytest; entities and `SchemaRevision`.
4. Go: `TaskEnd`, status, `ChatOpen`, Start/Complete, removed routes, task
   and class update hooks, `task:end` job and the check's `Find`; tests.
5. Frontend: `taskStatus`, class page, task page, dialog, chat page; tests.
6. Full checks; rebuild; E2E; `/log-work`.

## Docs to update

- Repo: Go `CLAUDE.md` (rule 8: task end; rule 12: the check is real), Go
  README (routes, status), frontend `CLAUDE.md` (directory map), root
  `CLAUDE.md` known gaps if any.
- Workspace: `docs/status.md` (TASK-STATUS, S-4..S-6, SS-2..SS-4, E-1..E-6),
  `docs/roadmap.md` WP-3, `docs/worklog.md`, `docs/schedule.md` (E4), the
  spreadsheet.
