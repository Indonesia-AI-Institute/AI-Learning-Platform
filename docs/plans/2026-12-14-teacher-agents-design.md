# WP-8 (slice): Teacher sidebar and teacher Tutor agents — design and plan

**Date:** 2026-12-14
**Status:** approved 2026-12-14 (D-025: Q-1 sidebar, Q-2 = A, Q-3 = A)
**WP:** WP-8 (`/Users/Project/IAII/docs/roadmap.md`), pulled forward from E8
**Sources:**
- PRD pages: 5–8 (roles, the Tutor agent data and field rules), 18 (AS-4), 20–22 (T-8, T-15), 34–35 (empty states, errors), edge cases ("a tutor agent edited mid-term")
- Design prototypes (layout only): `Teacher-Agents.dc.html` (2026-12-09); the teacher sidebar in `Teacher-Dashboard`, `Teacher-Literacy*`, `Teacher-Classes`, `Teacher-ClassDetail`
- Decisions: D-014 Q-1 (teacher sidebar, replaced by D-025 Q-1), D-021 (the admin agents screen), D-022
- Parent plan: `docs/plans/2026-12-11-teacher-screens-design.md` (draft). This slice takes its T-15, AS-4 tags and Q-2 (sidebar) and Q-3 (duplicate); the class detail, Q-1 and Q-4 stay there for E8.

## Why now

On 2026-12-14 the user asked why the teacher sidebar still shows Tasks and
Analytics, unlike the designs, and chose "follow the design fully now":
Dashboard, Tutor agents, Literacy test, Classes. Tutor agents needs a
teacher page, which needs T-15 (teachers create, edit and delete Private
agents). Today only an admin can write agents; a teacher can only read the
usable list (`GET /agents`).

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| T-15 | Create, edit and delete Private agents, visible only to the teacher who made them | `POST/PUT/DELETE /agents...` for teachers; a teacher's agent is always Private (`is_shared = false`, `owner_id` = the teacher); only its owner sees it in lists and pickers | — |
| Data p.8 | Visibility: Shared (Admin) or Private (teacher) | A teacher cannot make an agent Shared; the admin routes are unchanged | — |
| Data p.8 | Instructions required; placeholders `{class_name}`, `{task_title}`, `{task_instructions}` | The same `AgentInput` validation and `AssemblePrompt` preview as the admin form | — |
| Data p.8 | Deleting is blocked while any task uses the agent | The existing `409` "This agent is used by n tasks. Give those tasks another agent first." | — |
| Data p.8 | Name unique within its visibility | **Not enforced today, for admins either.** Out of scope here (see below) | — |
| AS-4 | Shared agents appear in every teacher's picker, labelled Shared | The teacher page lists Shared agents read-only (View) with the Shared tag; the task editor's picker tags each agent Shared or Private | — |
| T-8 | Picker: Shared agents plus the teacher's Private ones | Exists (`ListUsable`); adds the tags | — |
| Edge | A tutor agent edited mid-term: new behaviour for future replies only | Already true (the prompt is assembled per reply) | — |
| Sidebar | The PRD names the teacher sections (Classes, class tabs, Tutor agents); the designs give the order | Dashboard, Tutor agents, Literacy test, Classes | D-025 Q-1 |

**Out of scope here:**
- Teacher class detail, Chats tab, old pages `/tasks*` (parent plan, E8; WP-6 for Chats).
- Name uniqueness within a visibility (PRD p.8), for admins and teachers: a
  small rule and a migration-free check, but it changes admin behaviour too.
  Recorded as a gap in `docs/status.md`; take it with E8 or WP-13.
- Web search and fetch switches (WP-5b).

## Decisions

**Q-1. Teacher sidebar — DECIDED 2026-12-14 (user: "Ikuti desain penuh sekarang").**
Dashboard, Tutor agents, Literacy test, Classes. Tasks and Analytics leave
the menu but stay reachable by URL: tasks through Classes → Manage class
(create, view, edit), Analytics at `/analytics` until the Chats tab
(WP-6, E5–E6). Replaces D-014 Q-1 and the parent plan's Q-2.

