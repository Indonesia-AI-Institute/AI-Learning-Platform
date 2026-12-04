# Admin: overview and people — design

**Date:** 2026-12-03
**Status:** approved, not yet implemented
**Source:** four design prototypes (`Admin-Dashboard`, `Admin-Users`,
`Admin-UserDetail`, `Admin-Settings` as `.dc.html`)

## What this covers

Three admin screens, backend and frontend:

- **Overview** — stat tiles, pending registrations
- **Users** — all-users table and a waiting-for-approval tab, add user, CSV import
- **User detail** — account, password/access actions, learning activity

Admin **Settings** is deliberately *not* in this design. It is larger than these
three combined and introduces its own subsystems (DB-stored provider connections
with encrypted keys, embedding/RAG config, a four-level ICAP decision model, web
search and web fetch). It gets its own design.

## Decisions

### 1. Go only (`src/backend-go`)

All server-side work lands in the Go API. It already owns the admin role, account
approval and the `/admin/users` routes; the Python API has none of them, and the
root `CLAUDE.md` says not to put Python in front of the web app until approval is
ported.

Consequence, accepted: this feature cannot deploy until the Go API is in CI and
has a production image. That is PR 0 below, not a side quest.

### 2. Overview + People now, Settings next

See above.

### 3. `last_active` is derived, not stored

Reuse the existing precedent in `service/analytics.go` (`max(session_analytics.created_at)`).
No migration, no write on the request path, and consistent with what teacher
analytics already shows.

Known limitation: it measures *learning activity*, so teachers and admins who
never chat have no value. The UI renders "No chat activity" rather than a dash,
so it does not read as "inactive".

### 4. Audit columns are worth the migration

Add `users.status_changed_by` and `users.status_changed_at`. This started as a
way to render "Approved by Ratna Dewi, 3 Sep" on the detail page, but the real
justification is an audit trail for who approved, rejected or suspended an
account — a privileged action that is currently unattributable.

## Prerequisite — PR 0

The Go API is absent from `.github/` entirely (`grep -rln "backend-go\|api-go" .github/`
returns nothing) and `docker-compose.prod.yml` has no service or published image
for it. Without this, the feature ships nowhere.

- a Go job (`go vet ./...`, `go test ./...`) in `test-unit.yml` / `test-integration.yml`
- `test-build-api-go` in `pr-validate.yml`
- build + push `ai-learning-platform-api-go` in `release.yml`
- an `api-go` service in `docker-compose.prod.yml`

Note this does **not** resolve the open "port approval to Python or retire it"
decision. It makes the Go API deployable; the duplication question stays open.

## Backend

### Reused unchanged

`POST /admin/users`, the four status transitions (`approve`, `reject`, `suspend`,
`reactivate`), `reset-password`, `GET /admin/users/summary`. `UserSummary`
already carries every Overview stat tile except the two literacy ones.

### Already built — do not rebuild

Verified in `transport/http/handler/admin.go` and `repository/user.go`:

- `q` already searches `full_name`, `email` and `id_number`, case-insensitively
  and `LIKE`-escaped
- `role` and `status` filters already exist, validated against enums
- `skip`/`limit` pagination already exists (default 500, max 1000)
- the self-action guard ("You cannot suspend your own account") and the
  last-active-admin guard (`repository.ErrLastAdmin`) already protect every
  status transition

So the Users table's search and filter chips are wiring, not new backend work.

### Extended

`GET /admin/users` gains only two per-row fields: `classes` (teacher: count of
classes taught; student: enrolled class names; admin: "All classes") and
`last_active`.

**These must go on a new admin-only response type**, not on `UserResponse`.
`NewUserResponse` is shared by `/auth/register`, `/auth/login`, `/auth/me` and
`/setup/admin`, and `tests/parity` compares those responses against the Python
API field-for-field — adding fields there would break parity. Add
`model.AdminUserRow` wrapping `UserResponse` instead.

### New routes, all behind `mw.Admin`

| Route | Purpose |
|---|---|
| `GET /admin/overview` | stat tiles + pending registrations |
| `GET /admin/users/:user_id` | account, class membership, activity rollup, recent sessions |
| `PATCH /admin/users/:user_id/role` | role change |
| `POST /admin/users/import/validate` | CSV dry run, per-row verdicts |
| `POST /admin/users/import` | commit validated rows |

Each needs an entry in `routes.json`, plus an `access` entry in
`transport/http/routes/routes.go` (routes without one default to
any-signed-in-user, which would be wrong here), and a `withBody` entry for the
two that take a body.

### Service layer

Extend `UserAdminService` with `Get`, `ChangeRole`, `ImportValidate`, `Import`.
The Overview rollup reuses `AnalyticsService` rather than duplicating its
aggregate SQL.

### Invariants

Status changes are already protected: `UserAdminService.change` refuses a
self-action, and `repository.ChangeStatus` returns `ErrLastAdmin` rather than
letting the last active admin leave `ACTIVE`.

Role change is a **different code path** — it would go through the generic
`Update(ctx, u, fields)`, which has no guards at all. So the new work is giving
`ChangeRole` its own equivalents, reusing the same serialization as
`ChangeStatus`:

- a role change may not leave zero active admins (demoting the last one)
- an admin may not demote themselves
- a role change that would orphan data (a teacher who owns courses demoted to
  student) is refused with a coded 409 rather than silently cascading

The last one is a real risk: `User` has `cascade="all, delete-orphan"` on
courses and enrollments on the Python side, so a careless role change is not a
harmless field update.

## CSV import

Two-phase, matching the prototype's three-step wizard:

1. `POST /admin/users/import/validate` — parses and validates, creates nothing,
   returns a per-row verdict (`ready`, or a reason such as "ID already exists")
