# Admin: courses and classes — design and plan

**Date:** 2026-12-07
**Status:** in progress
**Source:** four design prototypes, as `.dc.html`: `Admin-Courses`,
`Admin-CourseDetail` (tasks and materials), `Admin-Classes`,
`Admin-ClassDetail`

As with the earlier admin work, everything server-side is in the Go API
(`src/backend-go`), under `/admin/...` routes (Go-only, admin only); the
schema change is an Alembic revision in `src/backend`. The teacher and
student screens keep working as they do today.

## Decisions the user made (2026-12-07)

1. **One course per class stays.** The designs link many courses to a class
   and keep classes when a course is deleted; that needs a join table and a
   rewrite of student access. Not now. Consequences, all *(call)*s that
   follow from it:
   - The class form picks a **course** (required, fixed after creation)
     instead of a teacher. The class's teacher is shown, and is the
     course's teacher — today's model, which teacher-side access already
     follows. A separate per-class teacher would be a teacher who cannot
     see their own class.
   - The class detail **Courses** tab shows the one course (ID, tasks,
     materials, "See course"); no Link / Unlink dialogs.
   - The class **Chats** tab has no course filter (there is one course).
   - Deleting a course that still has classes is **refused** (409), and the
     dialog says so instead of offering the delete: the existing foreign key
     would cascade to the classes, their enrollments and every chat.
2. **Materials: store files and extract text.** Upload, download, delete,
   and a background indexer that extracts text and splits it into chunks,
   giving real Queued / Indexing / Indexed (N chunks) / Failed (reason)
   statuses with Retry. No embeddings, and the tutor does not read them yet
   (that is RAG, owned by the Settings design). The design's line "The AI
   tutor can only use files marked Indexed" would be false, so the screen
   says the tutor does not use them yet.
3. **ICAP: layout and placeholders.** Columns, meters, legend and the
   transcript's label row are built; every ICAP value is `null` from the API
   and the UI says "Not enough data" / "Not classified yet". Nothing in the
   platform classifies ICAP today; the classifier belongs with the Settings
   design's "ICAP decision model".

Literacy scores (class card "avg literacy score", student "Literacy score")
are `null` from the API and render as "–" / "Not taken", like the earlier
admin user detail did: there is no literacy test in the platform yet.

## Data — Alembic revision after `31b79c141d01`

| change | notes |
|---|---|
| `courses.number` int identity, unique | shown as `CRS-0001`; existing rows numbered by `created_at` |
| `classes.number` int identity, unique | `CLS-0001`, same backfill |
| `classes.starts_at`, `classes.ends_at` timestamptz null | required by the admin form; null for older classes |
| `classes.invite_code` varchar(7) null, unique; `classes.invite_expires_at` timestamptz null | `ABC-123`, valid 15 minutes |
| `tasks.position` int not null default 0 | order within the course; backfilled 1..n per course by `created_at` |
| `course_materials` | `course_id` → courses ON DELETE CASCADE, `file_name`, `file_type` (extension), `size_bytes`, `content` bytea, `status` (`QUEUED`/`INDEXING`/`INDEXED`/`FAILED`), `error`, `chunk_count`, `uploaded_by` → users ON DELETE SET NULL, `created_at`, `updated_at`, `indexed_at` |
| `course_material_chunks` | `material_id` → course_materials ON DELETE CASCADE, `chunk_index`, `content`; unique (`material_id`, `chunk_index`) |

Files live in Postgres (`bytea`): production has an external Postgres and no
volume for the API, so this needs no new infrastructure. Lists never select
`content`.

A class's **status** is computed: Active when `is_active` and
(`ends_at` is null or in the future), otherwise Inactive.

## Rules

- **Course** create/edit: title (required, ≤ 255), description, teacher
  (required, an active teacher, as `POST /courses/create/` already requires
  for an admin). Delete: 409 while it has classes; otherwise one
  transaction removes its tasks (their chats go with them through the
  existing cascades) and materials. The dialog states both counts and asks
  for the ID typed back.
- **Task** create/edit: title (required, ≤ 255), instructions, tutor agent
  (an agent the admin may use; null = default). New tasks go last. Move
  up/down swaps `position` with the neighbour in one transaction. Delete:
  type `confirm`; the dialog states how many chats are deleted with it.
- **Materials**: one file per request (`multipart/form-data`, field
  `file`), extensions pdf/doc/docx/txt/ppt/pptx, ≤ 25 MB, checked on both
  sides. Indexing runs in-process (one worker); materials left `QUEUED` or
  `INDEXING` by a restart are queued again at start-up. Extraction: txt
  (UTF-8), docx (`word/document.xml`), pptx (`ppt/slides/*.xml`), pdf
  (`github.com/ledongthuc/pdf`); `.doc`/`.ppt` are accepted but fail with
  "save as .docx/.pptx", since the old binary formats cannot be read;
  no text → "No readable text was found…" (the design's scanned-PDF
  message). Chunks are ~1,200 characters with 200 overlap, on whitespace.
