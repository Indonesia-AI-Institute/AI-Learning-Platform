# Admin: Overview and People — Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

> **⚠️ COMMITS ARE PAUSED.** The user said "jgn dulu di commit" (don't commit
> yet) on 2026-12-03. Every task below ends with a commit step for when that
> hold lifts. **Do not run any `git commit` until the user says so.** Keep the
> work in the working tree and report what would be committed. When the hold
> lifts, `src/backend/db/seed.py` must be included — the user asked for it
> explicitly.

**Goal:** Build the admin Overview, Users and User-detail screens — backend and
frontend — against the Go API.

**Architecture:** All server work lands in `src/backend-go` (Echo + GORM), which
already owns the admin role, account approval and the `/admin/users` routes. The
frontend adds three pages under `src/frontend/src/app/(dashboard)/admin/` built
from the existing design-system components. One Alembic migration in
`src/backend/` adds two audit columns, because the Python project owns the schema
even though only Go reads them.

**Tech Stack:** Go 1.26 / Echo / GORM / zerolog · Next.js 16 / React 19 /
TanStack Query / MSW / `bun test` · Alembic · GitHub Actions · Docker Compose

**Design doc:** [`2026-12-03-admin-overview-people-design.md`](2026-12-03-admin-overview-people-design.md)

---

## Execution status — 2026-12-03

**18 of 21 tasks resolved. Nothing committed** (`HEAD` = `4aea216 1.4.0`).
Go: 73 tests / 11 packages, vet + gofmt clean. Frontend: 194 tests, tsc clean,
lint at its 8 pre-existing warnings, production build green.

| Task | State |
|---|---|
| 0.1 Go unit job | ✅ |
| 0.2 exclude parity | **CLOSED — unnecessary** (`//go:build parity` already excludes it) |
| 0.3 PR image build | ✅ (image really builds, 39.5MB) |
| 0.4 publish + prod service | ✅ |
| A.1–A.3 `seed.py` | ✅ (static verification only — see below) |
| B.1 audit migration | ✅ applied + round-tripped on the dev DB |
| B.2 Go reads columns | ✅ incl. the `SchemaRevision` bump the plan originally missed |
| B.3 status audit | ✅ |
| B.4 `AdminUserRow` | ✅ 3 batched queries, no N+1 |
| B.5 user detail endpoint | ✅ |
| B.6 guarded role change | ✅ all 4 invariants inside the advisory lock |
| B.7 overview endpoint | **CLOSED — unnecessary** (two existing endpoints cover it) |
| C.1–C.2 CSV import | ✅ **done** — but see the bcrypt finding below |
| D.1 types + service | ✅ |
| D.2 Overview page | **CLOSED — already existed** as `components/dashboard/AdminDashboard.tsx` |
| D.3 users table columns | ✅ (far smaller than planned — the screen already existed) |
| D.4 user detail page | ✅ |
| D.5 CSV wizard | ✅ **done** — verified end to end with a real import |

### What the plan got wrong, corrected in place above

Four planned tasks dissolved on contact with the code: 0.2 and B.7 were
unnecessary, D.2 was already built, and D.3 was a fraction of its estimate
because `AdminUsersScreen.tsx` already had tabs, debounced search, role
filtering, pagination and all five status actions. The plan over-estimated
greenfield work because it was written from the design prototypes rather than
from the existing frontend.

### End-to-end run, 2026-12-03 — closed the biggest verification gap

Driven with Playwright against the real stack (Chrome → frontend container
`:3000` → `api-go` container `:8001` → Postgres), signed in as a throwaway
admin. Screens captured: login, admin overview, users (pending + all), user
detail, and a refused role change.

**Proved live:** B.4's `class_count` / `class_names` / `last_active` against
real rows; B.5's detail rollup (`total_sessions: 2`, `total_prompts: 3`, audit
nulls, literacy null); **all four B.6 guards**, with accurate counts
("still owns 7 courses", "still enrolled in 6 classes", self-demotion refused,
unknown role → 422); and the full registration → pending → approve flow through
the real public endpoint.

**It found a regression that 195 tests, `tsc`, ESLint and the production build
all missed.** D.3's two new columns pushed the entire Actions column — Manage,
Approve, Reject, Suspend, Reset password — off-screen at every desktop width:

| Viewport | Overflow before | Manage link | After |
|---|---|---|---|
| 1440px | +229px | x=1488, off-screen | visible |
| 1280px | +389px | off-screen | visible |
| 1024px | +645px | off-screen | still scrolls |

Cause: the `Classes` column took **380px** of mostly whitespace and long emails
widened `Name` to 271px. Fixed by capping both with `truncate` + `title`.
**Lesson for future frontend tasks here: happy-dom has no layout engine, so no
amount of `bun test` will catch a column being pushed out of the viewport.
Screenshot any table change.**

A second, smaller fix came out of the same run: after a refused role change the
Select kept showing the attempted role while the account was unchanged, reading
as a half-applied change. It now reverts to the real role; the new test was
mutation-checked (fails with the fix removed, passes with it).

### ⚠️ Open decision from PR C: the 500-row cap is too high for bcrypt

**Measured twice, independently:** one bcrypt operation takes **~335ms** on this
machine. `utils/password.go` uses `passwordCost = 12` in passlib's
`bcrypt_sha256` format, **deliberately shared with the Python backend** — so
lowering the cost factor is not available without breaking password
compatibility across the two APIs and weakening security.

A 500-row import therefore costs ~167s of pure CPU in series. The
implementation creates rows through a small worker pool
(`importWorkers = max(1, min(GOMAXPROCS/2, 4))`, leaving half the cores for
other requests), bringing it to **~42s** — survivable, but near or past many
proxy read timeouts, and it pins several cores for that whole time.

**Three options, needs a product decision:**

1. **Lower the cap to ~150 rows** (~12s with the pool). Simplest, honest, and
   a school importing one class at a time never notices. The UI message
   already tells the admin to split the file.
