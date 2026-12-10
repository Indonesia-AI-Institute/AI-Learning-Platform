# WP-2: Copy class, with the teacher Classes page — design and plan

**Date:** 2026-12-10
**Status:** in review: built 2026-12-10, uncommitted on `feat/copy-class`; checks green; E2E 40/40 (`evidence/2026-12-10-copy-class/`) (D-018: Q-1..Q-4 = A)
**WP:** WP-2, plus WP-8's teacher Classes page (D24) pulled forward
(`/Users/Project/IAII/docs/roadmap.md`)
**Branch:** `feat/copy-class`, off `main` (v3.0.0)
**Sources:**
- PRD pages: p.6 "Copying a class", p.11 flow 2, p.17 A-12 and AS-5,
  p.19–21 T-1..T-4, TS-1..TS-3 and "Other teachers' classes", p.36 edge
  case "A copied class … keeps its own file copies"
- Design prototypes: `Teacher-Classes.dc.html` (received 2026-12-10);
  the admin cards reuse `Admin-Classes.dc.html` (D-008)
- Decisions: D-001, D-008, D-010, D-012, D-017 = A, D-018

## PRD trace

PRD check done inline on 2026-12-10 against `prd.txt` and `status.md`.

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| COPY | New class owned by the copier (or a teacher the Admin picks); needs a name and new start and end dates. Copied: description, tasks with instructions and agent links, materials. Tasks created at copy time, due dates cleared. Not copied: students, codes, chats, ICAP results | `POST /classes/:class_id/copy`, one request. Tasks get new rows with `due_date` null and `created_at` now; their images and the class's files are copied as new objects; no enrollments, invite code, sessions or classifications | Q-1 |
| COPY (edge, p.36) | A copy keeps its own file copies when the source's are deleted | Every material and task image gets its own object (`materials/<new class>/<new id>`, `task-images/<new class>/<new id>`); nothing shares a key | — |
| TS-2 | Copy modal "Copying <class> by <owner>", name (default "Copy of <name>"), start and end date; note on what is and is not copied; a Private agent of the source owner becomes a Private copy for the new owner; the source does not change | Teacher Copy modal as in the design, PRD texts (D-017 point 2). Agents: see Rules | Q-2 |
| A-12, AS-5 | Copy icon on every admin card; the New class modal opens prefilled with "Copy of <name>", the source's description and a teacher picker; the new class has the source's tasks, agents and materials, no students, the chosen teacher as owner | The admin's `ClassFormDialog` gets a copy mode (title "Copy class", the same fields, the PRD note) and saves through the copy route | — |
| T-1 | All school classes as cards: owner avatar and name, dates, task count, student count | New `GET /classes/school`; teacher `/classes` shows the admin card layout from the design | — |
| T-2 | Edit, delete, Manage and Invitation only on the teacher's own classes | Only on cards with `mine: true`; the API refuses the rest anyway (`User.Manages`) | Q-3, Q-4 |
| T-3 | Copy icon on every card opens the Copy modal | Yes, own cards included | — |
| T-4 | One New class button | Opens the class form dialog without a teacher picker | — |
| TS-1 | New class: name, description, start and end date; teacher is owner; new card first with 0 tasks and 0 students | Same dialog as admin minus the picker; list is newest first | — |
| OTHER | Other teachers' cards: Copy only; no detail page | No Manage, Edit, Delete, Invitation; `GET /classes/:id` stays owner/admin/enrolled only (already) | — |
| TS-3 (part) | Invitation: active code, expiry, Copy, Generate new code | Teacher route for their own class, same dialog as admin (8 chars, 10 minutes, D-008) | Q-4 |
| CLS-FIELDS | Name 3–80, unique per owner; description ≤ 300; dates required, end ≥ start | The copy goes through the same parser and `ClassService.check` | — |

**Out of scope here** (with the WP that takes it):
- Teacher class detail from `Teacher-ClassDetail.dc.html` (WP-8, D25).
  "Manage class" keeps opening today's teacher page until then (Q-3).
- Teacher Private agents screen (T-15, WP-8). A copied Private agent is
  usable on the new owner's tasks but has no teacher screen yet.
- `class_copied` event (WP-11).
- Student Classes page (WP-9): the student branch of `/classes` is not
  touched.

## Decisions needed from the user

**Q-1. Copy in the request, or as a queued job?**
- A (recommended). In the request. Files are copied inside MinIO with
  `CopyObject` (no bytes pass through the API); a full class is at most
  500 MB of materials plus 10 images per task, which is seconds. The
  user gets the new class at once, or a clear error.
- B. A worker job (D-016 queue) with a "Copying…" card state. More moving
  parts (state column, polling) for no gain at these sizes.

