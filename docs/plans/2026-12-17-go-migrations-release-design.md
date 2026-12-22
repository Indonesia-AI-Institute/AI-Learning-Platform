# WP-15: No Python left (goose migrations, Go release tool) — design and plan

**Date:** 2026-12-17
**Status:** approved 2026-12-22 (user: "setuju"), with the four updates below.
**Updates at approval (2026-12-22):**
1. Baseline is Alembic head `c8f3a1d7e5b2` (`analytics_events`, WP-11, merged
   in v3.7.0); WP-13a/13b added no revision. `SchemaRevision` on `main` v3.8.0
   is `c8f3a1d7e5b2`.
2. Branch off `main` v3.8.0; rebased on `main` once PR #25 (WP-13b) merges
   (it touches no schema or workflow file that this WP changes, apart from the
   version line in `src/backend/pyproject.toml`, which this WP deletes).
3. WP-16's image scans (D-039): `test-build-migrate` in `pr-validate.yml` and
   `build-migrate` in `release.yml` (build, push by digest, Trivy) are removed;
   `tag-images`, `update-release-notes` and the summary handle two images
   (`-api-go`, `-frontend`); the scan gate stays on both.
4. Scheduled 22–23 Dec (E7–E8, both free); E12 (31 Dec) stays the release.
**WP:** WP-15 (`/Users/Project/IAII/docs/roadmap.md`)
**Sources:**
- PRD pages: p.9–10 (architecture: Go API, workers and scheduler)
- Design prototypes: none
- Decisions: D-033 (this WP, decided 2026-12-17), D-002 (Python API
  retired; Alembic kept, overridden by D-033), D-016 (one binary, several
  commands)

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| ARCH-API | The backend is Go | The schema migrations run from the Go binary too (`backend-go migrate`); no Python image, runtime or test suite is left | D-033 |

No user-facing behaviour changes. Every route, response and screen stays
as it is.

**Out of scope here:**
- Python-era names that are only names: the `.env.be` variable names,
  the pydantic-shaped error bodies the web app reads (Go rule 5) and the
  `bcrypt_sha256` password hash format. These are contracts with the web
  app and existing data, not Python code.
- Old plans in `docs/plans/` that mention Alembic: history, not changed.
- The frontend's `package.json` version, which is not kept in sync today
  either.

## Decisions (D-033, made 2026-12-17)

- Q-1 = A: release with a Go tool in the repo (`tools/release`), keeping
  today's CHANGELOG and branded release notes.
- Q-2 = A: goose with one baseline; databases at Alembic head are
  stamped, older ones refused.
- Q-3 = A: `migrate` is a fourth command of the Go binary; the
  `-migrate` image and `src/backend` are removed.
- Q-4 = A: built after the WP-10 PR, on its own branch off `main`
  (`chore/go-migrations-release`), on the free days E7–E8 (22–23 Dec). WP-11 merged in v3.7.0, so its
  revision `c8f3a1d7e5b2` is the Alembic head the baseline is built from.

## Python today, and what replaces it

| Today | After WP-15 |
|---|---|
| `src/backend/` (Alembic, SQLAlchemy models, `pyproject.toml`, `uv.lock`, `Dockerfile`) | `src/backend-go/migrations/` (goose SQL files, embedded); `src/backend` removed |
| `ghcr.io/...-migrate` image (`alembic upgrade head`) | `ghcr.io/...-api-go` with `command: ["migrate"]` |
| CI `test-schema-migrations` (uv, 25 pytest tests) | CI `test-schema-migrations` (Go, real Postgres, `go test ./migrations/`) |
| `pr-validate.yml` and `release.yml` build, scan (Trivy, D-039) and push `-migrate` | no `-migrate` job; tagging, release notes and the summary list two images |
| `utils.SchemaRevision` checked against `alembic_version` | the newest embedded migration checked against goose's version table |
| `release.yml`: setup-python, `pip install python-semantic-release`, `semantic-release version/publish` | setup-go, `go run ./tools/release` |
| `pyproject.toml` (root) and `templates/*.j2` | `tools/release/` (its own Go module) with `text/template` files |
| version written to `src/backend/pyproject.toml` | the git tag is the version; nothing else is written |