2. **Keep 500 and make it a background job** — correct at scale, but needs a
   job runner this project does not have, plus somewhere to hold the generated
   passwords until collected, which is exactly the thing the current design
   deliberately avoids persisting.
3. **Keep 500 synchronous** and make sure every proxy in front of the API
   allows a >60s read timeout. Fragile, and silently breaks on a new deploy.

Recommendation: **option 1** until there is evidence anyone imports more than
150 at a time. Task D.5 must in any case set a client timeout well above the
worst case it allows.

Related, smaller: `users.id_number` has **no unique index** in the Alembic
schema, so "an account with this ID number already exists" is an import-time
business check only — two simultaneous imports could both pass it. Email is
backed by a real unique index and is safe.

### Known gaps in the verification, stated plainly

- **No end-to-end run against a live admin session.** The dev database has a
  working ACTIVE admin but its password is unknown, so no task past B.2 was
  exercised through a real HTTP request. Everything rests on unit tests plus
  read-only SQL probes against the real schema.
- **`seed.py` was never executed.** The dev database already has 8 courses, so
  the script bails early by design; proving it needs `--reset`, which would
  truncate real dev data. It will prove itself on the next fresh environment.
- **`repository` SQL has no DB-backed test.** `ChangeRole`'s and `ChangeStatus`'s
  counts and advisory lock are covered by review and a pure decision function
  only. The natural home for real coverage is `tests/parity/goauth_test.go`.
- **`make parity` was never run.** B.3 changed `repository.ChangeStatus`, which
  is shared code, so run it once before this ships.
- **Pre-existing failure, unrelated:** `test_config.py::test_default_values_for_optional_settings`
  fails locally for every developer who has a populated `.env.be`, because
  `core/config.py` eagerly `load_dotenv()`s it. Untouched by this work.

## Before you start: what is already built

Do **not** rebuild these. Verified in the code on 2026-12-03:

| Already works | Where |
|---|---|
| `q` search over `full_name`, `email`, `id_number` (case-insensitive, `LIKE`-escaped) | `repository/user.go:94-98` |
| `role` + `status` filters, enum-validated | `transport/http/handler/admin.go:27-58` |
| `skip`/`limit` pagination (default 500, max 1000) | same |
| approve / reject / suspend / reactivate / reset-password | `service/user_admin.go` |
| "cannot act on your own account" guard | `service/user_admin.go` `change()` |
| "cannot remove the last active admin" guard | `repository.ErrLastAdmin` |
| Add-user dialog + one-time password panel (frontend) | `components/admin/CreateUserDialog.tsx`, `TemporaryPasswordDialog.tsx` |
| `tabs`, `table`, `dialog`, `select`, `switch`, `badge`, `card`, `empty-state`, `pagination` | `components/ui/` |

### Hard constraint 0: backend-go only

**Directed by the user on 2026-12-03.** All backend API work goes in
`src/backend-go`. **No new Python API code** — no routes, services, schemas or
repositories under `src/backend`.

Two approved exceptions, and nothing else:

| Allowed in `src/backend` | Why |
|---|---|
| `alembic/versions/*` + the minimal `models/` declaration a revision needs | Alembic is the single owner of the schema. Go cannot do this — `utils/database.go` says "this service never creates or alters tables", and there is no Go migration tooling. Precedent: `0b4656e6c1bd` added the admin role for a Go-only feature. |
| `db/seed.py` | Dev seed tooling, not API runtime. The user asked for it explicitly. |

Whenever a schema change lands, **also bump `SchemaRevision` in
`src/backend-go/utils/database.go`** — no test asserts it, so it is easy to miss
(see Task B.2).

### Two further hard constraints

1. **Never add fields to `model.UserResponse`.** It is shared by
   `/auth/register`, `/auth/login`, `/auth/me` and `/setup/admin`. New admin
   fields go on a new `model.AdminUserRow`.

   **Corrected 2026-12-03:** I first justified this as "parity forbids it."
   That is not quite right — `tests/parity` has a sanctioned escape hatch,
   `goExtraFields`, which already lists `status`, `id_number` and
   `must_change_password` as Go-only extras on `/auth/me` and `/auth/login`.
   So parity *could* be made to accept extra fields.

   The real reason is design: `UserResponse` is what `/auth/me` returns to
   every signed-in student. Putting an admin table's `classes` summary and
   `last_active` on it would ship admin-screen concerns in every auth
   response, and would mean maintaining a `goExtraFields` entry per auth step
   forever. A separate `AdminUserRow` keeps the auth contract clean.
2. **Schema changes go in `src/backend/alembic`,** not in Go. Python owns the
   schema; Go only reads it. Precedent: revision `0b4656e6c1bd`.

### Test commands

```bash
# Go — no database needed, service tests use fakes
cd src/backend-go && go vet ./... && go test ./...

# Frontend — needs nothing but Bun
cd src/frontend && bun test

# Go service test fake pattern: embed the interface, override only what you need
type fakeUsers struct {
    repository.UserRepository   // everything else panics if called
    user *model.User
}
```

---

# PR 0 — Make the Go API deployable

Without this the feature ships nowhere: `grep -rln "backend-go\|api-go" .github/`
returns nothing today, and `docker-compose.prod.yml` has no service for it.

### Task 0.1: Add a Go job to the unit workflow

**Files:**
- Modify: `.github/workflows/test-unit.yml`

**Step 1:** Read the existing `test-backend` job and copy its structure (checkout, setup, run).

**Step 2:** Add a sibling job:

```yaml
  test-backend-go:
    name: Backend Go (unit)
    runs-on: ubuntu-latest
    defaults:
      run:
        working-directory: src/backend-go
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version-file: src/backend-go/go.mod
          cache-dependency-path: src/backend-go/go.sum
      - name: Vet
        run: go vet ./...
      - name: Test
        run: go test ./... -count=1
```

**Step 3:** Verify locally that the same commands pass.

Run: `cd src/backend-go && go vet ./... && go test ./... -count=1`
Expected: `ok` for 11 packages, 38 tests, no failures.

