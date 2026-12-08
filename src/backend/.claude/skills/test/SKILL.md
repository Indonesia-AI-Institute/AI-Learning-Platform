---
name: test
description: Run the schema's migration tests (pytest in src/backend/tests) against a disposable Postgres container. Use when asked to run the backend/schema tests, or to verify a new Alembic revision.
---

# Schema migration tests

The tests upgrade, seed, downgrade and upgrade a real database, and drop
the `public` schema as they go. `tests/conftest.py` refuses a database
whose name does not contain "test".

```bash
docker run -d --name schema-test-pg -p 5433:5432 \
  -e POSTGRES_USER=test -e POSTGRES_PASSWORD=test -e POSTGRES_DB=test postgres:15-alpine
until docker exec schema-test-pg pg_isready -U test -q; do sleep 1; done
cd src/backend
DATABASE_URL=postgresql+asyncpg://test:test@localhost:5433/test uv run pytest -q
docker rm -f schema-test-pg
```

- `tests/test_round_trip.py`: every revision since `c9905c328b95` goes
  down and up again.
- `tests/test_class_centric.py`: the course-to-class data moves of
  `5d2c7a91e4b3` (D-001, D-006).

A new revision that moves data gets its own test in the same shape.
Always remove the container afterwards.
