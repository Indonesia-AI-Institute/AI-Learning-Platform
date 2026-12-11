# WP-4: Every AI call through Go LiteLLM — design and plan

**Date:** 2026-12-11
**Status:** built and verified 2026-12-11 (D-023), committed locally on `chore/backend-go-litellm`, not pushed
**WP:** WP-4 (`/Users/Project/IAII/docs/roadmap.md`), its last slice
**Sources:**
- PRD p.9–10 (system architecture): "Neither the API nor the workers call
  a provider directly: every AI call goes through Go LiteLLM, one client
  for every provider protocol (OpenAI, Gemini, Claude, OpenRouter and
  OpenAI-compatible)."
- Earlier work: branch `chore/backend-go-litellm`, one commit `d3d9fd8`
  (04 Dec, never opened as a PR), built on `4702e01d`, before `main` added
  task images for the tutor (D-012) and the table-driven test rule.
- Decisions: D-002 (Python API retired, so the "parity" constraints in
  `d3d9fd8` no longer hold), D-012 (multimodal behind
  `DEFAULT_LLM_MULTIMODAL`), D-016 (queue), D-021 (WP-5a makes provider
  connections runtime).

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| ARCH-LLM | Every AI call goes through Go LiteLLM; one client for OpenAI, Gemini, Claude, OpenRouter, OpenAI-compatible | The hand-written clients (`openai.go`, `anthropic.go`, `http.go`, ~500 lines) are replaced by an adapter over `github.com/voocel/litellm` (Go SDK, Apache-2.0, no other dependencies). `repository/llm` is the only package that reaches a provider (checked: no other `net/http` caller in `service/` or `repository/`), so the tutor stream, the current classifier and every later worker go through it | Q-1 |
| ARCH-LLM | Five provider protocols | OpenAI, Gemini (OpenAI-compatible endpoint), custom base URL: litellm's `compat`; OpenRouter: `openrouter` (keeps the `provider` routing object); Claude: `anthropic` | — |
| D-012 | Task images reach a multimodal model as base64 | Ported: `Message.Images` become litellm `ImageBlock`s (data URLs); OpenAI-style `image_url` parts and Anthropic `base64` sources come from litellm. Text-only when `DEFAULT_LLM_MULTIMODAL` is off, as today | — |
| ARCH-S3 | MinIO for materials and task images | Status fix only: the row says "Not on a release yet", but it shipped in v2.0.0 (PR #13) → Done | — |

**What stays the same for callers:** the package's own `Message`,
`Params`, `Response`, `Event`, `Stream` types and `llm.NewService(cfg)`;
the `.env.be` names (`DEFAULT_LLM_PROVIDER`, `DEFAULT_LLM_MODEL`,
`DEFAULT_MAX_TOKENS`, `*_API_KEY`, `*_BASE_URL`); error wording
`"<provider> generate/streaming error"`.

**What changes:**
- Retries: litellm's retry client with the same curve (2 retries, 0.5 s
  doubling to 8 s, `Retry-After` up to 60 s) on 429 and 5xx, but **no
  retry after a dropped connection or a 409**: a request that may have
  reached the provider is not sent twice (double billing).
- `DEFAULT_MAX_TOKENS=0` omits `max_tokens` (the vendor default) instead
  of sending 0.
- Streams ask for usage (`stream_options.include_usage`), so the tutor's
  token counts come from the provider instead of counting chunks.
- The "parity with the Python SDK" constraints of `d3d9fd8` are dropped
  (D-002): Anthropic still gets one joined system message (its API takes
  one), but no other wire detail is kept only for parity.

**Out of scope here:**
- Provider connections stored encrypted and chosen in Admin Settings,
  Test connection, per-job models (ICAP, essay grader): WP-5a. The adapter
  takes a `spec` (protocol, key, base URL, model, limits), so 5a builds
  one per saved connection instead of from `.env.be`.
- Retiring the per-prompt classifier and the ICAP/essay/analytics queue
  consumers (ARCH-Q, ARCH-W): WP-6 (D-003 = A), WP-7, WP-11.

## Decisions needed from the user

**Q-1. Which "Go LiteLLM".**
- **A (recommended):** the `voocel/litellm` Go SDK inside the API and
  worker binaries (already built in `d3d9fd8`). One binary, no new
  container, no Python. Risk: a small project (single maintainer); the
  adapter keeps our own types, so swapping it later touches one package.
- B: the LiteLLM proxy (Python) as a sidecar container, called over its
  OpenAI-compatible API. Mature and wide, but a new Python service in
  both compose files, its own config and keys, and a second network hop
  on every tutor token stream.
- C: keep the hand-written clients and call them "LiteLLM-like". Does
  not meet the PRD's wording.

**Q-2. Retries after a dropped connection.** A (recommended): do not
retry (no double billing; the student sees the existing error and
presses Retry). B: retry as today.

## Data

None. No migration.

## Rules

- Provider errors keep the current wording and the SSE error event the
  web app already handles; no user-facing text changes.
- Multimodal stays behind `DEFAULT_LLM_MULTIMODAL` (D-012), read and
  tested in both states (Go rule 6).

## API

No route changes.

## Frontend

None.

## Tests

- **Go (table-driven, `repository/llm/llm_test.go`), each against an
  `httptest` server per protocol:** request body per dialect (OpenAI,
  Gemini, custom, OpenRouter with `provider` routing, Anthropic with one
  system message and no default temperature); streaming text and usage;
  images on and off (`image_url` data URL, Anthropic `base64`); retry on
  429/503 with `Retry-After`, no retry on 409 and on a dropped
  connection; `max_tokens` omitted at 0; error wording; context cancel
  stops a stream. `go vet`, `go test -race ./...`.
- **Live check (ask first, one approval):** one real tutor reply through
  OpenRouter with the configured free model
  (`nvidia/nemotron-3-ultra-550b-a55b:free`, cost 0, uses the free
  daily quota).
- **E2E (Playwright):** a student opens a task chat and gets a streamed
  reply; a second message after Stop; the classifier still records the
  prompt (until WP-6). Accounts: `e2e-llm-admin`, `e2e-llm-teacher-a`,
  `e2e-llm-student` with one class and task made by the run (ask first),
  deleted afterwards, `left_over = 0`. Evidence
  `evidence/2026-12-11-go-litellm/`.

## Order of work

1. Q-1, Q-2 answered.
2. Branch `chore/backend-go-litellm` rebased onto `main` (one commit,
   conflicts in `repository/llm`): port images, drop parity notes, make
   the tests table-driven.
3. Go checks; rebuild `api`, `worker`; live check; E2E.
4. `/log-work`.

## Docs to update

- Repo: Go README (LLM section: litellm, retries, max tokens 0), Go
  `CLAUDE.md` if a rule mentions the old clients.
- Workspace: `docs/status.md` ARCH-LLM (and ARCH-S3 fix); WP-4 state in
  `docs/roadmap.md`; `docs/worklog.md`; `docs/schedule.md` (E2, a day
  early); the spreadsheet.
