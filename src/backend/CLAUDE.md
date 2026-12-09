# Schema — AI Learning Platform

This folder is the database schema and nothing else: SQLAlchemy models
(metadata for autogenerate) and the Alembic revisions that build and
change the PostgreSQL schema. The API is `src/backend-go`; the FastAPI app
that used to live here was retired on 2026-12-08 (decision D-002). The
folder ships as the one-shot `ai-learning-platform-migrate` image, which
runs `alembic upgrade head` and exits; Compose starts the API only after
it succeeds.

## Layout

```
alembic/versions/   the revisions, oldest to newest
alembic.ini         script_location is %(here)s/alembic: keep them siblings
models/             one model per table; models/__init__.py imports them all
db/base.py          the declarative Base
core/config.py      Settings(DATABASE_URL), read from env or the repo's .env.be
tests/              migration tests against a real, throwaway Postgres
Dockerfile          the migrate image
```

## Critical rules

**1. Imports are `backend.*`.** The package root is `src/backend/` itself;
`PYTHONPATH` must hold the repo's `src/` directory (the Dockerfile sets it).

**2. Every schema change is a reviewed Alembic revision, and the Go side
moves with it.** Change the model, run `alembic revision --autogenerate`,
then read the file: autogenerate misses renames (it emits drop + add),
data moves and check constraints. In the same change, update
`src/backend-go/model/entities.go` and `utils.SchemaRevision`; the Go API
warns at start-up when the database revision differs from its own.

**3. A revision that moves data gets a test.** Seed the revision before
it, upgrade, assert the rows, downgrade, upgrade again
(`tests/test_class_centric.py` is the pattern). `tests/test_round_trip.py`
proves every revision since `c9905c328b95` downgrades and upgrades; older
revisions do not downgrade cleanly (`4de1b3a76839` drops an unnamed
constraint) and are left alone.

**4. The tests drop the whole `public` schema.** `tests/conftest.py`
refuses a `DATABASE_URL` whose database name does not contain "test".
Never point it at a database you care about.

## Commands

```bash
cd src/backend
uv sync --extra dev
uv run alembic upgrade head                       # needs DATABASE_URL or ../../.env.be
uv run alembic revision --autogenerate -m "..."
uv run alembic check                              # models and revisions agree
uv run ruff check . && uv run ruff format --check .
DATABASE_URL=postgresql+asyncpg://test:test@localhost:5433/test uv run pytest
```

A throwaway database for the tests:
`docker run -d -p 5433:5432 -e POSTGRES_USER=test -e POSTGRES_PASSWORD=test -e POSTGRES_DB=test postgres:15-alpine`.

## Conventions

- Revision messages and commits follow conventional commits
  (`feat|fix|refactor|...`); `python-semantic-release` in the repo-root
  `pyproject.toml` versions the whole repo from them, and reads
  `version` from this folder's `pyproject.toml`.
- Comments explain a non-obvious why (a data move's rule, a decision
  number), not what the next line does.