**Step 4:** Validate the workflow YAML parses.

Run: `python3 -c "import yaml,sys; yaml.safe_load(open('.github/workflows/test-unit.yml')); print('YAML OK')"`
Expected: `YAML OK`

**Step 5 (commit — HELD):**

```bash
git add .github/workflows/test-unit.yml
git commit -m "ci: run the Go backend's unit tests"
```

---

### Task 0.2: ~~Exclude the parity suite from the unit job~~ — CLOSED, not needed

**Resolved 2026-12-03 during execution. No work required.**

The premise was wrong. `tests/parity` does not need excluding, because all four
of its files carry a `//go:build parity` build tag:

```
src/backend-go/tests/parity/client_test.go:1://go:build parity
src/backend-go/tests/parity/fakellm_test.go:1://go:build parity
src/backend-go/tests/parity/goauth_test.go:1://go:build parity
src/backend-go/tests/parity/parity_test.go:1://go:build parity
```

Verified: `go list ./...` emits zero parity packages, so `go vet ./...` and
`go test ./...` skip the directory unconditionally on any machine, with no env
dependency. `go vet -tags parity ./tests/parity/` exits 0, confirming the
package is real and compiles — it is simply not selected without the tag. The
suite is driven by `src/backend-go/tests/parity/run.sh`, which stands up
Postgres and both backends in containers.

Adding a `grep -v /tests/parity` exclusion would be redundant and would create
a second, weaker mechanism to keep in sync with the build tag. **Do not add it.**

**Deliberate non-goal:** actually *running* the parity suite in CI. It needs
Postgres plus both API images, which is `test-integration.yml` territory and a
larger change than PR 0's goal (make the Go API testable and deployable). Worth
proposing separately — it is the only automated check that the Go and Python
APIs still agree.

---

### Task 0.3: Add the Go image build to PR validation

**Files:**
- Modify: `.github/workflows/pr-validate.yml`

**Step 1:** Copy the existing `test-build-api` job verbatim as `test-build-api-go`,
changing only the context and image name:

```yaml
  test-build-api-go:
    name: Test Build API Go Image
    needs: [test-unit, test-integration]
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: docker/setup-qemu-action@v3
      - uses: docker/setup-buildx-action@v3
      - name: Build API Go image
        uses: docker/build-push-action@v5
        with:
          context: ./src/backend-go
          push: false
          tags: ai-learning-platform-api-go:pr
```

**Step 2:** Verify the Dockerfile actually builds.

Run: `cd src/backend-go && docker build -t api-go:planning-check .`
Expected: a successful build. If Docker is not running, note it and check
`colima list` — see the backend's `test` skill for the Colima path on macOS.

**Step 3:** Validate YAML.

Run: `python3 -c "import yaml; yaml.safe_load(open('.github/workflows/pr-validate.yml')); print('YAML OK')"`

**Step 4 (commit — HELD):**

```bash
git add .github/workflows/pr-validate.yml
git commit -m "ci: build the Go API image on every PR"
```

---

### Task 0.4: Publish the Go image and add a prod service

**Files:**
- Modify: `.github/workflows/release.yml`
- Modify: `docker-compose.prod.yml`

**Step 1:** In `release.yml`, mirror the existing API build-and-push step for
`ghcr.io/indonesia-ai-institute/ai-learning-platform-api-go`, gated on the same
"a version was cut" condition.

**Step 2:** Add the prod service. Note it deliberately has **no host port
mapping**, matching the existing `api` service (Critical Rule 2: the API is not
internet-exposed directly in production):

```yaml
  api-go:
    image: ghcr.io/indonesia-ai-institute/ai-learning-platform-api-go:${IMAGE_TAG:-latest}
    container_name: ailearning-api-go
    restart: unless-stopped
    env_file:
      - .env.be
    networks:
      - ai-learning-net
```

**Step 3:** Validate both files parse.

Run:
```bash
python3 -c "import yaml; yaml.safe_load(open('.github/workflows/release.yml')); print('release OK')"
docker compose -f docker-compose.prod.yml config >/dev/null && echo "compose OK"
```

**Step 4:** Update the docs that describe the pipeline — the root `CLAUDE.md`
"Repo layout" section says `src/backend-go` is "not in CI yet". That is no longer
true after this PR, so fix it rather than leaving stale project memory.

**Step 5 (commit — HELD):**

```bash
git add .github/workflows/release.yml docker-compose.prod.yml CLAUDE.md
git commit -m "ci: publish the Go API image and add it to the prod compose file"
```

---

# PR A — Fix the dev loop (`seed.py`)

Seeded users currently default to `status = PENDING`, so **none of them can sign
in through the Go API** (403 `account_pending`), and no admin is seeded at all.
Both break the loop this feature needs constantly.

### Task A.1: Seed users as active

**Files:**
- Modify: `src/backend/db/seed.py:56-70`

**Step 1:** Add a `status` parameter and set `must_change_password` explicitly:

```python
        async def get_or_create_user(
            full_name: str,
            email: str,
            role: UserRole,
            status: UserStatus = UserStatus.ACTIVE,
        ) -> User:
            existing = await db.scalar(select(User).where(User.email == email))
            if existing:
                return existing
            user = User(
                id=uuid.uuid4(),
                full_name=full_name,
                email=email,
                hashed_password=pw_hash,
                role=role,
                status=status,
                must_change_password=False,
            )
            db.add(user)
            return user
```

**Step 2:** Add the import.

```python
from backend.models.user import UserRole, UserStatus
```

**Step 3:** Verify it compiles.

Run: `cd src/backend && python3 -m py_compile db/seed.py && echo "SYNTAX OK"`
Expected: `SYNTAX OK`

**Step 4 (commit — HELD):** include the file itself, which is still untracked.

```bash
git add src/backend/db/seed.py
git commit -m "fix(seed): seed accounts active so they can sign in via the Go API"
```

---

### Task A.2: Seed an admin

**Files:**
- Modify: `src/backend/db/seed.py:72-76`

