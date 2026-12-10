# WP-8 + WP-7 slice: teacher dashboard and teacher literacy results — design and plan

**Date:** 2026-12-09
**Status:** in progress (approved 2026-12-09, Q-1..Q-3 = A, D-014)
**WP:** two slices pulled forward by the user on 2026-12-09:
- WP-8 (teacher screens): the teacher Dashboard.
- WP-7 (literacy test): the literacy data model and the teacher side of
  grading.
The rest of WP-7 stays where it is: question authoring, the Graders tab,
the student test and gate, and AI essay grading (which needs WP-4's
worker and WP-5's essay prompt).
**Sources:**
- PRD pages: p.6 (role matrix: "Grade when assigned"), p.7 (Literacy test
  record), p.15 (flow 8: score rules), p.16–17 (A-7..A-9, AI essay
  grading table), p.19 (AS-6), p.20 (T-5), p.24 (G-4), p.32 (U-1..U-8).
- Design prototypes (2026-12-09, in `~/Downloads`):
  - `Teacher-Dashboard.dc.html`
  - `Teacher-Literacy.dc.html` (grader)
  - `Teacher-LiteracyNoGrade.dc.html` (not a grader)
  - `Teacher-LiteracyAttempt.dc.html`
- Decisions: D-013 = A (the PRD's rules over the designs on 7 points),
  D-001 (class-centric), D-005 (process).

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| — (no PRD row) | No teacher dashboard in the PRD | Teacher Dashboard from the design: 4 tiles, My classes, Recent student chats | D-013 (1) |
| p.6 | Teacher: literacy "Grade when assigned" | A Literacy test page for every teacher. Graders get Review and the attempt page; non-graders see scores and status only, with no answers and no row action | D-013 (2) |
| AS-6 | Admin or assigned grader grades; no class limit | Graders see every student who submitted; the page opens on "My classes" and the class filter offers "All students" and every class. Admins use the same API (their screens are WP-7) | D-013 (3) |
| A-9 | One attempt per student; no attempt count | `literacy_attempts.student_id` is unique. No attempt numbers anywhere | D-013 (4) |
| AI essay grading table | Essay status Pending, AI graded, Revised, Failed (shown as "Needs manual grading") | Stored per essay as these four. The row status is derived from them (Rules) | D-013 (5) |
| AS-6 | Revise with a reason; the AI score and feedback stay visible beside it | Revise dialog (score 0..max, whole number; reason 10–500 characters). The card keeps "AI grade n / max" and the AI feedback above the revision line | D-013 (7) |
| — (design) | Restore AI grade | Kept: it removes the revision and puts the AI score back. Shown only when an AI score exists | D-013 (6) |
| flow 8 | Choices + essays add up; final once no essay is Pending or Failed; recalculated after any revision | Score stored on the attempt and recomputed in the same transaction as any grade change. Shown as a percentage of the maximum points (the design's "75%"); before it is final, Total shows "—" | — |
| Literacy test record (p.7) | Per answer: essay AI score and feedback, status, revised score and reason | `literacy_answers` holds all of these, plus a snapshot of the question | — |
| p.17 | Each essay grade stores the prompt version it used | `ai_prompt_version` column, null until WP-5/WP-7 fill it | — |
| T-5 | Students tab: Literacy Score | The admin Students tab's column (already built, always null) now reads the final score | — |
| U-1..U-8 | Type, colours, tables with sticky header and pinned pagination | The existing tokens and `ui/table`, `ui/pagination` already follow them | — |

**Departures from the designs (D-013 = A):**
- No "Reviewed" status and no "#1 of 2".
- The dashboard tile is "Literacy average" with the note "Submitted
  tests", not "Best score per student".
- No rubric breakdown ("Content 1/2 · Evidence 1/2 …") on the AI grade
  line: the PRD's grader output is `{score, feedback}` only.
- The non-grader "View" page (`Teacher-LiteracyView.dc.html`) was not sent
  and is not built; non-graders get no row action.

**Out of scope here** (with the WP that takes it):
- Question authoring, the admin Graders tab, the admin literacy screens,
  the student test page, the gate (G-1..G-3), the P-0 setting and AI
  essay grading: WP-7.
- "Literacy test not taken" for teachers (G-4) and the teacher Students
  tab: WP-8. The admin Students tab already says "Not taken".
- Admin user detail literacy fields (A-4; today two null fields, the PRD
  names one result): WP-7.
- Teacher Tutor agents page (T-15): WP-8.

## Decisions needed from the user

**Q-1. Teacher sidebar.** The design's menu is Dashboard, Tutor agents,
Literacy test, Classes. Teachers today have Dashboard, Classes, Tasks and
Analytics, and the teacher Tutor agents page does not exist yet (T-15,
WP-8).
- **A (recommended):** Dashboard, Literacy test, Classes, then Tasks and
  Analytics until WP-8 replaces those pages. Tutor agents is added with
  T-15.
- B: exactly the design without Tutor agents: Dashboard, Literacy test,
  Classes. Tasks and Analytics disappear from the menu, but their URLs
  still work.

**Q-2. How graders are assigned until the admin Graders tab exists
(WP-7).** Without it, no teacher is a grader, so in real use every
teacher sees the non-grader page.
- **A (recommended):** add the table and the API now
  (`GET/PUT /admin/literacy/graders`), with no screen. The E2E seeds a
  grader through it. The screen comes with WP-7.
- B: table only; graders are set in the database by hand until WP-7.

**Q-3. Test data for the E2E.** No one can take the test yet, so the
results page is empty in real use (empty state: "No literacy tests
submitted yet."). To prove the screens, the E2E needs submitted attempts.
- **A (recommended):** a seed script, `tools/e2e/literacy-seed.sh`, that
  inserts questions and attempts for the temporary students of one run,
  and removes them with `accounts.sh delete` (`left_over = 0`). It is
  used for the E2E only. I ask before each run, because it creates
  accounts (rule 5).
- B: no seeded data. The E2E proves only the empty states, and the Go and
  MSW tests cover the rest.

## Data

One Alembic revision (new head after `c4a9e2d17f58`) in `src/backend`.

```
literacy_questions
  id uuid PK, number int identity (shown Q-1001), type varchar(8) MCQ|ESSAY,
  prompt text (sanitised HTML, same allowlist as task instructions),
  options jsonb null (MCQ: strings), correct_index int null (MCQ),
  rubric text null (ESSAY, required there), max_score int not null > 0,
  is_deleted bool default false, created_by uuid FK users null,
  created_at, updated_at

literacy_graders
  user_id uuid PK FK users (role must be TEACHER; checked in the service),
  added_by uuid FK users null, added_at timestamptz

literacy_attempts
  id uuid PK, student_id uuid FK users UNIQUE (A-9),
  started_at timestamptz, deadline_at timestamptz null,
  submitted_at timestamptz null, status varchar(16) IN_PROGRESS|SUBMITTED,
  mc_score int default 0, mc_max int default 0,
  essay_score int default 0, essay_max int default 0,
  is_final bool default false, final_at timestamptz null,
  index (submitted_at desc)

literacy_answers
  id uuid PK, attempt_id uuid FK literacy_attempts ON DELETE CASCADE,
  position int, question_id uuid FK literacy_questions null,
  -- snapshot, so editing or deleting a question never changes a past attempt
  q_type varchar(8), q_prompt text, q_options jsonb null,
  q_correct_index int null, q_rubric text null, q_max_score int,
  chosen_index int null, essay_text text null,
  auto_score int null                                  -- MCQ, on submit
  grading_status varchar(16) null  PENDING|AI_GRADED|REVISED|FAILED  (ESSAY)
  ai_score int null, ai_feedback text null, ai_prompt_version int null,
  ai_graded_at timestamptz null,
  revised_score int null, revision_reason text null,
  revised_by uuid FK users null, revised_at timestamptz null,
  unique (attempt_id, position)
```

- Students who are deleted (soft delete) keep their attempt. Lists skip
  `users.is_deleted`.
- Downgrade drops the four tables.
- `utils.SchemaRevision` moves to the new revision.

## Rules

- **Who:**
  - Literacy results list: every teacher and every admin.
  - Attempt page, revise and restore: admins and graders (a teacher in
    `literacy_graders`). Anyone else gets 403 "You do not have permission
    to access this resource."
- **Scope of the list:**
  - Non-grader teacher: students enrolled in a class they own.
  - Grader or admin: every student with a submitted attempt. The
    `class` filter accepts `mine` (the default for teachers: their own
    classes), `all`, or a class ID.
- **Row status**, derived from the attempt's essays:
  - "Needs manual grading": any essay Failed.
  - otherwise "Grading": any essay Pending.
  - otherwise "Revised": any essay Revised.
  - otherwise "AI graded". An attempt with no essays counts as AI graded.
  - Filter options: Any status, Needs manual grading, Grading, AI graded,
    Revised.
- **Tiles:**
  - "Total submitted": attempts in scope, with the note "Of n students in
    your classes", or "Of n students" for the all scope.
  - "Needs grading": attempts that are Grading or Needs manual grading.
    The note is "Essays not graded yet" for graders and "Waiting for a
    grader" for non-graders.
- **Score:**
  - `mc_score` is the sum of `auto_score`.
  - `essay_score` counts each essay's `revised_score`, or its `ai_score`
    when it has no revision.
  - `is_final` is true when no essay is Pending or Failed.
  - Total = round((mc + essay) / (mc_max + essay_max) × 100). It shows
    only when final; otherwise "—".
- **Revise** (`PUT …/revision`):
  - The answer must be an essay of a submitted attempt.
  - Score must be a whole number from 0 to max. Error 422: "Enter a whole
    number from 0 to {max}."
  - Reason is 10 to 500 characters after trim. Error 422: "Enter a reason
    of 10 to 500 characters."
  - The status becomes Revised and the attempt score is recomputed.
  - Allowed on Pending and Failed essays too: the grader has the final
    say, and the AI result arriving later must not overwrite it (WP-7's
    job checks for this).
- **Restore** (`DELETE …/revision`):
  - Only when `ai_score` is set; otherwise 409 "There is no AI grade to
    restore."
  - Clears the revision, sets the status back to AI graded and
    recomputes the score.
- **Concurrency:** revise and restore lock the attempt row
  (`SELECT … FOR UPDATE`) so two graders cannot miscount the total.
- **Dashboard (teacher):**
  - My classes: classes owned, with the note giving the counts by state
    ("2 active, 1 upcoming").
  - Students: distinct students enrolled across those classes.
  - Chats today: chat sessions started today (Asia/Jakarta) on tasks of
    those classes. The note is "Tutor sessions started".
  - Literacy average: the mean final score of students in those classes,
    each counted once, or "—" when there is none. The note is "Submitted
    tests".
  - My classes panel: up to 5 classes, newest first. Each shows
    description (or state) · task count, and the student count. It links
    to the class, and "View all" goes to Classes.
  - Recent student chats: the 5 latest sessions (student, task, time:
    "Today, 10:08", "Yesterday", or a date). "Open classes" goes to
    Classes. Rows are not links until the Chats tab exists (WP-6).
  - Empty states: "No classes yet." and "No student chats yet."

## API

```
GET  /teacher/dashboard                  teacher           → {tiles, classes[], recent_chats[]}
GET  /literacy/results                   teacher, admin    ?q&class=mine|all|<id>&status&page&size
                                                           → {can_grade, tiles, classes[{id,name,students}], items[], total}
GET  /literacy/attempts/:id              grader, admin     → {student, classes, submitted_at, summary, answers[]}
PUT  /literacy/attempts/:id/answers/:answer_id/revision   grader, admin  {score, reason} → attempt
DELETE /literacy/attempts/:id/answers/:answer_id/revision grader, admin  → attempt
GET  /admin/literacy/graders             admin             → [{user_id, full_name, email, added_at}]   (Q-2 = A)
PUT  /admin/literacy/graders             admin             {user_ids[]} → same   (teachers only, else 422)
```

`GET /auth/me` gains `is_literacy_grader` (bool), so the page can choose
its view without an extra request.

## Frontend

- **Sidebar** (Q-1): Literacy test (`/literacy/results`, icon
  `BookOpenCheck`) for teachers.
- **`/dashboard` for teachers:** `TeacherDashboard` rebuilt from the
  design. It reuses `StatCard` for the tiles, plus two list panels with a
  header link.
- **`/literacy/results`** (`TeacherLiteracyScreen`):
  - Title "Literacy test". The intro reads "Your students' literacy test
    results." for non-graders and "Your students' results. Review essays
    the AI graded and revise a grade when needed." for graders.
  - The rules line, unchanged: "Test rules are set by an admin: 30
    minutes, and each student takes the test only once."
  - Non-graders also get the info box "You are not a grader for the
    literacy test …".
  - The 2 tiles, then the filters: search (name or ID), a searchable
    class dropdown with counts, a status select, and Search and Reset.
  - The table: Student (avatar, name, ID), MC / Essay, Submitted, Total,
    Review (status pill), and an action ("Review" for graders only).
  - Pinned pagination.
  - Empty states: "No literacy tests submitted yet." and "No results
    match your filters."
- **`/literacy/results/[attemptId]`** (`LiteracyAttemptScreen`, graders
  and admins):
  - A back link "Literacy test results", then the student header (name,
    ID, classes, submitted time).
  - Three summary tiles: Total score, Multiple choice, Essay.
  - Filter chips: All questions, Incorrect answers, Essays, each with a
    count.
  - A banner when any essay grade has been revised.
  - Question cards:
    - MCQ: the student's answer, and the correct answer when they got it
      wrong.
    - Essay: the answer; "AI grade n / max" and the AI feedback, or the
      Pending or Needs manual grading pill; a "Revised by X from a to b.
      Reason: …" line; and the Revise and Restore AI grade buttons.
  - The Revise dialog shows a live "Total becomes n%" line. Restore asks
    for confirmation first.
  - A non-grader who opens the URL gets the 403 page.
- Colours, type and spacing come from the designs' inline values, mapped
  to the existing tokens (U-3, U-4 already in `globals.css`).

## Tests

- **Go:**
  - Service rules:
    - scope for a non-grader, a grader and an admin
    - the derived status and the filters
    - the score and the final rule
    - revise validation (score range, reason length) and restore
      (with and without an AI score)
    - only teachers become graders
    - the dashboard tiles, including the "today" boundary in
      Asia/Jakarta
  - Handlers: role and grader guards (403s).
  - The race detector, and the route table test.
- **Schema:** the migration upgrade and downgrade test gains the four
  tables.
- **Frontend:**
  - Unit: status pill mapping, score formatting, the "Total becomes"
    line.
  - MSW integration:
    - Dashboard with data and empty.
    - Results as a grader, as a non-grader, empty, and with filters.
    - Attempt page: revise (validation errors and success), restore, and
      a Pending and a Failed essay.
- **E2E (Playwright, with video):**
  - `evidence/2026-12-09-teacher-dashboard-literacy/`. It needs approval
    first, because it creates temporary accounts: 1 admin, 2 teachers
    (one a grader), 4 students, 2 classes.
  - Seeded attempts (Q-3 = A): one Pending, one Failed, two AI graded.
  - Steps:
    1. The grader opens the dashboard, then the results page, filters
       it, opens an attempt, revises a grade (with a validation error
       first), and restores it.
    2. The non-grader sees results without a Review action, and gets 403
       on an attempt URL.
    3. The admin Students tab shows the score.
  - Cleanup: `left_over = 0`. No LLM calls.
  - Fix `tools/e2e/accounts.sh` first: it still hashes passwords in the
    removed Python container (worklog 2026-12-08).

## Order of work

1. Migration, the schema test, `SchemaRevision`.
2. Go: entities, `LiteracyRepository`, `LiteracyService` (scope, status,
   score, revise, restore, graders) + tests.
3. Go: `TeacherDashboardService` + tests; handlers, routes, guards,
   `is_literacy_grader` on `/auth/me`; the admin Students tab score.
4. Frontend: types, services, hooks; sidebar; `TeacherDashboard`.
5. Frontend: `TeacherLiteracyScreen`, `LiteracyAttemptScreen`, dialogs +
   tests.
6. `accounts.sh` fix, seed script, E2E with video and screenshots.
7. Repo checks (`full-stack-check`), then `/log-work`.

## Changes found while building

- `GET /auth/me` does **not** gain `is_literacy_grader`. The results response
  already carries `can_grade`, the attempt API answers 403 to a non-grader,
  and nothing else needs it, so the auth contract stays as it is.
- The admin Students tab row drops `literacy_attempt` (A-9: "without an
  attempt count") and gains `literacy_grading`. A submitted test that is
  not final yet shows "Grading" instead of "Not taken".
- Restore answers 409 "This grade has not been revised." when nothing is
  revised, besides "There is no AI grade to restore."
- The results row status "Revised" uses the green (success) pill, as the
  design's attempt-level "Reviewed" did; on the attempt page an essay's
  "Revised" stays yellow, as in the design.
- `tools/e2e/accounts.sh` already hashed with the Go API (fixed before this
  work); `tools/e2e/literacy-seed.sh` is new.

## Docs to update

- Repo: Go `CLAUDE.md` and README (literacy routes, grader rule), the
  frontend `CLAUDE.md` (new screens), the root `CLAUDE.md` "Placeholders"
  (literacy fields are no longer all null).
- Workspace:
  - `docs/status.md` rows: AS-6 (Partial: the teacher side), A-9
    (Partial: one attempt in the schema), T-5, and a new row for the
    teacher dashboard (D-013).
  - `docs/roadmap.md`: WP-7, WP-8.
  - `docs/schedule.md`: these days pulled forward.
  - `docs/worklog.md`.
