# WP-13: UX, NFR and account-detail pass — design and plan

**Date:** 2026-12-18
**Status:** approved 2026-12-18 (D-041, all questions A)
**WP:** WP-13 (`/Users/Project/IAII/docs/roadmap.md`)
**Sources:**
- PRD pages: p.3 (roles), p.4 (account states, fields), p.6 (teachers
  grade when assigned), p.33 (non-functional requirements), p.34–35
  (empty states, errors, edge cases), U-1..U-9, T-5, G-4, AS-1..AS-3
- Design prototypes: "AI Learning Platform Redesign" canvas, pinned at the
  version read on the first build day (today `1797556645-fd86`; it changed
  twice on 2026-12-18), for layout only. Re-pinned for 13b on 2026-12-22 to
  `1797820792-9fef` (the earlier version can no longer be read; D-041). `Teacher-LiteracyView`,
  `Account-Status`, `Admin-Users`, `Admin-UserDetail`, every board for the
  visual pass
- Decisions: D-037 (A: non-grader View page), D-038 (B: "Suspended"
  everywhere), D-017 A and D-030 (the PRD wins on behaviour and texts),
  Q-1..Q-6 below

## PRD trace

What the code does today was checked on `main` (v3.6.0) on 2026-12-18.

| PRD ID | PRD says (short) | Today | This plan | Decision |
|---|---|---|---|---|
| STATES | Pending / Active / Deactivated / Rejected | Users list, filter, action and modal say "Deactivated"; user detail and the sign-in status page say "Suspended" | "Suspended", "Suspend account", "Reactivate account" on every screen (`UserStatusBadge`, `adminUsers.ts`, `AdminUsersScreen` filter, `UserActions` and its modal); API value `SUSPENDED` unchanged | D-038 B |
| T-5, G-4 | A non-grader sees the Literacy Score only | Non-grader results table, no row action | `Teacher-LiteracyView` built: a non-grader teacher opens the attempt of a student in one of their own classes, reads every answer, the AI grade, feedback and revisions; note "You can read this student's answers, but you are not a grader for the literacy test. Ask an admin if you need grading access."; essays show "View only. Only graders can revise this grade."; no Revise, no Restore | D-037 A, Q-6 |
| EMPTY | Nine written empty states with an action (p.34) | Six match. Differ: Admin Users "No users match these filters." (PRD "your filters"); Teacher Classes "No classes yet. Create the first one." (PRD "You have no classes yet." + New class); Student My classes "You have not joined a class yet" (PRD "You have not joined a class. Enter the code from your teacher." + Join class); Class Tasks (student) "Your teacher has not added tasks yet." not found | Every one as the PRD writes it, with its action (Reset, New class, Invitation, New task, Upload for teachers only, Join class) | — |
| ERR: offline, provider timeout | Composer keeps the message; "You are offline"; "The tutor could not reply. Try again." with Retry | Done in WP-9 | Re-checked in the E2E only | — |
| ERR: upload too large | Inline error naming the limit, "Files must be 25 MB or smaller." | Material check says "Files must be 25 MB or smaller" (no period); task images and chat images name their limits | The PRD's sentence, with the period, everywhere a file limit is hit (materials, task images, chat images, literacy images) | — |
| ERR: session expired | Return to sign-in, then back to the same page | A 401 sends to `/login`; after sign-in the user lands on the dashboard | `/login?next=<path>` from the API client and from `proxy.ts`; after sign-in (and after a forced password change) the app opens `next` if it is a same-site path, else the dashboard | — |
| ERR: no permission | "You don't have access to this page." with a link home | Some pages show the API's 403 message; no shared page | A `NoAccess` component (the text and a "Go to dashboard" link) for any 403 on a page load and for a role that opens another role's route | — |
| ERR: edit conflict | The later save of a task is warned that it changed and offered a reload | Not handled: the later save wins | Optimistic check on task save: the form sends the `updated_at` it loaded; the API answers 409 "This task was changed by someone else." when it differs; the form shows that with Reload (keeps the user's text until they choose) | Q-4 |
| EDGE | Removed mid-chat; task edited mid-chat; agent edited mid-term; task ends with the chat open; provider removed; copied class keeps its files; long chats | API refuses the send for a removed student (`CanSend` → `ChatOpen`); others done in WP-3, WP-5a, WP-6, WP-9 | Removed mid-chat shown in the UI: the message stays in the composer and the read-only note explains why; the copied class keeps its own files after the source's are deleted: checked in the E2E. The rest re-checked by test, not rebuilt | — |
| FIELDS | User ID max 32, letters/digits/dashes; name 2–100; email; password ≥ 8 with letters and digits | ID max 64, no pattern; name 1–255; password rule only on admin create and CSV; set-password form checks length only | API rules on register, admin create, CSV and edit: ID 1–32 `^[A-Za-z0-9-]+$`, name 2–100 (trimmed), password `utils.PasswordFits` on register and change too; the forms show the same rules (set-password checklist gains "Letters and digits") | Q-3 |
| U-1..U-9 | Scale, fonts, colours, icons, tables, confirm modals, search | Unverified; screens aligned to older canvas versions | Visual pass of every screen against the pinned canvas version: layout, spacing, type, colours, icons; any difference that changes behaviour or text becomes a decision, not a silent change | Q-1, Q-2 |
| NFR: accessibility | Keyboard-operable modals and tabs, labelled inputs, WCAG AA contrast | Not checked | axe-core on each main screen per role in the E2E; fix every serious and critical finding; keyboard walk of the modals and tabs | Q-5 |
| NFR: access control | Role checks on every API call | Done | Unchanged; the E2E opens another role's routes directly (expects `NoAccess`) | — |
| AGENT-FIELDS | Agent name unique per visibility | Not enforced | Out of scope here (WP-5/WP-8 row); noted for the release check | — |

**Out of scope here:**
- Analytics events (WP-11), security updates (WP-16), migrations (WP-15).
- Agent name uniqueness (AGENT-FIELDS): its own small fix if the user
  wants it before the release.
- "General literacy" on the user detail (D-036: not available yet).

## Decisions needed from the user

- **Q-1. Which canvas version.** The canvas is still being edited.
  - **A (recommended):** pin the version read on the first build day,
    write it in this plan, and build to it; later canvas edits are a new
    pass.
  - B: follow the live canvas (screens may change under the work).
- **Q-2. One PR or two.**
  - **A (recommended):** two parts on one branch, two PRs: 13a (PRD
    behaviour: D-037, D-038, empty states, errors, edge cases, fields)
    first, 13b (visual pass and accessibility) after, so the behaviour
    fixes are not held up by the long visual pass.
  - B: one PR.
- **Q-3. Stricter fields and existing data.**
  - **A (recommended):** the new rules apply when a value is created or
    changed; existing users with a longer ID or name keep it and are not
    blocked from signing in. The admin edit form shows the rule when such
    a value is touched.
  - B: also list or fix existing values that break the rules (a report
    for the admin).
- **Q-4. Edit conflict scope.**
  - **A (recommended):** tasks only, as the PRD says (teacher and admin
    can both edit a task).
  - B: tasks, classes and tutor agents.
- **Q-5. Accessibility tool.**
  - **A (recommended):** `@axe-core/playwright` in `tools/e2e` (the
    workspace runner, not the repo), run on each main screen; serious and
    critical findings fixed, moderate ones listed.
  - B: manual keyboard and contrast check only.
- **Q-6. The View page's API.**
  - **A (recommended):** `GET /literacy/attempts/:attempt_id` also serves
    a teacher who is not a grader, for students enrolled in one of the
    teacher's classes, with `can_revise: false`; the two revision routes
    keep refusing them (403). Other students' attempts answer 403.
  - B: a separate read-only route.

**Answered 2026-12-18 (D-041): every question A.**

## Data

None. No migration (the edit-conflict check uses the existing
`tasks.updated_at`).

## Rules

- **D-037 access:** teacher, not a grader, student enrolled in a class the
  teacher owns → read; else 403 "You don't have access to this page."
  Graders and admins unchanged.
- **Edit conflict:** `PUT /tasks/:id` takes `expected_updated_at`
  (optional for older clients; when present and different → 409
  `{detail: "This task was changed by someone else."}`).
- **Fields:** as in the trace; messages in the PRD's words where it has
  them, else short and specific ("User ID can have at most 32 characters:
  letters, digits and dashes.", "Name must be 2 to 100 characters.",
  "Use at least 8 characters with letters and digits.").
- **`next` after sign-in:** only a path starting with `/` and not `//`,
  never `/login` or `/register`; anything else → the dashboard.

## API

```
GET  /literacy/attempts/:attempt_id   admin, grader, non-grader teacher (own classes)  → attempt + can_revise
PUT  /tasks/:id                       owner teacher, admin   body + expected_updated_at → 200 | 409
POST /auth/register, /admin/users, /admin/users/import, PUT /admin/users/:id   stricter field rules (422)
POST /auth/change-password            password rule (422)
```

## Frontend

- `TeacherLiteracyAttempt` read-only mode from `Teacher-LiteracyView`
  (header, lock note, three tiles, filters All questions / Incorrect
  answers / Essays, question cards, "View only…" line); the non-grader
  results table gains a View action.
- "Suspended" labels (D-038).
- `NoAccess` component; `/login?next=`; sign-in and set-password honour
  `next`.
- Empty states and the upload sentence as in the trace.
- Task form: sends `expected_updated_at`; 409 → inline banner with
  Reload.
- Removed mid-chat: the refused send keeps the text and shows the API's
  note.
- Field rules in the register, admin create/edit and set-password forms.
- 13b: per-board visual fixes; accessibility fixes.

## Tests

- **Go (table-driven):** D-037 access matrix (admin, grader, non-grader
  own class, non-grader other class, student); task 409; field rules on
  each route; password rule on register and change.
- **Frontend:** unit and MSW tests for the View page, "Suspended" labels,
  `NoAccess`, `next` handling (safe and unsafe values), the nine empty
  states, the task conflict banner, the field messages.
- **E2E (Playwright, `evidence/<date>-ux-nfr-pass/`):** per role:
  - every empty state on a fresh account;
  - session expiry (cookie cleared) → sign-in → same page;
  - another role's URL → `NoAccess`;
  - two browser contexts editing one task → the second save warned;
  - a student removed mid-chat → message kept, note shown;
  - a non-grader teacher opens the View page; a student of another class → 403;
  - "Suspended" on the Users list, the detail and the sign-in page;
  - axe-core per screen (13b).
  - It needs temporary accounts (admin, two teachers, two students; asked
    first, deleted after, `left_over = 0`); no LLM call except one tutor
    reply for the removed-mid-chat case (asked first, free model).

## 13b visual pass results (canvas `1797820792-9fef`)

Boards read once each: every admin board, the teacher and student
dashboards, Student-Classes, Student-ClassDetail, Student-LiteracyTest,
Tutor-Chat, Main (sign in), Account-Status, Set-Password and
Setup-Onboarding. The teacher boards that share a screen with the admin
ones (Classes, ClassDetail, Agents, Literacy*) use the same components.

- Changed to the design: the admin Dashboard's Recent literacy attempts
  read the score out of 100 (D-034 A); D-042 Q-1 A: the Admin Classes
  intro, "Remove this connection?", the per-provider API key hints and
  the class Materials note.
- Left out: the Settings "Images from the model arrive as base64" switch
  (D-042 Q-2 A).
- Kept on purpose, a decision or the PRD settles them: the top bar
  (D-034); no Test settings tab, timer or "Reviewed" (D-026 Q-2, D-015,
  D-013); file types (PRD p.6); a 10–500 reason on revision (I-9); the
  Complete task confirm wording (S-6); file delete without "AI tutor"
  (T-11); Setup's "no admin yet" (the API opens setup while no admin
  exists, so "no users yet" would misstate it).