**Step 1:** Add an admin alongside the existing four users:

```python
        admin = await get_or_create_user(
            "Ratna Dewi", "admin@example.com", UserRole.ADMIN
        )
```

**Step 2:** Check whether anything downstream in the script assumes exactly four
users (counts, index-based lookups, printed summaries).

Run: `grep -n "teacher1\|student1\|len(\|print(" src/backend/db/seed.py | head -20`

**Step 3:** Print the admin in the script's final summary so the credentials are
discoverable without reading the source.

**Step 4:** Verify.

Run: `cd src/backend && python3 -m py_compile db/seed.py && echo "SYNTAX OK"`

**Step 5:** Full end-to-end check once Docker is available — this is the real
acceptance test for PR A:

```bash
docker compose up -d db api
docker compose exec -T api python - < src/backend/db/seed.py
docker compose -f docker-compose.yml -f docker-compose.go.yml up -d api-go
curl -s -X POST localhost:8001/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"admin@example.com","password":"Password123!"}' | head -c 400
```

Expected: a `200` with an `access_token`, **not** a 403 `account_pending`.

**Step 6 (commit — HELD):**

```bash
git add src/backend/db/seed.py
git commit -m "feat(seed): seed an admin account for the admin screens"
```

---

### Task A.3: Guard `--reset` against production

**Why:** `--reset` runs `TRUNCATE ... CASCADE` across ten tables including
`users`, with no confirmation, against whatever `DATABASE_URL` points at.

**Files:**
- Modify: `src/backend/db/seed.py:36-48`

**Step 1:** Guard at the top of `seed()`:

```python
async def seed(reset: bool = False) -> None:
    if reset and settings.ENVIRONMENT == "production":
        print("Refusing to --reset with ENVIRONMENT=production.", file=sys.stderr)
        raise SystemExit(1)
```

**Step 2:** Import settings — check the exact symbol first.

Run: `grep -rn "^from backend.core\|^settings\|class Settings" src/backend/core/*.py | head`

**Step 3:** Verify both paths.

```bash
cd src/backend && python3 -m py_compile db/seed.py && echo "SYNTAX OK"
ENVIRONMENT=production python3 -c "
import sys; sys.argv=['seed','--reset']
" # then run the module and confirm exit code 1
```
Expected: exit code 1 and the refusal message; without `--reset`, no refusal.

**Step 4 (commit — HELD):**

```bash
git add src/backend/db/seed.py
git commit -m "fix(seed): refuse --reset when ENVIRONMENT is production"
```

---

# PR B — Backend: detail, role change, overview

### Task B.1: Alembic migration for audit columns

**Files:**
- Create: `src/backend/alembic/versions/<rev>_add_status_change_audit.py`
- Modify: `src/backend/models/user.py`

**Step 1:** Find the current head.

Run: `cd src/backend && grep -rl "down_revision" alembic/versions | wc -l && python3 -c "
import re,pathlib
revs={}; downs=set()
for p in pathlib.Path('alembic/versions').glob('*.py'):
    t=p.read_text()
    r=re.search(r'revision(?::\s*str)?\s*=\s*[\"\x27]([^\"\x27]+)', t)
    d=re.search(r'down_revision(?::\s*[^=]+)?\s*=\s*[\"\x27]([^\"\x27]+)', t)
    if r: revs[r.group(1)]=p.name
    if d: downs.add(d.group(1))
print('HEAD:', [v for k,v in revs.items() if k not in downs])
"`

**Step 2:** Declare the columns on the model first, so `autogenerate` writes the
migration for you rather than hand-rolling it:

```python
    # Who last changed this account's status, and when. Written by the Go
    # backend's admin actions; this API only declares them so autogenerate
    # does not try to drop them.
    status_changed_by = Column(
        UUID(as_uuid=True), ForeignKey("users.id", ondelete="SET NULL"), nullable=True
    )
    status_changed_at = Column(DateTime(timezone=True), nullable=True)
```

**Step 3:** Generate and review. **Read the generated file before applying it** —
autogenerate on this project will also try to pick up unrelated drift.

```bash
docker compose up -d db
cd src/backend && uv run alembic revision --autogenerate -m "add status change audit"
```

**Step 4:** Apply, then confirm it round-trips.

```bash
uv run alembic upgrade head
uv run alembic downgrade -1
uv run alembic upgrade head
```
Expected: all three succeed. A migration that cannot downgrade is not done.

**Step 5 (commit — HELD):**

```bash
git add src/backend/alembic/versions/ src/backend/models/user.py
git commit -m "feat(db): add status-change audit columns to users"
```

---

### Task B.2: Read the audit columns in Go

**Files:**
- Modify: `src/backend-go/model/entities.go` (the `User` struct)
- Modify: `src/backend-go/utils/database.go:18` ← **easy to miss, see below**

**⚠️ Plan gap found during execution (2026-12-03).** The Go backend pins the
Alembic revision it was written against:

```go
// utils/database.go:18
const SchemaRevision = "0b4656e6c1bd"
```

`CheckSchema` compares it to `alembic_version` at boot and `main.go:72` logs a
warning on a mismatch. After B.1 the running API already logs:

```
WRN database schema revision differs from the one this backend was written for
    expected=0b4656e6c1bd found=1195ce546d23
```

**This must be bumped to `1195ce546d23`** as part of this task. It is a warning,
not fatal — the service still starts, by design — so it will not fail a test and
is easy to leave behind. No test asserts the constant's value, so nothing catches
it either.

**Step 1:** Add the two fields, matching the existing pointer style for nullables:

```go
	StatusChangedBy    *uuid.UUID
	StatusChangedAt    *time.Time
```

**Step 1b:** Bump `SchemaRevision` to `1195ce546d23` and confirm the warning is
gone from `docker compose -f docker-compose.yml -f docker-compose.go.yml logs api-go`.

**Step 2:** Verify GORM still maps the struct and nothing else broke.

Run: `cd src/backend-go && go vet ./... && go test ./... -count=1`
Expected: PASS, unchanged test count.

