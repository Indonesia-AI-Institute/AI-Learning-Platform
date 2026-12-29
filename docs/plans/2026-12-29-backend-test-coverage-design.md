# WP-20: backend tests to 100% statement coverage — design and plan

**Date:** 2026-12-29
**Status:** approved 2026-12-29 (Q-1 = B, Q-2 = A), built 2026-12-29, not committed
**WP:** WP-20 (`/Users/Project/IAII/docs/roadmap.md`), added 2026-12-29 at the
user's request: "coba pastikan semua unit test backend 100% coverage with
table test driven". WP-19 is kept for the two gaps of the 29 Dec PRD check.
**Sources:** no PRD page asks for a coverage figure. The PRD is the source of
what each test expects (Go `CLAUDE.md` rule 1); table style is rule 13.

## Where it stands (v4.2.1, `go test -coverprofile`, no services)

5,534 of 9,921 statements covered (55.7%), 4,387 not. `main.go` has no test and
is not in that count.

| Package | Not covered | Of | Why |
|---|---|---|---|
| `transport/http/handler` | 1,593 | 1,922 | Handlers are only reached through a few parser tests |
| `repository` | 1,182 | 1,205 | Needs Postgres; 3 files have Postgres tests |
| `service` | 814 | 4,023 | Mostly repository-error branches; `analytics.go` has none |
| `utils` | 310 | 1,022 | Validators, JSON helpers, `InitDB` |
| `model` | 88 | 248 | Response mapping |
| `repository/storage` | 76 | 76 | Needs MinIO; the in-memory store has no test of its own |
| `migrations` | 59 | 80 | Needs Postgres |
| the other 9 | 265 | 1,330 | Error branches, Redis, shutdown |
| `utils/guardrail` | 0 | 15 | Done |

Found on the way: the `repository` Postgres tests run in **no** CI job. Only
`./migrations/` gets `POSTGRES_TEST_URL`, so they always skip in CI.

328 tests exist; 15 are not tables. 4 of those run on real Redis or MinIO and
may stay as they are (rule 13).

## Decisions (user, 2026-12-29, through the question dialog)

- **Q-1 = B: a mocked SQL driver** (`go-sqlmock`, new test dependency). 100%
  must show with plain `go test ./...`, with no service running. Known limit,
  accepted: it compares SQL text and arguments and does not prove that the SQL
  runs; the existing Postgres tests stay for that. Not chosen: A, a throwaway
  Postgres with injected faults.
- **Q-2 = A: a branch that is provably unreachable is removed** from the
  production code, each one listed under "As built".

## Rules for the tests

- Every new test is a table: named cases, `t.Run(c.name, ...)`. The 11 other
  tests without a table are converted.
- Every case checks a result: status and body, the stored row, or the error
  type and text. No test that only runs lines.
- Expected values come from the PRD and `docs/decisions.md`. If the code
  disagrees, the test is not bent to fit: the bug is reported to the user.
- No new route, screen, migration or behaviour.

## Order of work

1. No containers. SQL on `go-sqlmock`, Redis on `miniredis` (already a
   dependency), S3 and AI providers on local fake HTTP servers.
2. Shared helpers: a GORM handle on `go-sqlmock`, and a handler harness that
   runs real routes with real services on fake repositories.
3. `utils`, `model`, `events`, `queue`, `scheduler`, `worker`, `middleware`,
   `agent`, `llm`, `web`, `storage`.
4. `repository` and `migrations` on the mocked driver.
5. `service` error branches, then `handler` and `routes`.
6. `main.go`: the commands started against the fakes and stopped.
7. CI: no change. Adding `./repository/` to the Postgres job and a coverage
   gate are separate choices for the user.
8. `gofmt`, `go vet`, `go test -race`, the coverage report kept in
   `evidence/2026-12-29-backend-coverage/`.

No E2E, temporary account or LLM call: provider calls go to a local fake
server. Nothing is committed until the user asks.

## Docs to update

- Repo: Go `CLAUDE.md` rule 13 and the Go README "Tests" (how to measure).
- Workspace: `roadmap.md`, `worklog.md`, `schedule.md` (E10, E11).

## As built (2026-12-29)

`go test ./...` with no service running covers every statement of all 19
packages, `main.go` and the new `dbtest` included; the total is in
`evidence/2026-12-29-backend-coverage/`. Each package reaches it with its
own tests.

