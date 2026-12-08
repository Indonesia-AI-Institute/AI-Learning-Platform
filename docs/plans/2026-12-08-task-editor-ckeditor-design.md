# Task instructions editor (CKEditor 5), task images, multimodal tutor — design and plan

**Date:** 2026-12-08
**Status:** approved 2026-12-08, all answers as recommended (D-012); built 2026-12-08 (uncommitted).
It starts after the storage slice
(`2026-12-08-file-storage-minio-design.md`).
**WP:** WP-3, editor part only (`/Users/Project/IAII/docs/roadmap.md`),
pulled ahead by D-009. Task status (Not started / In progress / …) stays
in WP-3.
**Sources:**
- PRD pages:
  - p.5 (Task entity: rich instructions with images);
  - p.7 (instructions: required rich text with paragraphs, headings, bold,
    italic, lists, links and images; images PNG, JPG or WebP, up to 5 MB
    each, max 10 per task);
  - p.13 (task images in MinIO);
  - p.20 (T-8: 720 px modal, CKEditor-style editor, optional due date,
    agent picker);
  - p.21 (TS-4: Save disabled until title, instructions and agent are
    filled);
  - p.25 (S-10: Task info panel shows the full rich instructions with
    image captions);
  - p.26 (tutor context: "task title and full instructions (text and
    images)");
  - p.34 (an upload error names the limit).
- Design prototypes: `Admin-ClassDetail.dc.html`, the task modal:
  - title "New task" / "Edit task";
  - fields Title, "Instructions for students" with a Formatting toolbar,
    "Due date (optional)" as a date input, and a searchable Tutor agent
    picker;
  - buttons "Create task" / "Save changes".
- Decisions: D-009 (CKEditor 5 GPL, sanitised HTML, images in MinIO,
  multimodal tutor), D-010 (storage first), D-008 ("Chats (n)" waits for
  WP-6).

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| TASK-FIELDS | Instructions required, rich text | CKEditor 5 output, cleaned by the Go API to an allowlist and stored as HTML in `tasks.description`. Empty after cleaning (no text, no image) → 422 "Enter the instructions for students." | D-009 |
| TASK-IMAGES | PNG, JPG, WebP; ≤ 5 MB; ≤ 10 per task; stored in MinIO | Images upload as you insert them, to `POST /admin/classes/:class_id/task-images`. Type and size are checked in the browser and in the API. The count is checked on save against the `<img>` tags in the cleaned HTML | D-009, D-010 |
| T-7 | Tasks table, newest first | Adds the **New task** button and each row's **Edit** button (the delete already exists) | — |
| T-8 | 720 px modal, block editor, optional due date, agent picker | Modal `max-w-[720px]` as in the design. Due date is a date input, saved as **23:59 Asia/Jakarta** that day. The agent picker is today's `TutorAgentSelect`, made searchable as in the design | — |
| TS-4 | Save disabled until title, instructions and agent are filled | Same. The API checks the same rules again | — |
| S-10 | Students see the full rich instructions, images with captions | One `RichText` component renders the stored HTML wherever instructions show: the student task page, the teacher pages and the admin table excerpt (text only there). It parses the allowlist into React elements, never `dangerouslySetInnerHTML` | D-009 |
| TUTOR-CONTEXT | Title and full instructions, text and images | The system prompt gets the instructions as plain text, with each image written as `[Image n: caption]`. When the model is multimodal, the images are sent too, attached to the first student turn | E-2 |
| Errors (p.34) | Inline error naming the limit | "Images must be PNG, JPG or WebP, up to 5 MB." and "A task can have up to 10 images." | — |

**Out of scope here:**
- task status and student progress (WP-3);
- "Chats (n)" (WP-6);
- images sent by students in chat (the PRD allows them only with a
  multimodal model; that belongs to the chat work);
- the literacy test editor (it will reuse this component);
- teacher screens beyond keeping the old edit page working (WP-8).

## Decisions needed from the user

**E-1. How the web app shows task images.** The CSP allows images only
from the app's own origin (`img-src 'self' data:`), and the API has a
different origin.
- **A (recommended):** the app fetches each image through the API with
  the session (like the material download), shows it as a `blob:` URL,
  and the CSP adds `blob:` to `img-src`. Images stay private to the
  class.
- **B:** widen `img-src` to any origin and point `<img>` at the API.
  This needs the session cookie on image requests and weakens the CSP.

**E-2. Knowing whether the chat model is multimodal.** Admin Settings,
where the PRD sets the model, does not exist yet.
- **A (recommended):** a setting `DEFAULT_LLM_MULTIMODAL=true|false` in
  `.env.be`, off by default. Admin Settings replaces it later. The
  example file notes that `gpt-4o` is multimodal.
- **B:** a built-in list of known vision models. It goes stale as
  providers add models.
- **C:** always send the images, and retry with text only if the provider
  refuses. That costs an extra call when it fails.

**E-3. Existing plain-text instructions** (3 tasks in dev; production
may have more).
- **A (recommended):** the migration turns each into HTML. The text is
  escaped, and each blank-line-separated block becomes `<p>`, with
  single line breaks as `<br>`. Every task then has one format.
  Downgrade strips the tags.
