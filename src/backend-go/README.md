# AI Learning Platform API — Go version

A Go implementation of the backend in [`../backend`](../backend), built on the
[hexa-go](https://github.com/erwinhermantodev/hexa-go) layout (Echo, GORM,
zerolog, viper). It is a drop-in alternative to the Python API, not a
replacement: same routes under `/api/v1`, same request validation and error
bodies (pydantic-style 422s), same JSON shapes, cookies, status codes and SSE
stream format, on the **same database**. Point the frontend's
`NEXT_PUBLIC_API_URL` at it and nothing else changes.

The Python API is the contract. `tests/parity` runs one scenario of ~170
requests (every route, the error paths, the chat stream, analytics) against
both backends on one throwaway database and requires identical responses,
apart from the deliberate differences listed below.

**Except for accounts.** The admin role, admin approval of every
registration, account status and first-run setup are implemented here
only (see [Accounts and approval](#accounts-and-approval-go-only)). The web
app depends on them, so it needs this API, not the Python one.

## Layout

```
main.go                      wiring: config -> DB -> repos -> services -> handlers -> router
transport/http/routes/       routes.json (route table) + routes.go (access rules)
transport/http/handler/      one file per resource; request parsing in requests.go
transport/http/middleware/   auth, body decoding, CORS, trailing-slash redirects
service/                     business rules and ownership checks (ports src/backend/services)
repository/                  GORM queries
repository/llm/              LLM providers: OpenAI-compatible (openai, openrouter, gemini, custom), Anthropic
repository/agent/            direct and socratic tutors, prompt classifier; prompts/ embeds the Python YAML
model/                       entities (the Alembic schema) and response bodies
utils/                       config, DB, JWT, passwords, pydantic-compatible validation and JSON
utils/guardrail/             keyword banlist
tests/parity/                the Python-vs-Go comparison (build tag "parity")
```

## Running it

The schema is created and migrated only by the Python backend's Alembic
migrations (`src/backend/alembic`); this backend never changes it. At start it
checks the `alembic_version` revision and logs a warning if it is not the one
it was written for (`utils.SchemaRevision`).

Configuration is the repo-root `.env.be`, the same file and variable names
the Python backend reads (`DATABASE_URL`, `SECRET_KEY`, `CORS_ORIGINS`,
`DEFAULT_LLM_PROVIDER`, the provider keys, `ENABLE_BANLIST_FILTER`, ...).
Variables set in the environment win over the file.

```bash
# from src/backend-go, with the dev stack's database up (docker compose up -d db)
DATABASE_URL=postgresql+asyncpg://USER:PASSWORD@localhost:5432/ai_learning PORT=8001 go run .
```

`DATABASE_URL` is overridden here only because `.env.be` points at the
`db` host, which resolves inside Docker Compose only.

### With the dev stack and the frontend

The repo-root `docker-compose.go.yml` overlay runs this backend next to the
Python one (on host port 8001, same `.env.be` and database) and points the
frontend at it:

```bash
# from the repo root
docker compose -f docker-compose.yml -f docker-compose.go.yml build api-go
docker compose -f docker-compose.yml -f docker-compose.go.yml up -d api-go frontend
docker compose up -d frontend      # back to the Python backend
```

The Python `api` service stays up: it is the one that applies migrations.

### Docker

```bash
make docker-build        # ai-learning-platform-api-go:dev, ~40 MB
```

Like the Python image: no `EXPOSE`, `HOST`/`PORT` are runtime-only (default
`0.0.0.0:8000`), and a `HEALTHCHECK` on `/api/v1/health/live`. It runs no
migrations. Give it the settings through Compose's `env_file: .env.be`
rather than `docker run --env-file`: `.env.be` builds `DATABASE_URL` from
`${POSTGRES_*}`, which Compose expands and `docker run` does not.

## Tests

```bash
make test      # unit tests, no database
make parity    # needs Docker and the Python API image
GO_IMAGE=ai-learning-platform-api-go:dev tests/parity/run.sh   # same, against the Go image
```

`tests/parity/run.sh` starts a Postgres container and the Python API
image (which applies the migrations), builds and starts this backend with a
clean environment, and runs a fake OpenAI-compatible LLM in the test
process, so no real key or dev data is involved. It also compares the
requests each backend sends to the LLM, and checks that accounts and tokens
from one backend work on the other.

## Deliberate differences from the Python backend

Each is a case where the Python backend fails (a 500, a broken stream) or
does something unsafe; the parity test checks the Go behaviour for each.

| Case | Python | Go |
|---|---|---|
| Error before a chat reply starts (session not found/ended, banned word, provider down) | `200` stream that breaks | `404`/`403`/`400`, provider failure `502` |
| Stream fails or client disconnects mid-reply | message left `streaming` | message marked `aborted` (left out of later context) |
| Logout | revokes only a Bearer token | also revokes the cookie's token (what the web app uses) |
| Logout twice with the same token | `400` | `200` |
| Delete a course that still has classes/tasks | `500` | `409` with a message |
| Task update with an unknown or another teacher's `class_id` | `500` / accepted | `404` / `403` |
| Class create with a non-UUID `course_id` | `500` | `404 "Course not found."` |
| Negative `skip`/`limit` where unbounded | `500` | treated as `0` |
| `null` for `title` or task `is_active` in an update | `500` | ignored |
| `null` course `is_active` in an update | stored, then every read of the course is a `500` | ignored |
| Registering the email of a deleted account | `500` | `400 "Email already registered"` |
| `/chat/direct/generate` with a banned word | `500` | `400` with the banlist message |
| Anthropic provider, several system messages | keeps only the last | joins them |
| `GET /` `docs` | `"/docs"` outside production | `null` (no API docs served) |
| Session chat system prompt (`/chat/sessions/{id}/stream`) | the `direct_tutor` YAML prompt | the task's tutor agent prompt (see below) |
| Task responses | no `agent_id` | `agent_id` (null = the default agent); create and update accept it |

Shared quirks kept on purpose: the banlist checks every user message in the
session's context, so after one banned message every later message in that
session is refused too; `/classes/course/{id}` is open to any signed-in user.

## Accounts and approval (Go only)

Accounts have a role (`student`, `teacher`, `admin`) and a status
(`pending`, `active`, `rejected`, `suspended`). The schema comes from the
Python project's Alembic migration `0b4656e6c1bd`, which backfilled every
existing account as `active`.

- **Registration** (`POST /auth/register`) takes `id_number` (the school
  ID, required) besides the Python fields, accepts only `student` or
  `teacher`, and creates a **pending** account: `201` with the user, no
  token, no cookie.
- **Sign-in** checks the password first, then the status. A pending,
  rejected or suspended account gets `403` with
  `{"detail": {"code": "account_pending", "message": "..."}}` (likewise
  `account_rejected`, `account_suspended`). The token response adds
  `role` and `must_change_password`.
- **Every authenticated request** re-checks the status, so suspending an
  account locks out its open sessions at once. An account with
  `must_change_password` (created or reset by an admin) gets `403`
  `password_change_required` everywhere except `GET /auth/me` and
  `POST /auth/change-password`.
- **First-run setup.** While no admin exists, `POST /setup/admin` creates
  one for whoever holds the setup code: `SETUP_CODE` from `.env.be`, or a
  code generated at start and logged at WARN (`docker logs
  ailearning-api-go`); it changes on every restart. Case, spaces and
  hyphens don't matter. Once an admin exists, setup answers `409` for
  good.
- **Admins** manage accounts under `/admin/users` and also get the teacher
  view of **every** course, class, task, enrollment list and analytics
  page. Creating a course as an admin requires `teacher_id`, naming an
  active teacher.

| Route | Access | Does |
|---|---|---|
| `GET /setup/status` | public | `{"setup_required": bool}` |
| `POST /setup/verify` | public | checks `setup_code` (`403` wrong, `409` done) |
| `POST /setup/admin` | public | creates the first admin (`setup_code`, `full_name`, `email`, `id_number`, `password`) |
| `POST /auth/change-password` | signed in | `current_password`, `new_password`; clears `must_change_password` |
| `GET /admin/users` | admin | filters `status`, `role`, `q` (name, email, ID), `skip`, `limit` |
| `GET /admin/users/summary` | admin | counts by status, active counts by role, courses, classes |
| `GET /admin/users/{id}` | admin | one account with its classes, last status change (and who made it), session and prompt totals, and the (always null) literacy scores |
| `POST /admin/users` | admin | creates an active account of any role; returns a one-time `temporary_password` |
| `POST /admin/users/{id}/approve` | admin | pending or rejected → active |
| `POST /admin/users/{id}/reject` | admin | pending → rejected |
| `POST /admin/users/{id}/suspend` | admin | active → suspended |
| `POST /admin/users/{id}/reactivate` | admin | suspended → active |
| `POST /admin/users/{id}/reset-password` | admin | new one-time `temporary_password`; the user must change it |
| `PATCH /admin/users/{id}/role` | admin | `role`; guarded (see below), no status change and no audit columns |
| `POST /admin/users/import/validate` | admin | dry run of a CSV import (`csv`): the verdict on every row, nothing created |
| `POST /admin/users/import` | admin | creates the rows that pass; `created`, `skipped`, one-time `passwords`, and the same per-row verdicts |

An admin cannot reject, suspend or reset themselves, and the last active
admin cannot be suspended (`409`). A transition from the wrong status is a
`409`, an unknown user a `404`.

A bulk import takes the CSV as a string in the JSON body (`csv`), not as
a file upload: the browser reads the file with `File.text()` and posts it,
so an import is validated by the same body pipeline, and reports the same
pydantic-shaped errors, as every other route. The columns are
`full_name,email,id,role` (case and surrounding spaces in the header do
not matter, a UTF-8 BOM and CRLF endings are tolerated) and the role is
`teacher` or `student` — bulk creation of admins is not offered. At most
500 data rows, enforced on the server; a longer file is rejected whole,
never truncated. A file that cannot be read at all (no rows, a missing
column, over the cap) is a `400`; anything else is one row's `problem`
and leaves the other rows importable. Each created account is active with
a generated password it must change at first sign-in, exactly as
`POST /admin/users` makes one; those passwords are in the import response
and nowhere else — no route re-serves them. Nothing is rolled back: if an
insert fails partway, the accounts already created stand, the import
stops there, and every row says what became of it (`created + skipped` is
always the number of rows).

A role change runs under the same advisory lock as a status change and is
refused with a `409` when it would demote the caller themselves, take the
last active admin out of the admin role, make a course-owning teacher a
student, or move an enrolled student to another role; the message says how
many courses or classes stand in the way. Asking for the role the account
already has writes nothing and answers `200`. Teacher → admin is allowed
even with courses: an admin manages every course.

## Tutor agents (Go only)

A tutor agent is a named set of instructions that decides how the AI tutor
behaves in a task's chats: a persona (required) and an optional teaching
approach, guardrails and response style. The schema is Alembic revision
`31b79c141d01`, which seeds **Default assistant** with the `direct_tutor`
prompt word for word, so tasks behave as before until someone picks
another agent. The parity test proves it: Go's session-chat prompt, with
the task context removed, matches Python's.

- **The prompt** a session chat sends is `service.AssemblePrompt`: a
  context paragraph (course, task title, task instructions), then each
  non-empty section under a `## Persona` / `## Teaching approach` /
  `## Guardrails` / `## Response style` heading. `{course_name}`,
  `{task_title}`, `{task_instructions}` and `{student_name}` in a section
  are filled in. It goes in through `injectSystemPrompt`, first, like
  every agent prompt (Critical Rule 4). `/chat/direct/*` is unchanged.
- **Which agent:** the task's `agent_id`, or the default agent when it is
  null or names a deleted agent; with no default row at all, the YAML
  prompt.
- **Make default** shares the agent and pins tasks that followed the old
  default to it, so existing tasks keep their tutor. **Delete** refuses
  the default (`409`); a deleted agent's tasks fall back to the default
  (`ON DELETE SET NULL`).
- A task may name a shared agent, its teacher's own private one, or any
  agent for an admin; otherwise `404 "Tutor agent not found."`.

| Route | Access | Does |
|---|---|---|
| `GET /admin/agents` | admin | every agent with owner and `tasks_count`, default first |
| `POST /admin/agents` | admin | `name`, `description`, `persona`, `approach`, `guardrails`, `response_style`; shared, owned by the admin |
| `PUT /admin/agents/{id}` | admin | same body, replaces the agent's text |
| `DELETE /admin/agents/{id}` | admin | `204`; `409` for the default |
| `POST /admin/agents/{id}/default` | admin | makes it the default (and shared); returns the list |
| `POST /admin/agents/{id}/duplicate` | admin | `"<name> (copy)"`, shared, owned by the admin |
| `GET /agents` | teacher, admin | what the user may attach to a task: shared and own (every agent for an admin) |

## Adding a route

1. Add the entry to `transport/http/routes/routes.json` and the handler method.
2. In `routes.go`, give it an access rule in `access` unless it is for any
   signed-in user (the default; nothing is public by accident), and list it
   in `withBody` if it takes a JSON body.
3. Add it to the parity scenario if the Python backend has it too.

`hexa-go add ...` can scaffold a model/service/handler, but its output uses
hexa-go's own response envelope and validator, so adapt it to the patterns
here.