2. `POST /admin/users/import` — commits the rows that passed

Columns: `full_name,email,id,role`. Role is `teacher` or `student` only — bulk
admin creation is not offered. The 500-row cap is enforced server-side, not just
in the UI.

New accounts are created `active` with `must_change_password: true`, consistent
with the existing single-user `Create`.

### Temporary passwords

The prototype implies a downloadable passwords file. Instead:

- `import` returns the generated temp passwords **once** in its response body
- the browser builds the CSV client-side from that response
- no server endpoint exists that can re-serve them, nothing is persisted in
  plaintext, nothing is logged

This keeps the prototype's workflow without creating a re-fetchable endpoint
full of plaintext credentials.

## Schema

One Alembic revision adding two nullable columns:

```
users.status_changed_by  uuid null  (FK -> users.id)
users.status_changed_at  timestamptz null
```

Nothing else. `last_active` and class counts are derived.

**Cross-project constraint:** this migration goes in `src/backend/alembic`, not
in the Go project, because the Python backend owns the schema even though only
Go reads these columns — the same arrangement as revision `0b4656e6c1bd`. The Go
models must be updated to read them, and the Python `User` model must declare
them so `alembic autogenerate` does not try to drop them.

## Frontend

The prototypes were drawn against the v1.4.0 design system — `globals.css`
already defines `--primary: #782474`, `--accent: #F3E6F2`,
`--accent-strong: #EBDDEA`, `--accent-foreground: #5A1B57`, the exact values in
the prototype markup. Build with those tokens and `components/ui/`, **not** the
prototypes' inline styles, so this feature does not fork the visual language
that was just unified.

`components/ui/` already ships everything needed: `tabs`, `table`, `dialog`,
`select`, `switch`, `segmented-control`, `badge`, `card`, `empty-state`,
`pagination`, `input`, `form`, `alert`, `button`.

### Already built, reuse

`components/admin/` has `CreateUserDialog`, `TemporaryPasswordDialog`,
`UserActions`, `UserStatusBadge`, `AdminUsersScreen`. The add-user flow and its
one-time password panel do not need rebuilding.

### Pages

- `admin/page.tsx` — new Overview
- `admin/users/page.tsx` — extend `AdminUsersScreen`: two tabs, search, role
  chips, `classes` and `last_active` columns
- `admin/users/[userId]/page.tsx` — new detail page

### Components

`AdminOverview`, `PendingRegistrations`, `UsersTable`, `CsvImportDialog`,
`UserDetail`, `LearningActivityCard`. Extend `admin.service.ts` and
`types/admin.types.ts`.

### Literacy placeholders

Overview's "Literacy attempts" and "Average score" tiles, and User detail's "AI
literacy" and "General literacy" figures, have no backend. The endpoints return
them nullable and the UI renders "Not measured yet", so nothing changes in the
UI when literacy lands.

## Dev-loop fix (PR A)

`src/backend/db/seed.py` is untracked but is deliberate tooling to be committed.
It has two problems that break the loop this feature depends on:

1. `get_or_create_user` never sets `status`, so all seeded users default to
   `PENDING` and are refused by the Go API with a 403 `account_pending` — the
   script only works against the Python API today
2. no admin is seeded, so the admin screens are unreachable after a fresh seed
   without running the `SETUP_CODE` first-run flow by hand

Fix: set `status=ACTIVE` on seeded users, seed one admin, and guard `--reset`
(which `TRUNCATE ... CASCADE`s ten tables including `users`) against
`ENVIRONMENT == "production"`.

## Testing

Test-driven, per the project's `test-driven-development` skill.

- **Go unit:** CSV parsing and validation, role-change invariants (zero-admin
  guard, self-demotion, orphaned-data refusal), `last_active` null handling
- **Go integration:** the new routes' auth gates — a teacher and a student must
  both get 403 on every `/admin/*` route
- **Frontend:** `bun test` integration tests following the existing
  `tests/integration/*.test.tsx` patterns, with MSW handlers for the new
  endpoints — tabs, search, the CSV wizard's three steps, the detail page
- **Parity:** no new `divergent` entries needed. **Corrected 2026-12-03** — I
  originally wrote that these routes "must be marked Go-only in `tests/parity`."
  They must not. `divergent` is keyed by *step name* in a fixed scenario script,
  so it only covers routes that scenario calls. The existing Go-only admin
  routes have **no** `divergent` entries, which confirms it: a route Python does
  not have is never exercised, and parity stays green.

  What `backend-go/CLAUDE.md` Critical Rule 1 does require: run `make parity`
  (`tests/parity/run.sh`, needs Postgres plus both backends) after touching
  anything the Python API also serves. PR B/C never touch `/auth/*`, but B.3
  changed `repository.ChangeStatus`, which is shared code — so run it once
  before this work is called done.

## Out of scope

- **Settings** — its own design
- **Tutor agents** and **Literacy test** nav pages — no backend exists for
  either; `RoleShowcase.tsx` already advertises both, but they are unbuilt
- **Admin-Courses / Admin-Classes** — no prototypes provided
- Porting approval to Python, or retiring the Python API — still open

## Risks

- **The Python/Go split widens.** This adds admin surface that only Go has,
  making "retire Python" more expensive the longer it waits. PR 0 makes Go
  deployable but does not resolve the duplication.
- **No rate limiting** anywhere, including these new admin routes. Pre-existing
  and documented as deferred, but `import` is a bulk-write endpoint and is a
  worse thing to leave unlimited than most.
- **Role change is genuinely destructive** given the cascade relationships. The
  409 guard is load-bearing, not defensive polish.
