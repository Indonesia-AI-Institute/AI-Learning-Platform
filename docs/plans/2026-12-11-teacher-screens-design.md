# WP-8: Teacher class detail with the Chats tab — design and plan

**Date:** 2026-12-11, revised 2026-12-15
**Status:** approved 2026-12-15 (D-030: "setuju asal sesuai artifact and PRD")
**WP:** WP-8 (`/Users/Project/IAII/docs/roadmap.md`), schedule E8, pulled
forward with WP-6's screens (D-028 Q-1 A)
**Sources:**
- PRD pages: 20–22 (T-5..T-14, TS-3..TS-7, other teachers' classes),
  26–27 (I-1..I-10), 14 (Flow 7), "Revision rules", "Chats tab filters"
  and the empty states (p.34–35)
- Design (layout only): `Teacher-ClassDetail.dc.html` in the "AI Learning
  Platform Redesign" canvas, version `1797286570-5de8`
- Decisions: D-001, D-008, D-009/D-012, D-017 A (the PRD wins over the
  designs on every difference), D-018, D-024, D-025 (sidebar, teacher
  agents: done in v3.2.0), D-028 (WP-6), D-030 (this plan)

Already done in WP-8: the teacher Dashboard and sidebar (v3.0.0), the
teacher Classes page with Copy (T-1..T-4, OTHER; v3.1.0), the teacher
sidebar and Private agents (T-15, AS-4, D-025; v3.2.0). This plan is the
rest: the teacher class detail, with WP-6's Chats tab and review modal.

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| T-5 | Students: Student ID, Student, Literacy Score, remove | The admin Students tab, shared with the owner teacher | — |
| T-6 | Invitation code; remove with a confirmation | `InviteCodeDialog` (teacher scope, exists); remove over the new owner route, the modal names the student | — |
| T-7 | Tasks: Task, Tutor agent, Due, actions; newest first | The admin Tasks tab, shared | — |
| T-8 | 720 px editor, optional due, Shared + own Private agents | `TaskEditorDialog` (exists) with the teacher's agent list | — |
| T-9, TS-6 | "Chats (n)" opens the Chats tab filtered to the task; n = students who started | Shown for admin and teacher; n counts chats of enrolled students | — |
| T-10, T-11 | Files table, upload modal, no indexing status | The admin Materials tab, shared | — |
| T-12 | Search, searchable task dropdown, classifier (All, AI, Teacher), Search and Reset | Chats tab filters over `GET /classes/{id}/chats` (WP-6) | — |
| T-13 | Student, Task, Total prompts, ICAP (level only), Classifier, AI status, Show chat | As the PRD | — |
| T-14, I-5..I-10 | Review modal | `ChatReviewDialog` over `GET /chats/{id}/review` and `PUT /chats/{id}/revision` | — |
| REV | Owner and Admin; reason 10–500 required; editable, audited; allowed while Pending | As the PRD (API done in WP-6) | — |
| TS-3 | Joiners appear at once | Students tab refetches when the invitation dialog closes | — |
| TS-5 | Delete confirms with the number of chats | Exists (admin Tasks tab), shared | — |
| TS-7 | Remove names the student; their chats hidden from the class, kept | Remove deletes the enrolment; the Chats tab and every chat count join on a current enrolment | — |
| OTHER | Another teacher's class: Copy only | The class detail answers `403` to them | — |

## Design vs PRD (D-017 A: the PRD wins; layout and look follow the design)

1. The design's chat search says "Search by student, ID or task"; the PRD
   filter matches student name or ID. Placeholder: "Search by student
   name or ID".
2. The design shows the revision reason as "(optional)" and "No reason
   given."; the PRD requires 10–500 characters.
3. The design hides Revise until the AI is ready; the PRD allows a
   revision while Pending (Flow 7). Revise is always offered.
4. The design labels each prompt with ICAP levels in the modal; the PRD
   classifies the whole chat once (I-2, D-003, D-017 point 3). No
   per-prompt labels or mix.
5. The design's chat empty text "Add a task to see chats here." becomes
   the PRD's "No chats match these filters." with Reset. With no chats at
   all: "No chats yet. Chats appear here once students start a task."
6. The design's literacy "Attempt #n", date-time class inputs, 6-character
   codes and file indexing statuses stay as D-008 / D-017 settled.

## Decisions (D-030)

- **Q-1** (Chats tab for teachers): answered by D-028 Q-1 A: the Chats tab
  and "Chats (n)" come now, with WP-6, for admin and teacher.
- **Q-2, Q-3**: settled by D-025 (sidebar; duplicate into Private).
- **Q-4 = A** (recommended): remove `/tasks` (teacher list),
  `/tasks/create`, `/tasks/[taskId]/edit` and `/classes/[classId]/edit`;
  their links go to the class detail. The student task page
  `/tasks/[taskId]` stays.

## Data

No migration.

## Rules

- **Who:** the class owner or an admin (`User.Manages`). Another teacher
  gets `403` "Access denied."; a student `403` by role; an unknown class
  `404` "Class not found.".
- **Remove a student (TS-7):** deletes the enrolment only; the chats stay
  and leave the class's Chats tab and counts. Rejoining shows them again.
- **Chats (n):** chats of the task by students currently enrolled.

## API

```
GET    /classes/{id}/card                    owner|admin   → AdminClass (the admin card shape)
GET    /classes/{id}/students                owner|admin   → [ClassStudent]
DELETE /classes/{id}/students/{student_id}   owner|admin   → 204
GET    /classes/{id}/tasks                   owner|admin   → [AdminTask] (agent name, chats_count)
POST   /classes/{id}/tasks                   owner|admin   TaskInput → AdminTask
GET    /classes/{id}/materials               owner|admin   → [ClassMaterial]
POST   /classes/{id}/materials               owner|admin   multipart → ClassMaterial
GET    /materials/{id}/download              owner|admin   → file
DELETE /materials/{id}                       owner|admin   → 204
```

Task edit and delete use the existing teacher routes `PUT/DELETE
/tasks/{id}` (TaskService checks `Manages`). The `/admin/...` routes stay.
The owner routes reuse the admin handlers behind one owner check
(`AdminCatalogService.ManagedClass`). Removed with WP-6: `GET
/admin/classes/{id}/chats` and `…/chats/{student_id}/{task_id}`.

## Frontend

- **`ClassDetailScreen`**, generalised from `AdminClassDetailScreen` with
  a `scope` (admin or teacher), like `ClassesBoard`: the scope picks the
  service routes and the back link. Header, Students, Tasks (with
  "Chats (n)"), Materials and Chats tabs per the design.
- **`ClassChatsTab`** (rebuilt): search, a searchable task dropdown with
  counts, classifier select (All classifiers / Classified by AI / Revised
  by teacher), Search, Reset; the PRD columns; pagination 10/20/50 from
  the server.
- **`ChatReviewDialog`**: header (avatar, name, ID), meta (Task, Last
  active, Prompts), Prompts and Chats tabs, the 320 px panel with AI
  classification (status, level, reasoning; "The AI has not finished
  classifying this chat yet. Results appear here when it is ready.") and
  Teacher revision ("Not revised. The AI classification stands.",
  Revise classification / Edit revision, four radios, reason 10–500,
  Cancel, Save revision); footer note "Classification is running in the
  background." while Pending, and Close.
- **`lib/icap.ts`**: level labels and colours (PRD p.25), the revision
  check, filter labels.
- **`/classes/[classId]`**: the owner teacher gets `ClassDetailScreen`
  (teacher); a student keeps their page; an admin is sent to
  `/admin/classes/[classId]`; another teacher sees the API's refusal.
- **Old pages (Q-4):** removed; links updated.
- **Analytics:** the teacher Analytics pages stay reachable by URL (D-025);
  their classification parts went with WP-6.

## Tests

- **Go:** owner check table (owner, admin, other teacher, unknown class)
  for every owner route; TS-7 counts (a removed student's chats leave the
  Chats tab and Chats (n)); routes access and `withBody`.
- **Frontend:** unit tests for `lib/icap.ts`; MSW integration tests for
  the Chats tab (filters, Chats (n) jump, empty, pending row) and the
  review modal (pending, ready, revise with a short reason refused, saved
  revision).
- **E2E (Playwright)**, after asking for accounts and LLM calls: one run
  with a teacher, a second teacher and a student; WP-6's flow (complete a
  task → classified → review → revise) plus TS-3, TS-5, TS-7 and OTHER.

## Order of work

1. Go: `ManagedClass`, owner routes, TS-7 joins, tests, route table.
2. Frontend: services and hooks with scopes; `ClassDetailScreen`.
3. Frontend: `ClassChatsTab`, `ChatReviewDialog`, `lib/icap.ts`; tests.
4. Teacher page wiring, old pages removed (Q-4), admin dashboard count.
5. Docs, full checks, E2E (with approval), `/log-work`.

## Docs to update

- Repo: Go README (routes), Go `CLAUDE.md` rule 3 (owner routes), frontend
  `CLAUDE.md` (component map), root `CLAUDE.md` gaps.
- Workspace: `docs/status.md` T-5..T-14, TS-3..TS-7, I-1..I-10, REV, OTHER;
  `docs/roadmap.md` WP-8; `docs/schedule.md` E5, E8; `docs/worklog.md`;
  `docs/decisions.md` D-030.

## As built (2026-12-15, not yet committed)

- API: owner routes `GET /classes/{id}/card`, `…/students` (+ `DELETE`),
  `GET/POST …/tasks`, `GET/POST …/materials`, `GET /materials/{id}/download`,
  `DELETE /materials/{id}`: the admin catalog handlers behind `asOwner`
  (`AdminCatalogService.ManagedClass`). The old `/admin/classes/{id}/chats*`
  routes are gone; the Chats tab uses WP-6's `/classes/{id}/chats`. A
  removed student's chats are hidden from the list and from `chats_count`
  (TS-7, a join on enrollments).
- Web: `components/classes/ClassDetailScreen` (both scopes;
  `AdminClassDetailScreen` wraps it with the admin guard), `ClassChatsTab`,
  `ChatReviewDialog`, `lib/icap.ts`, `hooks/useIcap.ts`,
  `services/icap.service.ts`, `ownClassService`. `/classes/[classId]` is the
  teacher detail (admins are redirected). Q-4: `/tasks`, `/tasks/create`,
  `/tasks/[id]/edit` and `/classes/[id]/edit` now only redirect; the task
  page's "Edit task" became "Edit in class".
- Not done in this pass: a link from the admin user detail's recent chats
  (optional in the plan).
- Checks: `go vet`, `go test -race ./...` (1652 passed); frontend tsc, lint
  (0 errors, the 2 old warnings), `bun test` 735 pass / 0 fail,
  `bun run build` ok. New tests: `tests/unit/icap.test.ts`,
  `tests/integration/ClassChats.test.tsx`; `AdminCatalog.test.tsx` updated.
- E2E: `evidence/2026-12-15-wp6-wp8/` 27/27 (spec
  `tools/e2e/specs/2026-12-15-icap-teacher-class.js`), with a real ICAP
  classification. It found one bug, fixed: Search with unchanged filters
  kept the cached rows, so a finished classification never showed; it
  now fetches again (`ClassChatsTab`, test added; `bun test` 736 pass).
- E2E as a teacher: `evidence/2026-12-15-wp8-teacher-crud/` 22/22 (spec
  `tools/e2e/specs/2026-12-15-teacher-class-crud.js`, no LLM calls):
  New task, Edit task, Delete task, upload, download and delete
  materials, the invitation code (New code, Copy code, a student joins
  with it and the replaced code is refused), Edit class, Delete class.