**Step 3 (commit — HELD):**

```bash
git add src/backend-go/model/entities.go
git commit -m "feat(backend-go): read the status-change audit columns"
```

---

### Task B.3: Record who changed a status

**Files:**
- Modify: `src/backend-go/repository/user.go` (`ChangeStatus`)
- Modify: `src/backend-go/service/user_admin.go` (`change`)
- Test: `src/backend-go/service/user_admin_test.go` (create)

**Step 1: Write the failing test.**

```go
package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

// recordingUsers captures what ChangeStatus was asked to write.
type recordingUsers struct {
	repository.UserRepository
	gotBy *uuid.UUID
	user  model.User
}

func (u *recordingUsers) ChangeStatus(
	_ context.Context, id uuid.UUID, _ []model.UserStatus, to model.UserStatus, by uuid.UUID,
) (*model.User, error) {
	u.gotBy = &by
	u.user = model.User{ID: id, Status: to, Role: model.RoleStudent}
	return &u.user, nil
}

func TestApproveRecordsTheActingAdmin(t *testing.T) {
	admin := &model.User{ID: uuid.New(), Role: model.RoleAdmin, Status: model.StatusActive}
	repo := &recordingUsers{}
	svc := NewUserAdminService(repo, nil, nil)

	if _, err := svc.Approve(context.Background(), admin, uuid.New()); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if repo.gotBy == nil || *repo.gotBy != admin.ID {
		t.Fatalf("expected the acting admin %v to be recorded, got %v", admin.ID, repo.gotBy)
	}
}
```

**Step 2: Run it and confirm it fails.**

Run: `cd src/backend-go && go test ./service/ -run TestApproveRecordsTheActingAdmin -v`
Expected: a compile error — `ChangeStatus` does not yet take a `by` argument.

**Step 3: Change the signature and write the columns.** In `ChangeStatus`, set
`status_changed_by` and `status_changed_at = now()` in the same `UPDATE` that
moves the status, so the audit cannot drift from the transition.

**Step 4: Run again.**

Run: `go test ./service/ -run TestApproveRecordsTheActingAdmin -v`
Expected: PASS

**Step 5: Run the whole suite** — the signature change touches every caller.

Run: `go vet ./... && go test ./... -count=1`
Expected: PASS

**Step 6 (commit — HELD):**

```bash
git add src/backend-go/repository/user.go src/backend-go/service/user_admin.go src/backend-go/service/user_admin_test.go
git commit -m "feat(backend-go): record which admin changed an account's status"
```

---

### Task B.4: `AdminUserRow` with classes and last_active

**Files:**
- Modify: `src/backend-go/model/responses.go`
- Modify: `src/backend-go/repository/user.go`
- Modify: `src/backend-go/service/user_admin.go`
- Modify: `src/backend-go/transport/http/handler/admin.go:58`
- Test: `src/backend-go/service/user_admin_test.go`

**Step 1:** Add the response type. **Do not touch `UserResponse`** — see the hard
constraints above.

```go
// AdminUserRow is one row of the admin users table. It wraps UserResponse
// rather than extending it, because UserResponse is compared against the
// Python API field-for-field by tests/parity.
type AdminUserRow struct {
	UserResponse
	// Classes is a human-readable summary: "4 classes" for a teacher,
	// the class name for a student, "All classes" for an admin.
	Classes string `json:"classes"`
	// LastActive is the student's most recent chat activity, null when
	// they have none — teachers and admins normally have none.
	LastActive *utils.IsoTime `json:"last_active"`
}
```

**Step 2: Write the failing test** for the three `Classes` shapes (admin →
"All classes", teacher → count, student → class name) and for a nil
`LastActive`, using a fake repo as in Task B.3.

**Step 3: Run it, confirm it fails.**

Run: `go test ./service/ -run TestAdminUserRow -v`

**Step 4:** Implement. `last_active` reuses the existing precedent — follow the
`max(session_analytics.created_at)` query in `service/analytics.go:147` rather
than inventing a second one. Fetch both aggregates in **one** query keyed by
user id; do not issue a query per row.

**Step 5: Run.**

Run: `go test ./... -count=1`
Expected: PASS

**Step 6:** Confirm parity is untouched.

Run: `grep -n "last_active\|classes" src/backend-go/model/responses.go`
Expected: the new fields appear only on `AdminUserRow`, never on `UserResponse`.

**Step 7 (commit — HELD):**

```bash
git add src/backend-go/model/responses.go src/backend-go/repository/user.go src/backend-go/service/user_admin.go src/backend-go/transport/http/handler/admin.go src/backend-go/service/user_admin_test.go
git commit -m "feat(backend-go): add classes and last_active to the admin users list"
```

---

**DONE 2026-12-03.** Implemented as `AdminRows(ctx, ids)` on `UserRepository`
(3 batched queries for any N ≥ 1, 0 for N = 0), composed by
`UserAdminService.ListRows`. 51 tests pass, gofmt clean.

**Design change from the original plan:** `classes` is NOT a pre-formatted
string (`"4 classes"` / `"All classes"`). It is structured — `class_count int`
and `class_names []string` — because a formatted string hardcodes English
presentation into the API, and this is an Indonesian-market product. The
frontend formats, and renders "All classes" for admins purely from `role`.
**Task D.3 must format these, not expect a ready string.**

**Two open product decisions surfaced here, for the frontend tasks:**

1. **Archived classes are counted.** Neither the teacher class count nor the
   student name list filters on `is_active`, deliberately matching
   `UserSummary.Classes` (`classRepository.Count` has no filter either). If the
   table should hide archived classes, it is a one-line change in *both* places
   — do not fix one and leave the other.
2. **`class_names` is unbounded** — a real student in the dev database already
   has 6. D.3 must truncate client-side (e.g. "VII-A, VII-B +4") or the cell
   will blow out the row height.

Also: `model.NewUserResponses` is now unused (this handler was its only caller).
Left in place for B.5–B.7; delete if it is still dead at the end of PR B.

