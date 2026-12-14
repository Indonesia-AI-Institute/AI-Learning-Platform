# WP-7 (slice): Literacy question bank and editor (A-7) — design and plan

**Date:** 2026-12-14
**Status:** approved 2026-12-14 ("setuju selama sesuai sama artifact dan PRD"; D-026 Q-1..Q-5 = A)
**WP:** WP-7 (`/Users/Project/IAII/docs/roadmap.md`), A-7 pulled forward from E7 (22 Dec)
**Sources:**
- PRD pages: 6 (roles: Admin authors, graders grade, students take once), 7 (Literacy test data: questions with rubrics and maximum scores), 15 (Flow 8), 17 (A-7, A-8, A-9), 18 (AS-6), 21–22 (G-1..G-4, the gate), 26 (TS-4: the task editor supports "paragraphs, headings, bold and italic, lists, links and images, as in the literacy test editor"), 31 (P-0), 34–35 (empty states, errors)
- Design prototypes (layout only): `Admin-Literacy.dc.html` (redesign canvas, version `1797210328-c54a`): tabs Results, Question bank, Graders, Test settings; the question dialog; the delete dialog
- Decisions: D-013 (PRD rules over the literacy designs), D-014 Q-2 (graders API without a screen until the Graders tab), D-015 (no time limit), D-019 point 6 (render what the A-7 editor saves: headings, paragraphs, lists, quotes, images with captions, tables), D-020 Q-2 (the gate holds only with a live question), D-022 (P-0 lives in Settings → General)

## Why now

