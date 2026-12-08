# WP-1: Class-centric classes, tasks, materials, invitation codes — design and plan

**Date:** 2026-12-08
**Status:** approved 2026-12-08. User answers: the empty-date rule, a course
without a class becoming a class, and "active" = not Ended, all as
recommended. Chats tab: **hidden** until WP-6. Old teacher pages:
**option a** (minimal fixes).
**WP:** WP-1 (`/Users/Project/IAII/docs/roadmap.md`), after WP-12
(`2026-12-08-retire-python-api-design.md`)
**Sources:**
- PRD pages: p.3 (capability matrix), p.4 (R-3), p.5 (invitation codes,
  data model), p.6–8 (class states and fields, task fields, material
  fields, tutor agent fields), p.16–19 (Admin A-10..A-13), p.19–20
  (Teacher T-5..T-11), p.22–23 (SS-1), p.33–34 (empty states, errors)
- Design prototypes: `Admin-Classes`, `Admin-ClassDetail`,
  `Admin-CourseDetail` (2026-12-07). **These show courses, so they do not
  fit the PRD.** The screens they cover wait for new designs (see
  "Designs needed").
- Decisions: D-001 = A, D-002 = A, D-006 (2026-12-08). D-004 is
  superseded.

This plan **revises work that already exists**: the uncommitted
2026-12-07 admin courses and classes work, plus one item merged in PR #12
(`{course_name}`). It adds no new features. Copy class is WP-2, the rich
editor and task status are WP-3, and the PRD Chats tab is WP-6.

## PRD trace

| PRD ID | PRD says (short) | Today | This plan | Decision |
|---|---|---|---|---|
| MODEL | The class owns students, tasks, materials and chats. No courses | Courses own tasks and materials | Courses are removed. Tasks and materials belong to a class. The class gets `owner_id` | D-001, D-006 |
| CLS-FIELDS | ID CLS-0001. Name 3–80, unique among the owner's active classes. Description ≤ 300. One owner, reassignable by the Admin. Start and end dates required, end ≥ start | Name ≤ 255, no owner, dates optional | Same as the PRD | — |
| CLS-STATE | Upcoming / Active / Ended from the dates, never set by hand | Active/Inactive + `is_active` | Computed from the dates in Asia/Jakarta: Upcoming before the start date, Ended after the end date, otherwise Active. `is_active` is removed | — |
| C-1 | 8 characters, no 0/O/1/I | 6 characters `ABC-DEF`, also no L | 8 characters from `ABCDEFGHJKLMNPQRSTUVWXYZ23456789`, no dash | — |
| C-2 | Valid 10 minutes, any number of uses | 15 minutes | 10 minutes | — |
| C-3 | One active code per class; a new code ends the old one | Same | Same | — |
| C-4 | Join while Upcoming or Active. Upcoming: no chats before the start date. Joining twice is ignored | Ended refused, no Upcoming | Upcoming and Active can be joined. Ended answers 409. A second join returns the class without an error. In an Upcoming or Ended class, starting or sending a chat answers 403 | — |
| SS-1 | Unknown or expired code: "This code is not valid. Ask your teacher for a new one." | Other text | The PRD text | — |
| TASK-FIELDS (part) | Title 3–120. Tutor agent required. Newest first, no manual ordering | ≤ 255, agent nullable (null = default), move up/down | Title 3–120. Agent required: existing nulls get the default agent. `position` and the move route are removed. Order is `created_at DESC`. Rich instructions stay plain text until WP-3 | — |
| MAT-FIELDS | PDF, DOCX, PPTX, XLSX, TXT, PNG, JPG. 25 MB per file, 500 MB per class. Duplicate names get a numbered suffix. Download only | pdf/doc/docx/txt/ppt/pptx, no class cap, indexing | Same as the PRD. `report.pdf` becomes `report (2).pdf`. The class total is checked in the same transaction | — |
| T-11 | No knowledge-base or indexing status | Queued/Indexing/Indexed/Failed + chunks | Removed: status, retry, text extraction, the `course_material_chunks` table | D-004 superseded |
| AGENT-FIELDS (part) | `{class_name}`. Deleting is blocked while any task uses the agent | `{course_name}`. Delete sets tasks to the default | `{class_name}`. Saved instructions are rewritten by the migration. Delete answers 409 "This agent is used by N tasks." | — |
| A-6 | `{class_name}` placeholder | `{course_name}` | As above | — |
| R-3 | A teacher who owns classes can be deactivated only after reassignment | No owner | Suspend answers 409 while the teacher owns classes. The admin reassigns them by editing the class owner | — |
| A-10, A-11 | Class cards: owner, dates, task count, student count. Create for any teacher; edit and delete any class | Built on courses | The API delivers these. **The screen waits for a design** | Design 1 |
| A-13 | Class detail with the teacher's tabs: Students, Tasks, Materials, Chats | Students / Course / Chats | The API delivers these. **The screen waits for a design** | Design 2 |
| p.16 | Admin sidebar: Dashboard, Users, Tutor agents, Literacy test, Classes, Settings | Has Courses | The Courses item and pages are removed | — |

