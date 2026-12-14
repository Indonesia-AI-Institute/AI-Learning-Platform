# WP-5a: Settings: AI providers, chat model, ICAP and essay prompts — design and plan

**Date:** 2026-12-14
**Status:** approved 2026-12-14 (D-027)
**WP:** WP-5a (`/Users/Project/IAII/docs/roadmap.md`, schedule days E2 and E3)
**Sources:**
- PRD pages: p.9 (architecture, AI providers through Go LiteLLM), p.15
  (flow 9, prompt versions stored with each result), p.16 (AI essay
  grading input), p.17–18 (DASH Needs attention), p.26–27 (I-3,
  classification job input and model), p.30–32 (P-1..P-5, connection
  modal, connection testing, saving settings, chat model limits), p.33
  (NFR Secrets).
- Design prototype: `Admin-Settings.dc.html` (redesign canvas), AI
  providers tab.
- Decisions: D-027 (Q-1..Q-5 = A), D-021 (A: three tabs, two prompt sections each with its own
  connection and model, no base64 or embedding, a Test button per row),
  D-022 Q-1 (the Settings shell and General tab exist), D-023 (every AI
  call through `voocel/litellm`), D-003 (whole-chat ICAP, WP-6).

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| P-1 | Connections table: name with masked key, type, endpoint with last test message, status (Connected, Unreachable, Not tested), edit, remove | Same, as the design's table, plus a Test button per row | D-021 #10 |
| P-2 | OpenAI, Gemini, Claude, OpenRouter, OpenAI-compatible; keys encrypted, never shown again | Five types on the existing litellm adapter; AES-256-GCM at rest; the API returns only a mask (first 3 and last 4 characters) | Q-1 |
| P-3 | Removing a connection in use is blocked; removal needs typed confirmation | API 409 naming the jobs that use it; the dialog names them and keeps Remove off; otherwise type `confirm` | — |
| P-4 | Chat model: connection, model ID, temperature 0–1 (default 1), max output tokens 256–8,192 (default 1,024), multimodal | Same; replaces `DEFAULT_LLM_*` and `DEFAULT_LLM_MULTIMODAL` at runtime | Q-2, Q-3 |
| P-5 | ICAP and Essay grader prompts: large text box, prefilled default, character count, Reset to default; each with its own connection and model ID | Same. Both are stored and versioned now; WP-6 (ICAP job) and WP-7 (essay job) read them | — |
| Modal | Type, name (required, unique, ≤ 60), API key (required on create except OpenAI-compatible; blank on edit keeps it), base URL (prefilled; required for OpenAI-compatible; https:// except allowed internal hosts) | Same | Q-4 |
| Testing | Test sends a minimal request; inline "Responded in 420 ms" or the host that could not be reached; Not tested when new or changed | Test lists the provider's models (no tokens spent); status and message stored | Q-5 |
| SAVE | Changes local until Save; "You have unsaved changes."; Discard restores; leaving asks; every save writes an audit entry (who, when, which fields; never key values); ICAP prompt version increments per saved change | Same, for General and AI providers together. Connection add, edit, test and remove act at once in their own modals (as in the design) and are audited too. The essay prompt is versioned the same way (flow 9) | — |
| DASH | Needs attention: unreachable provider connections | `GET /admin/dashboard` fills `unreachable_providers` (today "Not available yet") | — |
| NFR | Keys encrypted at rest, masked in the UI, never returned | Same; keys never logged; the audit lists field names only | — |
| CHAT failures | "The tutor could not reply. Try again." | A missing or broken chat model gives the same text to the student; the admin sees the cause in the logs and the connection status | — |

**Out of scope here** (with the WP that takes it):
- The Web search and fetch tab (P-6, P-7): WP-5b.
- The ICAP classification job and its use of the ICAP prompt (I-1..I-4,
  JOB): WP-6. The per-prompt classifier keeps using the chat model until
  WP-6 retires it (D-003).
- The essay grading job (WP-7, E7).
- Retry button on a failed reply (CHAT): WP-9.

## Decisions needed from the user

**Q-1. Where the encryption key comes from.**
- **A (recommended):** a new required env var `ENCRYPTION_KEY` in
  `.env.be` (32 random bytes, base64). Changing `SECRET_KEY` (which signs
  sign-in tokens) then never breaks stored keys. Each stored key carries a
  key ID, so a later rotation is possible.
- B: derive the key from `SECRET_KEY` (HKDF). No new env var, but
  rotating `SECRET_KEY` makes every stored provider key unreadable.

**Q-2. What happens to today's `.env.be` provider.**
- **A (recommended):** on the first start with no connection, the API
  imports the `.env.be` provider once as a connection named
  "<Type> (from .env.be)" and sets the Chat model from
  `DEFAULT_LLM_MODEL`, `DEFAULT_TEMPERATURE` (clamped to 0–1),
  `DEFAULT_MAX_TOKENS` and `DEFAULT_LLM_MULTIMODAL`; the ICAP and essay
  sections start on the same connection and model. After that `.env.be`
  LLM values are ignored and marked deprecated in `.env.be.example`.
  Existing installs keep working with no admin step.
- B: no import. Until an admin sets the Chat model, every tutor reply
  fails with "The tutor could not reply. Try again."

**Q-3. Per-agent model settings in the tutor YAML files.**
`direct_tutor.yaml` (temperature 0.3) and `socratic_tutor.yaml` (0.7)
set their own temperature and max tokens, which today override the
`.env.be` defaults.
- **A (recommended):** Settings wins: every tutor reply uses the Chat
  model's temperature and max tokens (PRD P-4); the YAML `model_config`
  is removed.
- B: keep the YAML values per agent, and Settings applies only when an
  agent sets none.

**Q-4. "Internal hosts the Admin allows" for a plain http:// base URL.**
The PRD does not say where they are listed.
- **A (recommended):** an env var `LLM_INTERNAL_HOSTS` (comma-separated,
  e.g. `vllm.internal,localhost`), set by whoever runs the server. It is
  a network-safety boundary, so it stays out of the web UI. Any other
  http:// URL is refused with "Use an https:// address."
- B: a list field in the Settings page itself.

**Q-5. What Test sends.**
- **A (recommended):** list the provider's models (`GET /models`; every
  supported type has it). Free, needs no model ID, proves the address
  and the key. 401/403 reads "The provider refused the key." and counts
  as Unreachable.