The user asked on 2026-12-14 how to create the literacy test. Students can
take it (PR #16) but there is no way to write questions: the bank is filled
by SQL (`tools/e2e/literacy-seed.sh`). The user chose "build the question
editor now, then fill the bank in the local database".

## What exists

- Table `literacy_questions` (`number` shown as `Q-1001`, `type` MCQ/ESSAY,
  `prompt` text, `options` jsonb, `correct_index`, `rubric`, `max_score > 0`,
  `is_deleted`, `created_by`). No title column.
- The student test takes **every** live question (choice questions first,
  then essays, by number) and snapshots each into `literacy_answers` at
  start, so editing or deleting a question never changes an attempt, open
  or submitted (Go CLAUDE.md rule 11).
- The student page renders a prompt with `RichText` (the task allowlist:
  p, h2–h4, lists, links, figure/figcaption, img). No blockquote or table.
- Admin sidebar "Literacy test" opens `/literacy/results` (the results
  screen shared with teachers). `GET/PUT /admin/literacy/graders` exist with
  no screen.
- Task images: `task_images` rows + MinIO objects, upload from CKEditor,
  served at `/task-images/<id>`, swept when unattached for a day.

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| A-7 | Author the literacy test with a rich-text (CKEditor-style) question editor | A Question bank tab on the admin Literacy test page: list, search, type filter, pagination; New / Edit question dialog with CKEditor 5 (headings, bold, italic, lists, link, block quote, table, image with alt text and caption); Delete | D-026 Q-1, Q-3, Q-4 |
| Data p.7 | Questions with rubrics and maximum scores | MCQ: four options, one correct, points ≥ 1. Essay: rubric ("AI grading prompt") required, points ≥ 1. Points 1–100 | — |
| Roles p.6 | Literacy test: Admin authors | Every bank route is `mw.Admin`; teachers and graders never see the bank | — |
| AS-6 / rule 11 | Editing never changes a past attempt | Already true (snapshot at start); the dialog says so | — |
| G-1..G-4, D-020 Q-2 | The gate holds only with a live question | Deleting the last live question turns the gate off by itself; the delete dialog warns when it is the last one | — |
| TS-4 | The literacy editor supports paragraphs, headings, bold and italic, lists, links and images | Same CKEditor build as the task editor, plus block quote and table (D-019 point 6) | D-026 Q-4 |
| A-8 | Graders tab | Optional in this slice | D-026 Q-1 |
| A-9 | One attempt per student | Unchanged | — |

**Out of scope here** (with the WP that takes it):
- AI essay grading (WP-7, E7: needs WP-5a's essay prompt and a provider).
- Results tab redesign (tiles, class filter) beyond adding the tab bar.
- Test settings tab (random draw, shuffle, time limit): see D-026 Q-2.
- Option images: see D-026 Q-4.

## Decisions needed from the user (D-026)

**Q-1. Which tabs on the admin Literacy test page?** The design has Results,
Question bank, Graders and Test settings.
- **A (recommended):** Results (today's screen), Question bank (A-7) and
  Graders (A-8). The graders API already exists, so the tab is a list of
  teachers with a "Can grade" switch, search and a filter. The "Essays
  graded" column shows the count of revisions each made (AI grading does
  not exist yet).
- B: Results and Question bank only; Graders stays with E7.

**Q-2. Test settings tab?** The design draws a random set (10 choice, 2
essays), shuffles options, has a time limit and the gate switch. The PRD
has none of these except the gate (P-0, already in Settings → General,
D-022); D-015 = no time limit; the built test is the whole bank.
- **A (recommended):** no Test settings tab. Every student answers every
  live question. The bank tab says "Every student answers every question in
  the bank: n multiple choice, then m essays."
- B: build the draw counts and shuffle now (new rules the PRD does not have).

**Q-3. A title per question?** The design's dialog starts with a Title
("A short name, for example Reading: river pollution") that the bank list
shows and searches. The schema has no title; students would never see it.
- **A (recommended):** add `title` (3–120 characters, required for new and
  edited questions; existing rows get the first line of their text).
- B: no title; the list shows the first line of the question text.

**Q-4. Images.** TS-4 says the literacy editor supports images. The design
also lets every answer option carry an image.
- **A (recommended):** images in the question text (upload, alt text
  required, optional caption), stored like task images in their own table
  and served at `/literacy-images/<id>`; options stay text only.
- B: also images on options (adds image fields to the option rows and the
  student screen).
- C: no images yet (text, lists, quotes, tables only).

**Q-5. Filling the bank and the local gate.** Your local database has the
gate on (`require_literacy_test = true`) and 2 active students. As soon as
the bank has a question, those students are held at the literacy test
until they submit it.
- **A (recommended):** after the build, seed the design's 13 complete
  questions (11 multiple choice with their answers, 2 essays with rubrics;
  the same set `literacy-seed.sh` uses), through the new admin API, owned by
  your admin account, and leave the gate on (the PRD default). Tell you
  which students it holds.
- B: the same 13, and turn the gate off in Settings → General until you
  want it.
- C: you write the questions yourself in the new editor; I seed nothing.

## Data

Alembic revision after the current head (`src/backend`), mirrored in
`model/literacy.go` and `utils.SchemaRevision`:
- `literacy_questions.title varchar(120)` — Q-3 = A. Backfill: the first
  line of the prompt's text, cut to 120 (`regexp_replace` of tags in SQL);
  then `NOT NULL`. Downgrade drops it.
- `literacy_images` — Q-4 = A: `id uuid pk`, `object_key text not null`
  (`literacy/<id>`), `content_type`, `size`, `question_id uuid null →
  literacy_questions ON DELETE SET NULL` (questions are soft deleted, so
  this only guards manual deletes), `created_by uuid → users ON DELETE SET
  NULL`, `created_at`. Bytes in MinIO (D-010).

## Rules

- **Who:** Admin only for every bank and image-upload route (403 otherwise).
  Reading an image: any signed-in user (it appears in a student's test, in
  a grader's attempt page and in the admin bank), and it joins the
  `literacyTest` route set so a held student can load it.
- **Fields:** title 3–120; question text required (some text or an image),
  through `service.CleanQuestion` (the task allowlist + `blockquote`,
  `table`, `thead`, `tbody`, `tr`, `th`, `td`; `img` only as
  `/literacy-images/<uuid>` that exists, with alt text required); type MCQ or
  ESSAY, fixed after creation; points 1–100.
  MCQ: exactly four options, each 1–300 characters, `correct_index` 0–3;
  no rubric. Essay: rubric 1–2,000 characters; no options.
- **Messages** (design wording where it has one): "Add a title so you can
  find this question in the bank." · "Add some text or an image to the
  question." · "Add alt text to every image." · "Fill in all four options."
  · "Write a grading prompt so the AI can grade fairly." · "Points must be
  a whole number from 1 to 100."
- **Edit:** changes the bank only; attempts keep their snapshot. The type
  cannot change (400).
- **Delete:** soft (`is_deleted = true`); typed `confirm`; 404 for a
  deleted or unknown question. If it was the last live question, the gate
  stops holding (D-020 Q-2) and the dialog warns first: "This is the last
  question in the bank. Without questions the literacy test is not
  required."
- **Images:** PNG, JPG or WebP, at most 5 MB (as task images). Unattached
  images older than a day are removed by a `literacy_image_sweep` scheduler
  job run in the worker (rule 12). An image stays while any question or
  answer snapshot references it (snapshots can outlive a deleted question).

## API

```
GET    /admin/literacy/questions          admin   ?q=&type=&page=&size= → {items[], total, mcq_count, essay_count}
POST   /admin/literacy/questions          admin   {title, type, prompt, options?, correct_index?, rubric?, max_score} → 201 question
PUT    /admin/literacy/questions/:id      admin   same body, type must match → 200 question
DELETE /admin/literacy/questions/:id      admin   → 204 (the dialog knows "last" from the list's counts)
POST   /admin/literacy/images             admin   multipart file → 201 {id, url}
GET    /literacy-images/:id               any signed-in user (in the literacyTest set) → bytes
GET    /admin/literacy/graders            exists (Q-1 = A uses it as is, plus the revision count)
PUT    /admin/literacy/graders            exists
```

The list returns `number` as `code` (`Q-1001`), `title`, `type`,
`max_score`, `image_count`, `updated_at`. One question (for Edit) includes
`prompt`, `options`, `correct_index` and `rubric`.

## Frontend

- `/literacy/results` for an admin gets the design's tab bar: **Results**
  (today's screen), **Question bank** (count badge), **Graders** (Q-1 = A,
  "n of m"). Tabs in the URL (`?tab=bank`) so a reload keeps the tab.
  Teachers keep the page without tabs.
- **Question bank:** note "n multiple choice and m essay questions. Every
  student answers every question in the bank." and New question; search
  (title and text, run on Enter or Search, Reset); type filter; table Type
  chip · Title with `Q-1001 · 1 image` meta · Pts · Edit / Delete; pagination
  10/20/50. Empty bank: "No questions yet. Add the first question to start
  the literacy test." Filtered empty: "No questions match your filters."
- **Question dialog** (880 px): Title; Question (CKEditor: heading, bold,
  italic, bulleted and numbered lists, link, block quote, insert table,
  upload image with alt text and caption, undo, redo); Question type
  (Multiple choice / Essay, locked on edit); Points (MCQ 1, essay 5 by
  default); MCQ: four options A–D with a "correct" radio; Essay: AI grading
  prompt. A note: "Changes apply to tests started from now. Tests already
  started or submitted keep the question as it was." Leave guard when dirty.
- **Delete dialog:** the design's text, the question title, type `confirm`.
- **Student test and attempt pages:** `RichText` learns `blockquote` and
  tables (a literacy-only allowlist option, so task instructions keep
  theirs) and maps `/literacy-images/<id>` to session-fetched `blob:` URLs
  like task images.
- **Graders tab** (Q-1 = A): search, filter All / Can grade / Cannot grade,
  rows Teacher (name, email) · Classes · Revisions · switch "Can grade";
  saving per switch through `PUT /admin/literacy/graders`.

## Tests

- **Go:** table-driven `TestQuestionInput` (every field rule and message),
  `TestQuestionCRUD` (create, edit with type change refused, soft delete,
  404s, admin only), `TestCleanQuestion` (allowlist incl. quote/table, image
  must exist, alt required), `TestLiteracyImageAccess` (held student can
  load, upload admin only), `TestLiteracyImageSweep`, route access in
  `routes_test.go` (`literacyTest` set gains the image route); race.
- **Schema:** the revision up/down and the title backfill
  (`tests/test_literacy.py`).
- **Frontend:** unit tables for the question form rules and the bank note;
  MSW integration: bank list/search/filter/empty, create MCQ, create essay,
  edit (type locked), delete with `confirm` and the last-question warning,
  Graders switch; `RichText` quote/table.
- **E2E (Playwright), no LLM call:** admin creates an MCQ with a table and
  an image and an essay; edits one; deletes one; a student takes the test
  and sees the table and image; Graders switch. Accounts (ask first):
  `e2e-lq-admin`, `e2e-lq-student`, `e2e-lq-teacher-a`. Evidence
  `evidence/2026-12-14-literacy-editor/`. Cleanup removes the run's
  questions, images and attempts.

## Order of work

1. D-026 answered; decision recorded.
2. Alembic revision + model + schema test.
3. Go: `CleanQuestion`, question service + repo + routes, image upload /
   serve / sweep, graders revision count; tests.
4. Frontend: service + hooks, tab bar, Question bank, dialog (CKEditor
   config with quote/table), delete dialog, `RichText` additions, Graders
   tab; tests.
5. Checks (Go vet/test/race, schema tests, frontend lint/build/test),
   rebuild the stack, E2E (after approval), `/log-work`.
6. Fill the local bank per Q-5.

## Docs to update

- Repo: Go `CLAUDE.md` rule 11 (authoring, images) and README routes;
  frontend `CLAUDE.md` (literacy rows); schema `CLAUDE.md` if it lists tables.
- Workspace: `docs/status.md` A-7..A-9 (and A-8 if Q-1 = A), `docs/roadmap.md`
  WP-7, `docs/schedule.md` E7, `docs/worklog.md`.

## As built (2026-12-14)

Differences from the plan above, found while building:

- **Graders tab data:** `GET /admin/literacy/graders` returns only the
  current graders, so the tab reads a new `GET /admin/literacy/teachers`
  (every active teacher with class names, essay revisions and
  `is_grader`); a switch sends the whole set to the existing PUT.
- **Type change** is a 422 with "The question type cannot be changed."
  (like every refused input), not a 400.
- **Alt text:** the sanitiser's alt pattern (bluemonday `Paragraph`) had
  no colon, so "Chart: …" lost its alt (silently on tasks too). Alt is
  now any text without `<`/`>`, up to 500 characters, in both policies.
- **Tables:** CKEditor wraps a table in `<figure class="table">`; the
  cleaner keeps a figure holding a table. No header rows or merged cells
  in the toolbar: the web app renders cells without colspan.
- **Images sweep:** one scheduled job (`task_image_sweep`) runs both
  sweeps through `service.ImageSweepers`, rather than a second job.
- **Admin header text:** "…Build the question bank, choose who grades and
  review results. Whether the test is required is set in Settings." (the
  design's "set the rules" lives in Admin Settings, Q-2).