- **B:** leave them, and render text without tags as plain text. Two
  formats live on.

**E-4. Images inserted in a modal that is then closed without saving.**
- **A (recommended):** each image uploads as soon as it is inserted, as
  CKEditor expects, and is stored as unattached. Saving the task
  attaches the images its HTML uses, and deletes the ones it no longer
  uses. Unattached images older than 24 hours are deleted by an hourly
  sweep inside the API, until the WP-4 scheduler takes the job.
- **B:** keep images in the browser and upload them only on save, in one
  multipart request with the task. There are no orphans, but the save
  request is large, and the editor needs a custom upload path.

## Data

New Alembic revision after the storage revision.

**Table `task_images`:**

| Column | Type | Notes |
|---|---|---|
| `id` | uuid PK | |
| `class_id` | FK classes | ON DELETE CASCADE |
| `task_id` | FK tasks, nullable | ON DELETE CASCADE; null until a save attaches it |
| `object_key` | | `task-images/<class_id>/<id>` |
| `content_type` | | |
| `size_bytes` | | |
| `uploaded_by` | FK users | SET NULL |
| `created_at` | | |

Index on `(task_id)`, and on `(created_at)` where `task_id` is null (for
the sweep).

**Instructions:**
- `tasks.description` stays `TEXT NULL`. Tasks without instructions keep
  null until someone edits them. "Required" is enforced by the API on
  create and edit.
- E-3 = A: a backfill converts plain text to `<p>` HTML.

**Downgrade:** drop `task_images`. Convert HTML back to text (E-3 = A).

## Rules

**Who may do what:**
- Upload, edit and delete: the Admin now. The owning teacher gets the
  same routes in WP-8.
- View an image: the Admin, the class owner, and students enrolled in the
  image's class. Anyone else gets 404.

**Upload checks:**
- Type comes from the file's first bytes (PNG, JPEG, WebP), not from its
  name.
- Size limit is 5 MB.
- A wrong type or a file over the limit gets 422 "Images must be PNG, JPG
  or WebP, up to 5 MB."

**Cleaning on save** (bluemonday allowlist, see the Go library below):
- Allowed tags: `p, h2, h3, h4, strong, em, ul, ol, li, br, a, figure,
  img, figcaption`.
- `a`: only an `href` starting `http:`, `https:` or `mailto:`; the API
  adds `rel="noopener noreferrer" target="_blank"`.
- `img`: only `src="/task-images/<uuid>"` for an image of **this class**,
  plus `alt`. Any other `img` is removed. The editor's blob URLs are
  mapped back to this form before saving.
- Every other tag, attribute and style is dropped, and its text kept.
- Over 10 images after cleaning → 422 "A task can have up to 10 images."
- Length limit is 100,000 characters of HTML → 422.

**On save:**
- Images used in the HTML get `task_id` set.
- Images of this task that are no longer used are deleted (row and
  object).

**Deletes:** deleting a task or class deletes its image objects, as the
storage plan does for materials.

**Tutor:**
- `llm.Message` gets optional image parts.
- When multimodal (E-2), the OpenAI and Anthropic providers send them as
  image parts (base64), on the first student turn.
- The system prompt always carries the text form.
- Images are read from MinIO when a chat turn starts, at most 10 × 5 MB.

## API

```
POST   /admin/classes/:class_id/task-images   admin   multipart file → 201 {id, url:"/task-images/<id>"}
GET    /task-images/:image_id                  admin, class owner, enrolled student → image stream
POST   /admin/classes/:class_id/tasks          admin   {title, description(HTML), due_date, agent_id} → 201
PUT    /admin/tasks/:task_id                   admin   same fields → 200
```

The old teacher routes `POST /tasks/class/:class_id` and
`PUT /tasks/:task_id` use the same cleaning and rules.

## Frontend

**New packages:**
- `ckeditor5` and `@ckeditor/ckeditor5-react`, `licenseKey: 'GPL'`.
- Loaded only in the browser (dynamic import, no server rendering).

**Editor toolbar** (only what the allowlist keeps):
- Paragraph / Heading 2–4;
- Bold, Italic;
- bulleted and numbered lists;
- Link;
- Image upload with a caption.
- No colours, tables, fonts or source editing.

**`TaskEditorDialog`** (720 px):
- **Title:** 3–120 characters, error "Enter a task title." as in the
  design.
- **Instructions for students:** CKEditor.
- **Due date (optional):** date input.
- **Tutor agent:** searchable picker.
- Footer: Cancel, and "Create task" or "Save changes". The submit button
  stays disabled until title, instructions and agent are filled.
- Closing with unsaved changes asks for confirmation.
- Used in the admin Tasks tab (New task, Edit) and on the old teacher
  page `tasks/[taskId]/edit`, which would otherwise show raw HTML in a
  textarea.

