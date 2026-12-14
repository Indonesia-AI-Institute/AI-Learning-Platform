# WP-14: Admin redesign (sidebar, Dashboard, Users, User detail) — design and plan

**Date:** 2026-12-11
**Status:** approved 2026-12-11 (D-022); built and verified 2026-12-11 (Go 1234, frontend 540 tests, E2E 44/44 in `evidence/2026-12-11-admin-redesign/`), uncommitted
**WP:** WP-14 (`/Users/Project/IAII/docs/roadmap.md`)
**Sources:**
- PRD pages: p.2–4 (roles, lifecycle, states, fields, R-1..R-8), p.16–19
  (A-1..A-4, AS-1..AS-3, admin dashboard contents), p.30 (P-0), p.34–35
  (empty states, errors)
- Design prototypes (2026-12-11): `Admin-Dashboard.dc.html`,
  `Admin-Users.dc.html`, `Admin-UserDetail.dc.html`; the sidebar as drawn
  in all four admin designs. `Admin-Settings.dc.html` is WP-5 (5a, 5b).
- Decisions: D-021 = A (PRD behaviour, design look; PRD dashboard cards
  with the design's two panels; Generate by default with an option to
  type a password; optional CSV password column; WP-14 before WP-5),
  D-014 Q-1 and D-020 Q-3 (old pages stay reachable by URL)

## What exists today

