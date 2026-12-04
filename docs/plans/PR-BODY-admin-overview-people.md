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
tabs, search, role filter and pagination already existed and were left alone;
its per-row status buttons moved into a row menu to make room (see below).

### Bugs found and fixed along the way

- **The users table pushed its own Actions column off-screen.** Adding two
  columns took the table to 1383px inside a 1154px container — the Manage link
  sat at x=1488, so Manage, Approve, Reject, Suspend and Reset password were all
  unreachable at 1440px, 1280px and 1024px. **195 passing tests, `tsc`, ESLint
  and the production build all went green with this broken**, because happy-dom
  has no layout engine. Caught by a screenshot. A first fix (width-capping
  two cells) was **not enough** — re-measured, the All tab was still 1175px in
  a 994px container at 1280px, because active and suspended rows stack two
  buttons. Fixed in `11d1f40`:
  - the row's status actions (approve, reject, suspend, reactivate, reset
    password) live in a per-row **⋯ menu**, so the Actions column is one
    narrow width whatever the status. Manage stays a link; the detail page
    and the overview keep their inline buttons, where there is room;
  - the Actions column is **pinned** to the right edge of the table's scroll
    area, so where the table still has to scroll (1024px) Manage and the
    menu stay on screen;
  - Name and Classes are capped tighter and "No chat activity" may wrap.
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

## Screenshots

Taken on 2026-12-04 from the dev stack with the Go overlay, both images rebuilt
from `314d0be`, Chrome headless via Playwright at 1440×900 (one at 1280×900).
Signed in as a temporary admin created for the run and deleted afterwards. The
role change was refused by the server and the CSV run used only the dry-run
endpoint, so taking them changed nothing in the database.

**Overview** — stat tiles and the pending registration

![Overview](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/blob/pr-assets/admin-overview-people/admin/01-overview.png?raw=true)

**Users table, after the fix (`11d1f40`)** — All tab at 1440, 1280 and 1024px.
No horizontal scroll at 1440 or 1280; at 1024 the other columns scroll under
the pinned Actions column

![Users at 1440px, fixed](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/blob/pr-assets/admin-overview-people/admin/08-after-all-1440.png?raw=true)

![Users at 1280px, fixed](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/blob/pr-assets/admin-overview-people/admin/08-after-all-1280.png?raw=true)

![Users at 1024px, fixed](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/blob/pr-assets/admin-overview-people/admin/08-after-all-1024.png?raw=true)

The row menu (an active account), and Suspend still asking first:

![Row menu open](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/blob/pr-assets/admin-overview-people/admin/08-after-menu-open-1280.png?raw=true)

![Suspend confirmation from the menu](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/blob/pr-assets/admin-overview-people/admin/08-after-suspend-confirm-1280.png?raw=true)

<details><summary>Before the fix: All tab at 1440px and 1280px</summary>

At 1440px the Actions column runs past the container's right edge; at 1280px
Manage is cut to "Ma" and every action button is outside the visible area.

![Users at 1440px, before](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/blob/pr-assets/admin-overview-people/admin/02-users-1440.png?raw=true)

![Users at 1280px, before](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/blob/pr-assets/admin-overview-people/admin/03-users-1280.png?raw=true)

</details>

**User detail** — account, guarded role change, password and access, learning
activity

![User detail](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/blob/pr-assets/admin-overview-people/admin/04-user-detail.png?raw=true)

**Role change** — confirmation, then the server's 409 shown verbatim, with the
select back on the account's real role ("Teacher")

![Role change confirmation](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/blob/pr-assets/admin-overview-people/admin/05a-role-change-confirm.png?raw=true)

![Role change refused](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/blob/pr-assets/admin-overview-people/admin/05-role-change-refused.png?raw=true)

**CSV import** — step 1, then the dry-run preview: 2 ready, 1 clashing email
named, button reads "Import 2 users"

![CSV import, step 1](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/blob/pr-assets/admin-overview-people/admin/06-csv-step1.png?raw=true)

![CSV import, preview](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/blob/pr-assets/admin-overview-people/admin/07-csv-preview.png?raw=true)

## Test plan