---

### Task B.5: `GET /admin/users/:user_id`

**Files:**
- Modify: `src/backend-go/transport/http/routes/routes.json` (add the route)
- Modify: `src/backend-go/transport/http/routes/routes.go` (add to `access`)
- Modify: `src/backend-go/transport/http/handler/admin.go`
- Modify: `src/backend-go/service/user_admin.go` (`Get`)
- Test: `src/backend-go/transport/http/routes/routes_test.go`

**Step 1: Write the failing test.** `routes_test.go` already asserts over the
route table — extend it so an admin route without an `access` entry fails. This
is the guard that matters: a missing entry silently defaults to
"any signed-in user", which would expose a user's full record.

```go
func TestEveryAdminRouteIsAdminOnly(t *testing.T) {
	rf, err := loadRoutes()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rf.Routes {
		if !strings.HasPrefix(d.Path, "/admin/") {
			continue
		}
		key := strings.ToUpper(d.Method) + " " + d.Path
		if access[key] != mw.Admin {
			t.Errorf("%s is not admin-only", key)
		}
	}
}
```

**Step 2:** Run it against the current table.

Run: `go test ./transport/http/routes/ -run TestEveryAdminRouteIsAdminOnly -v`
Expected: PASS today (all admin routes are listed) — it is a regression guard
that will fail the moment you add the route in Step 3 without an `access` entry.

**Step 3:** Add the route to `routes.json`, the `access` entry, the handler, and
`UserAdminService.Get`. Response: account fields, class membership, the activity
rollup (sessions, prompts), recent sessions, and the audit attribution from
B.3. Literacy figures are `null` — see Task B.7.

**Route ordering:** `/admin/users/summary` is a **static** path that must stay
registered before the dynamic `/admin/users/:user_id`, or `summary` gets
captured as a user id. `routes.json` is ordered and `summary` is already listed
first — keep the new route after it. (Same hazard the Python
`chat_routes.py` comments call out.)

**Step 4: Run.**

Run: `go test ./... -count=1`
Expected: PASS

**Step 5:** Verify the ordering hazard is actually handled, not assumed.

```bash
curl -s localhost:8001/api/v1/admin/users/summary -b cookies.txt | head -c 200
```
Expected: the summary object, **not** a 404 or a UUID parse error.

**Step 6 (commit — HELD):**

```bash
git add src/backend-go/transport/http/routes/ src/backend-go/transport/http/handler/admin.go src/backend-go/service/user_admin.go
git commit -m "feat(backend-go): add an admin user detail endpoint"
```

---

### Task B.6: `PATCH /admin/users/:user_id/role`

The riskiest task in the plan. Role change goes through the generic
`Update(ctx, u, fields)`, which has **no guards at all**, and `User` has
`cascade="all, delete-orphan"` on courses and enrollments.

**Files:**
- Modify: `routes.json`, `routes.go` (`access` **and** `withBody`)
- Modify: `handler/admin.go`, `service/user_admin.go`
- Test: `src/backend-go/service/user_admin_test.go`

**Step 1: Write the failing tests — all four invariants, one test each.**

```go
func TestChangeRoleRefusesDemotingTheLastAdmin(t *testing.T)   { /* expect ConflictError */ }
func TestChangeRoleRefusesSelfDemotion(t *testing.T)            { /* expect ConflictError */ }
func TestChangeRoleRefusesTeacherWhoOwnsCourses(t *testing.T)   { /* expect 409, courses intact */ }
func TestChangeRoleAllowsAStudentWithNoData(t *testing.T)       { /* expect success */ }
```

**Step 2: Run them, confirm all four fail.**

Run: `go test ./service/ -run TestChangeRole -v`
Expected: compile error — `ChangeRole` does not exist.

**Step 3: Implement `ChangeRole`**, reusing the same serialization as
`ChangeStatus` so two concurrent admins cannot both demote the other. Refuse
with `conflictErr` for each invariant. Do **not** cascade — refuse.

**Step 4: Run.**

Run: `go test ./service/ -run TestChangeRole -v && go test ./... -count=1`
Expected: all PASS

**Step 5: Prove the cascade is not triggered** — the test that matters most.
After a refused demotion, assert the teacher's courses still exist.

**Step 6 (commit — HELD):**

```bash
git add src/backend-go/transport/http/routes/ src/backend-go/transport/http/handler/admin.go src/backend-go/service/user_admin.go src/backend-go/service/user_admin_test.go
git commit -m "feat(backend-go): add a guarded role-change endpoint"
```

---

### Task B.7: ~~`GET /admin/overview`~~ — CLOSED, not needed

**Resolved 2026-12-03 during execution. No backend work required.**

Every tile the Overview screen shows is already served by two existing,
already-tested endpoints. A dedicated endpoint would be redundant surface:

| Overview element | Already served by |
|---|---|
| "Users — N approved, M pending" | `GET /admin/users/summary` → `active`, `pending` |
| "Active classes — across N courses" | same → `classes`, `courses` |
| Pending registrations panel | `GET /admin/users?status=pending&limit=4` → `AdminUserRow` with `full_name`, `role`, `created_at` |
| "Literacy attempts" / "Average score" | **nothing** — no literacy backend exists |

So **Task D.2 composes the Overview from those two calls**, and renders the two
literacy tiles as static "Not measured yet" placeholders with no backend field
at all. When literacy is built it gets its own endpoint; nothing here needs to
change in anticipation of it.

**Prototype gap found here — D.2 must not try to build this.** The pending rows
in the design read "Teacher · Mathematics" and "Student · Grade 11". Neither
**subject** nor **grade** exists anywhere in the schema: `users` has only
`full_name`, `email`, `role`, `id_number`, `must_change_password`, `status`, the
audit columns and timestamps. Render role + `id_number` instead — which is what
the Users screen already does, and what the prototype's own "Personal email,
verify the ID" flag implies is the useful datum. Adding a subject or grade field
is a product decision and an Alembic migration, not part of this work.