## Data

### The baseline

`src/backend-go/migrations/00001_baseline.sql` is the schema at Alembic
head `c8f3a1d7e5b2`, built once:

1. A fresh Postgres 15 (the version in both compose files and CI), with
   `alembic upgrade head` run on it from the current `src/backend`. Not
   the dev database, so no local drift gets in.
2. `pg_dump --schema-only --no-owner --no-privileges`, without the
   `alembic_version` table and the `SET`/`SELECT pg_catalog` lines, as the
   goose `Up` section.
3. `pg_dump --data-only` of the same database, without `alembic_version`:
   any rows the revisions seed (the class-centric and school settings
   revisions insert rows) go at the end of `Up`.
4. No `Down` for the baseline (goose: `-- +goose Down` empty, refused at
   run time with a clear message). Every later migration has a `Down`.

`00002_drop_alembic_version.sql`: `DROP TABLE IF EXISTS alembic_version`,
so a stamped database and a new one end up identical.

### The `migrate` command

`backend-go migrate`, run by compose before `api`, `worker` and
`scheduler`, as `migrate` is today:

1. Reads only `DATABASE_URL` (it runs before the full config check, so a
   missing `S3_*` or `REDIS_URL` does not stop it), and connects with the
   same DSN code as the API (`utils.PostgresDSN`).
2. Takes a Postgres advisory lock, so two `migrate` runs cannot apply the
   same file twice.
3. Decides:
   - goose's table exists → `goose up`.
   - no goose table, `alembic_version` holds `c8f3a1d7e5b2` → create the
     goose table, record `00001` as applied without running it (the
     stamp), then `goose up` (which runs `00002` onwards). No row of data
     is touched.
   - no goose table, `alembic_version` holds another revision → exit 1
     with "database is at Alembic revision <x>, not c8f3a1d7e5b2: upgrade
     it with the v3.x -migrate image first, then run migrate again".
     Nothing is changed.
   - neither table, no tables in `public` → `goose up` from `00001`.
   - neither table, but other tables exist → exit 1, nothing changed.
4. Logs each file applied and the version reached; exit 0.

### The schema check at start

`utils.CheckSchema` reads goose's current version and compares it with
the newest file embedded in the binary (no hand-kept constant any more,
so `SchemaRevision` goes). A mismatch still only logs a warning, as now.

## Rules

- The schema belongs to `src/backend-go/migrations` (goose). Never
  AutoMigrate; DDL only in a migration file. A new file is
  `NNNNN_<what>.sql` with `Up` and `Down`, and `model/entities.go`
  changes in the same commit (Go rule 2 rewritten).
- A file that has been released is never edited; a fix is a new file.

## API

No route changes.

## Release tool (`tools/release`)

A separate Go module at the repo root (`tools/release/go.mod`), so the
backend's module stays the app only.

```
go run ./tools/release            # real run in release.yml
go run ./tools/release --dry-run  # prints the next version and the notes
```

1. Finds the newest `v*` tag and the commits since it (first parent of
   `main`).
2. Parses them as conventional commits with today's settings: `feat` →
   minor; `fix`, `perf`, `refactor` → patch; `BREAKING CHANGE:` or `!` →
   major; the other allowed types (`docs`, `style`, `test`, `chore`,
   `ci`, `build`, `revert`) bump nothing. No bump → writes
   `released=false` to `$GITHUB_OUTPUT` and stops.
3. Prepends the new section to `CHANGELOG.md` in today's format: `##
   vX.Y.Z (date)`, `### Features` / `### Bug Fixes` / `### Performance
   Improvements` / `### Refactoring` / `### Breaking Changes`, each entry
   the subject with its first letter capitalised and the short hash
   linked, then the body wrapped at 100 columns with a 2-space hanging
   indent.
