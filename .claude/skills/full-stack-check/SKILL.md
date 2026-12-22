---
name: full-stack-check
description: Run every project's comprehensive check (Go API vet/test/race, schema migration tests on Postgres, release tool tests, frontend lint/build/test) and report one consolidated pass/fail summary. Use when asked to check, verify, or validate the whole repo before pushing or opening a PR that touches both backend and frontend, or when unsure which side a change affected.
---

# Full-stack check

Runs each project's own comprehensive check and merges the results into
one report. This is a thin wrapper — the actual logic lives in each
project's own `check`/`test` skill; read those (or the "Testing"
sections of `src/backend-go/README.md` and `src/frontend/CLAUDE.md`)
for what each step
actually does and how to debug a failure.

## When to use this vs. the per-project skills

If a change only touched one of `src/backend-go/` (the API and the schema
migrations), `tools/release/` or `src/frontend/`, run that project's own
check directly — only the schema tests need a Postgres container. Use this skill specifically when a change touches both sides
(a new endpoint plus the frontend code that calls it, a shared env var,
anything in the root-level compose/deploy files), or when kicking off a
final check before opening a PR and it's not worth reasoning about which
side is actually affected.

## Steps

1. **Go API** (no database needed):
   ```bash
   cd src/backend-go
   gofmt -l . && go vet ./... && go test ./... && go test -race ./...
   cd ../..
   ```

2. **Schema**: the goose migration tests (`src/backend-go/migrations`)
   on a disposable Postgres. They drop the `public` schema, so never a
   real one; they refuse a database whose name lacks "test":
   ```bash
   docker run -d --rm --name pg-test -p 5433:5432 \
     -e POSTGRES_USER=test -e POSTGRES_PASSWORD=test -e POSTGRES_DB=test \
     postgres:15-alpine
   until docker exec pg-test pg_isready -U test -d test; do sleep 1; done

   cd src/backend-go
   POSTGRES_TEST_URL='postgresql://test:test@localhost:5433/test?ssl=disable' \
     go test -race -count=1 ./migrations/
   cd ../..
   ```

   **Release tool** (`tools/release`, needs the full git history and tags):
   ```bash
   cd tools/release && go vet ./... && go test -count=1 ./... && cd ../..
   ```

3. **Frontend**: this project's own `check` skill — lint, build, test:
   ```bash
   cd src/frontend
   bun install
   bun run lint
   bun run build
   bun test
   cd ../..
   ```

4. **Clean up** anything this skill started (the `pg-test` container) —
   but leave any Docker daemon or Colima VM running if it was already up
   before this skill touched anything:
   ```bash
   docker stop pg-test
   ```

5. **Report one consolidated summary**: pass/fail for each check (Go
   vet/test/race, schema migrations, release tool, lint, build, bun test), and for any failure, the
   actual error output attributed to which side it came from. Don't
   collapse "4 of 5 passed" into a vague "mostly good" — a reader needs
   to know exactly what's still broken and where.

## Notes

- Run each project's checks independently of the others' outcome — a
  Go test failure is not a reason to skip the frontend checks. Gather the full picture before reporting, don't
  stop at the first red result.
- If both sides are clean, say so plainly. This skill exists to save the
  back-and-forth of running each project's checks separately, not to
  produce a longer report than a plain "all clean" would be.
