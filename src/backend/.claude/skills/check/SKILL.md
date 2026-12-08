---
name: check
description: Run the schema project's full check — ruff lint, ruff format check, alembic check (models agree with the revisions) and the migration tests — with a consolidated pass/fail report. Use before considering a schema change done, or before committing/opening a PR that touches src/backend.
---

# Schema comprehensive check

`src/backend` holds only the schema (see its CLAUDE.md). Four checks:

1. **Sync:** `cd src/backend && uv sync --extra dev`
2. **Lint:** `uv run ruff check .`
3. **Format:** `uv run ruff format --check .`
4. **Migration tests and model drift**, on a throwaway Postgres (the
   tests drop the `public` schema, so never a real database):
   ```bash
   docker run -d --name schema-check-pg -p 5433:5432 \
     -e POSTGRES_USER=test -e POSTGRES_PASSWORD=test -e POSTGRES_DB=test postgres:15-alpine
   until docker exec schema-check-pg pg_isready -U test -q; do sleep 1; done
   export DATABASE_URL=postgresql+asyncpg://test:test@localhost:5433/test
   uv run pytest
   uv run alembic upgrade head && uv run alembic check
   docker rm -f schema-check-pg
   ```

Report each step as pass/fail with the failing output. A pre-existing
ruff finding in an old revision is reported, not fixed silently.