4. Commits `CHANGELOG.md` as `X.Y.Z` ("Automatically generated by
   tools/release" in the body), tags `vX.Y.Z`, pushes both.
5. Creates the GitHub Release through the REST API with `GH_TOKEN`; the
   body is the branded template ported from `.release_notes.md.j2` (the
   header, the "Getting started" link, the same sections). The
   `update-release-notes` job still appends "## Images" afterwards.
6. Writes `released`, `version` and `tag` to `$GITHUB_OUTPUT`, the outputs
   `release.yml` reads today.

## Frontend

None.

## Tests

- **Go, migrations** (`src/backend-go/migrations`, real Postgres from
  `POSTGRES_TEST_URL`, skipped without it, like the Redis and MinIO
  tests; table-driven per rule 13):
  - the `migrate` decision table: empty database → all files applied;
    run again → nothing applied; Alembic head with data → stamped, row
    counts unchanged, `alembic_version` gone; older Alembic revision →
    refused, nothing changed; foreign tables without either version
    table → refused; two runs at once → one applies, the other waits and
    applies nothing.
  - the schema rules the pytest suite checks today, against the baseline:
    AI settings limits, connection names unique ignoring case, a
    connection in use cannot be deleted, prompt versions unique per kind;
    `effective_level` (teacher over AI) and the ICAP limits; revisions
    follow the chat and stay when the reviser goes; one chat per task;
    scheduler runs, school settings, literacy, task and chat images
    round trips. The data-move tests (class-centric move, sessions merge,
    title backfill, instructions to HTML) and the downgrade tests are
    not ported: they test the upgrade from revisions older than the
    baseline, which no database can run any more.
  - every GORM model in `model/entities.go` has its table and columns in
    the migrated schema (drift check).
- **Go, unit:** the `CheckSchema` comparison; `go vet` and `go test -race
  ./...` as usual.
- **Release tool** (table-driven): commit parsing, the bump table, no
  release, the first-letter rule, wrapping; golden tests that render the
  v3.4.0 and v3.3.0 sections from their real commits and compare them
  with `CHANGELOG.md`; the release notes header. `--dry-run` on the
  branch prints the expected next version.
- **One-time proof** (kept in `evidence/<date>-go-migrations/`):
  - a fresh database from Alembic head and a fresh database from goose:
    `pg_dump --schema-only` of both, minus the version tables, diff
    empty.
  - a copy of the dev database (`pg_dump` / restore into a scratch
    database, never the dev database itself): row counts per table
    before, `migrate` (stamp), row counts after, equal; then the API
    started on it answers `/health/ready` 200.
- **E2E (Playwright):** `docker compose up -d --build` with the new
  `migrate` service on a fresh volume and on the existing dev volume;
  then a short role smoke (admin Dashboard, teacher class detail,
  student chat page loads) with screenshots and video. It needs
  temporary accounts (1 admin, 1 teacher, 1 student) and no LLM calls:
  asked before the run, deleted after (`left_over = 0`).
- **Frontend:** lint, build and tests, unchanged, to show nothing moved.

## Order of work

1. Branch `chore/go-migrations-release` off `main` v3.8.0 (Alembic head
   `c8f3a1d7e5b2`); rebase on `main` after PR #25 merges.
2. Build the baseline from a fresh Alembic head; the schema diff proof.
3. `migrations` package (embed, goose, the decision table, advisory
   lock) and its Postgres tests; the `migrate` command in `main.go`;
   `CheckSchema` on goose.
4. Port the schema-rule tests; the entities drift check.
5. Compose (dev and prod): `migrate` on the `-api-go` image; the Go
   Dockerfile comments.
6. CI: `test-schema-migrations` on Go and Postgres; drop the `-migrate`
   build in `pr-validate.yml` and `release.yml`; release notes images.
7. `tools/release` with its tests and templates; `release.yml` on it;
   `--dry-run` on the branch.
8. Remove `src/backend`, `pyproject.toml`, `templates/`, the Python lines
   in `.gitignore`.
9. Docs and skills (below); `full-stack-check`; dev DB copy proof; the
   compose E2E.

## Docs to update

- Repo: root `CLAUDE.md` (layout, rule 4 on versioning, testing, the
  known gaps), root `README.md` (setup, deploy: the prod compose file
  changes and an existing database must be at `c8f3a1d7e5b2` first),
  `src/backend-go/CLAUDE.md` rule 2 and its intro, `src/backend-go/README.md`
  (commands, schema), `main.go` and `model/entities.go` comments,
  `src/backend/CLAUDE.md` removed, `src/frontend/README.md`; the skills
  that run Alembic, pytest or semantic-release: `full-stack-check`,
  `release`, `docs-sync-check`, `new-feature`, `open-pr`,
  `security-check`, and `src/frontend/.claude/skills/new-service`.
- Workspace: `docs/templates/plan.md` (the Data section names Alembic),
  `.claude/agents/planner.md`, `docs/status.md` ARCH-API, the WP-15 row
  in `docs/roadmap.md`, `docs/schedule.md` (E7–E8) and `docs/worklog.md`.

## As built (2026-12-22)

Built on `chore/go-migrations-release` off `main` v3.8.0, uncommitted.
Evidence: `/Users/Project/IAII/evidence/2026-12-22-go-migrations/`.

- **Baseline:** `migrations/00001_baseline.sql` from a fresh Postgres 15
  upgraded by the v3.8.0 `-migrate` image (built from `main`, not the dev
  database). The 16 IN-list CHECKs are written as `col IN (...)`, as Alembic
  created them: pg_dump's `= ANY ((ARRAY[...])::text[])` form re-parses into
  a different text, so the schema diff would not be empty otherwise. The
  seeds (default tutor agent, school settings) use `gen_random_uuid()` and
  defaults like their revisions. Its Down raises ("restore a backup").
- **`migrate`:** `migrations.Run` with the decision table as `Decide` (pure,
  unit-tested) and the stamp in one transaction (goose's own table DDL);
  goose v3.30.2 Provider API, no global state. goose needs pgx v5.12.0
  (was 5.10.0).
- **Tests:** the pytest rules ported as `TestSchemaRefuses` (41, each must
  be refused by Postgres with SQLSTATE class 23/22, not a broken statement)
  and `TestSchemaKeeps` (21); `TestModelsMatchSchema` (23 models).
- **Release tool:** ported from the python-semantic-release 9.21.2 source,
  not from its docs: commits come from `git log --topo-order HEAD`, each
  belonging to the newest tag at or below it (merged branches included,
  not first-parent as this plan first said); sections sorted by name;
  only the first commit of a section is read for Breaking Changes (a quirk
  of PSR's template, kept); the first word of a subject is capitalised and
  the rest of that word lowered ("UX" -> "Ux"). Golden tests: all 25
  releases and the whole `CHANGELOG.md` byte-equal; release notes of
  v3.8.0 and v3.0.0 equal to the real bodies. It runs as
  `go -C tools/release run .` (it moves to the repo's top folder).
- **CI:** `test-release-tool` job in `test-unit.yml` (fetch-depth 0); the
  schema job is `go test -race ./migrations/` with `POSTGRES_TEST_URL`.
- **`.gitignore`:** the GitHub Python template replaced by the env rules
  and generic build/coverage entries; nothing else became tracked.
- **Version (user, 22 Dec):** commit as `feat!:` with a `BREAKING CHANGE:`
  footer → v4.0.0: an old `docker-compose.prod.yml` with the new `-api-go`
  image does not start (no `goose_db_version`). Upgrade steps in the root
  README ("Upgrading from Alembic").
- **E2E (user, 22 Dec: on the dev volume):** the dev database was stamped
  (backup in `/Users/Project/IAII/backups/`); the v3.x `-migrate` image no
  longer works on it.
