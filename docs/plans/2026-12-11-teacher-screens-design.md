# WP-8: Teacher class detail, Private agents and teacher stories — design and plan

**Date:** 2026-12-11
**Status:** draft
**WP:** WP-8 (`/Users/Project/IAII/docs/roadmap.md`), schedule E8
**Sources:**
- PRD pages: 6–8 (roles, data, agent fields), 20–22 (T-5..T-15, TS-1..TS-7, other teachers' classes), 18 (AS-4), 34–35 (empty states)
- Design prototypes (layout only): `Teacher-ClassDetail.dc.html` (2026-12-10), `Teacher-Agents.dc.html` (2026-12-09)
- Decisions: D-001 (class-centric), D-008 (admin class screens), D-009/D-012 (task editor), D-014 Q-1 (teacher sidebar), D-017/D-018 (teacher Classes page, copy), D-024 (one chat per task); the Chats tab is hidden until WP-6 (2026-12-08)

Already done in WP-8: the teacher Dashboard and sidebar (v3.0.0), the
teacher Classes page with Copy, and Copy-only for other teachers' classes
(T-1..T-4, OTHER; v3.1.0). This plan is the rest.

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| T-5 | Students: Student ID, Student, Literacy Score, remove | The admin Students tab, shared with the owner teacher (`GET /classes/{id}/students`) | — |
| T-6 | Invitation code; remove a student with a confirmation | Invitation dialog over the existing `POST /classes/{id}/invite-code`; remove over `DELETE /classes/{id}/students/{student_id}` with the confirmation naming the student | — |
| T-7 | Tasks table (Task, Tutor agent, Due, actions), newest first | The admin Tasks tab, shared (`GET /classes/{id}/tasks`, agent name and chat count) | — |
| T-8 | 720 px editor modal, optional due, picker with Shared plus own Private | `TaskEditorDialog` (exists), saving through the teacher routes `POST /tasks/class/{id}`, `PUT /tasks/{id}`; the picker labels each agent Shared or Private | — |
| T-9 | "Chats (n)" opens the Chats tab filtered to the task | Hidden with the Chats tab until WP-6 | Q-1 |
| T-10 | Files: Type, File, Size, Added by, Added; download, delete | The admin Materials tab, shared; new owner routes (the material service already checks `Manages`) | — |
| T-11 | Upload in a modal; no indexing status | `MaterialUploadDialog` (exists) | — |
| T-12..T-14 | Chats tab, filters, review modal | WP-6 | Q-1 |
| T-15 | Create, edit, delete Private agents, visible only to their teacher | Teacher Tutor agents page; `POST/PUT/DELETE /agents`; a teacher changes only their own Private agents; delete blocked while a task uses it (PRD p.8) | Q-3 |
| AS-4 | Shared agents in every teacher's picker, labelled Shared | Picker shows a Shared or Private tag | — |
| TS-1 | New class: name, description, dates; card first with 0 and 0 | Done in v3.1.0 (`TeacherClassesScreen`); E2E re-checks it | — |
| TS-2 | Copy a colleague's class | Done in v3.1.0 (D-018) | — |
| TS-3 | Invitation shows code, expiry, Copy, Generate new; joiners appear at once | `InviteCodeDialog` (exists); the Students tab refetches on open | — |
| TS-4 | Editor features; Save disabled until filled; new task on top and Not started for students | Editor exists (TS-4 in PR #13); Not started from D-024 | — |
| TS-5 | Edit keeps chats, tutor uses the new text; delete confirms with the number of chats | Exists in the admin Tasks tab (`chats_count`), shared | — |
| TS-6 | Chats (n), n = students who started | WP-6, with the Chats tab | Q-1 |
| TS-7 | Remove names the student; their chats in the class hidden but kept | Remove deletes the enrolment only (chats stay); the class chat list and its counts join on enrolment so a removed student's chats are hidden | — |
| OTHER | Other teachers' classes: Copy only, no detail | Done; the class page still refuses another teacher's class | — |
| Empty states | Students, Tasks (teacher), Materials texts (PRD p.34) | PRD wording on each tab, with its action | — |

**Out of scope here:** the Chats tab, Chats (n) and the review modal
(WP-6); students downloading materials (WP-9); web search and fetch
switches on agents (WP-5b); the student Tasks tab layout (WP-9).

## Decisions needed from the user

**Q-1. The Chats tab and "Chats (n)" for teachers.** The admin class
detail hides both until WP-6 (decided 2026-12-08), because without ICAP
the table's main columns are empty.
- **A (recommended):** the same for teachers; both come with WP-6.
  Teachers keep the old Analytics page until then (Q-2).
- B: show the tab now with Student, Task, Total prompts, Show chat, and
  "Not available yet" for ICAP, Classifier and AI status.

**Q-2. The teacher sidebar.** D-014 Q-1 keeps Tasks and Analytics "until
WP-8 replaces them"; Tutor agents comes with T-15. The design's order is
Dashboard, Tutor agents, Literacy test, Classes.
- **A (recommended):** Dashboard, Tutor agents, Literacy test, Classes,
  Analytics. Tasks goes (its job moves to the class Tasks tab); Analytics
  stays until the Chats tab arrives in WP-6.
- B: drop Analytics too now (teachers have no chat review until WP-6).
- C: keep Tasks and Analytics both.

**Q-3. Duplicate on the teacher Tutor agents page.** The design shows it;
the PRD only names create, edit and delete.
- **A (recommended):** a teacher can duplicate any agent they can see into
  a new Private agent of their own, "<name> (copy)" (the admin rule,
  made Private). The easy way to tailor a Shared agent.
- B: leave it out.

**Q-4. The old teacher pages** `/tasks`, `/tasks/create`,
`/tasks/[taskId]/edit` and `/classes/[classId]/edit`, which the class
detail replaces.
- **A (recommended):** remove them; old links go to the class detail (or
  the Classes page). The student task page `/tasks/[taskId]` stays.
- B: keep them alongside.

## Data

No migration. `tutor_agents` already has `owner_id` and `is_shared`; a
teacher's agent is `is_shared = false`, `owner_id` = the teacher.

## Rules

- **Who manages a class:** its owner teacher, or an admin
  (`User.Manages`). Another teacher gets `403` "Access denied."; a
  student `403` by role. A wrong id is `404`.
- **Remove a student (TS-7):** deletes the enrolment only. Their chats
  stay in the database and are left out of the class's chat list and
  counts (join on a current enrolment). Rejoining shows them again.
  Confirmation: "Remove <name> from <class>? Their chats in this class
  are hidden from the class but kept for audit."
- **Agents (T-15, PRD p.8):** a teacher creates Private agents only;
  they see Shared agents and their own Private ones; they edit, delete or
  (Q-3) duplicate only what the rule allows: their own for edit and
  delete, any visible one for duplicate. Another teacher's Private agent
  is `404` "Tutor agent not found."; a Shared agent is `403` "Only an
  admin can change a Shared agent." Delete is blocked while a task uses
  it (`409`, existing wording). Same field limits and prompt assembly as
  the admin form (`AssemblePrompt`, unchanged).
- **Picker (T-8, AS-4):** Shared agents plus the teacher's own Private
  ones (exists: `ListUsable`), each tagged Shared or Private.

## API

```
GET    /classes/{id}/students                owner|admin   → [ClassStudent]  (admin shape)
DELETE /classes/{id}/students/{student_id}   owner|admin   → 204
GET    /classes/{id}/tasks                   owner|admin   → [AdminTask]     (agent name, chats_count)
GET    /classes/{id}/materials               owner|admin   → [ClassMaterial]
POST   /classes/{id}/materials               owner|admin   multipart → ClassMaterial
GET    /materials/{id}/download              owner|admin   → file
DELETE /materials/{id}                       owner|admin   → 204
POST   /agents                               teacher       AgentInput → Agent (Private)
PUT    /agents/{id}                          teacher, own  AgentInput → Agent
DELETE /agents/{id}                          teacher, own  → 204 | 409
POST   /agents/{id}/duplicate                teacher (Q-3) → Agent (Private)
GET    /agents                               teacher       → exists; adds visibility, owner, task count if missing
```

Task create, edit and delete keep the teacher routes that exist
(`POST /tasks/class/{id}`, `PUT/DELETE /tasks/{id}`); the screen refetches
the task rows after each. The `/admin/...` routes stay as they are; both
sets call the same service methods, which now take the user and check
`Manages`.

## Frontend

- **`ClassDetailScreen`**, generalised from `AdminClassDetailScreen`:
  one screen with a `scope` (admin or teacher) that picks the service
  calls and the header (admin: owner and reassign; teacher: their own
  class with Edit, Delete, Invitation). Tabs Students, Tasks, Materials;
  Chats per Q-1.
- **`/classes/[classId]`:** the owner teacher gets `ClassDetailScreen`
  (teacher); a student keeps their view (WP-3); an admin is sent to
  `/admin/classes/[classId]`.
- **Teacher Tutor agents page** `/agents`: the design's cards (Shared or
  Private tag, owner, task count), search, New agent, View for Shared,
  Edit and Delete for their own, Duplicate (Q-3). `AgentFormDialog`
  reused, with the note "Only you can see and use this agent."
- **`AgentPicker`:** Shared or Private tag; "Manage tutor agents" link to
  `/agents` for teachers.
- **Sidebar** per Q-2; old pages per Q-4.
- **Empty states** (PRD p.34): "No students yet. Share the invitation
  code to let students join." (Invitation), "No tasks yet. Add the first
  task for this class." (New task), "No files yet." (Upload).

## Tests

- **Go:** table-driven service tests: each new class route for owner,
  other teacher, admin and student; remove student hides chats and keeps
  them; agents create/edit/delete/duplicate for own Private, Shared,
  another teacher's Private, in use. `routes_test.go`: the access map
  and the `withBody` set. `go test -race ./...`.
- **Frontend:** unit tests for the scope helpers and agent permissions;
  MSW integration tests for the teacher class detail (each tab: loading,
  list, empty, error), the agents page and the picker tags.
- **E2E (Playwright), no LLM calls:** accounts `e2e-tw-teacher-a`,
  `e2e-tw-teacher-b`, `e2e-tw-student` (asked first). Teacher A: New
  class (TS-1) → Invitation code (TS-3) → student joins and appears →
  Private agent (T-15) → New task with it (picker tags, TS-4) → student
  sees Not started → upload, download and delete a file (T-10, T-11) →
  remove the student (TS-7) → delete the task with its count (TS-5).
  Teacher B: does not see A's Private agent; A's class detail refused
  (OTHER); cannot edit a Shared agent. Evidence
  `evidence/2026-12-11-teacher-screens/`.

## Order of work

1. Go: service methods take the user and check `Manages`; the new class
   routes; TS-7 join on enrolment; agent create/edit/delete/duplicate for
   teachers; tests.
2. Frontend: `ClassDetailScreen` with scopes; the teacher class page;
   tests.
3. Frontend: Tutor agents page and picker tags; tests.
4. Sidebar and old pages (Q-2, Q-4).
5. Docs, full checks, E2E.

## Docs to update

- Repo: Go `CLAUDE.md` (rule 3 note on owner routes), Go README (routes,
  agents), frontend `CLAUDE.md` (component map: `ClassDetailScreen`,
  agents page), root `CLAUDE.md` gaps (Chats tab note).
- Workspace: `docs/status.md` rows T-5..T-11, T-15, TS-1..TS-7, AS-4;
  `docs/roadmap.md` WP-8; `docs/schedule.md` E8; `docs/worklog.md`.
