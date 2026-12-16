# WP-9: Student screens and tutor chat behaviour — design and plan

**Date:** 2026-12-16
**Status:** approved 2026-12-16 (D-031: Q-1..Q-5 = A); built 2026-12-16, E2E 24/24 `evidence/2026-12-16-wp9-student-chat/`. As built: Retry is offered after a failed reply, not after Stop (Stop keeps the partial reply); the student Materials pager uses the class page's 5/10/20 sizes.
**WP:** WP-9 (`/Users/Project/IAII/docs/roadmap.md`, schedule day E9, pulled forward)
**Sources:**
- PRD pages: p.23 (S-3..S-8 class page), p.24 (S-9..S-12 chat page,
  SS-1..SS-5), p.24–25 (Tutor chat behaviour table), p.34 (empty states,
  errors), p.35 (edge cases).
- Design prototypes: `Student-ClassDetail` and `Tutor-Chat` (canvas "AI
  Learning Platform Redesign"), used for the 2026-12-14 design alignment.
  The Materials tab reuses the class Materials table's layout (admin and
  teacher, v2.0.0 and v3.3.0), without Upload or Delete.
- Decisions: D-031 (this plan's Q-1..Q-5, all A), D-001 (class-centric), D-003 (ICAP per whole chat), D-009 and
  D-012 (task instructions, images to the tutor only when multimodal),
  D-010 (files in object storage), D-019 (student Dashboard), D-024 (one
  chat per task, Complete task, read-only), D-027 (Chat model in Settings,
  "Accepts images"), D-028 (ICAP classifier gets long chats in chunks).

## What exists (v3.3.0)

PRD check done inline against `prd.txt` and the code on `main` (no
`prd-analyst` agent in this session).

| Area | State on `main` | Gap |
|---|---|---|
| My classes (S-3), Join (S-2, SS-1 bad code) | Done | — |
| Tasks tab, actions, Complete (S-4..S-6, SS-2..SS-4) | Done | Upcoming class: Start chat is enabled and the API answers 403 "Chats open on …" only after the click. PRD SS-1: disabled with the note **"Chats open on <start date>"** |
| Materials tab (S-7, SS-5) | Not built: `StudentClassDetailScreen` has no tab; `MaterialService.List` and `Open` allow only the class's managers (`User.Manages`) | Route access for enrolled students, the tab |
| My chats (S-8) | Task, Last active, View chat | **Prompts** column: no count in `GET /chat/sessions/my` |
| Chat page (S-9..S-11) | Header, back link, task panel, composer, read-only note, disclaimer; `MarkdownContent` already renders GFM, KaTeX maths and `CodeBlock` with Copy | See the stream bug below; task panel never refetches while the page is open |
| 4,000 characters | Parser allows 8,000 (`requests.go`), composer has no limit | Both ends to 4,000 |
| Stream | `sse.write` sends each token raw after `data: `; the client `trim()`s every token and reads only lines that start with `data: ` | **Bug:** spaces at token edges and every token line after a newline are lost while streaming, so lists, code blocks and `$$` maths break until the history refetch replaces the text. A mid-stream provider failure drops the connection with no message |
| Failures, Retry | Generic "Failed to send message. Please try again.", no Retry; the user message is removed from the list on 403 only | PRD text **"The tutor could not reply. Try again."** with a **Retry** button; the student's message kept |
| Timeout | `DEFAULT_TIMEOUT=60` s, used for the stream idle timeout | PRD: provider error or timeout **30 s** |
| Offline | Nothing | PRD: message stays in the composer, **"You are offline"** banner, Send retries when back online |
| History | `GET /chat/sessions/:id/history` returns the last 50 messages (`historyLimit`) | SS-3: Continue chat opens the **full** history |
| Images from students | Not built (text only) | PRD: allowed only when the chat model accepts images; PNG or JPG up to 5 MB |
| Removed mid-chat, task ended mid-chat | Done in the API (`CanSend` → `ChatOpen` on every message, 403 with the note; the page locks via `onLocked`) | E2E only |
| Task edited mid-chat | Next reply uses the new instructions (prompt built per message) | The task panel does not refresh (PRD: "the task panel refreshes") |
| Very long chats | `trimContext` drops the oldest turns past 10,000 estimated tokens | PRD: oldest turns are **summarised** for the tutor. The classifier half (chunks) is done (D-028) |

Found while checking, not in the PRD tables but against Go rule 4:
`POST /chat/sessions/:id/stream` still reads a client `system_prompt`
and puts it in the context as a second system message; the web app never
sends it. `POST /chat/direct/stream` and `/chat/direct/generate` let any
signed-in user call the tutor model with no task, class or limit; the
web app does not call them either (Q-5).

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| S-4..S-6 | Rows, chips, actions, Complete | Exists; unchanged | — |
| SS-1 | Upcoming class: tasks show with Start chat disabled and "Chats open on <start date>" | Start chat disabled with the note, date as "Mon 4 Jan" (the API's format) | — |
| S-7 | Materials: search by file name; Type, File, Size, Added by, Added, download; read-only; paginated | New tab with that table, search, 10/20/50 pager; `GET /classes/:id/materials` and `GET /materials/:id/download` open to enrolled students | — |
| SS-5 | Lists all class files with search; Download saves the original file | Same download route (original name, `Content-Disposition`) | — |
| S-8 | My chats: Task, **Prompts**, Last active, View chat | `prompts_count` (the student's own messages) on each chat in `GET /chat/sessions/my`; new column | Q-4 |
| S-9 | Message list with code blocks; Enter sends, Shift+Enter new line | Exists in `MarkdownContent`; made correct while streaming by the stream fix | — |
| S-10 | Task info panel | Exists; refetches after each tutor reply and on focus | — |
| S-11 | No materials in the chat page | Unchanged | — |
| S-12 | Tutor guides, follows its agent | Unchanged; the client system prompt removed so only the agent's prompt steers it | Q-5 |
| CHAT Message length | Up to 4,000 characters | Parser `MaxLen: 4000` with the PRD message; composer counter from 3,600, Send disabled over 4,000 | — |
| CHAT Images | Only when the chat model is multimodal; PNG or JPG up to 5 MB | Attach button shown only when "Accepts images" is on; image stored in MinIO, shown in the bubble, sent to the tutor with the message | Q-1 |
| CHAT Formatting | Markdown, lists, bold, inline code, code blocks with Copy, maths | Exists; `\(…\)` and `\[…\]` normalised to `$…$` and `$$…$$` before rendering (models use both) | — |
| CHAT Streaming | Word by word; Stop ends a reply early | Exists; Stop keeps the partial reply on screen (it is stored as aborted) | — |
| CHAT Failures | "The tutor could not reply. Try again." with Retry; message kept | That text, a Retry button; Retry asks for a new reply to the stored message | Q-3 |
| CHAT Read-only | History without composer, note | Exists | — |
| CHAT Disclaimer | Text under the composer | Exists | — |
| ERR Offline | Message stays; "You are offline" banner; Send retries when back online | `navigator.onLine` + `online`/`offline` events; the unsent text stays; a send made offline is queued and sent once on `online` | — |
| ERR Timeout | Provider error or timeout (30 s) | No first token within 30 s, or 30 s idle mid-stream → the failure text with Retry | — |
| SS-3 | Full history, scrolled to the latest | History route returns every message of the chat; the page scrolls to the end | — |
| EDGE removed / task ended mid-chat | Next message refused with an explanation | Exists in the API; covered in the E2E | — |
| EDGE task edited mid-chat | Next reply uses the new instructions; the task panel refreshes | Panel refetch | — |
| EDGE very long chats | Oldest turns summarised for the tutor | Summary of the dropped turns, stored and reused | Q-2 |

**Out of scope here** (with the WP that takes it):
- Chat analytics events (`chat_started`, `message_sent`, …): WP-11.
- Web search and fetch for the tutor: WP-5b.
- The student Dashboard (D-019): done in v3.2.0; unchanged.
- U-1..U-9, EMPTY, ERR beyond the chat page: WP-13.

## Decisions needed from the user

**Q-1. Student images in chat (PRD CHAT, "Images from students").**
- **A. (recommended)** Build it in WP-9: an attach button (PNG or JPG, at
  most 5 MB, up to 3 per message) shown only when the Chat model's
  "Accepts images" is on; images go to MinIO under the chat, appear in
  the student's bubble, and are sent to the tutor with that message. ICAP
  and the teacher's review get the text with "[Image]" in its place and
  the image shown in the review modal. Adds a table, two routes and a
  storage registration (class delete, copy does not copy chats).
- B. Split it into its own slice after the rest of WP-9 (the PRD row stays
  Partial until then).

**Q-2. Very long chats (PRD edge case: "oldest turns are summarised").**
- **A. (recommended)** When the context passes the budget, the turns that
  no longer fit are summarised by one call to the Chat model (a fixed
  system instruction: keep the task, the student's reasoning and what
  the tutor already gave away), stored on the chat with the last message
  index it covers, and reused; a new summary only when more turns fall
  out. The tutor gets: agent prompt, then "Earlier in this chat: …",
  then the recent turns. One extra provider call per overflow, rare at
  12,000 tokens.
- B. Keep dropping the oldest turns (today) and record it as a departure
  from the PRD.

**Q-3. What Retry sends.**
- **A. (recommended)** Retry asks for a new reply to the message already
  stored (no second copy of it): `POST /chat/sessions/:id/retry`,
  allowed only when the chat's last message is the student's or an
  aborted reply. The failed reply stays out of the context (aborted).
- B. Retry sends the same text again as a new message (simpler, but the
  chat, the Prompts count and ICAP then see it twice).

**Q-4. What "Prompts" counts (S-8).**
- **A. (recommended)** The student's own messages in the chat (the same
  unit the ICAP chunk weighting uses, D-028).
- B. Every message, student and tutor.

**Q-5. Session-less tutor routes and the client system prompt.**
- **A. (recommended)** Remove `POST /chat/direct/stream`,
  `POST /chat/direct/generate`, and the `system_prompt` field of the
  session stream. The web app uses none of them; they let a signed-in
  user reach the model outside a task, or add a system message next to
  the agent's (Go rule 4). A `system_prompt` still sent is ignored, not
  refused, so an old client does not break.
- B. Keep them (record why).

## Data

One Alembic revision in `src/backend` (after `f3c9a2d8e4b1`):

- Q-1 = A: `chat_message_images` (`id` uuid PK, `message_id` FK
  `chat_history` ON DELETE CASCADE, nullable until sent, `session_id` FK
  `chat_sessions` ON DELETE CASCADE, `object_key` text unique,
  `content_type` (`image/png`, `image/jpeg`), `size_bytes` int ≤ 5 MB,
  `created_at`); index on `message_id`. Object key
  `chat-images/<class_id>/<session_id>/<id>`.
- Q-2 = A: `chat_sessions.context_summary` text NULL,
  `context_summary_until` int NULL (the last `message_index` it covers),
  `context_summary_at` timestamptz NULL.
- No backfill. Downgrade drops the table and the three columns (objects
  are left to the hourly sweep, which removes unattached chat images
  older than a day, as for task images).

`model/entities.go` and `utils.SchemaRevision` change with it (Go rule 2).

## Rules

- **Materials for students.** `MaterialService.List` and `Open` accept a
  user who manages the class **or** is enrolled in it (any class state:
  ended classes keep their files readable). Upload and Delete stay
  managers only. A non-enrolled student gets 403 "You are not enrolled in
  this class." Response carries `added_by` name only (no email).
- **Prompts count:** `GET /chat/sessions/my` gains `prompts_count` per chat
  (student messages, completed status), one grouped query.
- **Message length:** 1..4,000 characters after trim; error detail "Messages
  can be up to 4,000 characters." (422, pydantic shape).
- **Stream format:** each event is `data: {"t":"<token>"}` (JSON, so
  newlines and spaces survive), then `data: {"done":true,"message_id":…}`;
  a failure after the first token sends `data: {"error":"The tutor could
  not reply. Try again."}` and ends the stream, instead of dropping the
  connection. Before the first token, failures stay HTTP errors (502 with
  the same text; 403 notes unchanged).
- **Timeout:** the tutor's stream fails with that text if the first token
  takes over 30 s or a gap between tokens passes 30 s (a constant, the PRD
  value). `DEFAULT_TIMEOUT` keeps bounding the ICAP and essay jobs.
- **Retry (Q-3 = A):** only the chat's student; same `CanSend` checks
  (locked, ended, removed → 403 with the note); 409 "There is nothing to
  retry." when the last message is a completed tutor reply. Builds the
  context the same way and streams like a send.
- **History:** the student's own chat and the teacher's history routes
  return every message, in order (the 50 cap goes; a chat is bounded by
  the task, and the review modal already loads whole chats).
- **Images (Q-1 = A):** `POST /chat/sessions/:id/images` (multipart, one
  file) → `{id, url}`; checks `CanSend`, the Chat model's "Accepts images"
  (else 400 "This tutor does not accept images."), type by sniffing
  (PNG or JPG) and size ("Images must be 5 MB or smaller."). A send names
  up to 3 image IDs of this chat that are not yet attached.
  `GET /chat-images/:id` for the chat's student, the class's managers and
  admins. Class delete collects their keys (`ClassService.AddFiles`, Go
  rule 9); class copy does not copy chats.
- **Summary (Q-2 = A):** built in the API request before the stream opens
  (only when needed), with the Chat model; a failure to summarise falls
  back to dropping the oldest turns and is logged, never blocks the reply.
- **Q-5 = A:** the two direct routes and their handlers, service methods
  and route-table rows removed; `routes_test.go` updated.

## API

```
GET    /classes/:class_id/materials        manager | enrolled student   → [{id, file_name, content_type, size_bytes, added_by, created_at}]
GET    /materials/:material_id/download    manager | enrolled student   → file
GET    /chat/sessions/my                   student                      → [... + prompts_count]
POST   /chat/sessions/:session_id/stream   chat's student   {messages:[{role,content}], image_ids?:[uuid]} → SSE (JSON events)
POST   /chat/sessions/:session_id/retry    chat's student                → SSE (JSON events)
GET    /chat/sessions/:session_id/history  chat's student               → all messages (+ images[] per message)
POST   /chat/sessions/:session_id/images   chat's student   multipart    → {id, url}           (Q-1 = A)
GET    /chat-images/:image_id              student | manager | admin     → image               (Q-1 = A)
DELETE /chat/direct/stream, /chat/direct/generate                        (removed, Q-5 = A)
```

## Frontend

- **Class page** (`StudentClassDetailScreen`): three tabs Tasks,
  Materials, My chats, each with its count (PRD p.23).
  - Tasks: in an Upcoming class, Start chat disabled with "Chats open on
    Mon 4 Jan" beside it (SS-1).
  - Materials: search by file name, table Type (icon + extension), File,
    Size, Added by, Added ("Mon 12 Oct"), Download; 10/20/50 pager.
    Empty "No files yet." (no action for a student); search with no
    match "No files match your search." with Reset (PRD p.34).
  - My chats: Prompts column between Task and Last active.
- **Chat page:**
  - `useChat` reads the JSON events (no trim); on an `error` event or a
    502 keeps the student's message and shows the failure alert with
    **Retry**; Stop keeps the partial reply.
  - Composer: counter "3,812 / 4,000" from 3,600, Send disabled above
    4,000; offline banner "You are offline" (top of the message list), the
    text stays in the box, a send while offline waits and goes once when
    back online.
  - `MarkdownContent`: normalise `\(…\)` / `\[…\]` maths delimiters.
  - Task panel: refetch the task after each reply and on window focus.
  - Images (Q-1 = A): attach button with the composer when the session
    says images are accepted (`accepts_images` on the session detail);
    thumbnails with remove before sending; image grid in the student
    bubble; errors inline under the composer.
  - Full history; scroll to the latest message on open.
- **Teacher review modal:** student images shown in the Chats tab of
  `ChatReviewDialog` (Q-1 = A).

## Tests

- **Go (table-driven, rule 13):** `TestMaterialAccess` (manager, enrolled,
  not enrolled, ended class, upload/delete refused to students);
  `TestMyChatsPromptsCount`; `TestChatMessageLength` (4,000 ok, 4,001
  refused with the PRD text); `TestSSEEvents` (newline and leading space
  survive, done event, error after the first token);
  `TestStreamTimeout` (no first token in 30 s, idle gap) with a fake
  clock/provider; `TestRetry` (after an aborted reply, after a 502,
  nothing to retry 409, locked 403, no duplicate user row);
  `TestHistoryReturnsAll`; `TestSystemPromptIgnored`, direct routes gone
  (`routes_test.go`); Q-2: `TestContextSummary` (made once, reused,
  remade when more turns drop, failure falls back to trimming); Q-1:
  `TestChatImages` (type sniffing, 5 MB, model without images 400, max 3,
  other chat's image refused, sent to the provider as image parts, ICAP
  text has "[Image]", class delete collects the keys). Race detector on.
- **Schema:** pytest for the revision (upgrade, downgrade, cascade).
- **Frontend:** `useChat` (JSON events, error event keeps the message,
  Retry, Stop keeps partial, offline queue), `ChatInput` (counter,
  4,000 limit, offline banner), `MarkdownContent` (delimiter
  normalisation), `StudentClassDetailScreen` (Materials tab states,
  Upcoming note, Prompts column), images (Q-1).
- **E2E (Playwright),** `evidence/2026-12-<day>-wp9-student-chat/`, needs
  approval (rule 5): accounts `e2e-wp9-{teacher,student}` and a small
  number of real tutor replies on the free model (about 6; one summary
  call only if Q-2's case is forced with a lowered budget, else unit
  tests only):
  1. Teacher makes an Upcoming class with a task and uploads two files;
     the student joins: Start chat disabled with "Chats open on …";
     Materials lists both, search, download byte-for-byte.
  2. Class made Active (dates moved): Start chat; a message asking for a
     list, code and a formula; the streamed reply shows the list, a code
     block with Copy and rendered maths **before** any reload.
  3. 4,001 characters: Send disabled, counter shown.
  4. Offline (`context.setOffline`): banner, text kept, sent after going
     online.
  5. Provider failure (Chat model pointed at a bad model through Admin
     Settings for one send): failure text and Retry; model restored;
     Retry gets a reply; one copy of the student's message.
  6. Teacher edits the task's instructions; the panel shows them after
     the next reply.
  7. Image (Q-1 = A, Chat model with "Accepts images" on): attach a PNG,
     sent, shown; a 6 MB file refused with the PRD text.
  8. Teacher removes the student mid-chat: next send refused with the
     note, composer locked.
  9. My chats shows the Prompts count. Accounts deleted, `left_over = 0`.

## Order of work

1. Revision (images table and summary columns, per Q-1/Q-2), models,
   `SchemaRevision`.
2. Go: materials access; `prompts_count`; 4,000 limit; JSON SSE events
   with the error event; 30 s timeout; full history; Retry route; Q-5
   removals. Tests green.
3. Frontend: class page Materials tab, Upcoming note, Prompts column;
   `useChat` events, failure and Retry, Stop, offline; composer limit;
   maths delimiters; panel refetch; full history scroll. Tests green.
4. Q-2: context summary. Tests green.
5. Q-1: chat images end to end (API, storage registration, composer,
   bubble, review modal, ICAP text).
6. Repo checks (`full-stack-check`), dev stack rebuilt and migrated, E2E
   after the user approves accounts and calls, `/log-work`.

## Docs to update

- Repo: root `CLAUDE.md` (Known gaps: student images), Go `CLAUDE.md`
  (rule 9 chat images, rule 4 no client prompt, rule 8 materials for
  students), Go README route table, frontend `CLAUDE.md` (chat stream
  format).
- Workspace: `docs/status.md` rows S-7, S-8, S-9..S-11, SS-1..SS-5, CHAT,
  EDGE, ERR (chat part); `docs/roadmap.md` WP-9; `docs/schedule.md` E9;
  `docs/worklog.md`; `docs/decisions.md` D-031 with the answers.