**Q-2. Copied Private agents: name and reuse.**
- A (recommended). Each copy makes one new Private agent per source agent
  that needs it, with the same name and instructions. Copying the same
  class twice makes two agents of that name for the new owner (agent
  names are not unique today, AGENT-FIELDS is Partial; T-15 can show them
  as they are).
- B. Reuse an earlier copy of the same source agent for the same owner.
  Needs a `copied_from_id` column and makes later edits to one class's
  agent change the other's.

**Q-3. "Manage class" on the teacher's own cards before WP-8 D25.**
- A (recommended). Link to today's teacher page `/classes/[classId]`, so
  teachers keep working; WP-8 replaces it with the new detail.
- B. Hide "Manage class" until WP-8.

**Q-4. Invitation code on the teacher's own cards now.**
- A (recommended). Yes: `POST /classes/:class_id/invite-code`, owner only,
  same rules and dialog as the admin's (C-1..C-3). The card in the design
  has the button, and without it a teacher cannot invite from the new
  page.
- B. Wait for WP-8.

## Data

No migration. Rows written by a copy, in one transaction:
- `classes`: new id, `owner_id`, name, description, dates; no invite code.
- `tutor_agents`: one Private copy per agent that needs it (Rules).
- `tasks`: title, description (image ids rewritten), `agent_id` (the copy
  or the same agent), `is_active`, `due_date` null; `created_at` now plus
  one microsecond per task in the source's order, so "newest first" keeps
  the source's order.
- `task_images`: new id, new class, new task, new key; only images
  attached to a task (unattached ones are editor leftovers the sweep
  removes).
- `class_materials`: new id, new class, new key, same name, type, size and
  content type; `uploaded_by` the person who made the copy and
  `created_at` now ("Added by" and "Added" say who put it in this class).

## Rules

**Who:** an admin copies any class to an active teacher it names; a
teacher copies any school class to themselves (own classes too). Students:
403 "Only teachers can copy classes." The source class is read, never
written.

**Fields:** `name` 3–80 (parser, PRD wording), `description` ≤ 300
(optional; omitted means the source's), `start_date`, `end_date`
(required, end ≥ start), `owner_id` (admin: required; teacher: absent or
self, else 403 "Only an admin can choose a class's teacher."). Name
clash: 409 "You already have a class with this name." / "This teacher
already has a class with this name." (existing messages).

**Agents (TS-2):** a task's agent is linked as it is when it is shared or
already the new owner's. Otherwise (a Private agent of the source owner,
or any agent the new owner may not use) the copy links a new Private
agent owned by the new owner: same name, description, persona, approach,
guardrails, response style; `is_shared` false, `is_default` false. Tasks
that share one source agent share one copy (Q-2 A).

**Task instructions (D-012):** the stored HTML is already clean; the copy
swaps each `/task-images/<old id>` for its new id and nothing else, so
`CleanInstructions` holds without re-running it on another class's rules.

**Order (repo rule 9):**
1. Read the source, its tasks, attached images and materials.
2. Check owner, name, dates.
3. Copy every object to its new key. On a failure, delete the objects
   already copied and answer 503 "The class could not be copied. Try
   again."
4. Insert all rows in one transaction. On a failure, delete the copied
   objects and answer the error (409 for a name race on the unique
   check).
5. Answer 201 with the new class as a class row (owner, counts, state).

