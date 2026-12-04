# Admin: tutor agents and literacy test — design

**Date:** 2026-12-04
**Status:** in progress (the user asked to go ahead without a design review;
the calls marked *(call)* are mine and open to correction)
**Source:** three design prototypes, as `.dc.html`: `Admin-Agents`,
`Admin-Literacy`, `Admin-LiteracyAttempt`

Two independent features on one branch, built in this order: tutor agents,
then the literacy test. As with the admin users work, everything server-side
is in the Go API (`src/backend-go`); the schema is Alembic in `src/backend`.

---

## 1. Tutor agents

### Why it matters

An agent is a named set of instructions that decides how the AI tutor
behaves in a student chat. Today every student chat uses one prompt from
`repository/agent/prompts/direct_tutor.yaml` (`handler/chat.go`), and a task
has no say in it. Agents only matter if the chat uses them, so this feature
goes end to end: admin screen → task picks an agent → chat builds its
prompt from it.

### Data — Alembic revision after `1195ce546d23`

`tutor_agents`

| column | notes |
|---|---|
| `id` uuid pk, `created_at`, `updated_at` | `BaseModel` |
| `number` int, identity, unique | shown as `AGT-0001`; typed to confirm a delete |
| `name` varchar(120) not null | |
| `description` varchar(300) null | "shown to teachers when they pick this agent" |
| `persona` text not null | the only required section |
| `approach`, `guardrails`, `response_style` text not null default `''` | |
| `owner_id` uuid → `users.id` ON DELETE SET NULL | null = the platform (the seeded default) |
| `is_shared` bool not null default true | admin-made agents are shared |
| `is_default` bool not null default false | partial unique index: at most one default |

`tasks.agent_id` uuid null → `tutor_agents.id` ON DELETE SET NULL. Null means
"use the default agent", so deleting an agent moves its tasks to the default
with no extra write, which is what the design's delete dialog promises.

The migration seeds **Default assistant** (shared, default, no owner) whose
persona is the current `direct_tutor` prompt word for word, so every
existing task keeps today's behaviour exactly. *(call)*

### Rules

- Admin only for the screen and its writes (`/admin/agents…`, `mw.Admin`).
- Anyone who manages courses (teacher, admin) can read the agents they may
  attach: `GET /agents` returns shared agents plus their own. *(call: teacher
  authoring of private agents is in the design's teacher variant, not in the
  admin screens; the data model supports it, the screen is later.)*
