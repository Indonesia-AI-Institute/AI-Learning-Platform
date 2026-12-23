# Frontend — AI Learning Platform

Next.js 16 (App Router) + React 19 + TypeScript frontend for an AI-tutoring
platform. Teachers run classes and their tasks; students chat with an LLM
through session-based chat tied to a task. Auth is JWT via an httpOnly
cookie — the frontend never sees or stores the token itself.

This file is project memory for whoever (human or Claude) works in this
directory. It leans heavily on lessons from real bugs found and fixed here
— follow the "Critical rules" section literally, they exist because
violating them already caused production-shaped bugs once.

## Architecture

```
src/app/(auth)/*        signed-out pages: /login, /register, /account-status,
                        /setup (public) and /set-password (needs the session)
src/app/(dashboard)/*   everything else — protected by src/proxy.ts
src/proxy.ts            route guard (Next 16 renamed "middleware" to "proxy")
src/hooks/               data-fetching + mutation hooks (TanStack Query)
src/services/            thin per-resource axios wrappers, one file per API resource
src/lib/api.ts            the shared axios instance + 401 / account-status redirect guard
src/lib/env.ts            getApiUrl() — runtime vs build-time API URL resolution
src/components/ui/       shadcn/ui primitives (Radix-based)
src/components/          feature components, grouped by domain (auth/, chat/, dashboard/, layout/)
src/types/                TypeScript types mirroring backend schemas
```

Data flow: `page.tsx` (Server or Client Component) → a hook in `src/hooks/`
(wraps `useQuery`/`useMutation`) → a service in `src/services/` (thin axios
call) → the shared `api` instance in `src/lib/api.ts` → backend, whose base
URL is resolved by `getApiUrl()`.

## Critical rules (each exists because breaking it already caused a bug)

**1. Never read `process.env.NEXT_PUBLIC_API_URL` in client-side code —
always call `getApiUrl()` (`src/lib/env.ts`).** Next.js inlines
`NEXT_PUBLIC_*` vars into the client bundle at *build time*. This image is
deliberately built without that var set (see rule 3), so any direct
reference compiles to a literal `"undefined"` baked into the shipped JS —
unfixable without a rebuild. `useChat.ts` shipped with exactly this bug
(two raw `process.env.NEXT_PUBLIC_API_URL` references), which silently
broke chat streaming in every production container. `getApiUrl()` reads
`window.__ENV__` instead, which `entrypoint.sh` writes into
`public/env-config.js` fresh at every container *start*, so the same
image works unmodified across environments.