Most behaviour is already built (PR #11, #12): the users table with
search, role and status filters and pagination; the "Waiting for
approval" tab; the sidebar's collapse button and pending badge; create
with a generated password shown once; approve, reject, deactivate,
reactivate and reset with confirmation modals; role change with the
data lock (`ChangeRole`); CSV import with a dry run, 500-row cap and a
passwords file. This WP is mostly a restyle to the designs, plus the gaps
below.

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| Sidebar (p.16) | Dashboard, Users, Tutor agents, Literacy test, Classes, Settings | Admin menu becomes exactly that, in the design's look. Tasks and Analytics leave the menu (pages stay reachable by URL). Literacy test opens `/literacy/results` (admins are allowed) until A-7 and an admin literacy design exist. Settings: see Q-1 | D-021, Q-1 |
| AS-2 | Pending filter and a count badge in the sidebar | Exists; restyled | — |
| A-1, DASH | Cards People, Classes, Activity, ICAP mix, Needs attention | New `GET /admin/dashboard`. People: admins, teachers, students, pending. Classes: active, upcoming, ended. Activity: chats started in 7 days; "completed" shows "Not available yet" (Complete task is WP-3). ICAP mix: "Not available yet" (WP-6). Needs attention: pending registrations, literacy attempts waiting for grading; unreachable providers (WP-5) and failing classification jobs (WP-6) show "Not available yet". Panels: Pending registrations (4 newest), Recent literacy attempts (4 newest submitted: student, their classes, score or "Grading") | D-021 |
| A-2 | Table: search, role and status filters, scroll, pagination | Design layout (role chips with counts, table columns User, Role, Classes, Status, Last active, Manage); the status filter and pagination stay | D-021 (3) |
| STATES | Pending / Active / Deactivated / Rejected | `SUSPENDED` is labelled "Deactivated" everywhere in the admin UI; "Must change password" is a tag beside Active, not a status | D-021 (3) |
| A-3, AS-2 | Every action needs a confirmation modal; Approve lets the Admin confirm or change the role | Pending tab uses the design's cards. Approve opens a modal with a role picker (Teacher or Student, prefilled with the requested role); Reject opens the existing confirmation. Approve takes an optional `role` so both happen in one request | D-021 (2) |
| R-7 | Admin can change the role before approving | Met by the Approve modal above | — |
| (design) | "Personal email, verify the ID" hint | Shown on pending rows whose email domain is on a fixed list of public mail domains (gmail.com, yahoo.com, outlook.com, hotmail.com, icloud.com, ymail.com, live.com). A hint only; it blocks nothing | D-021 (4) |
| AS-1, FIELDS | Form: ID, name, email, role, default password or Generate; duplicates show "Already used by another account" | Design's Add user dialog. Password: "Generate" selected by default, "Type a password" reveals a field (≥ 8, letters and digits). User ID becomes required. Done step shows the password once with Copy | D-021 (5) |
| R-6 | CSV bulk create with a row-by-row error report | Design's 3-step dialog (exists). New: an optional `password` column; a row with one keeps it (validated like FIELDS), a row without one gets a random password. The passwords file lists every created user | D-021 (6) |
| A-4 | Detail: profile, role, status, classes, literacy result for students | Design layout: Account card (email, ID, role select, created/approved by), Password and access card, Learning activity (sessions, prompts, one Literacy score, recent chats). One literacy score: final score, "Grading" or "Not taken" | D-021 (7) |
| Role rule (p.4) | Role cannot change after the user has class data | The role select is disabled, with the reason under it, when the API says the role is locked (new `role_locked_reason`); the server check stays | D-021 (7) |
| R-1, R-3, R-5, R-8 | Last admin, teacher with classes, sessions end, reset sets the flag | Unchanged (server rules exist); the existing modals are restyled | — |
| (design) | Recent chats with "Open transcript" | Listed (task, class, date, message count) without the link until WP-6's chat review | D-021 (7) |

**Out of scope here:** Settings AI providers and web tabs (WP-5a/5b);
ICAP mix, failing jobs and unreachable providers data (WP-6, WP-5);
chats "completed" (WP-3); the admin literacy authoring page and Graders
tab (WP-7, A-7, A-8); a Tutor agents redesign (no design yet).

## Decisions needed from the user

**Q-1. The Settings item in the sidebar.** P-0's API already exists
(`/admin/settings/literacy`, PR #16, not merged yet).
- **A (recommended):** WP-14 builds the Settings page shell with the
  design's tab bar and save bar and only the General tab (the P-0 switch,
  showing `gate_active` and its reason). WP-5a adds the AI providers tab,
  5b the Web tab. Needs PR #16 merged first.
- B: leave Settings out of the sidebar until WP-5a.

**Q-2. Branch base.** PR #16 (`feat/student-literacy-test`) is open.
- **A (recommended):** merge PR #16 first, then branch
  `feat/admin-redesign` off the new `main`.
- B: branch off `feat/student-literacy-test` now and rebase after #16
  merges.

**Q-3. Existing users without a User ID.** Making ID required on create
does not touch old rows.
- **A (recommended):** required for new accounts only; the detail page
  shows "No ID" for old ones.
- B: also add an "Edit" for ID on the detail page (not in the design).

## Data

No migration. The literacy score comes from the existing attempt tables;
the dashboard counts from `users`, `classes`, `chat_sessions` and
`literacy_attempts`.

## Rules

- `GET /admin/dashboard`: admin only. "Waiting for grading" counts
  submitted attempts with an essay Pending or Failed. Counts are
  school-wide.
- Approve with `role`: allowed values `teacher`, `student`; `admin` is
  refused (422, "Admin accounts can only be created by an Admin.").
  Role and status change in one transaction; the existing transition and
  last-admin rules apply.
- Create with `password`: optional; when given it must meet FIELDS
  ("At least 8 characters, with letters and digits."); `must_change_password`
  is always set (PRD p.3). `id_number` required: "User ID is required."
- CSV `password`: optional header; a bad value is that row's problem
  ("Password needs at least 8 characters, with letters and digits.").
- `role_locked_reason`: the same message `ChangeRole` would return
  (classes owned / enrollments), or null.

## API

```
GET  /admin/dashboard                      admin → { people{admins,teachers,students,pending},
                                                     classes{active,upcoming,ended},
                                                     activity{chats_started_7d},
                                                     needs_attention{pending_registrations,attempts_waiting_grading},
                                                     pending_registrations[4]{id,full_name,role,id_number,email,created_at},
                                                     recent_attempts[4]{attempt_id,student_name,class_names,score,max_score,status,submitted_at} }
POST /admin/users/:id/approve              admin  { role? } → user
POST /admin/users                          admin  { ..., id_number (required), password? } → { user, temporary_password? }
POST /admin/users/import[/validate]        admin  CSV may carry a password column
GET  /admin/users/:id                      admin → + literacy{status: not_taken|grading|final, score, max_score},
                                                     role_locked_reason, recent_chats[3]{task_title,class_name,last_at,messages};
                                                     drops ai_literacy_score, general_literacy_score
```

## Frontend

- `navItems.ts`: the admin menu per the PRD; Sidebar restyled to the
  design (220/60 px, tint for the current page, badge on Users, account
  block at the bottom).
- `AdminDashboard`: 4 stat cards in the design's style mapped to the PRD
  cards (People, Classes, Activity, Needs attention) plus ICAP mix as a
  fifth card showing "Not available yet"; the two panels with "Review all"
  and "Open literacy test" links.
- `AdminUsersScreen`: design header (title, subtitle, Import from CSV,
  Add user), underline tabs with counts, role chips with counts, status
  filter, table, Pending cards with the personal-email hint; empty state
  "Nothing waiting for approval".
- `CreateUserDialog`, `CsvImportDialog`, `TemporaryPasswordDialog`:
  design look; password mode; template download carries the password
  column.
- `AdminUserDetailScreen`: design layout; one literacy score; recent
  chats; role select lock.
- Q-1 = A: `/admin/settings` with a General tab only.

## Tests

- **Go (table-driven):** dashboard counts and panels (`service/admin_dashboard_test.go`);
  approve with role (allowed, refused admin, rejected → active with
  role); create with typed password (valid, weak) and required ID; CSV
  password column (present, absent, bad); detail literacy states and
  `role_locked_reason`. `go vet`, `go test -race`.
- **Frontend:** unit and MSW tests per screen state: dashboard (data,
  "Not available yet", empty panels), users tabs and filters, approve
  modal with role, add user both password modes, CSV with and without
  password, detail (locked role, three literacy states), sidebar items
  for admin. Lint, build.
- **E2E (Playwright):** admin signs in → Dashboard cards and panels →
  Users: filters, pending tab, approve with role change, reject → Add
  user (generate, then typed) → CSV import with mixed rows, passwords
  file → User detail: reset, deactivate, reactivate, locked role →
  (Q-1 = A) Settings General switch. Accounts: one temporary admin, one
  self-registered pending teacher and student, plus the CSV rows; all
  deleted afterwards, `left_over = 0` (ask first). Evidence
  `evidence/2026-12-11-admin-redesign/`, with screenshots beside the
  designs.

## Order of work

1. Q-1..Q-3 answered; PR #16 merged if Q-2 = A; branch `feat/admin-redesign`.
2. Go: dashboard endpoint, approve role, create password and ID, CSV
   password, detail fields; tests.
3. Frontend: sidebar, then Users (and dialogs), User detail, Dashboard,
   Settings General (Q-1 = A); tests.
4. Repo checks (full-stack-check), docker rebuild, manual look against
   the designs, E2E with evidence.
5. `/log-work`.

## Docs to update

- Repo: frontend `CLAUDE.md` (admin menu), Go README (new route and
  fields), root `CLAUDE.md` "Known gaps" (ICAP fields line).
- Workspace: `docs/status.md` rows A-1..A-4, DASH, AS-1..AS-3, R-6, R-7,
  STATES, FIELDS, U-1..U-9; WP-14 state in `docs/roadmap.md`;
  `docs/worklog.md`; the day in `docs/schedule.md`.