- **Class** create/edit: name (required, ≤ 255), description, course
  (create only), start and end (required, end after start). Delete: type
  the ID; removes enrollments, plus any tasks made only for this class
  (`tasks.class_id`, with their chats) — the dialog counts both.
- **Invitation code**: `POST /admin/classes/:id/invite-code` returns the
  current code while it is valid, or makes one; `{"renew": true}` always
  makes a new one, which stops the old one. 6 characters from an alphabet
  without look-alikes (no 0/O/1/I/L), shown `ABC-DEF`, 15 minutes.
  Students join with `POST /enrollments/join {"code"}`; the join page
  takes the code (and still takes a class ID, which the teacher screens
  hand out).
- **Remove student**: type `confirm`; deletes the enrollment only.
- **Chats** of a class: one row per (enrolled student, task of the
  class's course or of the class), with the number of student prompts
  across that student's sessions on the task; the transcript joins those
  sessions in time order.

## API (all `mw.Admin` except the last)

```
GET    /admin/courses                     list with teacher and counts
GET    /admin/courses/:course_id
POST   /admin/courses                     {title, description, teacher_id}
PUT    /admin/courses/:course_id          {title, description, teacher_id}
DELETE /admin/courses/:course_id          204 | 409 while it has classes
GET    /admin/courses/:course_id/tasks    ordered, with agent name and chat count
POST   /admin/courses/:course_id/tasks    {title, description, agent_id}
PUT    /admin/tasks/:task_id              {title, description, agent_id}
DELETE /admin/tasks/:task_id
POST   /admin/tasks/:task_id/move         {direction: "up"|"down"} → the course's tasks
GET    /admin/courses/:course_id/materials
POST   /admin/courses/:course_id/materials        multipart, one file
GET    /admin/materials/:material_id/download
POST   /admin/materials/:material_id/retry
DELETE /admin/materials/:material_id
GET    /admin/classes                     list with course, teacher, status, counts
GET    /admin/classes/:class_id
POST   /admin/classes                     {name, description, course_id, starts_at, ends_at}
PUT    /admin/classes/:class_id           {name, description, starts_at, ends_at}
DELETE /admin/classes/:class_id
POST   /admin/classes/:class_id/invite-code       {renew?} → {code, expires_at}
GET    /admin/classes/:class_id/students
DELETE /admin/classes/:class_id/students/:student_id
GET    /admin/classes/:class_id/chats
GET    /admin/classes/:class_id/chats/:student_id/:task_id   transcript
POST   /enrollments/join                  (student) {code}
```

Lists return every row; the screens search and page on the client, as the
agents screen does (a school has tens of courses and classes, not
thousands).

## Frontend

- Sidebar (admin): Courses → `/admin/courses`, Classes → `/admin/classes`.
  The teacher pages stay where they are.
- `/admin/courses`: search (Enter / Search / Reset), card grid, 6/9/12/18 per
  page, card counts (tasks, materials, classes, students), Manage course,
  edit and delete icons; course form dialog; delete by typing the ID.
- `/admin/courses/[courseId]`: header with edit/delete; **Tasks** tab (search,
  table with No., task, tutor agent, move up/down, edit, delete; task dialog
  with the existing tutor-agent picker) and **Materials** tab (search,
  accepted-types note with the status summary, table with type badge, file,
  size, status, added by, date, download, delete; failed rows show the
  reason and Retry; upload dialog that stages files and marks the ones it
  will skip). The Materials tab polls while anything is queued or indexing.
- `/admin/classes`: search, All / Active / Inactive chips with counts, card
  grid, Manage class, Get Invitation Code, edit and delete icons; class form
  dialog; invitation dialog (code, expiry, New code, Copy code).
- `/admin/classes/[classId]`: header (status, ID, teacher, dates,
  description) with edit/delete/invitation; **Students** tab (search, ICAP
  legend, name, student ID, chats, literacy, ICAP meters, remove),
  **Course** tab, **Chats** tab (search, rows, Show chat → transcript dialog
  with the per-level meters and per-prompt label row as placeholders).
- `/enrollments/join` accepts an invitation code.

## Order of work

1. Migration + Python models (columns only, so Alembic stays the schema's
   owner and autogenerate stays clean).
2. Go: entities, repositories, services (+ unit tests), extractor/chunker
   (+ tests), indexer worker, handlers, routes, access map, routes test.
3. Frontend: types, services, hooks, sidebar, four screens, join page,
   integration tests.
4. Checks: `go test ./...`, `go vet`, frontend lint/build/test.
5. End to end in a real browser (Playwright + Chrome, video and
   screenshots) against the dev stack with the Go overlay.

Not committed — the user tests by hand first.