- Make default: one transaction, clears the old default, sets
  `is_shared = true` on the new one (a private agent becomes shared, as the
  design's note says). New tasks preselect the default; existing tasks keep
  theirs.
- Duplicate: copy named "<name> (copy)", owned by the admin, shared, not
  default.
- Delete: refused (409) for the default agent — make another one default
  first. *(call: the design does not show this case; deleting the default
  would leave tasks with nothing to fall back to.)* Otherwise a hard delete;
  tasks fall back to the default via SET NULL.
- `tasks_count` per agent; the default also counts tasks with a null agent.
- Validation: name required ≤ 120, persona required, description ≤ 300,
  each section ≤ 4000.

### The prompt the tutor receives

Assembled by the Go API at chat time, exactly as the design's "Preview the
full prompt" shows:

```
Context
You are tutoring a student in the course "{course_name}" on the task
"{task_title}". Task instructions: {task_instructions}.

## Persona
...
## Teaching approach        (omitted when empty)
...
```

Placeholders `{course_name}`, `{task_title}`, `{task_instructions}`,
`{student_name}` are substituted inside the sections too. `{materials}` is
dropped from the design: there are no course materials in the platform yet,
and promising them in the prompt would make the tutor claim to have read
something it has not. *(call)*

It is still added only through `agent.injectSystemPrompt` (Go Critical
Rule 4): the agent supplies the text, the injection point does not change.
If no default agent row exists (deleted out of band), the YAML prompt is
used, as today.

Only the session stream route (`POST /chat/sessions/:id/stream`, the one
the web app uses) changes. Its LLM request now differs from the Python
API's (task context in the prompt): a deliberate difference, declared in
`tests/parity` and the Go README. Tasks gain `agent_id` in their responses,
declared the same way.

### Frontend

- Sidebar: "Tutor agents" (admin).
- `/admin/agents`: the design — search (Enter / Search / Reset), card grid,
  6/9/12 per page, card badges (ID, Default, Shared/Private), owner, task
  count, Make default / View / Duplicate, edit and delete icons; the form
  dialog with the four sections, variable chips inserting into the focused
  section, and the assembled-prompt preview; confirm dialogs for default and
  duplicate; delete requires typing the ID.
- Task create/edit: a "Tutor agent" select, preselecting the default.

---

## 2. Literacy test

### Why it matters

Every student takes a literacy test before using the rest of the platform.
Admins build the question bank, set the rules and review results; essays
are graded by AI and an admin can revise a grade with a reason.

The designs are the admin side only. Without a way for students to take
the test, Results and Attempt detail never have data, and the access rule
would lock students out of everything. So this includes a plain student
test page and the gate. *(call)*

### Data — a second Alembic revision

- `literacy_questions`: `number` (shown as `Q-1001`), `type` (`MCQ` |
  `ESSAY`), `prompt`, `options` (jsonb, four strings, MCQ only),
  `correct_index`, `explanation`, `rubric` (essay only, required), `points`,
  `is_deleted` (soft delete: a deleted question is no longer drawn, past
  attempts keep it).
- `literacy_settings`: one row — `mcq_count` 10, `essay_count` 2,
  `shuffle_options` true, `max_attempts` (null = unlimited), `score_mode`
  (`BEST` | `LATEST`), `time_limit_minutes` (null = none, default 30),
  `gate_enabled` **false** on deploy *(call: on would lock every current
  student out the moment the migration runs; the admin turns it on once the
  bank is ready)*.
- `literacy_attempts`: `student_id`, `attempt_no`, `started_at`,
  `deadline_at`, `submitted_at`, `status` (`IN_PROGRESS` | `SUBMITTED`).
- `literacy_answers`: one row per drawn question with a **snapshot** of the
  question (prompt, options, correct index, points, rubric) so editing or
  deleting a question never changes a past attempt, the shuffled option
  order, the student's choice or essay, `ai_score`, `ai_feedback`,
  `grading_status` (`PENDING` | `GRADED` | `FAILED`), and the revision
  (`revised_score`, `revision_reason`, `revised_by`, `revised_at`).

### Rules

- An attempt draws `mcq_count` MCQ and `essay_count` essay questions at
  random from the live bank; refused if the bank is short (the settings
  page warns about this).
- The time limit is enforced on the server: a submit after the deadline is
  accepted with what was saved; an open attempt past its deadline is closed
  as submitted when next read. *(call)*
- MCQ is graded on submit. Essays are graded by the configured LLM in the
  background against the rubric (JSON score + feedback), like the prompt
  classifier — the student is never kept waiting. A failed grading is marked
  `FAILED` and can be retried by an admin.
- "Reviewed" = at least one essay grade revised by staff. *(call: the
  design has no separate "mark reviewed" action.)*
- Revise: new score 0..points, reason required; Restore puts the AI score
  back and removes the reason.
- Score that counts (best / latest) is what the admin user detail's
  literacy fields show, replacing today's always-null values.
- Gate: when on, a student with no submitted attempt gets a coded 403
  (`literacy_test_required`) from every student route except the literacy
  routes, auth and `/auth/me`; the web app routes it to the test page, the
  same way it handles `password_change_required`.

### Screens

Admin `/admin/literacy` with the three tabs (Results, Question bank, Test
settings) and `/admin/literacy/attempts/:id` (per-question review, revise /
restore). Student `/literacy`: rules, start, the questions with a timer,
submit, and their past attempts.

---

## Order of work

1. Agents: migration + Python model → Go entity/repo/service/routes/tests →
   chat prompt → parity → frontend screen + task picker → browser check.
2. Literacy: migration → Go bank/settings/attempts/grading/gate → tests →
   parity → admin screens → student page → browser check.
