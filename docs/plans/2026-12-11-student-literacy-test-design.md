# WP-7 (student slice) + WP-9 student Dashboard: the literacy test, its gate and the student Dashboard — design and plan

**Date:** 2026-12-11
**Status:** approved 2026-12-11
**WP:** WP-7, student slice (schedule D21: student attempt, gate, toggle),
plus WP-9's student Dashboard pulled forward (D-019)
(`/Users/Project/IAII/docs/roadmap.md`)
**Branch:** `feat/student-literacy-test`, off `main`
**Sources:**
- PRD pages: p.7 (literacy, one attempt), p.11 flow 1 ("Students take the
  literacy test before anything else"), p.15 flow 8, p.16–17 A-7..A-9,
  p.21–22 S-1 and the literacy test gate table, G-1..G-4, S-3, p.30 P-0
- Design prototypes (received 2026-12-11): `Student-DashboardLocked.dc.html`,
  `Student-Dashboard.dc.html`, `Student-LiteracyTest.dc.html`
- Decisions: D-001, D-013, D-014, D-015 = A (no time limit), D-019 = A
  (seeded questions first), D-020 (Q-1..Q-3 = A)

## PRD trace

PRD check done inline on 2026-12-11 against `prd.txt`, `status.md` and
the code (the `prd-analyst` agent is not reachable from a session started
in the repo).

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| S-1 | Sign in, change the password, then take the literacy test once | Order kept: `password_change_required` is checked before the gate, so a new student sets a password first, then lands on the test | — |
| A-9 | One attempt per student | `literacy_attempts.student_id` is already unique. Start returns the student's attempt if one exists; leaving and coming back continues the same attempt; after submit, start and save answer 409 | — |
| Flow 8 | Choices scored on submit, no AI; each essay becomes one job; final once no essay is Pending or Failed | Submit scores choices (`auto_score`), sets every essay `PENDING`, stores `mc_score`/`essay_max`, `is_final = false` when there are essays. The grading job is not built here (D22), so essays stay Pending | — |
| G-1 | The gate opens as soon as the test is submitted | The gate checks `status = SUBMITTED` only, never grading | — |
| G-2 | The API enforces the gate on every student request | `middleware.Auth.Require` refuses a gated student with 403 `{code: "literacy_test_required"}` on every route except the allow-list (below) | — |
| G-3 | Turning the setting off opens the app for every student at once; turning it on blocks every student without a submitted test, from their next request | The setting is read on every student request (no cache) | Q-1 |
| G-4 | Teachers see "Literacy test not taken" in the Students tab | The admin Students tab's "Not taken" becomes "Literacy test not taken". The teacher Students tab comes with WP-8 D25 and uses the same text | — |
| Gate: after sign-in | Lands on the literacy test page instead of My classes | Sign-in and any page redirect a gated student to `/literacy-test` (`/auth/me` carries `literacy_test_required`) | — |
| Gate: navigation | Sidebar shows only Literacy test and Sign out | Gated student's sidebar: Literacy test only; Sign out stays where it is today (Navbar) | — |
| Gate: direct URLs | Any other page redirects to the literacy test page | `DashboardLayout` redirects; the API's 403 code redirects too (`lib/api.ts`) | — |
| Gate: joining classes | Blocked; Join class is not shown | `POST /enrollments/join` is not on the allow-list; the join page is unreachable | — |
| Gate: classes already joined | Not visible until submitted | `GET /enrollments/me`, `/classes/*` refused | — |
| Gate: tasks, chats, materials | The API refuses these calls | Refused (not on the allow-list) | — |
| Gate: message | "Take the literacy test to start using your classes. You can take it once." | The intro card's text, exactly; the design's card look (D-019) | — |
| P-0 | Require the literacy test, on or off, default on | New single-row `school_settings` with `require_literacy_test` default true; admin API now; the Settings screen comes with WP-5 | Q-1, Q-2 |
| A-7 | Rich-text questions | Not built here (D-019: seeded first). The student page renders the stored `prompt` HTML through the existing allowlist (`lib/richText.ts`) | — |
| S-3 | Joined classes as tiles | Not touched (WP-9). Reached from the Dashboard and the sidebar | — |
| — (D-019) | Student Dashboard: not in the PRD | Added: tiles Active classes, Ongoing tasks, Literacy test; lists Upcoming tasks and Recent chats; landing page once the gate is open | Q-3 |
| — (D-019) | Student's own score: the PRD is silent | Shown only when final; "Grading" while an essay is Pending or Failed. The done screen shows the choice score and "Grading" for essays | — |
| — (D-015) | No time limit | No countdown, banners, auto-submit or "Time is up"; `deadline_at` stays null | — |

**Out of scope here** (with the WP that takes it):
- Question editor (A-7) and the Graders tab (A-8): WP-7 D20.
- AI essay grading job and its enqueue on submit: WP-7 D22 (needs WP-5's
  essay prompt and a working provider key).
- Question images, quotes and tables (the design's blocks beyond the
  current allowlist): with the A-7 editor, which decides how they are
  stored.
- Settings screen with the P-0 switch: WP-5 (General tab).
- Student My classes, class page, task status chips (WP-9, WP-3). The old
  student pages `/tasks`, `/chat/sessions` and `/analytics/me` stay
  reachable by URL but leave the sidebar (Q-3).
- Literacy result on the admin user detail (A-4): WP-7 D23.
- `literacy_*` analytics events: WP-11.

## Decisions needed from the user

**Q-1. Where P-0 is stored before WP-5's Settings exist.**
- A (recommended). A single-row table `school_settings`
  (`require_literacy_test boolean default true`). WP-5 adds its other
  settings as columns of the same row. G-3 holds: an admin change is read
  on the next student request.
- B. An env flag `REQUIRE_LITERACY_TEST` in `.env.be`. No migration, but a
  change needs an API restart, which breaks G-3's "at once" and is not an
  admin setting.

**Q-2. The gate when the question bank is empty.**
The PRD default is on. On release every existing student would be
blocked, and with no questions authored (A-7 is not built) nobody could
take the test.
- A (recommended). The gate applies only when the setting is on **and**
  the bank has at least one question that is not deleted. Otherwise
  students pass, and the admin settings API reports
  `gate_active: false` with the reason, so the WP-5 screen can show it.
- B. The PRD as written: on means blocked, even with no questions. The
  test page says "The literacy test is not ready yet". Every student is
  stuck until an admin adds questions or switches the gate off.

**Q-3. The student sidebar once the gate is open.**
- A (recommended). The design's: Dashboard and My classes. Tasks, Chat
  and Analytics leave the sidebar; their pages stay reachable until WP-9
  replaces them with the class page tabs (PRD S-4..S-8).
- B. Keep today's five links until WP-9.

**Answered 2026-12-11: Q-1 = A, Q-2 = A, Q-3 = A (D-020).**

## Data

Alembic revision (Q-1 = A) in `src/backend`:
- `school_settings`: `id smallint primary key default 1`,
  `check (id = 1)`, `require_literacy_test boolean not null default true`,
  `updated_by uuid null references users(id) on delete set null`,
  `created_at`, `updated_at`. The revision inserts the one row.
  Downgrade drops the table.
- No change to the literacy tables: `literacy_attempts` already has
  `IN_PROGRESS`/`SUBMITTED`, `started_at`, `submitted_at`, the score
  columns; `literacy_answers` already holds a per-position snapshot,
  `chosen_index` and `essay_text`.
- Go: `model.SchoolSettings` in `entities.go`, `utils.SchemaRevision`
  moves to the new revision. A migration test in `tests/` (one row,
  default true, round trip).

## Rules

**The gate** (`middleware.Auth.Require`, after the active and password
checks, so the order is account → password → literacy):
- Applies to students only. Admins and teachers are never gated.
- Gated = setting on, and (Q-2 = A) at least one live question, and the
  student has no `SUBMITTED` attempt.
- Allow-list while gated (a new `literacyTest` map beside
  `passwordChange` in `routes.go`): `GET /auth/me`,
  `POST /auth/change-password`, and the four `/literacy/test` routes.
  Logout is public already.
- Refusal: 403, `{"detail": {"code": "literacy_test_required", "message":
  "Take the literacy test to start using your classes. You can take it
  once."}}`.
- One query per student request: the setting, the bank check and the
  attempt status in one `SELECT`. No cache, so G-3 holds.

**Starting:** `POST /literacy/test/start` makes the attempt if there is
none: one answer row per live question, snapshot taken now, ordered
multiple choice first, then essays, each by question `number` (the
design's order). Returns the existing attempt if it is `IN_PROGRESS`;
409 "You have already taken the literacy test." if it is `SUBMITTED`;
409 "The literacy test is not ready yet." when the bank is empty.
Editing or deleting a question later never changes a started attempt
(Go rule 11).

**Saving an answer:** `PUT /literacy/test/answers/:position`. A choice
must be an index of the snapshot's options; an essay is trimmed text of
at most 5,000 characters (422 with the field's message). Empty clears the
answer. 409 after submit. Only the attempt's own student.

**Submitting:** `POST /literacy/test/submit`, in one transaction with
the attempt row locked (`FOR UPDATE`): choices get `auto_score`
(`q_max_score` if right, 0 if wrong or blank); essays get
`grading_status = PENDING` (blank essays too: a grader grades them, and
the PRD gives no "blank" status); the attempt gets `SUBMITTED`,
`submitted_at`, `mc_score`, `mc_max`, `essay_max`, `essay_score = 0`,
`is_final` true only when there are no essays. A second submit is 409.
Unanswered questions are allowed (design: "they score zero").

**What the student sees:** the questions without `correct_index` or
`rubric`, ever. After submit: the choice score and max, the count left
blank, and the essay state: "Grading" until final, then the score. AI
feedback and grader revisions are not shown to the student (PRD silent;
not in the designs).

**The student Dashboard** (`GET /student/dashboard`, students only):
- Active classes: enrolled classes whose state is Active (Go rule 8).
- Ongoing tasks: active tasks in those classes on which the student has
  a chat session. Task completion (S-6, WP-3) does not exist yet; when it
  does, completed tasks drop out.
- Literacy test: `submitted_at`, and the percentage with the choice and
  essay points only when final (D-019), else "Grading".
- Upcoming tasks: active tasks in Active classes with a due date from
  today (school day) on, soonest first, at most 5; title, class name, due
  date.
- Recent chats: the student's latest 5 sessions by last activity: task
  title, message count, last active.

## API

```
GET  /auth/me                          any       + literacy_test_required: bool (true only for a gated student)
GET  /literacy/test                    student   → {state: not_started|in_progress|submitted,
                                                   questions?: [{position, type, prompt, options?, max_score,
                                                                 chosen_index?, essay_text?}],
                                                   result?: {mc_score, mc_max, essay_max, blank, final, percent?}}
POST /literacy/test/start              student   → same body, state in_progress (409 above)
PUT  /literacy/test/answers/:position  student   {chosen_index} | {essay_text} → {position, saved_at}
POST /literacy/test/submit             student   → same body, state submitted
GET  /student/dashboard                student   → {active_classes, ongoing_tasks, literacy: {...},
                                                   upcoming_tasks: [...], recent_chats: [...]}
GET  /admin/settings/literacy          admin     → {require_literacy_test, gate_active, reason?}
PUT  /admin/settings/literacy          admin     {require_literacy_test} → same
```

The `/literacy/test` routes are `mw.Student` and on the gate's
allow-list. The existing teacher routes under `/literacy/*` do not
change.

## Frontend

- **Gate routing.** `lib/errors.ts`: `literacy_test_required` is a coded
  403 sending to `/literacy-test` (`accountCodePath`), with the same loop
  guard in `lib/api.ts`. `useAuth` sends a gated student there after
  sign-in. `DashboardLayout` redirects a gated student from any other
  page. `proxy.ts` is unchanged (presence check only).
- **Sidebar** (`navItems.ts`): `navItemsFor(role, { gated })`. Gated:
  Literacy test only. Open (Q-3 = A): Dashboard, My classes.
- **`/literacy-test`** (new page, `components/literacy/StudentLiteracyTest*`):
  - Not started: the design's gate card in the normal layout, with the
    PRD's text and "Start the literacy test".
  - In progress: the design's full-screen test (own header, no sidebar):
    question n of N with type chip and points, the prompt through
    `RichText`, choices A–D as radios or the essay box with a word count,
    Previous / Next, the question grid (current / answered / not
    answered) with a computed note ("1 to 11 are multiple choice. 12 and
    13 are essays."), "x of N answered" with a progress bar, "Saved" after
    each save, Save and exit, Submit answers. No timer (D-015).
  - Answers save on choice, and on essay pause (debounced) or leaving the
    question; a failed save shows "Not saved. Check your connection." and
    retries on the next change.
  - Save and exit dialog: "Leave the test?" / "Your answers are saved.
    You can come back and finish later." / Stay in the test, Save and
    exit (back to the intro).
  - Submit dialog: "Submit your answers?" / "x of N answered. After you
    submit you cannot change your answers or retake the test." / the
    blank list ("Not answered: questions 4, 9. These score zero.") / Keep
    working, Submit answers.
  - Done: "Test submitted" / "Thank you. Your multiple choice answers are
    graded. Your essays are being graded by AI and a teacher may adjust
    the grade." / Multiple choice x / y, Essay "Grading" (or the score
    once final), Unanswered n / Go to dashboard. Coming back to
    `/literacy-test` after submit shows this screen.
- **Student Dashboard** (`components/dashboard/StudentDashboard.tsx`,
  rewritten from the design): three tiles and the two lists, with empty
  states ("No upcoming tasks.", "No chats yet."). "Continue latest chat"
  opens the latest session; the list rows open their chat or class. The
  old analytics tiles go (that data stays on `/analytics/me`).
- **Admin Students tab:** "Not taken" becomes "Literacy test not taken"
  (G-4).
- Types in `types/literacy.types.ts`, `services/literacy.service.ts`
  (student calls), `services/student.service.ts`, hooks in
  `hooks/useLiteracy.ts` and `hooks/useStudentDashboard.ts`.

## Tests

- **Schema:** the revision's test (one row, default true, round trip);
  ruff, `alembic check`.
- **Go** (table-driven, rule 13):
  - `TestLiteracyGate`: role × setting × bank empty or not × attempt
    none / in progress / submitted × route on or off the allow-list →
    pass or 403 code; the password check comes first; G-3 (toggle between
    two requests).
  - `TestStartAttempt` (new, existing in progress, submitted 409, empty
    bank 409, snapshot order, no answer key in the body),
    `TestSaveAnswer` (index range, essay 5,000, empty clears, other
    student, after submit 409), `TestSubmitAttempt` (scores, Pending
    essays, blank essays, `is_final` with and without essays, double
    submit 409, concurrent submit once).
  - `TestStudentDashboard` (Active vs Upcoming/Ended classes, due date
    from today in WIB, limits of 5, score hidden until final).
  - `TestLiteracySettings` (admin only, read back, `gate_active` reason).
  - Route matching and the access map (`routes_test.go`).
  - `go vet`, `gofmt`, `go test -race ./...`.
- **Frontend:** unit tables for the gate redirect (`errors.ts`,
  `api.ts` guard), `navItemsFor` with `gated`, the answered/blank helpers
  and the grid note; MSW integration for `/literacy-test` (each state,
  save, failed save, exit, submit with blanks, done) and the Dashboard
  (data, empty, score final vs Grading). Lint, `tsc`, build, `bun test`.
- **E2E (Playwright)**, `evidence/2026-12-11-student-literacy-test/`:
  1. Seed (new `literacy-seed.sh questions <prefix>`): the design's 11
     choice and 2 essay questions, text only; a class with two tasks (one
     due soon), the student enrolled.
  2. Student signs in → lands on `/literacy-test`; sidebar shows only
     Literacy test; `/dashboard`, `/classes` and `/enrollments/join` by
     URL go back to the test; an API call to `/enrollments/me` answers
     403 `literacy_test_required`.
  3. Start; answer some; Save and exit; sign out and in; the answers are
     still there.
  4. Finish with one blank; the submit dialog names it; submit; done
     screen shows the choice score and "Grading".
  5. Dashboard: tiles, Upcoming tasks, literacy tile "Grading"; the
     sidebar shows Dashboard and My classes; `/literacy-test` shows the
     done screen.
  6. Admin turns the setting off and on through the API; a second,
     untested student is open, then blocked on the next request (G-3).
  7. Admin Students tab shows "Literacy test not taken" for the second
     student.
  Accounts (ask first): `e2e-studentlit-admin`, `e2e-studentlit-teacher`,
  `e2e-studentlit-student`, `e2e-studentlit-student2`. Deleted after the
  run with the seed (`left_over = 0`); the setting is put back to on. No
  LLM call.

## Order of work

1. Schema: `school_settings` revision, model, test; Go model and
   `SchemaRevision`. Checks green.
2. Go: settings repository and service, the admin routes, `/auth/me`
   flag. Tests.
3. Go: the gate in `Auth.Require` with the allow-list. `TestLiteracyGate`.
4. Go: start, save, submit, get (`service/literacy.go`, the repository).
   Tests.
5. Go: `GET /student/dashboard`. Tests.
6. Frontend: gate routing, sidebar, `/auth/me` type. Tests.
7. Frontend: `/literacy-test` page. Tests.
8. Frontend: Student Dashboard and the admin "Literacy test not taken".
   Tests.
9. Seed script mode, rebuild the dev stack, E2E (after account approval).
10. Docs, then `/log-work`.

## Docs to update

- Repo: Go `CLAUDE.md` rule 11 (the gate, start/save/submit) and README
  routes; frontend `CLAUDE.md` directory map (`/literacy-test`, the gate
  code, the Dashboard); schema nothing beyond the revision; root
  `CLAUDE.md` "placeholders" note ("no student can take the test until
  WP-7" goes).
- Workspace: `docs/status.md` rows S-1, G-1..G-4, P-0, A-7..A-9 (student
  part); `docs/roadmap.md` WP-7 and WP-9; `docs/schedule.md` D21;
  `docs/worklog.md`.
