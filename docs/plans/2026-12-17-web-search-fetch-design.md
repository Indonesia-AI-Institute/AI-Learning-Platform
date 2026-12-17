# WP-5b: Web search and fetch, Settings as the design — design and plan

**Date:** 2026-12-17
**Status:** approved 2026-12-17
**WP:** WP-5 part b (`/Users/Project/IAII/docs/roadmap.md`)
**Sources:**
- PRD pages: p.8 (tutor agent fields: "Web search, web fetch: per-agent
  switches, available only when enabled in Settings"), p.30 (Settings
  tabs, shared save bar, P-6, P-7)
- Design prototypes: `Admin-Settings.dc.html` (2026-12-11), the Web
  search and fetch tab and the two-tab header; screenshot from the user
  2026-12-17
- Decisions: D-035 (this WP), D-021 (design look, PRD behaviour; points
  8 and 10), D-027 (Settings read on every call, keys sealed), D-031
  (chat stream as JSON events), D-034 (exactly the design, for the
  Dashboard)

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| p.30 tabs | Three tabs, General, AI providers, Web search and fetch, one save bar | Two tabs as the design (AI providers, Web search and fetch), one save bar; General goes | D-035 Q-1 |
| P-0 | Require the literacy test, on or off | Same switch and API (`/admin/settings/literacy`), moved to the admin Literacy test page | D-035 Q-1 |
| P-6 | Web search: on/off, provider and key, results per query, safe search, blocked domains | As the design: on/off; provider Tavily, Brave Search, SerpAPI, Google Programmable Search or SearXNG; API key (Google also needs its search engine ID) or SearXNG's instance URL; results per search 1–10; safe search; blocked domains; Test search | D-035 Q-3 |
| P-7 | Web fetch: on/off, direct or via a fetch service, timeout, max page size, robots.txt, allowed domains | As the design: on/off; Direct request or Reader service (Jina Reader, Firecrawl) with its key; timeout; max page size; respect robots.txt; private network addresses always blocked; allowed domains; Test URL and Test fetch | — |
| AGENT-FIELDS | Per-agent web search and web fetch switches, available only when enabled in Settings | Two switches on the agent form; disabled, with "Turn on web search in Settings first", while Settings has it off; an agent's switch has no effect while Settings is off | — |
| (not in PRD) | — | The pages a tutor searched or read are listed under its reply, for the student and in the teacher's chat review | D-035 Q-4 |

**Out of scope here:**
- The design's "Images from the model arrive as base64" switch and the
  embedding and decision models: dropped by D-021 point 10, unchanged.
- The AI providers tab keeps the Essay grader prompt section with its own
  connection and model (PRD P-5, D-021 point 9); the design has the ICAP
  prompt only.

## Decisions (D-035, made 2026-12-17)

Q-1 two tabs, P-0 to the Literacy test page; Q-2 complete, tutors really
use the web; Q-3 all five search providers; Q-4 sources under the reply.

## Data

Alembic revision in `src/backend` (still the schema tool until WP-15; if
WP-15 lands first, a goose file instead):

- Columns on the one `school_settings` row (D-027 keeps every Admin
  Setting there; revision `b6e2f9c4d8a1`): `web_search_enabled` bool
  (false), `web_search_provider` (`tavily`, `brave`, `serpapi`, `google`,
  `searxng`; default `tavily`), `web_search_key_enc` bytea null and
  `web_search_key_mask`, `web_search_engine_id` (Google), `web_search_url`
  (SearXNG), `web_search_results` 1–10 (5), `web_search_safe` (true),
  `web_search_blocked` text[] ({}), `web_fetch_enabled` (false),
  `web_fetch_mode` (`direct`, `reader`), `web_fetch_reader` (`jina`,
  `firecrawl`), `web_fetch_key_enc` and `web_fetch_key_mask`,
  `web_fetch_timeout` 1–30 (15), `web_fetch_max_mb` 1–5 (2),
  `web_fetch_robots` (true), `web_fetch_allowed` text[] ({}). The row's
  `updated_at` and `updated_by` cover them. CHECK constraints for every
  range and choice.
- `tutor_agents.web_search`, `tutor_agents.web_fetch`: bool, default
  false. A class copy copies them with the agent (TS-2).
- `chat_histories.sources`: jsonb null, a list of `{kind: "search" |
  "fetch", title, url}` for a tutor reply that used the web.