### How

- **`dbtest`** (tests only, not in the binary) is the mocked database on
  `go-sqlmock` and, for code that opens its own connection, a small
  PostgreSQL wire server. `Open` expects exact statements in order (the
  repositories); `NewWorld` answers in any order (services and routes).
- **`Faults` and `Sweep`** make the error branches: the same case runs once
  per statement it sends with that statement failing, and the call must
  report the failure, except for statements the case lists as only logged.
- **`handler`**: real requests through the real routes, access rules and
  services. One line per route (130, checked against `routes.json`): the good
  request, no rows, a bad ID, a bad body, every statement failing. A second
  table holds the answers that depend on the query, the body or the rows'
  state (`answers_test.go`), a third the error mapping (`edges_test.go`).
- **`main.go`**: every command starts on the fakes (`dbtest.Server`,
  `miniredis`, a small S3) in an empty directory, so no `.env.be` is read and
  no real provider can be reached, and is stopped with SIGTERM.
- All tests without a table were converted, except the 4 on a real Redis or
  MinIO (rule 13).

### Differences from the plan

- The handler tests use real services on the mocked database, not fake
  repositories: one harness then also checks the wiring.
- Small changes to the code besides removed branches: `summarizer` moved out
  of `newServer`, ping's 30 s is the variable `pingWait`, `routes.MustSetup`
  panics on a bad embedded route table, and passwords and sealed keys read
  `rand.Reader` through `io.ReadFull`, so their failure can be tested.

### Branches removed (Q-2 = A)

None changes what a caller sees.

| Where | Why it could not run |
|---|---|
| `repository/user.go` `roleDataCheck` | `!plan.data`: both callers ask only when the role changes |
| `utils/pyjsondecode.go`, `utils/pyjson.go` | an unknown panic value; parsing a number Go has just formatted |
| `utils/password.go`, `utils/secretbox.go` | the ciphers fail only on a key length that is checked before |
| `utils/config.go` | `BindEnv` fails only without a key; the return without a working directory did the same as finding no file |
| `utils/database.go` | gorm's `DB()` fails only on a handle that is not a `*sql.DB` |
| `utils/email.go` | an unclosed quote before the @; the fallback after the dot check; `allowSpace` was never true |
| `utils/jwt.go`, `service/auth.go` | HS256 signing of a byte key and JSON claims cannot fail, so `CreateAccessToken` returns no error; a token that is not valid always has one |
| `service/auth.go` | the dummy hash no longer panics at start; without a random source it is empty and matches nothing |
| `service/instructions.go`, `service/literacy_question_html.go` | rendering a parsed tree into a string builder cannot fail |
| `service/class_copy.go` | the pattern matches whole UUIDs only |
| `migrations/migrate.go`, `utils.CheckSchema` | the files are embedded and a test checks each name |
| `repository/agent` | the prompt files are embedded: a bad one panics at start, and a test loads each |
| `repository/llm` | every vendor client can list its models; the type says so now |
| `repository/web` | the request is built from a parsed URL; `Cut` counted twice |
| `scheduler/service.go` | Asynq's `Start` fails only on a server that was started before |
| `handler`, 4 uploads | the body limits (6 to 26 MB) keep a file in memory (32 MB), so opening it again cannot fail |
| `handler`, download | a file name can always be encoded in the header |
| `handler`, analytics and the reply stream | plain rows, strings and a bool always marshal |
| `handler/requests.go` `boolean` | its only caller never allows null |

### Found, not fixed (a fix changes behaviour)

- **CSV import** (`service/user_import.go`, `isImportRowError`): when an email
  or ID number is taken between the check and the import, the import stops at
  that row and the rows after it are not created, though the comment in the
  code says only that row fails. Since WP-17 the refusal is a `FieldErrors`,
  which the check does not know. Shown with a throwaway test: a taken email on
  row 2 of 3 left row 3 "Not imported".
- **`LOG_LEVEL=WARNING`** logs at INFO: zerolog knows the level as `warn`.
- **Scheduler stop**: a stop that arrives during a lease renewal (one short
  call every 30 s) leaves the lease unreleased, so the next leader waits for
  it to expire, 60 s at most, instead of taking over at once.
- The `repository` tests on a real Postgres still run in no CI job, and no CI
  job checks the coverage figure.