### Task B.7 (original text, for reference): `GET /admin/overview`

**Files:**
- Modify: `routes.json`, `routes.go`, `handler/admin.go`
- Create: `src/backend-go/service/admin_overview.go`
- Test: `src/backend-go/service/admin_overview_test.go`

**Step 1: Write the failing test** asserting the response carries the stat tiles,
the pending-registration list, and **`null`** for both literacy figures.

```go
func TestOverviewReportsLiteracyAsNull(t *testing.T) {
	// literacy has no backend yet; the field must be present and null so
	// the UI needs no change when it lands.
}
```

**Step 2:** Run, confirm it fails.

**Step 3:** Implement. Reuse `UserSummary` (it already covers every tile except
literacy) and `AnalyticsService` — do not duplicate their aggregate SQL.

**Step 4:** Run.

Run: `go test ./... -count=1`
Expected: PASS

**Step 5 (commit — HELD):**

```bash
git add src/backend-go/transport/http/routes/ src/backend-go/transport/http/handler/admin.go src/backend-go/service/admin_overview.go src/backend-go/service/admin_overview_test.go
git commit -m "feat(backend-go): add an admin overview endpoint"
```

---

# PR C — CSV import

### Task C.1: Pure parse-and-validate function

Keep this a pure function over bytes so it is fully unit-testable with no
database and no HTTP.

**Files:**
- Create: `src/backend-go/service/user_import.go`
- Test: `src/backend-go/service/user_import_test.go`

**Step 1: Write the failing tests** — one per rule:

```go
func TestImportRejectsMissingColumns(t *testing.T)       {}
func TestImportRejectsBadRole(t *testing.T)              {} // only teacher|student
func TestImportRejectsAdminRole(t *testing.T)            {} // no bulk admin creation
func TestImportRejectsInvalidEmail(t *testing.T)         {}
func TestImportFlagsDuplicateIDWithinTheFile(t *testing.T) {}
func TestImportRejectsOver500Rows(t *testing.T)          {} // server-side cap
func TestImportStripsBOMAndCRLF(t *testing.T)            {} // Excel exports
func TestImportIsCaseInsensitiveOnHeaders(t *testing.T)   {}
```

`TestImportStripsBOMAndCRLF` is not padding — a CSV exported from Excel on
Windows begins with a UTF-8 BOM, which makes the first header `﻿full_name`
and silently fails the column check.

**Step 2:** Run, confirm all fail.

Run: `go test ./service/ -run TestImport -v`

**Step 3:** Implement `ValidateImport([]byte) ([]ImportRow, error)` returning a
per-row verdict (`ready`, or a reason string). Creates nothing.

**Step 4:** Run.

Run: `go test ./service/ -run TestImport -v`
Expected: all PASS

**Step 5 (commit — HELD):**

```bash
git add src/backend-go/service/user_import.go src/backend-go/service/user_import_test.go
git commit -m "feat(backend-go): add CSV parsing and validation for user import"
```

---

### Task C.2: The two endpoints

**Files:**
- Modify: `routes.json`, `routes.go` (`access` + `withBody`), `handler/admin.go`
- Modify: `src/backend-go/service/user_admin.go`

**Step 1: Write the failing handler tests** — multipart upload, the 500-row cap
enforced server-side, and a teacher/student receiving 403.

**Step 2:** Run, confirm failure.

**Step 3:** Implement:
- `POST /admin/users/import/validate` — dry run, creates nothing
- `POST /admin/users/import` — commits the rows that passed; returns
  `{created, skipped, passwords: [{email, temporary_password}]}`

**Passwords are returned once in this body and never persisted in plaintext or
logged.** There is deliberately no endpoint that can re-serve them. Confirm with:

Run: `grep -rn "temporary_password\|TemporaryPassword" src/backend-go/ | grep -i "log\|zerolog"`
Expected: no matches.

Also check the body-size limit — `middleware/body.go` exists; a 500-row CSV must
fit, and a hostile 100 MB upload must be rejected before parsing.

Run: `grep -n "Limit\|BodyLimit\|MaxBytes" src/backend-go/transport/http/middleware/body.go src/backend-go/main.go`

**Step 4:** Run.

Run: `go test ./... -count=1`

**Step 5 (commit — HELD):**

```bash
git add src/backend-go/transport/http/ src/backend-go/service/user_admin.go
git commit -m "feat(backend-go): add CSV user import validate and commit endpoints"
```

---

# PR D — Frontend

### Task D.1: Types and service methods

**Files:**
- Modify: `src/frontend/src/types/admin.types.ts`
- Modify: `src/frontend/src/services/admin.service.ts`
- Test: `src/frontend/tests/unit/` (extend the existing `api.test.ts` patterns)

**Step 1:** Add types mirroring the Go responses exactly — `AdminUserRow`
(`classes: string`, `last_active: string | null`), `AdminUserDetail`,
`AdminOverview` (literacy fields `number | null`), `ImportRow`, `ImportResult`.

**Step 2:** Add service methods: `getOverview`, `getUser`, `changeRole`,
`validateImport`, `commitImport`. Follow the existing object-literal style in
`admin.service.ts` — do not introduce a different pattern.

**Step 3:** Run.

Run: `cd src/frontend && bun test && bunx tsc --noEmit`
Expected: 174+ tests pass, no type errors.

**Step 4 (commit — HELD):**

```bash
git add src/frontend/src/types/admin.types.ts src/frontend/src/services/admin.service.ts
git commit -m "feat(frontend): add admin overview, detail and import service methods"
```

---

### Task D.2: Overview page

**Files:**
- Create: `src/frontend/src/app/(dashboard)/admin/page.tsx`
- Create: `src/frontend/src/components/admin/AdminOverview.tsx`
- Create: `src/frontend/src/components/admin/PendingRegistrations.tsx`
- Test: `src/frontend/tests/integration/AdminOverview.test.tsx`

**Step 1: Write the failing test**, following `TeacherDashboard.test.tsx`
exactly — MSW handler, `withQueryClient`, `mock.module` for `next/navigation`:

```tsx
it("renders 'Not measured yet' when literacy has no data", async () => {
  // overview returns literacy_attempts: null, average_score: null
  // assert the tile does NOT render "null", "0" or "NaN"
});
```

That assertion is the point of the task: a null literacy figure must not render
as `0`, which would read as a real measurement of zero.

**Step 2:** Run, confirm failure.

Run: `bun test tests/integration/AdminOverview.test.tsx`

**Step 3:** Build the components using **design-system tokens and
`components/ui/`** — `Card`, `Badge`, `EmptyState`. Do not port the prototypes'
inline styles; `globals.css` already defines the same palette
(`--primary: #782474`, `--accent: #F3E6F2`, `--accent-strong: #EBDDEA`).

**Step 4:** Run.

Run: `bun test && bunx tsc --noEmit`

**Step 5 (commit — HELD):**

```bash
git add "src/frontend/src/app/(dashboard)/admin/page.tsx" src/frontend/src/components/admin/ src/frontend/tests/integration/AdminOverview.test.tsx
git commit -m "feat(frontend): add the admin overview page"
```

---

### Task D.3: Users table — tabs, search, new columns

**Files:**
- Modify: `src/frontend/src/components/admin/AdminUsersScreen.tsx`
- Create: `src/frontend/src/components/admin/UsersTable.tsx`
- Test: `src/frontend/tests/integration/AdminUsersScreen.test.tsx`

**Step 1: Write the failing tests:**
- the two tabs switch between all users and pending
- search is debounced and sent as `q` (the backend already supports it)
- role chips filter
- `last_active: null` renders "No chat activity", **not** a bare dash
- the pending tab's approve/reject call the existing endpoints

**Step 2:** Run, confirm failure.

**Step 3:** Implement with `components/ui/tabs`, `table`, `input`, `pagination`.
Reuse the existing `UserStatusBadge` and `UserActions` rather than new ones.

**Step 4:** Run.

Run: `bun test && bunx tsc --noEmit`

**Step 5 (commit — HELD):**

```bash
git add src/frontend/src/components/admin/ src/frontend/tests/integration/AdminUsersScreen.test.tsx
git commit -m "feat(frontend): add tabs, search and new columns to the admin users table"
```

---

### Task D.4: User detail page

**Files:**
- Create: `src/frontend/src/app/(dashboard)/admin/users/[userId]/page.tsx`
- Create: `src/frontend/src/components/admin/UserDetail.tsx`
- Create: `src/frontend/src/components/admin/LearningActivityCard.tsx`
- Test: `src/frontend/tests/integration/UserDetail.test.tsx`

**Step 1: Write the failing tests:**
- account card renders email, ID, role, audit attribution
- reset-password shows the one-time password panel (reuse `TemporaryPasswordDialog`)
- suspend/reactivate toggles
- **a 409 from role change surfaces the server's message** rather than a generic
  error — this is how an admin learns *why* a demotion was refused
- literacy figures render "Not measured yet"

**Step 2:** Run, confirm failure.

**Step 3:** Implement. Role change uses `ui/select` + `ui/confirm-dialog`, since
it is a privileged, hard-to-reverse action.

**Step 4:** Run.

Run: `bun test && bunx tsc --noEmit`

**Step 5 (commit — HELD):**

```bash
git add "src/frontend/src/app/(dashboard)/admin/users/[userId]/" src/frontend/src/components/admin/ src/frontend/tests/integration/UserDetail.test.tsx
git commit -m "feat(frontend): add the admin user detail page"
```

---

### Task D.5: CSV import wizard

**Files:**
- Create: `src/frontend/src/components/admin/CsvImportDialog.tsx`
- Test: `src/frontend/tests/integration/CsvImportDialog.test.tsx`

**Step 1: Write the failing tests:**
- three steps: upload → preview → done
- preview shows per-row verdicts, invalid rows visually distinct
- "Import N users" counts only valid rows
- the passwords CSV is generated **client-side** from the import response
- re-opening the dialog after it closes does **not** re-expose the passwords

**Step 2:** Run, confirm failure.

**Step 3:** Implement with `ui/dialog`. Build the CSV with a `Blob` and
`URL.createObjectURL`; revoke the URL on unmount.

**Step 4:** Run the full suite plus lint and build.

```bash
cd src/frontend && bun test && bunx tsc --noEmit && bun run lint && bun run build
```
Expected: all pass.

**Step 5 (commit — HELD):**

```bash
git add src/frontend/src/components/admin/CsvImportDialog.tsx src/frontend/tests/integration/CsvImportDialog.test.tsx
git commit -m "feat(frontend): add the CSV user import wizard"
```

---

# Final verification

Before calling this done — per the `verification-before-completion` skill,
evidence before assertions:

```bash
# Both suites, from the repo root
cd src/backend-go && go vet ./... && go test ./... -count=1
cd ../frontend && bun test && bunx tsc --noEmit && bun run lint && bun run build
cd ../backend && uv run pytest tests/unit -q     # must still pass: B.1 touched models/user.py
```

Then the real thing, in a browser, against the Go API:

```bash
docker compose up -d --build db api
docker compose exec -T api python - < src/backend/db/seed.py
docker compose -f docker-compose.yml -f docker-compose.go.yml up -d --build api-go frontend
open http://localhost:3000/admin
```

Sign in as `admin@example.com` / `Password123!` and walk all three screens. The
`debugging-rendered-output` skill applies here: a passing test is not evidence
these screens render correctly.

Finally, use `full-stack-check` (the repo's own skill) — it is what CI runs.

## Nothing in this plan covers

- Admin **Settings** — its own design, not started
- **Tutor agents** and **Literacy test** pages — no backend exists; `RoleShowcase.tsx`
  advertises both
- **Admin-Courses / Admin-Classes** — no prototypes provided
- **Rate limiting** on the new routes, `import` included — pre-existing gap,
  deliberately deferred, but worth raising before this ships publicly
