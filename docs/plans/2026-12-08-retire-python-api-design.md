# WP-12: Retire the Python API — design and plan

**Date:** 2026-12-08
**Status:** approved 2026-12-08 (migrate image name `ai-learning-platform-migrate`)
**WP:** WP-12 (`/Users/Project/IAII/docs/roadmap.md`)
**Sources:**
- PRD pages: p.9–10 (architecture: Next.js, Go API, Go workers, Scheduler,
  Redis, PostgreSQL; no Python service)
- Design prototypes: none (no screen changes)
- Decisions: D-002 = A (2026-12-08), D-001 = A (WP-1 follows right after)

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| ARCH-API | One Go API serves the web app (REST + SSE) | The Go API becomes the only API, on port 8000 in dev and prod | D-002 |
| ARCH-* | No Python service in the architecture | The FastAPI app, its tests and its image are removed | D-002 |

**Out of scope here:** Redis, workers, Scheduler, MinIO (WP-4); the
class-centric schema (WP-1, which needs this WP first).

## What stays, what goes

**Stays: Alembic as the schema tool.** The schema history
(`src/backend/alembic/versions/`, 20+ revisions) keeps working on
existing databases. `src/backend/` shrinks to a schema-only project:

```
src/backend/
  alembic/  alembic.ini
  models/          SQLAlchemy models, metadata for autogenerate only
  db/base.py       declarative Base
  core/config.py   trimmed to DATABASE_URL (POSTGRES_*)
  pyproject.toml   alembic, sqlalchemy, asyncpg, pydantic-settings only
  Dockerfile       slim image whose command is `alembic upgrade head`
  README.md, CLAUDE.md   rewritten: "schema only, how to add a revision"
```

**Goes:** `main.py`, `api/`, `auth/`, `services/`, `repositories/`,
`schemas/`, `agents/`, `llm/`, `guardrails/`, `observability/`, `utils/`,
`tests/`, `entrypoint.sh` (the `uvicorn` half), and in Go
`tests/parity/`, the `make parity` target and the `divergent` lists.

## Compose (repo CLAUDE.md rules 1 and 2 still hold: two env files, dev and prod differ on purpose)

- **Dev `docker-compose.yml`:**
  - `api` becomes the Go API (build `./src/backend-go`), on `8000:8000`.
  - New one-shot `migrate` service (build `./src/backend`, runs
    `alembic upgrade head` and exits). `api` waits on it with
    `condition: service_completed_successfully`.
  - The frontend keeps `http://localhost:8000/api/v1`.
- **`docker-compose.go.yml`:** deleted. The Go API is the default now.
- **Prod `docker-compose.prod.yml`:**
  - The Python `api` service is dropped.
  - `migrate` pulls `ghcr.io/.../ai-learning-platform-migrate:${IMAGE_TAG}`.
  - `api-go` keeps its name and image, and waits on `migrate`.

## CI

- `test-unit.yml`: drop `test-backend-unit` (pytest). Go and frontend
  stay.
- `test-integration.yml`: drop `test-backend-integration`. Add a job that
  runs `alembic upgrade head` then `downgrade base` then `upgrade head`
  on a fresh Postgres service, so every revision stays proven.
- `pr-validate.yml` and `release.yml`: the `-api` image build becomes a
  `-migrate` image build (context `./src/backend`). The `-api-go` and
  `-frontend` builds are unchanged.
- The release notes template lists the image references. Update the
  image names there if it hard-codes them.

## Decisions needed from the user

1. **The image name for migrations.** The recommendation is
   `ai-learning-platform-migrate`. The old `ai-learning-platform-api`
   image stops getting new tags; the old tags stay in GHCR.
   Alternative: reuse the `-api` name for the migrate image. That is
   confusing, so it is not recommended.
2. **Whoever deploys prod must change their command order.**
   `docker compose -f docker-compose.prod.yml pull && up -d` still works,
   because `migrate` runs first. Nothing else changes for them.

## Tests

- **Go:** `go vet`, `go test ./...`, `go test -race ./...`. All green
  after the parity package is removed.
- **Alembic:** upgrade, downgrade and upgrade on a fresh database (local
  and the new CI job).
- **Frontend:** lint, build and `bun test`, unchanged. The dev API URL is
  the same.
- **Stack:** `docker compose up -d --build` on a fresh volume. `migrate`
  exits 0, `/api/v1/health/ready` answers 200, and the login page loads.
  Then a short Playwright run (admin login, users list) into
  `evidence/2026-12-08-retire-python-api/`. It uses the existing dev
  admin and needs no new accounts. If one is needed, I ask first.

## Order of work

1. Work in the current working tree. It already holds the uncommitted
   2026-12-07 work, which WP-1 revises. Nothing is committed until the
   user asks (D-005). At that point the work splits into commits on one
   branch, `feat/class-centric-classes`: this WP first, then WP-1.
2. Trim `src/backend` to the schema-only project; slim Dockerfile.
3. Compose (dev, prod), delete the Go overlay.
4. Remove the Go parity suite and the `divergent` lists.
5. CI workflows and the release notes template.
6. Docs: root `CLAUDE.md` and `README.md` (Quick start, layout, known gaps:
   "Account approval is enforced by the Go API only" and the parity
   notes go), `src/backend/{CLAUDE,README}.md`, `src/backend-go/{CLAUDE,README}.md`,
   `src/frontend/CLAUDE.md` (API port), and repo skills that start the
   Python API (`full-stack-dev`, `full-stack-check`, `docker-smoke-test`).
7. Checks and the stack run above; `/log-work`.

## Docs to update

- Repo: see step 6.
- Workspace: `docs/status.md` ARCH-API, `docs/roadmap.md` WP-12,
  `docs/worklog.md`, `docs/schedule.md` (D2 moves to today).
