# WP-10: Admin Dashboard data (chats completed, ICAP mix, Scheduler alert) — design and plan

**Date:** 2026-12-17
**Status:** approved 2026-12-17
**WP:** WP-10 (`/Users/Project/IAII/docs/roadmap.md`)
**Sources:**
- PRD pages: p.16 (A-1), p.19 ("Admin dashboard contents", DASH), p.25 and
  p.28–29 (ICAP levels and record), p.37 ("How the service runs", SC-5)
- Design prototypes: `Admin-Dashboard.dc.html` (D-021: layout only; it has
  no ICAP mix card, so the card keeps the look of the other cards)
- Decisions: D-032 (Q-1..Q-4 = A, 2026-12-17), D-021 (A: PRD cards in the design's look, "Not available
  yet" for missing data), D-024 (chat completion and task end), D-028
  (ICAP record, `effective_level`), D-016 (scheduler, `scheduler_runs`)

## Where it stands

`GET /admin/dashboard` (WP-14, v3.2.0) already returns People, Classes,
chats started (7 days), and Needs attention: pending registrations,
attempts waiting for grading, unreachable connections (WP-5a) and failing
classification jobs (WP-6). Two figures are still `null` and shown as
"Not available yet": `activity.chats_completed_7d` and `icap_mix`. The
Scheduler alert (SC-5) is only a `scheduler.alert` log line
(`scheduler/runner.go`). The data behind all three now exists on `main`
(v3.4.0): `chat_sessions.completed_at`, `chat_sessions.effective_level`
and `scheduler_runs`.

## Changed after the build: D-034 (2026-12-17)

The user compared the built screen with the `Admin-Dashboard` design and
chose the design exactly (D-034, overriding D-021 point 1 and DASH/SC-5 on
screen). The Dashboard now shows the design's cards, Users ("n approved,
n pending"), Active classes ("This term"), Literacy attempts ("In the last
7 days") and Average score ("Best score per student"), and its two panels.
Chats, the ICAP mix and Needs attention are no longer on screen. The API
built below still computes them, and gained `people.total` and
`literacy` (`attempts_7d`, `average_score`). The top bar stays.

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| A-1 | School-wide counts (users by role, active classes, chats) and items that need attention | Every count and item filled; no "Not available yet" left on the Dashboard | — |
| DASH Activity | Chats started and completed in the last 7 days | Completed = chats whose `completed_at` falls in the same 7-day window as Started (today included, school time zone): both the student's Complete task and the task end count; a task end undone by an extension drops out again | — |
| DASH ICAP mix | Share of chats per level school-wide, last 30 days | Chats completed in the last 30 days that have a level, by `effective_level` (the teacher's revision when there is one, else the AI's), as four shares that add up to 100 %, plus "Based on n chats" and the number not classified yet | Q-1, Q-2 |
| DASH Needs attention | Unreachable provider connections, literacy attempts waiting for grading, classification jobs failing | Unchanged (all three real since WP-5a / WP-6), plus the Scheduler alert below | — |
| SC-5 | Three failed runs in a row show a Scheduler alert in Needs attention on the Admin dashboard | New Needs attention item "Scheduler jobs failing": the jobs whose last 3 finished runs all failed (`model.SchedulerAlertAfter`, `LeadingFailures`), among jobs that ran in the last 24 hours | Q-3 |

**Out of scope here** (with the WP that takes it):
- Analytics events and success metrics (EVT, METRICS): WP-11.
- Web search and fetch settings (P-6, P-7): WP-5b.
- A drill-down page for the ICAP mix or the scheduler runs: not in the
  PRD.

## Decisions needed from the user

**Q-1. Which chats make up the ICAP mix?**
- **A (recommended):** chats *completed* in the last 30 days that have a
  level, counted by the effective level (teacher's revision wins). Pending
  and failed ones are left out of the shares and shown as "n not
  classified yet". Matches the PRD: only finished chats are classified,
  and the teacher's revision is the level the school goes by (D-028).
- B: by classification time (`ai_at`) in the last 30 days. A chat
  re-classified after a prompt change would move window.
- C: by the AI level only, ignoring teacher revisions. The figure would
  disagree with the Chats tab.

**Q-2. How the card shows it.**
- **A (recommended):** the card's big figure is the number of classified
  chats; under it one stacked bar in the four ICAP colours of `lib/icap.ts`
  and a legend "Interactive 25 % · Constructive 40 % · Active 20 % ·
  Passive 15 %" (whole percents, largest remainder so they add up to
  100). With no classified chat: "No classified chats in the last 30
  days."
- B: the big figure is the most common level ("Constructive, 40 %"),
  the rest as a line of text, no bar.

**Q-3. The Scheduler alert.**
- **A (recommended):** a fifth Needs attention item, "Scheduler jobs
  failing", the number of jobs with 3 failed runs in a row; warning colour
  when above 0. A job that has not run in 24 hours (removed or paused) is
  not counted, so an old failure cannot alert for ever.
- B: leave the log line only (SC-5 stays Partial).

**Q-4. The unused `icap` field on admin class students.**
`ClassStudentResponse.icap` (`model/admin_catalog.go`) is always `null`,
no screen shows it, and the PRD puts ICAP on the Chats tab (done in
WP-6/WP-8).
- **A (recommended):** remove it from the API and the frontend type, and
  drop the "ICAP fields on the admin class screens are always null" line
  from the repo's known gaps.
- B: keep it as it is.

## Data

No migration. Every column exists:
- `chat_sessions.completed_at` (D-024), `chat_sessions.effective_level`
  (generated column, D-028), `chat_sessions.ai_status`.
- `scheduler_runs` (`job_name`, `started_at`, `status`; SC-4).

The window queries filter on `completed_at`. A partial index on
`chat_sessions (completed_at) WHERE completed_at IS NOT NULL` is not
needed at today's size (one school); note it, do not add it.

## Rules

- Admin only (`GET /admin/dashboard` keeps its `AdminGuard`).
- Windows are in the school time zone (`SCHOOL_TIMEZONE`, Asia/Jakarta):
  7 days = from the start of today minus 6 days (as Started today); 30
  days = from the start of today minus 29 days.
- ICAP shares: `count(level) / classified` for each of the four levels,
  rounded to whole percents by largest remainder so they add up to 100;
  all four levels always present (0 when none).
- Scheduler: for each `job_name` with a run started in the last 24 hours,
  the latest `SchedulerAlertAfter` (3) finished runs (`succeeded` or
  `failed`; `paused` and `running` skipped); a job counts when all 3
  failed. The scheduler keeps its `scheduler.alert` log line.

## API

```
GET /admin/dashboard    admin    → AdminDashboard (shape below)
```

Changes to the response (`model/responses.go`):

```json
{
  "activity": { "chats_started_7d": 12, "chats_completed_7d": 5 },
  "icap_mix": {
    "classified": 20, "not_classified": 3,
    "levels": { "interactive": 5, "constructive": 8, "active": 4, "passive": 3 },
    "percent": { "interactive": 25, "constructive": 40, "active": 20, "passive": 15 }
  },
  "needs_attention": { "...": "as today", "failing_scheduler_jobs": 0 }
}
```

- `chats_completed_7d` becomes a number (not null); `icap_mix` an object
  (never null). `failing_classification_jobs` and `unreachable_providers`
  stay as they are (already numbers).
- Q-4 A: `icap` leaves `GET /admin/classes/:id/students` (and the teacher
  equivalent if it shares `ClassStudentResponse`).
- `routes.json` unchanged (same route).

## Frontend

`components/dashboard/AdminDashboard.tsx`:
- Chats card note: "Started · completed: 5" (the figure now always a
  number).
- ICAP mix card per Q-2: big figure = classified chats; stacked bar
  (`role="img"`, `aria-label` with the four shares in words); legend with
  the four levels, names and colours from `ICAP_LEVEL_STYLES`; "3 not
  classified yet" when above 0; empty text "No classified chats in the
  last 30 days."
- Needs attention: fifth item "Scheduler jobs failing".
- `types/admin.types.ts`: `AdminDashboardData` updated; Q-4 A removes
  `icap` / `IcapShares` from `types/catalog.types.ts`.
- The page subtitle "Overview of people, classes and literacy test
  activity." becomes "Overview of people, classes, chats and literacy
  test activity."

## Tests

- **Go:** table-driven, with `t.Run` cases (as the user asks):
  - `TestAdminDashboard` extended: completed in and out of the 7-day
    window; ICAP mix with a teacher revision overriding the AI level,
    pending and failed chats counted as not classified, a chat completed
    31 days ago left out, no classified chats (all zeros), the largest
    remainder (e.g. 1/1/1 → 34/33/33).
  - `icapPercent` (pure function) cases.
  - Scheduler: 3 failed in a row → 1; 2 failed then a success → 0; a
    paused run between failures ignored; a job last run 2 days ago → 0.
  - Repository queries: the Go suite has no Postgres-backed tests for
    the dashboard repository, so the three queries are run read-only on
    the dev database and proven end to end by the E2E.
  - `go vet`, `go test -race ./...`.
- **Frontend:** `AdminRedesign.test.tsx` (MSW): the ICAP card with shares,
  its empty text, "not classified yet", the Scheduler item in warning
  colour, completed chats shown as a number. `bun run lint`, `build`,
  `test`.
- **Schema:** no migration; `pytest` unchanged.
- **E2E (Playwright):** `tools/e2e/specs/2026-12-17-admin-dashboard-data.js`,
  evidence `evidence/2026-12-17-admin-dashboard-data/`.
  1. Ask the user first: create one temporary admin, one teacher and two
     students (`tools/e2e/accounts.sh`).
  2. Seed through the API: a class, a task, two chats completed by the
     students. Their ICAP levels come from a teacher revision
     (`PUT /chats/:chat_id/revision`), so the figures do not depend on
     what a model answers. Completing a chat queues `classify_chat`:
     either the worker is stopped for the run (no LLM call; the queued
     jobs find their chats gone after cleanup), or it runs on the free
     ICAP model (2 calls, cost 0). Which one is asked with the accounts.
  3. Admin Dashboard: chats completed 2, ICAP mix with the two levels at
     50 % each, "Based on 2 chats"; screenshots.
  4. One `scheduler_runs` failure streak inserted in the dev database for
     a test job name → "Scheduler jobs failing 1"; then removed.
  5. Clean up: run data and accounts deleted, `left_over = 0`.

## Order of work

1. Record the answers to Q-1..Q-4 as D-032 in `docs/decisions.md`.
2. Branch `feat/admin-dashboard-data` off `main`.
3. Go: repository queries (`ChatsCompletedSince`, `ICAPMix`,
   `FailingSchedulerJobs`), `icapPercent`, the service and response
   model; tests green.
4. Q-4 A: remove `icap` from the class student response; tests green.
5. Frontend: types, the ICAP card, the Scheduler item, tests; lint and
   build green.
6. Full check (`full-stack-check`), then the E2E after the user approves
   the accounts.
7. `/log-work`; commit and PR only when the user asks.

## Docs to update

- Repo: root `CLAUDE.md` known gaps (drop "ICAP mix and chats completed
  … Not available yet", and the admin class ICAP line if Q-4 = A);
  `src/backend-go/README.md` dashboard note; `model/scheduler_run.go`
  comment ("until then the scheduler logs it").
- Workspace: `docs/status.md` rows A-1, DASH, SC-1..SC-8; `docs/roadmap.md`
  WP-10; `docs/schedule.md` E10; `docs/worklog.md`; the timeline Sheet.