**2. The route-guard file is `src/proxy.ts`, exporting a function named
`proxy` — not `middleware.ts` / `export function middleware`.** Next.js
16 deprecated and renamed the "middleware" convention to "proxy" (see
[migration guide](https://nextjs.org/docs/app/api-reference/file-conventions/proxy#migration-to-proxy)).
This repo actually shipped a `middleware.ts` at the wrong location
entirely (`src/frontend/middleware.ts`, sibling to `package.json`, not
`src/middleware.ts` sibling to `src/app`) for an entire session — Next
never loaded it, so **every unauthenticated visitor could reach every
protected page's shell with zero redirect**, silently, because the file
looked correct on inspection. If you ever add a second proxy-like file or
move this one, verify the fix live: build the image, curl a protected
path with no cookie, confirm a 307 to `/login`.

**3. `PORT` is runtime-only — no build-time default, no `EXPOSE` in the
Dockerfile. `HOSTNAME` is force-set to `0.0.0.0` in `entrypoint.sh`, not
left configurable.** Docker/Linux auto-populates `HOSTNAME` with the
container ID *before* any entrypoint script runs, so a
`${HOSTNAME:-0.0.0.0}` fallback pattern (which works fine for `PORT`)
silently never triggers for `HOSTNAME` — the app would bind to whatever
IP that container-ID hostname resolves to instead of all interfaces,
making it unreachable from its own healthcheck. There is no legitimate
reason to bind to anything other than all interfaces inside a container,
so this is an unconditional `export HOSTNAME=0.0.0.0`, not a fallback.

**4. Auth state lives only in the httpOnly cookie — never
`localStorage`/`sessionStorage`, never a client-side auth store holding a
token.** A `Zustand` auth store existed here with `user`/`isAuthenticated`
state and was never actually wired to anything (`setUser` was called
nowhere in the app) — dead code left over from an earlier design that was
correctly abandoned in favor of the cookie being the sole source of
truth. If you need "is this user logged in," fetch it (`useCurrentUser`,
which hits `GET /auth/me`); don't cache a boolean client-side.

**5. In `components/ui/form.tsx`-based forms, `FormControl` must wrap the
actual input element directly — never a wrapping `<div>`.** `FormControl`
uses Radix `Slot` to clone `id`/`aria-describedby`/`aria-invalid` onto its
*single child*. `LoginForm`'s password field wrapped `FormControl` around
a `<div className="relative">` (to position the show/hide-password
button), which sent those attributes to the div instead of the `<input>`
— the `<label>`'s `htmlFor` pointed at an id the real input never had,
breaking the accessible name entirely (caught by `getByLabelText` failing
in `tests/integration/LoginForm.test.tsx`). If an input needs a sibling
overlay element (an icon button, a suffix), put the wrapping `<div>`
*outside* `FormControl`, with `FormControl` wrapping only the `Input`:
```tsx
<div className="relative">
  <FormControl><Input className="pr-10" {...field} /></FormControl>
  <button className="absolute ...">...</button>
</div>
```

**6. `package.json`'s `trustedDependencies` must only list packages
actually present in `bun.lock`.** It had a stale `"msw"` entry (a leftover
from an earlier pnpm `.npmrc` config, carried over uncritically during
the pnpm→Bun migration) even though `msw` wasn't in the dependency tree
at all until this session's test suite added it for real. A stale entry
here is harmless to Bun itself but is misleading, unreviewed config —
when adding a new one, confirm the package is real via `grep <name>
bun.lock` first.

**7. Package manager is Bun, exclusively — no `pnpm-lock.yaml`,
`pnpm-workspace.yaml`, `.npmrc`, or `package-lock.json` should ever
reappear.** This project migrated from pnpm to Bun end-to-end (Dockerfile,
`entrypoint.sh`, lockfile). A `pnpm-workspace.yaml` survived the
migration completely undetected for a while — it doesn't contain the
literal string "pnpm" in its own content, so a `grep -r pnpm .` swept the
repo clean while missing it by filename alone. If auditing for
leftover-package-manager cruft, search by filename too:
`find . -iname "*pnpm*" -o -iname "*.npmrc"`.

**8. The CSP in `next.config.ts` allows `'unsafe-inline'` on `script-src`
— this is a deliberate, considered tradeoff, not an oversight.** A
nonce-based strict `script-src` was tried first; Next's App Router only
applies a request's nonce automatically if it reads it back out of the
`Content-Security-Policy` *request* header (set in `proxy.ts`, not
`next.config.ts`), and doing that correctly requires **every page to
render dynamically** — no more static prerendering — plus the mechanism
is still marked experimental. Given this app has no
`dangerouslySetInnerHTML`/`rehype-raw` anywhere (verified; task
instructions, which are HTML, are parsed into React elements by
`lib/richText.ts`, never injected), CSP here is
defense-in-depth on top of React's default escaping, not the only layer,
so the tradeoff favors keeping static generation. Revisit if Next
stabilizes nonce support without the dynamic-rendering cost.

**9. `PORT` in `.env.fe` changes what the app listens to *inside* the
container, but not `docker-compose.yml`'s host-side port mapping
(`"3000:3000"`) — the two have to be changed together, by hand.**
`docker compose`'s own `${VAR}` interpolation (used to fill in a compose
file's own placeholders) reads nothing from `env_file:` entries — those
are injected into the *container*, a separate mechanism that only
happens after Compose has already resolved the compose file itself. A
root-level `.env` file threading a single var into both sides was tried
here and then deliberately reverted (this project settled on keeping
only `.env.be`/`.env.fe`, no third orchestration-only env file) — if
`PORT` changes, update both `.env.fe` and the `ports:` line in
`docker-compose.yml` by hand.

**10. The Next.js image optimizer is off (`images: { unoptimized: true }`
in `next.config.ts`), so `/_next/image` is not served.** The app uses no
`next/image` (task, literacy and chat images are session-fetched `blob:`
URLs). The optimizer was the reachable surface of an unauthenticated RCE
(GHSA-2464-fhr4-w9xw, fixed in 16.4.1) and an SSRF, and `src/proxy.ts`
leaves `_next/image` outside the route guard; with it off, that class of
advisory cannot come back in a later version (WP-16, D-039). Turning it on
again is a security decision, not a performance tweak.

## Directory map

| Path | What's there |
|---|---|
| `src/app/(auth)/{login,register}/page.tsx` | Sign in; `/register` is the same page with the request-an-account dialog open |
| `src/app/(auth)/account-status/page.tsx` | Public: `?state=pending\|rejected\|suspended`, where a refused sign-in or a suspended session lands |
| `src/app/(auth)/set-password/page.tsx` | Signed in: replaces an admin-issued temporary password |
| `src/app/(auth)/setup/page.tsx` | Public: first-run setup, creates the first admin with the server's setup code |
| `src/app/(dashboard)/admin/users/**` | Admin only (`AdminUsersScreen`, `AdminUserDetailScreen`), the `Admin-Users` / `Admin-UserDetail` designs with the PRD's rules (D-021): All users and Waiting for approval tabs, role chips, a status filter and pagination; `SUSPENDED` reads Suspended everywhere (D-038) and must change password is a tag; Approve opens `ApproveDialog` (confirm or change the role, R-7); Add user has Generate or a typed password and a required ID; CSV has an optional `password` column. The detail is the `Admin-UserDetail` design as drawn (D-036, over D-021 point 7): label-left Account rows, a Role select that saves on change, "Approved by X, 3 Sep"; Reset password shows the temporary password inline once; Suspend / Reactivate act at once; Edit on the Account card opens `EditUserDialog` (name, email, ID with the Add user rules, A-3, WP-17); the status pill reads Active, Suspended or Must reset password; AI literacy is the test score out of 100 (General literacy "Not available yet"); recent chats open the chat review ("Open transcript"). The API's own refusals (last admin, a teacher who owns classes) show as it words them. In the users table Reactivate asks first, and Suspend of a teacher who owns classes lists them with the confirm disabled (AS-3). A taken email or ID (a 422 at `body.<field>`, `lib/accountFields.fieldErrors`) shows under its field in Add user, Edit, Register and Setup (AS-1). Pending and rejected accounts keep Approve / Reject |
| `src/app/(dashboard)/admin/settings/page.tsx` | Admin only: `AdminSettingsScreen` (one draft for both tabs, the save bar, `useLeaveGuard` asks before leaving with unsaved changes), tabs AI providers and Web search and fetch (D-035): `AIProvidersTab` (P-1..P-5, D-027): the connections table with Test, `ConnectionDialog` (520 px, the key never shown again) and `RemoveConnectionDialog` (typed confirm, blocked with the jobs named), Chat model, ICAP and Essay grader prompts with Reset to default; a connection that is not Connected cannot be chosen for a job (its status after the name, the hint "Only a connection that passed its test can serve models.", PRD flow 9, `connectionOption`); `WebToolsTab` (P-6, P-7): Web search and Web fetch cards whose fields show and hide per provider and mode, a saved key only as its mask, Test search and Test fetch on the unsaved draft. A save with an error opens the tab that has it (`errorTab`) |
| `src/lib/aiSettings.ts`, `src/hooks/useAISettings.ts` | The connection and Settings rules and messages (mirroring the API's `service/ai_settings.go`), the draft, what changed and the save body; the queries and mutations (a connection change refreshes the dashboard's unreachable count) |
| `src/lib/adminUsers.ts` | Admin wording and rules: status and role labels, the personal-email hint, the password rule (mirrors the API's), the user detail's status pill, Created line and AI literacy figure (D-036), dates in Asia/Jakarta |
| `src/app/(dashboard)/admin/agents/page.tsx` | Admin only: tutor agents, the instructions a task's AI tutor follows (`AgentsScreen scope="admin"`); a teacher is sent to `/agents` |
| `src/app/(dashboard)/agents/page.tsx` | Teachers only: `AgentsScreen scope="teacher"` (PRD T-15, D-025): Shared agents to View and Duplicate, their own Private agents to create, edit and delete through `/agents`; an admin is sent to `/admin/agents` |
| `src/components/agents/` | `AgentsScreen`, one screen for both scopes (search, cards, pagination, the form, delete and confirm dialogs). An agent a task uses cannot be deleted (PRD p.8, API 409), so the delete dialog says so |
| `src/app/(dashboard)/admin/classes/**` | Admin only: every class (owner, dates, state), its students and invitation code. There are no courses (D-001). Built from the `Admin-Classes` / `Admin-ClassDetail` designs with the PRD's behaviour (D-008): `AdminClassDetailScreen` is `ClassDetailScreen scope="admin"` behind the admin guard |
| `src/app/(dashboard)/classes/page.tsx` | Teachers and admins: `TeacherClassesScreen`, every school class (`GET /classes/school`) with Copy on all cards and Edit, Delete, Manage, Invitation only on their own (PRD T-1..T-4, D-017, D-018); students: their enrolled classes (WP-9 restyles it). "Manage class" opens `/classes/[classId]` |
| `src/app/(dashboard)/classes/[classId]/page.tsx` | The owner teacher's class detail, `ClassDetailScreen scope="teacher"` (WP-8, D-030); a student gets `StudentClassDetailScreen`; an admin is sent to `/admin/classes/[classId]`. The old `/tasks`, `/tasks/create`, `/tasks/[id]/edit` and `/classes/[id]/edit` pages only redirect (D-030 Q-4); `/tasks/[taskId]` stays the student's task page |
| `src/components/classes/` | `ClassDetailScreen` (one class detail for both scopes, the Admin- and Teacher-ClassDetail designs with the PRD's rules: header with Edit, Delete and Get Invitation Code; tabs Students, Tasks, Materials and Chats with counts; "Chats (n)" on a task opens Chats filtered to it, T-9; the PRD empty texts with their actions; a suspended student is marked Suspended; an Ended class is read only for its teacher, CLS-STATE, WP-17: Delete, New task, Edit/Delete task, Upload, Delete file and Remove student are disabled under a note, and Edit class enables only a later End date; admins keep every control), `ClassChatsTab` (PRD T-12..T-14: search by student name or ID, a searchable task picker with counts, the classifier filter, applied on Search, Reset; server paging 10/20/50), `ChatReviewDialog` (I-5..I-10: Prompts and Chats tabs, the AI classification and the teacher revision side by side, revise with a level and a 10–500 character reason, also while Pending; no per-prompt labels, D-017), `ClassesBoard` (search, state filter, cards, pagination and the class dialogs, shared by the admin and teacher Classes pages; `scope` picks `/admin/classes` or `/classes` routes), `CopyClassDialog` (teacher copy, PRD TS-2), `ClassStateBadge`. The admin copy is `ClassFormDialog` with `copyOf` (AS-5) |
| `src/app/(dashboard)/literacy/results/**` | Teachers and admins: literacy results (`TeacherLiteracyScreen`), and an attempt's answers (`LiteracyAttemptScreen`): graders and admins get Revise / Restore AI grade (`ReviseGradeDialog`); a teacher who is not a grader gets View on their own students, read only (the API's `can_revise` false: the lock note, "View only. Only graders can revise this grade.", D-037). PRD rules over the designs (D-013): no "Reviewed" status. A grader's score on an essay the AI never graded reads "No AI grade" (`aiGradeLine`). An admin gets tabs Results / Question bank / Graders (`?tab=bank\|graders`, D-026) under `LiteracyRequirement`, the P-0 switch, saved as it is switched with what the gate does now (`gateNote`, D-035): `QuestionBankTab` (search, type filter, delete with "confirm"), `QuestionDialog` (880 px, CKEditor with block quote, table and images that need alt text; the type is fixed once saved), `GradersTab` (the switch sends the whole set to `PUT /admin/literacy/graders`) |
| `src/lib/literacyBank.ts` | The question rules and messages (mirroring the API's `service/literacy_bank.go`), the request body, the bank note, the tab param, the graders filter |
| `src/app/(dashboard)/literacy-test/page.tsx` | Students: the literacy test (`StudentLiteracyTestScreen`): the gate card with the PRD message, the full-screen runner (no timer, D-015), Save and exit, the submit dialog with the blanks, the done screen; the score only once final (D-019). A held student is sent here by `DashboardLayout` (`mustTakeLiteracyTest`) and by the `literacy_test_required` 403 in `lib/api.ts`; the sidebar then shows only Literacy test (`navItemsFor(role, { literacyGate })`) |
| `src/lib/literacyTest.ts` | The student test's rules: what counts as answered, the grid note, the blank list, word count, the Dashboard tile |
| `src/lib/literacy.ts`, `src/hooks/useLiteracy.ts` | Review-status labels, totals (mirroring the API), the revision checks (0..max, reason 10–500), dates in Asia/Jakarta; the grade mutations, which refresh results, the dashboard and the admin Students tab |
| `src/app/(dashboard)/**/page.tsx` | Protected pages — classes, tasks, chat, analytics; `/enrollments/join` takes an 8-character invitation code only |
| `src/proxy.ts` | Route guard — presence-only cookie check, see Critical Rule 2; a signed-out visit goes to `/login?next=<page>` |
| `src/lib/returnTo.ts` | PRD p.35 "back to the same page": `safeNext` follows only a same-site path (not `//`, `\`, control characters, or the sign-in pages); `loginPathFor` builds the `/login?next=`; login and `/set-password` honour it |
| `src/components/layout/NoAccess.tsx`, `/no-access` | PRD p.35: "You don't have access to this page." with Go to dashboard; a wrong role's page (`useRequireAdmin`, the agents pages, and `RequireRole` / `RequireManager` / `isStudent` in `components/layout/RequireRole.tsx` around the analytics, chat history, class create, literacy test and results pages) goes to `/no-access`, rendering nothing until the role is known; a 403 on a page load (`isForbidden` in `lib/errors.ts`: a 403 with no account code, e.g. another teacher's class) renders `NoAccess` |
| `src/lib/accountFields.ts` | PRD p.4 FIELDS, mirroring the API's `utils/account_fields.go`: User ID up to 32 letters, digits and dashes, name 2–100 characters, the password rule; the zod fields of Register, Setup, Add user and Set password use them |
| `src/hooks/useAuth.ts` | login/register/logout mutations; login routes on `must_change_password` and on account-status 403s, and goes back to a safe `?next=` |
| `src/hooks/useUserAdmin.ts` | Admin account mutations (status changes, approve with a role, reset password, create user, import); each refreshes the lists, the counts, the detail and the admin dashboard |
| `src/hooks/useCurrentUser.ts` | `GET /auth/me`, cached, no refetch-on-focus (avoids 401 redirect loops) |
| `src/hooks/useChat.ts`, `src/lib/chatStream.ts` | Manual SSE streaming over raw `fetch` (not axios). Each `data:` line is one JSON event (`{"t"}`, `{"sources"}` just before `{"done"}`, `{"error"}`), so tokens keep their spaces and newlines; never trim them. A failed reply keeps the student's message and offers Retry (`POST /retry`, D-031 Q-3); Stop keeps the partial reply; a refused send gives the text back to the composer, and a 403 one (removed from the class, the task ended) locks the chat with the API's note and shows the unsent text read only (PRD p.36). `chatStream.ts` has the message limit and counter, the image checks and `normalizeMaths` (`\(…\)` to `$…$`) |
| `src/services/*.ts` | One file per backend resource, each a thin object of axios calls — no business logic lives here |
| `src/lib/api.ts` | Shared axios instance; response interceptor redirects to `/login` on 401, and on a coded 403 (`account_*`, `password_change_required`, `literacy_test_required`, see `lib/errors.ts`) to the matching page, guarded against redirect loops |
| `src/lib/roles.ts` | `managesClasses()` (teacher **or admin** gets the teacher view) and `isAdmin()` — use these, not `role === "teacher"` |
| `src/lib/env.ts` | `getApiUrl()` — see Critical Rule 1 |
| `src/lib/utils.ts` | `cn()` — clsx + tailwind-merge |
| `src/components/ui/` | shadcn/ui primitives — generally no business logic, safe to treat as a black box. Two local changes (WP-13b): `Dialog` and `ConfirmDialog` give focus back to whatever opened them (`use-return-focus.ts`), not only a Radix `Trigger`; `form.tsx`'s `FormControl` sets `aria-describedby` only to the description and error ids that are rendered (axe flags a dangling id). A hand-made hint does the same: render the hint element, hidden when empty, rather than point at nothing |
| `src/components/auth/` | `LoginScreen` (sign in + role showcase + request dialog), `LoginForm`, `RegisterForm` (the account request), `SetPasswordForm`, `SetupWizard`, `AccountStatusCard`, `AuthShell` |
| `src/components/admin/` | `AdminUsersScreen`, `AdminUserDetailScreen`, `UserActions` (per-status actions and their confirmations, used by the users table; Approve opens `ApproveDialog`), `CreateUserDialog`, `CsvImportDialog`, `TemporaryPasswordDialog`, `UserStatusBadge` (with `RolePill` and `MustChangeTag`), `AdminSettingsScreen`, `AgentFormDialog` (its `scope` picks the admin or teacher routes and note; the Web search and Web fetch switches are disabled with "Turn on … in Settings first." while `GET /agents/web-tools` says Settings has the tool off); the classes screens (`AdminClass*`, their dialogs, and `CatalogParts`: search bar, type-to-confirm). `components/classes/ClassStateBadge` shows Upcoming/Active/Ended |
| `src/components/tasks/` | `TaskEditorForm` (title, instructions in CKEditor 5 GPL, due day saved as 23:59 WIB, `AgentPicker` with Shared/Private tags and a "Manage tutor agents" link; D-009, D-012, D-025), `TaskEditorDialog` (720 px, the class detail's Tasks tab for both scopes; a save sends the task's `updated_at` as `expected_updated_at`, and a 409 shows "This task was changed by someone else." with Reload, keeping the user's text until they choose, PRD p.35); `InstructionsEditor` is the CKEditor itself, loaded with `next/dynamic` `ssr: false`, its balloons rendered inside the modal (`ui.overlayContainer`); `RichText` shows instructions to everyone; `TaskChatActions` (`TaskStatusChip` and Start / Continue / View chat / Complete task) and `CompleteTaskDialog` on the student's class and task pages (D-024) |
| `src/lib/taskStatus.ts`, `src/hooks/useTaskChat.ts` | A student's task status: labels, chip variants, which action shows, when Complete is allowed, the confirm text; `useOpenChat` (one chat per task, `POST /chat/sessions` returns the existing one) and `useCompleteTask`, which refresh the task lists and the chat |
| `src/lib/richText.ts`, `src/hooks/useTaskImage.ts` | The instructions allowlist (mirrors the API's), text form for excerpts and search, image-src mapping (blob: in the editor, `/task-images/<id>` stored); images are fetched with the session and shown as `blob:` URLs (the CSP allows `img-src blob:`). The `literacy` variant (`RichText variant="literacy"`, `useLiteracyImage`) is a question's text: also block quotes and tables, images as `/literacy-images/<id>` |
| `src/lib/catalog.ts`, `src/hooks/useCatalog.ts` | Class screen helpers (upload staging that mirrors the API's checks, class dates as plain `YYYY-MM-DD` days, today in Asia/Jakarta, invitation-code normalising, search) and their mutations, which refresh every catalog list; `detailRoutes(scope)` picks `catalogService` (admin) or `ownClassService` (teacher) |
| `src/lib/icap.ts`, `src/hooks/useIcap.ts` | ICAP names and PRD colours (p.25), the status tone, the classifier filter, the revision rules and messages (mirroring the API's `service/chat_review.go`); the Chats list (kept while paging), the review and the revise mutation. Students never see ICAP |
| `src/lib/agents.ts` | Tutor-agent prompt preview (mirrors the Go API's `AssemblePrompt`), search and labels, and the per-scope rules: `agentActions` (what a card offers), `deleteBlocker`, `visibilityNote` |
| `src/components/chat/` | `ChatInput` (counter from 3,600, Send off over 4,000, Attach when the session's `accepts_images`, waits while offline and sends on the browser's `online` event), `ChatMessage`, `ChatSources` (a reply's web sources, http(s) only, new tab with `noopener noreferrer`; also in `ChatReviewDialog`), `ChatImages` (`useChatImage`: `/chat-images/<id>` as blob: URLs), `StreamingMessage`, `ChatTaskPanel` (S-10: beside the chat from `lg` up; below `lg` the rail opens it over the chat, Escape or Hide closes it and focus goes back to the rail, WP-17) |
| `src/components/dashboard/` | `AdminDashboard` (one `GET /admin/dashboard`, exactly the design (D-034): the cards Users ("n approved, n pending"), Active classes ("This term"), Literacy attempts ("In the last 7 days") and Average score ("Best score per student", "—" with none), and the Pending registrations and Recent literacy attempts panels; the API's activity, ICAP mix and Needs attention are not shown), `StudentDashboard` (one `GET /student/dashboard`: tiles, Upcoming tasks, Recent chats; D-019), `TeacherDashboard` (one `GET /teacher/dashboard`: tiles, My classes, Recent student chats), `DashboardPanel` (the list card all three use), `StatCard` |
| `src/components/layout/` | `DashboardLayout`, `Navbar`, `Sidebar`; the menus are in `navItems.ts` (teacher: Dashboard, Tutor agents, Literacy test, Classes, D-025; `/tasks` and `/analytics` stay reachable by URL only) |
| `entrypoint.sh` | Generates `public/env-config.js` from runtime env, then `exec bun server.js` |
| `tests/` | Bun test suite — `unit/` and `integration/`, see "Testing" below |

## Running locally

```bash
cd src/frontend
bun install

# Configure environment (from the repo root)
cd ../..
cp .env.fe.example .env.fe
# edit .env.fe — NEXT_PUBLIC_API_URL should point at your running backend

cd src/frontend
bun run dev
```

The app is now at `http://localhost:3000`. See the repo root `README.md`
for running the full stack (frontend + backend + Postgres) via Docker
Compose instead.

## Testing

```bash
cd src/frontend
bun test              # everything
bun run test:unit     # tests/unit/ only
bun run test:integration  # tests/integration/ only
bun test --watch
```

No database, no Docker container needed for any of it — `tests/unit/`
tests pure logic and hooks with no network calls (except the
security-critical `src/proxy.ts` route guard, tested directly against
real `NextRequest` objects); `tests/integration/` renders real components
with React Testing Library and mocks the network boundary with
[MSW](https://mswjs.io) rather than mocking service modules — this
verifies hook → service → axios → (mocked) HTTP actually wires up
correctly, not just that a mocked function got called.

**Unit tests are table-driven:** a `cases` array of named rows looped with
`for (const c of cases) it(c.name, ...)` (or `it.each`), not one
hand-written `it` per scenario. A test of shared module state (the
redirect guard in `api.test.ts`) sets that state up in each case rather
than relying on the order the cases run in. MSW screen flows in
`tests/integration/` may stay scenario-style.

**Test infrastructure, if you're touching it:**
- `bunfig.toml`'s `[test] preload` lists three files, **in this exact
  order**: `tests/dom.setup.ts` (registers happy-dom's global
  `window`/`document` — must import nothing else, see its own comment for
  why), `tests/setup.ts` (jest-dom matchers + RTL `afterEach(cleanup)`),
  `tests/msw.setup.ts` (the MSW server lifecycle). Reordering the first
  two breaks every component test (`@testing-library/dom`'s `screen`
  binds to `document` at *its own* module-load time, which ES import
  hoisting would put before a same-file `GlobalRegistrator.register()`
  call).
- MSW's `server` (`tests/mocks/server.ts`) is a **shared singleton** —
  its `listen()`/`close()` lifecycle is registered exactly once, globally,
  in `tests/msw.setup.ts`. Do not add a per-file
  `beforeAll(() => server.listen())` in an integration test — that
  actually happened here once, and running the suite one file at a time
  (each file's own `beforeAll`/`afterAll` closing and reopening the same
  singleton) passed, while running the *whole* suite together produced
  `ECONNREFUSED` failures, because one file's `afterAll(close)` could fire
  while another file's tests were still relying on the server being open.
  Always verify test changes against the full `bun test`, not just the
  file you touched.
- Mocking a third-party module (e.g. `next/navigation`'s `useRouter`)
  needs `mock.module("next/navigation", () => ({...}))` called *before* a
  **dynamic** `await import(...)` of the component/hook under test — a
  static top-of-file `import` is hoisted above the `mock.module` call
  and resolves the real module first. Every test file that needs a
  router mock in this suite follows this pattern; copy it rather than
  using a static import.
- A `mock.module(...)` stub can leak into **other test files** of the
  same run: several integration tests stub `@/components/layout/Sidebar`
  with `() => null`, and `Sidebar.test.tsx` then rendered that stub
  instead of the real Sidebar, but only on Linux (CI failed, macOS passed
  with the same Bun 1.4.2 and file order; reproduced in
  `oven/bun:1.4.2-alpine`). Don't render-test a module another file
  stubs: test its logic from a separate module instead (the menus are in
  `components/layout/navItems.ts`, tested in `tests/unit/`). To check a
  test-order problem, run the suite in that Linux image, not only on a Mac.
- `NextRequest`'s constructor `headers: { cookie: "..." }` option
  silently doesn't work once `tests/dom.setup.ts` has registered
  happy-dom's global `Headers` polyfill (it shadows the platform's own,
  which `next/server` expects) — set cookies via
  `request.cookies.set(name, value)` after construction instead (see
  `tests/unit/proxy.test.ts`).
- Radix `Select`/`SelectItem` renders its item text **twice** (a hidden
  measurement copy plus the real, interactive option) — happy-dom doesn't
  compute layout well enough for jest-dom's visibility checks to filter
  the hidden one out, so a bare `getByText("Teacher")` throws "found
  multiple elements." Query `getByRole("option", { name: "Teacher" })`
  instead — it correctly resolves to only the real one.
- Asserting the exact rendered text of a client-side zod validation error
  (`FormMessage`'s content) was flaky in this specific React 19 +
  react-hook-form 7 + `@hookform/resolvers` 5 + zod 4 + happy-dom
  combination for reasons not fully root-caused — `handleSubmit` reliably
  blocked submission (verified independently), but the `FormMessage`
  component sometimes didn't re-render to show it in this harness. The
  existing form tests assert the *functional* outcome (no API call made)
  for this reason. If you get a clean repro of the exact trigger, it's
  worth revisiting — but don't spend unbounded time on it; assert
  function over form text where this shows up again.

## Docker

- `Dockerfile` is a 3-stage Bun build (`oven/bun:1.4.2-alpine`, pinned
  exact patch, not the floating `1-alpine` tag) — `bun install
  --frozen-lockfile`, `bun run build`, then a minimal runner stage
  copying only `.next/standalone`, `.next/static`, and `public/`.
- `entrypoint.sh` generates `public/env-config.js` from the container's
  runtime env, then `exec bun server.js` (Next's standalone server runs
  fine directly under Bun — verified live, not just built).
- No `EXPOSE`, no build-time `PORT`/`HOSTNAME` — see Critical Rules 1 and 3.
- `HEALTHCHECK` curls `http://localhost:${PORT:-3000}/`.
- Root `docker-compose.yml` builds this image locally (dev). Root
  `docker-compose.prod.yml` pulls the prebuilt
  `ghcr.io/indonesia-ai-institute/ai-learning-platform-frontend:${IMAGE_TAG:-latest}`
  image — see Critical Rule 9 for how host port mapping is wired there.

## Known, deliberately deferred gaps

Don't "fix" these without a product decision — they were evaluated and
explicitly left as-is:

- **No middleware/proxy-level JWT *validation*, only presence.**
  `src/proxy.ts` checks that an `access_token` cookie exists, not that
  it's a currently-valid, unexpired JWT — it structurally can't do more,
  since the signing secret is backend-only and must never reach the
  Edge/Node runtime this file executes in. The backend's own auth checks
  (`middleware.Auth.Require` in `src/backend-go`) remain the actual
  authorization boundary; this file only avoids showing a protected
  page's shell to a visitor with no session at all.
- **CSP `connect-src` is `*`**, not scoped to the API's real origin —
  `NEXT_PUBLIC_API_URL` is resolved at container runtime (Critical Rule
  1), so it isn't known at the `next.config.ts` build-time when the CSP
  header is assembled. A per-deployment fix (baking the real API origin
  into `connect-src` via `entrypoint.sh` rewriting a placeholder, similar
  to how `env-config.js` is generated) is possible but wasn't judged
  worth the added moving part yet.

## Conventions

- Commit messages follow Angular/conventional-commit style
  (`feat|fix|perf|refactor|docs|style|test|chore|ci|build|revert: ...`).
- No comments that just restate the next line. A comment earns its place
  by explaining a non-obvious *why* — a library quirk, a workaround for a
  specific bug, a tradeoff that isn't obvious from the code alone. Several
  comments in this codebase (`src/lib/env.ts`, `src/proxy.ts`,
  `entrypoint.sh`) are exactly that; match that bar, not decorative
  section banners.
- Services (`src/services/*.ts`) stay thin — one async function per
  endpoint, no business logic, no error handling beyond what axios/the
  interceptor already does. Business logic belongs in a hook or the
  backend, not here.

<!-- BEGIN:nextjs-agent-rules -->

# This is NOT the Next.js you know

This version has breaking changes — APIs, conventions, and file structure may all differ from your training data. Read the relevant guide in `node_modules/next/dist/docs/` (resolved from this file's directory; in monorepos the `next` package may not be visible from the repo root) before writing any code. Heed deprecation notices.

This block is written and re-added by `next dev` — verify at `node_modules/next/dist/server/lib/generate-agent-files.js`. Removing it from a diff only re-creates the uncommitted change; committing it with your work keeps the tree clean.

<!-- END:nextjs-agent-rules -->
