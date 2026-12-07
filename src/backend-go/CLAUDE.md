# Backend (Go) — AI Learning Platform

A Go port of `src/backend` (FastAPI) on the hexa-go layout. It must stay
interchangeable with the Python API: same routes, bodies, errors, cookies
and SSE format, on the same database — except for accounts (Rule 7), where
Go leads. See README.md for layout and commands.

## Critical rules

**1. The Python API is the contract; `make parity` proves it.** Any change
to a route here, or to the Python route it mirrors, needs the parity test
(`tests/parity/run.sh`) green. A difference is allowed only when it is
deliberate: add it to `divergent` in `tests/parity/parity_test.go` with the
expected Go status, and to the README's table.

**2. The schema belongs to Alembic in `src/backend`.** Never AutoMigrate or
write DDL here. When a Python migration lands, update `model/entities.go`
and `utils.SchemaRevision` together.

**3. Routes are authenticated by default.** Access rules live in the
`access` map in `transport/http/routes/routes.go`, not in routes.json
(`hexa-go add` rewrites that file). `routes_test.go` pins the public set.
Ownership is checked in services, as in the Python backend's Critical
Rule 2.

**4. The tutor's system prompt is added only by `agent.injectSystemPrompt`,
always first.** Don't add prompts per agent (Python Critical Rule 3).
A session chat's prompt comes from the task's tutor agent
(`service.AssemblePrompt`, handed over through `agent.Prompted`); it
still goes in through `injectSystemPrompt`. Tutor agents are Go-only, like
Rule 7 — see the README's "Tutor agents" section.

**5. Validation and errors are pydantic-shaped.** Use `utils.Errors` and the
parsers in `handler/requests.go`; checks run path, then query, then body,
after auth, and the body is decoded before auth (as FastAPI does). Services
return `ValueError`/`PermissionError`; handlers map them per route like the
Python route does.

**6. Configuration is the repo-root `.env.be` only**, with the Python
backend's variable names. No `.env.example` here, no `EXPOSE` or build-time
`PORT` in the Dockerfile. A toggle must be read and tested in both states
(see `repository/llm/llm_test.go`).

**7. The admin role and account approval exist only here.** Registration
creates a PENDING account and no session; only ACTIVE accounts pass
`middleware.Auth.Require`, which re-reads the user on every request (so a
suspension takes effect at once) and answers 403 with a coded detail
(`account_pending|rejected|suspended`, `password_change_required`) that the
web app routes on — keep those codes stable. Admins get the teacher view
of every course: check ownership with `User.Manages`/`ManagesCourses` and
scope queries with `User.TeacherScope()` (nil = all), never
`role == TEACHER` or `teacher_id = user.ID` directly. Status changes and
first-admin creation run under one advisory lock (`repository/user.go`)
so two admins cannot lock each other out and setup cannot create two
admins. The parity test lists these differences in `divergent` and
`goExtraFields`; `tests/parity/goauth_test.go` covers the Go-only
behaviour.