- Downgrade drops all three.

## Rules

- Keys: sealed with `ENCRYPTION_KEY` (`utils.SecretBox`), never returned
  or logged; responses carry `key_mask` like provider connections. Blank
  on save keeps the stored key. Every save writes a `settings_audit` row
  with field names only.
- Save validation (the design's hints as the messages): results per
  search between 1 and 10; timeout 1–30 seconds; max page size 1–5 MB;
  a key is required for every provider but SearXNG while search is on;
  SearXNG needs an `https://` instance URL (http:// only for
  `LLM_INTERNAL_HOSTS`); Google needs its search engine ID; a reader
  service needs its key; domains one per line, a bare host name each
  (`example.com`, no scheme or path), at most 200.
- Fetch safety, always on and not configurable: http(s) only; the host is
  resolved and every address checked, refusing loopback, private,
  link-local (cloud metadata `169.254.169.254`), unique local and
  unspecified addresses, on every redirect too (at most 3 redirects);
  the connection dials the checked address, so DNS cannot change between
  the check and the request. Text, HTML and plain text only; the body is
  cut at the max page size; HTML becomes plain text; the tutor gets at
  most 20,000 characters of it. A reader service gets the URL only after
  the same checks.
- robots.txt: when on, a direct fetch reads the host's `/robots.txt`
  (same limits, cached for the run) and skips a disallowed path for our
  user agent `AILearningPlatformBot` or `*`.
- Domains: a blocked domain (search) or an allowed domain (fetch)
  matches the host and its subdomains. With allowed domains filled in, any
  other host is refused.
- Search results: title, URL and snippet; blocked domains are removed
  before the tutor sees them; safe search is passed to the provider in
  its own parameter.
- Tools reach the tutor only when Settings has them on **and** the task's
  agent has its switch on, read on every message (D-027 style). The Chat
  model must accept tool calls; if the provider refuses tools, the reply
  is made without them and the server logs `web_tools.unsupported`.
- The tool loop: while tools are available, the tutor's turn is asked
  for with the two tools (`web_search(query)`, `web_fetch(url)`), at most
  3 rounds and 5 tool calls in all; tool results go back as tool
  messages; a tool that fails returns its error text to the model (the
  reply goes on). When the model answers without a tool call, that answer
  is the reply; after the last round, the reply is asked for without
  tools. The reply still arrives as the JSON event stream (D-031): the
  answer's tokens, then one `sources` event, then `done`. Retry, Stop, the
  30 s limit and the 4,000-character rules are unchanged; the 30 s
  first-token limit counts from the end of the tool rounds, and each tool
  call has its own timeout (the fetch timeout; 10 s for a search).
- Sources: the pages the reply's tool calls fetched, then the search
  results they returned, deduplicated by URL, at most 8, saved in
  `chat_histories.sources`. Whether the model actually used a result is
  not tracked.
- Access: Settings and the tests are admin only; agent switches follow
  the agent's existing edit rights (admin for shared, owner for private).

## API

```
GET  /admin/settings                 admin   → adds "web": {search: {...,key_mask}, fetch: {...,key_mask}}
PUT  /admin/settings                 admin   {..., web: {...}} → same; one save for both tabs
POST /admin/settings/web/test-search admin   {web.search draft, query?} → {ok, message, count, ms}
POST /admin/settings/web/test-fetch  admin   {web.fetch draft, url} → {ok, message, bytes, ms}
GET/POST/PUT /agents*                as now  + web_search, web_fetch
GET  /admin/settings/literacy        admin   unchanged (P-0)
PUT  /admin/settings/literacy        admin   unchanged body; now writes a settings_audit row on a change
GET  /agents/web-tools               teacher, admin → {search, fetch}: Settings' switches, for the agent form
SSE  /chat/sessions/:id/stream       student + {"sources":[{kind,title,url}]} before {"done":true}
GET  /chat/sessions/:id/messages     as now  + sources on tutor messages
```

Added while building (2026-12-17):

- `GET /agents/web-tools`, so the agent form can disable a switch with
  "Turn on web search in Settings first." rather than save a tool that
  does nothing.
- `PUT /admin/settings` no longer takes `general`: the literacy switch
  is saved only through `PUT /admin/settings/literacy`, so a Settings
  save never writes back a value read before the Literacy page changed
  it. `GET /admin/settings` still returns `general`, read only.
- That route now writes a `settings_audit` row (PRD p.31) when the value
  changes, since the switch left the audited Settings save.
- D-036 (after the E2E): Sources list only the top 3 results of each
  search (the tutor still reads them all). The admin user detail is redone
  as its design on this branch too (D-036 points 1-3).

The tests use the draft on screen (blank key = the stored one), so the
admin can test before saving. Test messages follow the design: "5 results
in 380 ms.", "Fetched 38 KB in 520 ms.", "Blocked: private network
address.", "Blocked: not in the allowed domains.", "Turn on web search
first.", "Enter the instance URL first.", "Enter a full URL starting with
https://.", and the provider's own error otherwise.

## Frontend

- Settings header as the design: "Settings", its subtitle, two tabs, AI
  providers first. Chat model note: "Answers students in tutor chats. LLM
  or multimodal LLM." ICAP prompt texts as the design.
- Web search and fetch tab, laid out as the design: two cards, switches,
  selects, number fields with their hints, textareas for domains (one per
  line), Test search and its message, Test URL field and Test fetch with
  its message; the key field shows the mask as placeholder ("Saved. Enter
  a new key to replace it"). Fields hide or show as the design does
  (key vs instance URL; reader service and its key only for Reader
  service). The shared save bar covers both tabs.
- Admin Literacy test page: the "Require the literacy test" switch with
  its PRD note, saved on its own (it has its own API today).
- Tutor agent form: "Web search" and "Web fetch" switches with one line
  each; disabled with "Turn on web search in Settings first." (or fetch)
  when Settings has it off.
- Chat (student) and chat review (teacher, admin): under a tutor reply
  with sources, a "Sources" list of links (title, host), opening in a new
  tab with `rel="noopener noreferrer"`.

## Tests

- **Go (table-driven):** save validation per field; key sealing and
  masks, blank keeps; audit rows; each search provider's request
  (URL, headers, safe search, count) and response parsing against an
  `httptest` server, blocked domains removed; SearXNG URL rules; the fetch
  guard (each address class refused, redirects re-checked, DNS pinned,
  size cut, content types, timeout); robots.txt; allowed domains; HTML to
  text; reader services' requests; the tool loop with a fake LLM (no
  tool, one search, search then fetch, a failing tool, round and call
  limits, tools refused by the provider, Settings off but agent on, agent
  off); sources saved and sent; agent switches and copy; routes in
  `routes_test.go`.
- **Schema:** the revision's pytest (defaults, ranges, downgrade).
- **Frontend (MSW):** the two tabs and the save bar over both; each
  field's show and hide; validation messages; Test search and Test fetch
  messages; key masks; the literacy switch on the Literacy test page;
  agent switches enabled and disabled; Sources under a reply and in the
  review.
- **E2E (Playwright):** admin fills the web tab, tests search against a
  local SearXNG container (no key) and fetch against a public page, saves;
  a private address is refused; an agent gets both switches; a student
  asks a question that needs the web and sees the reply with Sources; the
  teacher sees them in the review. Needs temporary accounts (1 admin, 1
  teacher, 1 student), a SearXNG container started and removed for the
  run, and about 3 real tutor messages (tool calls need a Chat model that
  supports them): asked before the run.

## Order of work

1. Branch off `main` (after the WP-10 PR), Alembic revision and its test;
   entities.
2. `repository/web`: search providers, the fetch guard and client,
   robots, reader services, HTML to text.
3. Web settings service (validation, sealing, audit, tests) and routes.
4. Tool calls in `repository/llm` and the tool loop in
   `ConversationService`, sources in the stream and history.
5. Agent switches (API, copy).
6. Frontend: Settings header and tabs, the web tab, P-0 on the Literacy
   test page, agent switches, Sources.
7. Checks, docs, E2E, `/log-work`.

## Docs to update

- Repo: root `CLAUDE.md` (known gaps: Web search and fetch exists),
  `src/backend-go/CLAUDE.md` rule 14 (web keys sealed too; the fetch guard
  as a rule), Go README (routes, tools), `src/frontend/CLAUDE.md`
  (settings and chat rows).
- Workspace: `docs/status.md` P-6, P-7, AGENT-FIELDS, p.30 tabs; roadmap
  WP-5; schedule E10; worklog.