- B: a one-token chat request to a model ID typed in the modal. Proves
  the model too, but costs a request each time.

## Data

Alembic revision after `c8f2a6d4b1e9`:

- `ai_connections`: `id` uuid, `name` varchar(60) (unique,
  case-insensitive), `type` (`openai`, `gemini`, `claude`, `openrouter`,
  `compatible`, check constraint), `base_url` text, `api_key_enc` bytea
  null (key ID byte, nonce, ciphertext), `key_mask` varchar(16) null,
  `status` (`not_tested`, `connected`, `unreachable`), `status_message`
  text null, `tested_at` null, `created_by`/`updated_by` FK users SET
  NULL, `created_at`, `updated_at`.
- `school_settings` (the existing one-row table) gains:
  `chat_connection_id`, `icap_connection_id`, `essay_connection_id`
  (FK `ai_connections` ON DELETE RESTRICT, null until set),
  `chat_model`, `icap_model`, `essay_model` varchar(200) null,
  `chat_temperature` numeric(3,2) default 1 (check 0..1),
  `chat_max_tokens` int default 1024 (check 256..8192),
  `chat_multimodal` bool default true.
- `ai_prompts`: `id`, `kind` (`icap`, `essay`), `version` int, `text`,
  `created_by`, `created_at`; unique (`kind`, `version`). Version 1 of
  each is the default text, inserted by the migration. The current
  prompt is the highest version.
- `settings_audit`: `id`, `actor_id` FK users SET NULL, `at`, `area`
  (`settings`, `connection`), `subject` (connection name or null),
  `fields` text[] (names only).
- Downgrade drops the tables and the columns.

## Rules

- Admin only, every route (`403` for others, as today).
- Connection name: required, trimmed, ≤ 60, unique ignoring case:
  "A connection with this name already exists."
- API key: required on create except `compatible` ("Enter the API key.");
  on edit, blank keeps the stored key. Never returned, never logged.