**`RichText`** (`components/tasks/RichText.tsx`):
- Parses with `DOMParser` and walks the allowlist into React elements.
- Images load as blob URLs (E-1 = A) through a `useTaskImage(id)` hook.
- **Admin table:** the excerpt shows text only, first 140 characters.
- **Student task page and teacher pages:** the instructions show in full.

**Upload adapter:**
- Checks type, size and the count of 10 before uploading.
- Shows errors inline under the editor.

## Tests

**Go (unit, race):**
- Cleaning: every allowed tag kept; scripts, styles, events, `javascript:`
  links, foreign `img` and other-class images removed.
- Image limit: 10 allowed, 11 refused.
- Empty instructions refused.
- Attach and detach on save.
- Image access per role.
- Sweep deletes only old unattached images.
- Provider payloads: OpenAI and Anthropic, with images and without.
- The system prompt's text form, with `[Image n: caption]`.

**Schema (pytest):**
- `task_images` upgrade and downgrade.
- Backfill: plain text to `<p>`, and back.

**Frontend (bun, MSW):**
- `RichText` renders allowed elements and drops the rest; it never puts
  raw HTML into the DOM.
- The dialog:
  - Save disabled until title, instructions and agent are filled;
  - create and edit;
  - unsaved-changes confirmation.
- Upload adapter: wrong type, too large, the 11th image.
- CKEditor itself is mocked in happy-dom. The real editor is covered by
  E2E.

**E2E (Playwright):**
- Steps:
  1. Admin creates a task with a heading, a list, a link and 2 images
     (one with a caption).
  2. Admin edits it and removes one image.
  3. Student opens the task and sees the formatted instructions with the
     image.
  4. Admin deletes the task.
  5. Check MinIO: no image objects left for the class.
- Temporary accounts: one admin and one student. I ask first.
- Tutor: one real multimodal chat turn only if you approve the spend
  separately. Otherwise the provider payload is checked by the Go tests.
- Evidence: `evidence/2026-12-08-task-editor/`.

## Order of work

1. Revision: `task_images` and the backfill. Schema tests.
2. Go:
   - cleaning (bluemonday);
   - image upload and serving;
   - attach and detach on save;
   - sweep;
   - tests.
3. Go: image parts in `llm.Message`, OpenAI and Anthropic payloads, the
   multimodal setting, the text form in the prompt. Tests.
4. Frontend:
   - `RichText` and `useTaskImage`;
   - the CSP `blob:` (E-1);
   - every place that shows instructions switched to `RichText`.
5. Frontend: CKEditor, `TaskEditorDialog`, New task and Edit in the
   Tasks tab, the old teacher edit page. Tests.
6. Full check, Docker build (the CKEditor bundle), E2E.

## Docs to update

- **Repo:**
  - root `CLAUDE.md`: CSP note (`blob:`), and the instructions are HTML;
  - frontend `CLAUDE.md`: `RichText` is the only way to show task HTML,
    and Critical Rule 8's "no dangerouslySetInnerHTML" still holds;
  - Go `CLAUDE.md` and `README.md`: the sanitiser, task-image routes, the
    multimodal setting;
  - `.env.be.example`.
- **Workspace:**
  - `docs/status.md`: TASK-FIELDS, T-7, T-8, TS-4, S-10, the tutor
    context;
  - `docs/roadmap.md`: WP-3 split;
  - `docs/schedule.md`: D10;
  - `docs/worklog.md`.

## Changes found while building

- **Image upload route:** `POST /classes/{class_id}/task-images` (teacher
  of the class or admin), not under `/admin/`, so the owning teacher's
  editor can use the same route. Reading is `GET /task-images/{id}`.
- **Teacher pages:** both `tasks/create` and `tasks/[taskId]/edit` use
  the same form inline. The create page had a one-line "Description
  (optional)", which the required instructions (TS-4) now refuse.
- **Agent picker:** `AgentPicker` (search plus a radio list) replaces
  `TutorAgentSelect`, which is removed. Choosing the default agent for a
  new task is not counted as a change.
- **CKEditor in a Radix modal:** balloons render inside the modal
  (`ui.overlayContainer`), since Radix keeps focus and pointer events to
  the modal. Escape closes an open balloon, not the dialog.
- **AutoLink is off:** with it, pressing Enter at the end of a link just
  inserted deleted the link's text (E2E, CKEditor 49.2). Links come from
  the toolbar.
- **GIF:** CKEditor drops a file type it is not told about without a
  word, so GIF is passed to the upload check, which refuses it with the
  PRD message.
- **Unsaved changes** are reported from the change handler: reported
  from an effect, an Escape right after typing closed the dialog without
  asking.
- **Editor styles:** Tailwind's preflight strips heading and list styles
  inside CKEditor; `globals.css` gives `.task-editor .ck-content` the
  same look as `RichText`.
- **"Powered by CKEditor"** shows under the editor: the GPL licence key
  requires it.

## Risks

- **Licence:** CKEditor 5 under GPL makes the frontend bundle GPL-bound
  when distributed (accepted in D-009).
- **Bundle size:** the editor adds roughly 1 MB of JS, loaded only when
  the modal opens.
- **Cost:** sending images with every chat turn raises token cost.
  Images are not resized in this step.
