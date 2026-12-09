# Schema (Alembic)

The PostgreSQL schema of the AI Learning Platform: SQLAlchemy models and
the Alembic revisions that build it. The API that uses it is
[`src/backend-go`](../backend-go/README.md). See [CLAUDE.md](CLAUDE.md)
for the rules.

## Apply the schema

With Docker Compose (from the repo root), the `migrate` service does it
before the API starts:

```bash
docker compose up -d --build
docker compose logs migrate
```

Without Docker:

```bash
cd src/backend
uv sync --extra dev
DATABASE_URL=postgresql+asyncpg://USER:PASS@HOST:5432/DB uv run alembic upgrade head
```

`DATABASE_URL` can also come from `POSTGRES_*` in the repo's `.env.be`
(see `core/config.py`).

## Add a revision

1. Change or add a model in `models/` (and import a new one in
   `models/__init__.py`).
2. `uv run alembic revision --autogenerate -m "feat: what changes"`.
3. Read the generated file. Fix renames, add data moves, write a
   downgrade.
4. Update `src/backend-go/model/entities.go` and
   `src/backend-go/utils/database.go` (`SchemaRevision`).
5. Test it (below), and add a test if it moves data.

## Test

```bash
docker run -d --name schema-test-pg -p 5433:5432 \
  -e POSTGRES_USER=test -e POSTGRES_PASSWORD=test -e POSTGRES_DB=test postgres:15-alpine
DATABASE_URL=postgresql+asyncpg://test:test@localhost:5433/test uv run pytest
uv run alembic check
docker rm -f schema-test-pg
```

CI runs the same tests (`test-schema-migrations` in
`.github/workflows/test-integration.yml`).