- Base URL: prefilled per type (OpenAI `https://api.openai.com/v1`,
  Gemini `https://generativelanguage.googleapis.com/v1beta/openai`,
  Claude `https://api.anthropic.com`, OpenRouter
  `https://openrouter.ai/api/v1`); required for `compatible` ("A base URL
  is required for this type."); must be https:// unless its host is in
  `LLM_INTERNAL_HOSTS` (Q-4).
- Changing type, key or base URL sets the status to Not tested.
- Remove: 409 when a job uses it, body names the jobs ("Chat model",
  "ICAP classifier", "Essay grader"); the UI also needs `confirm` typed.
- Settings save: every field validated (temperature 0–1, max tokens
  256–8,192, a model ID of 1–200 characters when a connection is chosen,
  a connection that exists); a prompt of 1–20,000 characters. A changed
  prompt text gets the next version; an unchanged one does not.
- Every save, and every connection create, edit, test and remove,
  writes one `settings_audit` row with the field names.
- Runtime: the tutor (both agents, the Socratic reflection step) and the
  per-prompt classifier read the Chat model from the database on every
  call, so a save applies to the next message. No Chat model set, or an
  unreadable key: the student sees "The tutor could not reply. Try
  again."; the log says why.
- Multimodal: `chat_multimodal` replaces `DEFAULT_LLM_MULTIMODAL` (task
  images are sent only when on).

## API

```
GET    /admin/ai-connections              admin  → {connections: [{id, name, type, base_url, key_mask, status, status_message, tested_at, used_by: []}]}
POST   /admin/ai-connections              admin  {type, name, api_key?, base_url?} → 201 connection
PUT    /admin/ai-connections/:id          admin  {type, name, api_key?, base_url?} → connection
DELETE /admin/ai-connections/:id          admin  → 204 | 409 {detail, used_by}
POST   /admin/ai-connections/:id/test     admin  → connection (status and message updated)
GET    /admin/settings                    admin  → {general: {require_literacy_test, gate_active, reason},
                                                    chat: {connection_id, model, temperature, max_tokens, multimodal},
                                                    icap: {connection_id, model, prompt, version, default_prompt},
                                                    essay: {connection_id, model, prompt, version, default_prompt}}
PUT    /admin/settings                    admin  same shape, any section may be left out → same as GET
```

`GET/PUT /admin/settings/literacy` stay (PR #16 and its E2E use them); the
screen moves to `/admin/settings`.

## Backend layout (Go)

- `utils/secretbox.go`: AES-256-GCM seal and open with a key ID.
- `repository/ai_settings.go`: connections, the settings row, prompts,
  audit.
- `service/ai_settings.go`: the rules above, the mask, the import
  (Q-2), the Test call.
- `repository/llm`: `NewProvider` takes a `Connection` (type, key, base
  URL) and the job's model and parameters instead of `utils.Config`;
  `Service` gets a resolver that loads the Chat model per call.
  `ListModels` for Test.
- `handler/ai_settings.go`, routes in `routes.json` and `routes.go`.
- `service/admin_dashboard.go`: `unreachable_providers` count.

## Frontend

- `AdminSettingsScreen`: tabs General and AI providers (Web search and
  fetch with WP-5b); one draft for both tabs; the save bar as today;
  Discard restores; leaving with unsaved changes asks ("Leave without
  saving?") on browser close and on in-app links.
- AI providers tab, per the design: Provider connections (table, Add
  connection, a Test button, Edit, Remove; "No connections yet. Add one
  to choose models."), Chat model (connection, model ID, temperature,
  max output tokens, Accepts images), ICAP classifier system prompt and
  Essay grader system prompt (connection, model ID, text box, "n
  characters. Changes apply to chats classified after you save.",
  Version n, Reset to default).
- `ConnectionDialog` (520 px) and `RemoveConnectionDialog` (460 px,
  typed `confirm`, blocked with the jobs named) as in the design.
- Admin Dashboard: Needs attention shows the unreachable count.
- `lib/aiSettings.ts`: the rules (mirroring the API), the draft compare,
  the type defaults.

## Tests

- **Go:** table-driven unit tests for secretbox (round trip, wrong key,
  tampered data), the connection rules, the mask, used-by and remove,
  the settings validation, prompt versioning, the audit field list, the
  import (once only), the resolver (no Chat model → error), the Test
  result mapping (200, 401, unreachable host), the routes and their
  access. The race detector over everything.
- **Schema:** pytest for the migration (defaults, checks, FK RESTRICT,
  downgrade).
- **Frontend:** unit tests for `lib/aiSettings.ts`; MSW integration
  tests for the tab (load, empty, add, edit, test, remove blocked and
  allowed, save, discard, validation, the leave guard).
- **E2E (Playwright):** `evidence/2026-12-15-settings-ai-providers/`.
  Accounts (ask first): `e2e-ai-admin`, `e2e-ai-teacher`,
  `e2e-ai-student` with a submitted literacy attempt so the gate lets
  the student through. Flow:
  1. Admin opens Settings → AI providers: the connection imported from
     `.env.be` is listed with a masked key.
  2. Test it: "Responded in … ms", Connected.
  3. Add an OpenAI-compatible connection on an http:// host not in the
     list: refused; then on an allowed host that is not running: Test
     says it could not be reached, Unreachable; the Dashboard counts it.
  4. Edit it (blank key keeps it), remove it with `confirm`.
  5. Try to remove the connection the Chat model uses: blocked, the jobs
     named.
  6. Change temperature, max tokens and the ICAP prompt; Discard; change
     again; Save: version goes up; reload shows the saved values.
  7. Student opens a task chat and sends one message: a real reply
     through the Settings connection (**one real LLM call**, free model;
     ask first).
  8. Clean up: delete the accounts and the run's connection, confirm
     `left_over = 0`, restore the settings the run changed.

## Order of work

1. Decisions Q-1..Q-5 into `docs/decisions.md` (D-027).
2. E2 (15 Dec): migration and schema test; secretbox; connections
   repository, service, API and Test; the import; Go tests.
3. E3 (16 Dec): settings and prompts API; the runtime resolver (tutor,
   classifier, multimodal); the Dashboard count; the frontend tab,
   dialogs and leave guard; frontend tests.
4. Checks: gofmt, go vet, `go test -race ./...`, schema pytest, frontend
   lint, build, `bun test`; rebuild the dev stack.
5. E2E with video and screenshots; `/log-work`.

## Docs to update

- Repo: root `CLAUDE.md` (deferred gaps: Admin Settings has AI providers;
  `DEFAULT_LLM_*` deprecated), Go `CLAUDE.md` and README (routes,
  `ENCRYPTION_KEY`, `LLM_INTERNAL_HOSTS`), frontend `CLAUDE.md`,
  `.env.be.example`, the root README's LLM section.
- Workspace: `docs/status.md` rows P-1..P-5, SAVE, ARCH-LLM, DASH, A-1,
  NFR; `docs/roadmap.md` WP-5 state; `docs/schedule.md` E2, E3;
  `docs/worklog.md`; the timeline spreadsheet.

## As built (2026-12-14)

Built on E1's afternoon instead of E2/E3, uncommitted on `feat/admin-redesign`.
Differences from the plan above:

- **Prompt version 1 is inserted by the API at start**
  (`AISettingsRepository.AddFirstPrompt`, called from
  `AISettingsService.Start`), not by the migration, so the default text
  lives in one place (`service/ai_prompts.go`).
- **The import writes an audit row** (`area = connection`, fields
  `imported from .env.be`), so the first connection has a "who and when"
  like every later change.
- **The Test result for an unreachable host names host and port**
  ("Could not reach localhost:9."), from the base URL's host part.
- **Messages added beyond the plan:** "Enter a full address, such as
  https://api.example.com/v1.", "The model ID can be at most 200
  characters.", "That connection no longer exists. Choose another one.",
  "Choose a provider connection." (the plan said "Choose a connection.").
- **Used-by lists read "a, b and c"** ("Chat model, ICAP classifier and
  Essay grader").
- **`GET/PUT /admin/settings/literacy` stay** as planned; the web app no
  longer calls them (its Settings page uses `/admin/settings`).
- **Not changed here, noted for later:** a failed tutor reply shows the
  chat's "Failed to send message. Please try again." (WP-3), not the PRD's
  "The tutor could not reply. Try again." (CHAT); the per-prompt
  classifier still runs on the Chat model until WP-6 moves it to the ICAP
  job (`JobTarget` is ready).