- Added (user, 2026-12-21, same terms as D-042 Q-1): the student
  Materials tab note "Files from your teacher for this class. Download
  them to read or study."

## Order of work

1. Branch `feat/ux-nfr-pass` off `main`; record the pinned canvas version.
2. 13a API: D-037 access, task conflict, field rules; Go tests.
3. 13a frontend: View page, "Suspended", empty states, upload sentence,
   `NoAccess`, `next`, conflict banner, removed mid-chat, field messages;
   tests.
4. 13a checks and E2E; PR on request.
5. 13b: board-by-board comparison at the pinned version (screenshots side
   by side in the evidence folder), fixes, axe-core, keyboard walk; any
   behaviour difference → a decision first.
6. 13b checks and E2E; PR on request.

## Docs to update

- Repo: `src/frontend/CLAUDE.md` (NoAccess, `next`, the View page),
  `src/backend-go/CLAUDE.md` (field rules, task 409, literacy access),
  root `CLAUDE.md` if a known gap closes.
- Workspace: `docs/status.md` STATES, FIELDS, EMPTY, ERR, EDGE, U-1..U-9,
  NFR, T-5, G-4; `docs/roadmap.md` WP-13; `docs/schedule.md` (E11);
  `docs/worklog.md`; the Claude Sheet.
