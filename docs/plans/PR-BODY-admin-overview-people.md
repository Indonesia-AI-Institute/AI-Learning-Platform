## Summary

Builds the admin **Overview**, **Users** and **User detail** screens from the
design prototypes, end to end, on the Go API. Settings is deliberately not here
— it is bigger than these three combined and needs its own design.

**Made the Go API shippable first.** `src/backend-go` is the backend the web app
must run against (it alone implements the admin role and account approval), but
nothing in `.github/` referenced it and `docker-compose.prod.yml` had no service
for it. Anything built on it had nowhere to deploy. It now has a unit-test job,
a PR image build and GHCR publication alongside the other two images.

**Backend (`src/backend-go`).** A user-detail endpoint, a guarded role change,
`class_count` / `class_names` / `last_active` on the users list, and CSV bulk
import. One Alembic revision (`1195ce546d23`) adds `users.status_changed_by` /
`status_changed_at` so a privileged action on an account is attributable;
`utils.SchemaRevision` is bumped to match.

**Frontend (`src/frontend`).** Two columns and a Manage link on the existing
users table, a new user-detail page, and the CSV import wizard. The table's
tabs, search, role filter, pagination and status actions already existed and
were left alone.

### Bugs found and fixed along the way

- **The users table pushed its own Actions column off-screen.** Adding two
  columns took the table to 1383px inside a 1154px container — the Manage link
  sat at x=1488, so Manage, Approve, Reject, Suspend and Reset password were all
  unreachable at 1440px, 1280px and 1024px. **195 passing tests, `tsc`, ESLint
  and the production build all went green with this broken**, because happy-dom
  has no layout engine. Caught by a screenshot, fixed by width-capping two
  cells.
- **`seed.py` could not produce a usable database for the Go API.** It never set
  `status`, so every seeded account fell to the `PENDING` server default and was
  refused at sign-in with a coded 403 — it only worked against the Python API,
  which ignores status. It also seeded no admin, making the admin screens
  unreachable after a fresh seed. Both fixed; the file was untracked and is now
  committed.
- **A refused role change left the UI looking half-applied** — the select kept
  showing the attempted role next to an error saying it had not applied. It now
  reverts to the account's real role.
- **The Go backend pins the Alembic revision it was written against**
  (`utils.SchemaRevision`) and nothing asserts it, so a migration silently puts
  the service into a "schema differs" warning. Bumped with the migration.

### Decisions worth reviewing

- **Role change is guarded, not cascading.** It would otherwise have gone
  through a bare `UPDATE` with no checks, leaving courses owned by a
  non-teacher. All four guards run inside the existing advisory lock. Note
  `teacher → admin` is deliberately allowed even with courses owned, because an
  admin manages every course, so nothing is orphaned.
- **CSV arrives as a JSON string, not a multipart upload.** There is no
  multipart handling anywhere in this service, and `ParseBody` already handles
  bodies to 10MB and feeds the pydantic-shaped error pipeline. A 500-row file is
  ~40KB.
- **The import has no transaction, by design.** Temporary passwords exist only
  in the response already sent; rolling back would destroy accounts nobody has
  the password for. `created` and `skipped` are counted from the rows after the
  work, so the report always matches reality.
- **Passwords are shown once and are unrecoverable** — not persisted, not
  logged, no endpoint can re-serve them. The download is built in the browser
  from that one response.
- **Literacy fields are present and always `null`.** There is no literacy
  backend; the UI reads "Not measured yet" rather than `0`, which would look
  like a real score.
- **Two planned endpoints were dropped as unnecessary** after reading the
  existing code: a dedicated `/admin/overview` (two existing endpoints already
  cover every tile) and a parity-suite exclusion (a `//go:build parity` tag
  already handles it).

### Known limitation, not fixed here

**A 500-row import takes ~42 seconds.** bcrypt at cost 12 is ~335ms per account
(measured twice), and that cost factor is deliberately shared with the Python
backend, so it cannot be lowered. The worker pool gets 500 rows to ~42s, the UI
warns the admin and the client timeout is 180s — but if real imports approach
the cap, **lower the cap** (~150 rows ≈ 12s) rather than lengthening timeouts.
Related: `users.id_number` has no unique index, so its duplicate check is
advisory only; email is index-backed and safe.

## Test plan

**Automated — all green**

- [x] `cd src/backend-go && go test ./... -count=1` → **97 pass**, 11 packages (was 73)
- [x] `go vet ./...` → clean · `gofmt -l .` → clean · `go test -race` → clean
- [x] `cd src/frontend && bun test` → **211 pass, 0 fail** (was 174)
- [x] `bunx tsc --noEmit` → clean
- [x] `bun run lint` → 8 warnings, **0 errors** — unchanged from `main`'s baseline
- [x] `bun run build` → compiles, 21 static pages
- [x] Alembic `upgrade head → downgrade -1 → upgrade head` round-trips cleanly
- [x] The new "select reverts on refusal" test was **mutation-checked**: it fails
      with the fix removed, passes with it
- [x] `cd src/backend-go && make parity` → `TestGoAuth` pass, `TestParity`
      pass: **156 steps identical, 17 deliberate differences checked**. Required
      by `backend-go/CLAUDE.md` Rule 1, since `6b558ad` changed the shared
      `repository.ChangeStatus`. Run locally only: CI has no Go integration job.

**Live API, against a real database**

- [x] `class_count` / `class_names` / `last_active` return real values (one
      teacher 5 classes, one student 6 class names + a real timestamp; `null`
      for everyone who does not chat)
- [x] detail endpoint → `total_sessions: 2`, `total_prompts: 3`, audit fields
      `null`, both literacy fields `null`
- [x] role guards, with accurate counts:
      - teacher owning courses → student → **409** *"This user still owns 7 courses…"*
      - student with enrollments → teacher → **409** *"…still enrolled in 6 classes…"*
      - admin demoting themselves → **409**
      - unknown role → **422**, pydantic-shaped
- [x] full registration → `PENDING` (no token issued) → appears for approval

**In a real browser (Playwright + Chrome, containers rebuilt)**

- [x] signed in as an admin and walked all three screens
- [x] users table measured at 1440 / 1280 / 1024px — Manage and the action
      buttons visible at 1440 and 1280 after the fix (1024 falls back to the
      container's horizontal scroll)
- [x] a 409 renders verbatim on screen **and** the Account card still shows the
      unchanged role, proving the write was refused rather than merely reported
- [x] CSV wizard driven end to end with a 3-row file (2 valid, 1 clashing
      email): preview showed *"2 ready, 1 needs a fix"* and named the clash, the
      button read *"Import 2 users"*, the result read *"2 accounts created, 1
      skipped."*
- [x] database confirmed afterwards: 2 rows `ACTIVE` with
      `must_change_password = true`, clashing row **not** created
- [x] no page errors in the console

**Not done — call before merge**

- [ ] Python `pytest` was run only inside the API container (no `uv` on the dev
      machine). Note `tests/unit/test_config.py::test_default_values_for_optional_settings`
      fails locally for **anyone with a populated `.env.be`**, because
      `core/config.py` eagerly `load_dotenv()`s it — pre-existing, untouched by
      this PR, and green in CI where no `.env.be` exists.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