**Out of scope here:**
- Copy class: WP-2.
- Rich editor, task status, Complete task, task end: WP-3.
- Teacher Classes page and class detail per T-1..T-11: WP-8.
- The PRD Chats tab and review modal (T-12..T-14): WP-6, D-003.
- Moving materials to MinIO: WP-4.

## Designs needed (not assumed)

1. **Admin Classes page.** Cards with the owner's avatar and name,
   dates, task count and student count. Filter Upcoming / Active / Ended.
   The New/Edit class modal with name, description, owner (teacher picker),
   start and end date. Delete confirmation. Invitation code modal
   (8 characters, 10 minutes). The copy icon can be drawn now and wired
   in WP-2.
2. **Admin class detail.** A header (CLS id, name, owner, dates, state)
   and the tabs Students / Tasks / Materials / Chats.
   - **Tasks:** columns Task, Tutor agent, Due, actions, with a
     "Chats (n)" button.
   - **Materials:** columns Type, File, Size, Added by, Added, with
     download and delete, plus an upload modal without indexing.
   - The task modal can stay as it is now (plain text) until the WP-3
     editor.
3. **The Chats tab in class detail: hidden until WP-6** (user,
   2026-12-08). The `/admin/classes/:id/chats*` routes stay for WP-6.
4. **The old teacher pages** (`/courses`, `/classes`, `/tasks`): **a**
   (user, 2026-12-08). The options were:
   - **a.** Fix them minimally: delete the course pages, create a class
     without a course and a task inside a class, with no new layout. The
     PRD screens come in WP-8, with designs.
   - **b.** Use the admin class detail for the teacher too, scoped to
     their own classes (A-13 says the tabs are the same).

Until designs 1 and 2 arrive, the backend, the migration and the smaller
frontend fixes go first. The admin screens are rebuilt once the designs
are in hand.

## Data — Alembic revision after `83c8d292c46e`

`83c8d292c46e` was never shipped, but the dev database already has it, so
the change is a **new** revision, `class_centric`. In order:

1. **Owner.** `classes.owner_id` ← the course's `teacher_id`, then
   `NOT NULL`, FK `users` `ON DELETE RESTRICT` (users are never hard
   deleted).
2. **A course with no class** (its tasks and materials would have nowhere
   to go): a class is created from it, with the course's title and
   description, owned by the course's teacher. The dates are set by rule 3.
3. **Dates.**
   - `starts_at`/`ends_at` become `start_date`/`end_date` of type `DATE`
     (dates only, as the PRD says), converted in Asia/Jakarta.
   - Empty dates are filled with **start = the date the class was created,
     end = start + 6 months**. The admin can change them afterwards.
4. **Course-wide tasks** (`class_id IS NULL`), D-006:
   - **Copies.** The first class of the course (lowest number) keeps the
     original task. Every other class gets a copy (new id, same title,
     instructions, due date, agent and `created_at`).
   - **Chats.** A chat on that task moves to the student's own class: the
     class of that course the student is enrolled in (the earliest join
     if there are several). A student in none of the classes stays with
     the first class. `prompt_classifications.task_id` and
     `session_analytics.task_id` follow their chat.
5. **`tasks`.**
   - `class_id NOT NULL`. `course_id` and `position` are dropped.
   - `agent_id` nulls get the default agent, then `NOT NULL`, FK
     `ON DELETE RESTRICT`.
6. **Materials.**
   - `course_materials` becomes `class_materials`, copied to each class
     of its course (the file bytes are copied too). Name clashes get a
     numbered suffix.
   - `status`, `error`, `chunk_count` and `indexed_at` are dropped. The
     `course_material_chunks` table is dropped.
7. **Classes.** `course_id` and `is_active` are dropped. `invite_code`
   becomes `varchar(8)` and old codes are cleared.
8. **`tutor_agents`.** Saved instructions get `{course_name}` replaced
   with `{class_name}`.
9. **`courses`** is dropped.

**Downgrade:** brings the structure back, with one course per class and
that class's tasks and materials under it. The original grouping (one
course, several classes) cannot be rebuilt. This is stated in the
docstring.

**Proving it:** a seed SQL file covers:
- a course with 2 classes, a course-wide task and chats from students in
  both classes;
- a course without a class;
- a null agent;
- clashing material names;
- an agent prompt with `{course_name}`.

The test runs upgrade, checks the results with queries, then downgrade
and upgrade again. It runs on a fresh database, and on a copy of the dev
database (`pg_dump`) before the real dev database.

The Python models (`src/backend/models`, which after WP-12 only feed
Alembic metadata) are updated to match.

## Rules

- **Who can do what (p.3).** Admin: any class. Teacher: their own classes
  (`owner_id`). Student: classes they are enrolled in.
- **Class.** Validation per CLS-FIELDS, 422 with the field.
  - **Name uniqueness.** "Unique among the owner's active classes": we
    read "active" as **not Ended** (Upcoming + Active). A clash answers
    409 on `name`. Confirmed by the user, 2026-12-08.
  - **Delete.** Deleting a class deletes its tasks, materials, enrolments
    and chats (existing cascades). The dialog says so, and the CLS id is
    typed back to confirm (as today).
  - **Owner.** The owner must be an Active teacher.