Missing source: 404 "Class not found."; other value errors ("Choose an
active teacher.", date order) are 400, as on the other class routes
(`notFoundOr400`); body errors from the parser are 422. A source object missing from the
bucket (should not happen): 503 as in step 3, logged with the key.

**Teacher list (T-1):** every class in the school, newest first, with
owner name, dates, state, task, student and material counts, and `mine`.
Students, chats and invite codes are not in it.

## API

```
GET  /classes/school                    teacher, admin   ?state=&q= → ClassRow[] + mine
POST /classes/:class_id/copy            teacher, admin   {name, description?, start_date, end_date, owner_id?} → 201 ClassRow
POST /classes/:class_id/invite-code     owner, admin     {renew} → {code, expires_at}   (Q-4)
```

Go pieces:
- `storage.Store.Copy(ctx, src, dst)`: MinIO `CopyObject`, `Memory` in
  tests.
- `repository.ClassCopyRepository.Insert(ctx, plan)`: one transaction.
- `service.ClassService.Copy` (needs tasks, images, materials, agents and
  the store), `service.ClassService.School`.
- Handlers in `handler/class.go`; access entries in `routes.go`;
  `routes.json` via `hexa-go add`.

## Frontend

- **`/classes`, teacher branch:** new `TeacherClassesScreen`
  (`components/classes/`): header text from the design ("Every class in
  the school and its owner. You can manage, edit and delete only your own
  classes. Copy any class to start your own."), New class, search,
  filter All / Upcoming / Active / Ended (D-008), page sizes 6/9/12/18,
  cards. Empty: "No classes match" / "Try a different search or filter."
  The student branch is unchanged.
- **Shared `ClassCard`:** the admin card moves to `components/classes/`
  with a Copy icon (every card) and own-card actions (Edit, Delete,
  Manage class, Get Invitation Code) only when the viewer manages the
  class. Admin screen uses it with all actions.
- **`CopyClassDialog` (teacher):** "Copy a class", "Create your own class
  from this one. You become its owner and can edit everything.",
  "Copying <class> by <owner>", name (default "Copy of <name>", cut to
  80), start date, end date (plain dates, D-008), note: "Copies the
  description, <n> tasks with their tutor agents and <m> files. Due dates
  are cleared. Students, invitation codes, chats and ICAP results are not
  copied." Copy class disabled while saving; errors inline.
- **Admin copy:** `ClassFormDialog` copy mode: "Copy class", name "Copy of
  <name>", the source's description, teacher picker, dates, the same note.
- **Dialogs reused:** `ClassFormDialog` (teacher: no picker),
  `ClassDeleteDialog`, `InviteCodeDialog`, made scope-aware
  (`useClassMutations("admin" | "teacher")` picks the routes).
- New card appears first; the list refetches after save.

## Tests

- **Go (table-driven, `t.Run`):**
  - `TestCopyClass` (PRD COPY, TS-2): fields copied; due dates cleared;
    created at copy time in source order; no students, code, chats;
    source unchanged.
  - `TestCopyClassAgents` (TS-2): shared kept; new owner's own kept;
    source owner's Private copied once per agent; admin copying to a
    teacher.
  - `TestCopyClassFiles` (p.36): new keys, objects exist, deleting the
    source's material leaves the copy; image ids in HTML rewritten.
  - `TestCopyClassAccess`: student 403, teacher → other owner 403, admin
    without owner 422, missing source 404, name clash 409, bad dates 422.
  - `TestCopyClassRollsBack`: object copy fails → copied objects removed,
    no rows; insert fails → objects removed.
  - `TestSchoolClasses` (T-1): all classes, `mine`, filters; student 403.
  - Teacher invite code (Q-4): owner ok, other teacher 403.
  - `storage` MinIO integration test for `Copy`; `go vet`, `go test
    -race`.
- **Frontend:** `TeacherClassesScreen.test.tsx` (own vs other cards'
  actions, filters, empty state), `CopyClassDialog.test.tsx` (default
  name, cut to 80, note counts, validation, 409 text), admin copy mode in
  `AdminCatalog.test.tsx`; lint and build.
- **E2E (Playwright)**, `evidence/<date>-copy-class/`, video and
  screenshots. **Needs approval for temporary accounts** (rule 5): two
  teachers (A owns the source, B copies) and one admin, made by
  `tools/e2e/accounts.sh`, deleted after (`left_over = 0`). A Private
  agent for teacher A is seeded by SQL (no teacher agent screen yet). No
  LLM calls.
  1. Teacher A: New class, a task with an image and the Private agent, a
     material.
  2. Teacher B: Classes page shows A's card with Copy only; copy it.
  3. B's new card first, 0 students; B's copy has the task (no due date)
     with its image, the material, and a Private agent owned by B.
  4. Teacher A deletes the source material; B's copy still downloads.
  5. Admin copies A's class to B with the picker; checks owner and note.

## Order of work

1. Branch `feat/copy-class` off `main`.
2. `storage.Store.Copy` (MinIO, Memory) + test.
3. Repository: school list with `mine`, copy insert transaction.
4. `ClassService.Copy` and `School`, teacher invite code; Go tests.
5. Handlers, routes, access map; route tests.
6. Frontend: shared `ClassCard`, scope-aware hooks and dialogs.
7. `TeacherClassesScreen`, `CopyClassDialog`, admin copy mode; tests.
8. Checks (`full-stack-check`), E2E (after account approval), evidence.
9. `/log-work`; the user tests by hand; PR only when asked.

## Docs to update

- Repo: Go `CLAUDE.md` rule 9 (copies get their own objects), Go README
  routes, frontend `CLAUDE.md` (teacher Classes screen, shared card).
- Workspace: `docs/status.md` rows COPY, A-12, AS-5, T-1..T-4, TS-1,
  TS-2, OTHER, TS-3 (part); `docs/roadmap.md` WP-2 state and WP-8 note;
  `docs/schedule.md` D9 and D24; `docs/worklog.md`.