**Re-verified on `314d0be` (2026-12-04), outputs read from the runs**

- [x] `cd src/backend-go && go vet ./...` → clean · `gofmt -l .` → no files
- [x] `go test ./... -count=1` → **97 passed in 11 packages**, 0 failed
- [x] `cd src/frontend && bun test` → **211 pass, 0 fail**, 427 `expect()` calls, 24 files
      (on `11d1f40`: **219 pass, 0 fail**, 439 `expect()` calls — see the
      layout fix below)
- [x] `bunx tsc --noEmit` → no errors
- [x] `bun run lint` → **0 errors**, 8 warnings (`main`'s baseline)
- [x] Go API and frontend Docker images rebuilt from the branch
      (`docker compose -f docker-compose.yml -f docker-compose.go.yml up -d --build`,
      which runs the frontend's production build) → both containers healthy
- [x] `cd src/backend-go && make parity` → `TestGoAuth` pass, `TestParity`
      pass: **156 steps identical, 17 deliberate differences checked** (required by
      `backend-go/CLAUDE.md` Rule 1, since `6b558ad` changed the shared
      `repository.ChangeStatus`; local only — CI has no Go integration job)
- [x] in the browser: `PATCH /admin/users/{id}/role` for a teacher who owns 7
      courses → **409** `{"detail":"This user still owns 7 courses. Reassign or
      delete them before changing the role."}`; afterwards the database still
      has that account as `TEACHER`
- [x] in the browser: `POST /admin/users/import/validate` → 200, preview shows
      the verdicts above; afterwards none of the CSV's rows exist in the database
- [x] the only console error in the whole run is the browser's own log line for
      that expected 409

**Users-table layout fix (`11d1f40`), verified 2026-12-04**

- [x] 7 new integration tests for the row menu (items per status ×4, actions
      kept out of the row, approve from the menu, suspend asks first), plus the
      own-row "You" case. The 7 were **written first and failed** against the
      old buttons, then pass
- [x] `bun test` → **219 pass, 0 fail** · `tsc` → no errors · lint → 0 errors,
      8 warnings (baseline) · frontend image rebuilt (production build) → healthy
- [x] measured in Chrome on the rebuilt image, table width / container width,
      and where the last control in the Actions column ends against the
      container's right edge:

      | tab     | 1440px                 | 1280px                | 1024px                      |
      |---------|------------------------|-----------------------|-----------------------------|
      | before  | All: 1175 / 1154 ✗     | All: 1175 / 994 ✗     | All: 1175 / 738 ✗           |
      | All     | 1154 / 1154 ✓          | 994 / 994 ✓           | scrolls; controls end 975 < 992 ✓ |
      | Active  | 1154 / 1154 ✓          | 994 / 994 ✓           | scrolls; controls end 975 < 992 ✓ |
      | Waiting | 1154 / 1154 ✓          | 994 / 994 ✓           | scrolls; controls end 975 < 992 ✓ |

- [x] menu driven in Chrome: an active row offers *Suspend, Reset password*, a
      pending row *Approve, Reject*; Suspend opens the same confirmation as
      before and Cancel sends **no request** (no non-GET request in the run);
      no page errors

**From development, before this re-verification**

Automated:

- [x] `cd src/backend-go && go test ./... -count=1` → **97 pass**, 11 packages (was 73)
- [x] `go vet ./...` → clean · `gofmt -l .` → clean · `go test -race` → clean
- [x] `cd src/frontend && bun test` → **211 pass, 0 fail** (was 174)
- [x] `bunx tsc --noEmit` → clean
- [x] `bun run lint` → 8 warnings, **0 errors** — unchanged from `main`'s baseline
- [x] `bun run build` → compiles, 21 static pages
- [x] Alembic `upgrade head → downgrade -1 → upgrade head` round-trips cleanly
- [x] The new "select reverts on refusal" test was **mutation-checked**: it fails
      with the fix removed, passes with it

Live API, against a real database:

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

In a real browser (Playwright + Chrome, containers rebuilt):

- [x] signed in as an admin and walked all three screens
- [x] users table measured at 1440 / 1280 / 1024px — superseded by the
      layout fix above, which found the first fix incomplete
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