- **Join (C-4, SS-1).**
  - An unknown or expired code: 404 with "This code is not valid. Ask
    your teacher for a new one."
  - An Ended class: 409.
  - Already joined: 200 with the class.
- **Chat in an Upcoming or Ended class.** 403 on start and on send.
  "Chats open on <start date>" for Upcoming. The Ended text is the
  existing session-ended text until WP-3.
- **Materials.** Wrong type or too large: 422 "Files must be 25 MB or
  smaller." or the type list. Class over 500 MB: 422 "This class has
  reached its 500 MB limit."

## API (Go)

```
Removed:  /courses*  /admin/courses*  /classes/course/:course_id
          /tasks/course/:course_id (GET, POST)  /admin/tasks/:id/move
          /admin/materials/:id/retry  /analytics/course/:id/classifications

GET    /admin/classes?state=&q=&skip=&limit=   admin   → cards: id, number, name, owner{id,name},
                                                         start_date, end_date, state, task_count, student_count
POST   /admin/classes                           admin   {name, description, owner_id, start_date, end_date}
PUT    /admin/classes/:id                       admin   same body (owner reassign)
DELETE /admin/classes/:id                       admin
POST   /admin/classes/:id/invite-code           admin   {renew} → {code, expires_at}
GET    /admin/classes/:id/students              admin   (unchanged)
GET    /admin/classes/:id/tasks                 admin   newest first, with chat count
POST   /admin/classes/:id/tasks                 admin   {title, description, due_date?, agent_id}
PUT    /admin/tasks/:id   DELETE /admin/tasks/:id      admin   (unchanged paths)
GET    /admin/classes/:id/materials             admin
POST   /admin/classes/:id/materials             admin   multipart file
GET    /admin/materials/:id/download   DELETE /admin/materials/:id   admin

Teacher (minimal, so the old pages keep working; the PRD screens are WP-8):
POST   /classes/                                teacher {name, description, start_date, end_date} → owner = self
GET    /classes/  /classes/:id  PUT  DELETE     teacher own classes
POST   /tasks/class/:class_id                   teacher own class (replaces POST /tasks/course/:id)

Student:
POST   /enrollments/join                        {code}  per C-4 / SS-1
```

`routes.json` and `routes_test.go` are updated in the same change.

## Frontend

**Now (no new design needed):**
- Sidebar: Courses removed.
- `/admin/courses*` and the course components deleted.
- Join page: input for 8 characters, the SS-1 text.
- Agent form: the placeholder hint becomes `{class_name}`.
- API types and hooks follow the API above.
- The old teacher pages, if question 4 = a: course fields removed.

**After designs 1 and 2:** the admin Classes page and class detail,
reusing the 2026-12-07 tables, dialogs and invitation modal where the
design allows.

Empty states (p.33): "No classes yet", "No tasks yet", "No files yet",
following the PRD text in each screen.

## Tests

- **Go:**
  - Service rules: name, dates, state, unique name, code (length,
    alphabet, 10 minutes), join (Upcoming, Ended, twice), chat in
    Upcoming/Ended, materials (types, 25 MB, 500 MB, suffix), agent
    delete 409, R-3.
  - `go vet`, test, race.
- **Alembic:** the seed test above, and up/down/up.
- **Parity:** none (removed in WP-12).
- **Frontend:** lint, build, unit and MSW tests for join, the sidebar,
  the agent hint, and the admin screens once they are built.
- **E2E (Playwright)**, into `evidence/2026-12-08-class-centric/`:
  - The flow: admin creates a class for a teacher → task + material →
    invitation code → student joins an Upcoming class (Start chat closed)
    → dates moved to Active → student opens the chat.
  - **It needs 1 temporary teacher and 1 temporary student. I ask
    before creating them**, and delete them afterwards (`left_over = 0`).
  - No real LLM call is needed (stop at opening the chat), unless you
    approve one.

## Order of work

1. WP-12 (its own plan).
2. Alembic `class_centric` + seed test; run on a fresh database and on a
   copy of the dev database.
3. Go: model, repository, service, handler, routes; tests.
4. Frontend parts that need no design.
5. Checks (Go, Alembic, frontend); `/log-work` as **Partial** (the admin
   screens are still waiting for designs).
6. After designs 1–2: the admin screens, E2E, `/log-work`.

## Docs to update

- **Repo:**
  - Root `CLAUDE.md`: the known gaps section on courses, materials and
    agents.
  - `src/backend-go/CLAUDE.md` and README: routes.
  - `src/frontend/CLAUDE.md`: admin screens.
  - `src/backend/CLAUDE.md`: schema.
- **Workspace:**
  - `docs/status.md`: MODEL, CLS-*, C-1..C-4, MAT-FIELDS, T-11, A-6,
    A-10, A-11, A-13, R-3, S-2, AGENT-FIELDS.
  - `docs/roadmap.md`: WP-1.
  - `docs/worklog.md`, and `docs/schedule.md` (D3–D5 move up).