**Q-2. Duplicate on the teacher page** (the parent plan's Q-3) — DECIDED: A. The design
shows it; the PRD names only create, edit and delete.
- **A (recommended):** a teacher can duplicate any agent they can see
  (Shared, or their own) into a new Private agent of their own named
  "<name> (copy)" (the admin rule, made Private). The easy way to tailor a
  Shared agent.
- B: leave Duplicate out for teachers.

**Q-3. What a teacher sees of a Shared agent** — DECIDED: A.
- **A (recommended):** View (read-only dialog with the instructions and the
  prompt preview), like the design, so a teacher knows what a Shared agent
  does before picking it. No owner name beyond "Shared".
- B: name and description only.

## Data

No migration. `tutor_agents` already has `owner_id` and `is_shared`.

## Rules

- **Who:** teachers only on the new write routes (admins keep `/admin/agents`).
  A student gets `403` by role.
- **Create:** always Private, owned by the caller. Same field limits as the admin form.
- **Edit / delete:** only the owner's own Private agent.
  - Another teacher's Private agent, or an unknown id: `404` "Tutor agent not found." (`msgNoAgent`; its existence is not revealed).
  - A Shared agent: `403` "Only an admin can change a Shared agent."
  - In use: `409`, existing wording. The default agent is always Shared, so a teacher never meets the default rule.
- **Duplicate (Q-2 A):** any agent in the caller's usable list → a new Private agent of the caller's; anything else `404`.
- **List (`GET /agents`):** unchanged rows (Shared plus own); the response already carries `is_shared`, `owner_name`, `tasks_count`.
  - `tasks_count` for a Shared agent counts every school task (it is what the admin sees). For a teacher this leaks only a number. Recommended: show it only on their own agents; the Shared card shows no count.
- **Prompt:** unchanged; tasks pick up edits on the next reply.

## API

```
GET    /agents                       teacher (exists)  → [TutorAgentResponse]  Shared + own Private
POST   /agents                       teacher           AgentInput → 201 Agent (Private, own)
PUT    /agents/:agent_id             teacher, own      AgentInput → 200 Agent | 403 | 404
DELETE /agents/:agent_id             teacher, own      → 204 | 403 | 404 | 409
POST   /agents/:agent_id/duplicate   teacher (Q-2 A)   → 201 Agent (Private, own) | 404
```

`routes.json` and `routes.go`: the four new routes with `mw.Teacher`; POST
and PUT in the `withBody` set (`TestBodyReadersAreFlagged` guards it).

**Service:**
- `Create` takes the owner and `shared bool`: admin `true`, teacher `false`.
- New `UpdateOwn`, `DeleteOwn` and `DuplicateFor(user, id)` check ownership first, then reuse `Update` / `Delete`.
- The admin handlers keep calling the existing methods.

## Frontend

- **Sidebar (`navItems.ts`):** teacher menu Dashboard, Tutor agents (`/agents`), Literacy test, Classes; the comment cites D-025.
- **`/agents` page:**
  - `TeacherAgentsScreen` from `Teacher-Agents.dc.html` (layout), built from `AdminAgentsScreen`'s cards, search and filter.
  - Shared cards: Shared tag and View.
  - Own cards: Private tag, task count, Edit, Duplicate and Delete. Delete has the in-use message; there is no Make default.
  - New agent opens `AgentFormDialog` with the note "Only you can see and use this agent."
  - Empty state (PRD p.34 style): "No private agents yet. Create one, or duplicate a Shared agent to tailor it."
  - `/agents` is teacher-only; an admin is sent to `/admin/agents`.
- **Hooks and service:**
  - `agent.service.ts` gains `createMine`, `updateMine`, `deleteMine`, `duplicateMine`.
  - `useTutorAgents` mutations refresh `["agents"]` and the picker's list.
- **`AgentPicker`:** a Shared or Private tag on each option. The "Manage tutor agents" link goes to `/agents` for teachers and `/admin/agents` for admins.

## Tests

- **Go (table-driven):**
  - Service `TestTeacherAgents`: create (Private, owned); edit and delete own; another teacher's → 404; Shared → 403; in use → 409; duplicate of Shared / own / other's Private.
  - Handler tests for status codes; `routes_test.go` access map and `withBody`.
  - `go vet`, `go test -race ./...`.
- **Frontend:**
  - Unit: `navItemsFor("teacher")`; the agent permission helpers (which actions show).
  - MSW integration: `TeacherAgentsScreen` (list, empty, error, create, edit, delete 409, duplicate, View on Shared), and the picker tags.
  - Full `bun test`, lint, build.
- **E2E (Playwright), no LLM calls:**
  - Accounts `e2e-ta-teacher-a`, `e2e-ta-teacher-b`, `e2e-ta-admin`, created only after you approve them (rule 5).
  - Teacher A: sidebar shows Dashboard, Tutor agents, Literacy test, Classes. Then New agent → Duplicate a Shared one → Edit → use it in a new task (picker tags) → Delete blocked while in use → delete the task, then the agent.
  - Teacher B: does not see A's agent; cannot open A's agent by id (404); cannot edit a Shared one (403 by API).
  - Admin: still sees every agent at `/admin/agents`.
  - Evidence: `evidence/2026-12-14-teacher-agents/`.

## Order of work

1. Go: service methods, handlers, routes, tests.
2. Frontend: service, hooks, `TeacherAgentsScreen`, the `/agents` route, sidebar, picker tags, tests.
3. Docs; full checks (Go vet/test/race, frontend lint/build/test); E2E (after approval for accounts).

## Docs to update

- **Repo:**
  - Go README (agent routes) and Go `CLAUDE.md` if its route rules mention agents.
  - Frontend `CLAUDE.md`: directory map (`/agents`, `TeacherAgentsScreen`) and the teacher sidebar note.
- **Workspace:**
  - `docs/decisions.md` D-025.
  - `docs/status.md` rows T-15, AS-4, T-8, the agent fields row, the sidebar row.
  - `docs/roadmap.md` WP-8.
  - `docs/schedule.md` (E1/E8).
  - `docs/worklog.md`.
