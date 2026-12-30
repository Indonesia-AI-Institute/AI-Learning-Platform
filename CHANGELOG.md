# CHANGELOG


## v4.2.2 (2026-12-30)

### Bug Fixes

- Keep a CSV import going when an email or ID is taken while it runs
  ([`59f7dfa`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/59f7dfab6866659dd556df50210440a1442a1f7c))

When another account took a row's email or ID number while an import was running, the import treated
  the refusal as a database failure: it stopped there, and the good rows after it were not created.
  Only that row is skipped now, with the preview's words, so the admin sees why.

A regression of WP-17 (v4.1.0): the refusal became a FieldErrors, and the import still knew only the
  older ValueError. The old test faked the older error, so it stayed green; TestImport now refuses
  rows the way the repository does and checks each row's exact words.

A failure of the database still stops the import.

Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>

### Documentation

- Mark the backend test coverage plan as in review
  ([`f6140bb`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/f6140bbd4b1424a4444398e60b571d4377032301))

Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>

### Testing

- Cover every backend statement with table-driven tests
  ([`fd16820`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/fd16820bb08ea2d0ee9effeb035f8eb80a5bd6ea))

go test ./... now covers all 10,429 statements of the 19 backend packages with no service running
  (55.7% before, main.go not counted).

- dbtest (tests only): a mocked PostgreSQL that checks the SQL text a call sends and can fail any
  statement of it. - All 130 routes are called over HTTP; every command is started on fakes and
  stopped with SIGTERM. - Tests without a table are converted; the 4 on a real Redis or MinIO stay
  scenarios. - Branches that could not run are removed from the code; no behaviour change. The plan
  lists each one, and the bugs found but not fixed.

Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>


## v4.2.1 (2026-12-28)

### Bug Fixes

- Keep ICAP and essay grading jobs from getting stuck
  ([`60dbfc5`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/60dbfc5614315564ba3abfc9a00d0f45a2b702c5))

- Count a Failed chat's re-queues once per job, not per attempt: one re-queue used up the limit of 3
  (D-028 Q-3). - Replace an archived task when its ID is queued again; it blocked the item for up to
  90 days. End the AI call 15 s before the job's timeout so the outcome is saved, and give
  grade_essay 5 minutes. - Send the essay grader the question's tables, and its images as caption
  and alt text; both were lost.

Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>


## v4.2.0 (2026-12-23)

### Features

- Confirm before logging out
  ([`26ab10e`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/26ab10ef54bdff3cb72bcc0682bece5906750413))

The Logout button in the top bar now opens a "Log out?" confirmation (the shared ConfirmDialog), so
  a stray click does not end the session, for example in the middle of a chat. The session ends only
  on Log out; Cancel keeps it. Applies to every role, since they share the top bar.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>


## v4.1.1 (2026-12-23)

### Bug Fixes

- Student chat layout, display equations and stopped replies
  ([`1d7a2bc`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/1d7a2bc5cf85632a1f1a4ef6b5d06047c29ceee1))

- Scroll only the message list. scrollIntoView also scrolled the window, and the sr-only labels
  (position:absolute with no positioned ancestor) made the page taller than the screen, so the chat
  was pushed up with an empty band under it. - Turn a line that is only $$ ... $$ into a display
  block, so equations written one per line no longer run together in one paragraph. - Mark a reply
  saved ABORTED (Stop, a reload, a lost connection) as stopped in the chat history, and show a note
  under it instead of presenting the cut-off text as a whole answer.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>


## v4.1.0 (2026-12-23)

### Features

- Prd closing pass from the whole-PRD check (WP-17)
  ([`1d07195`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/1d0719549f3e00ec83dcd7d118be88ad1df16a1f))

Closes the gaps the whole-PRD check of 22 Dec found (D-043):

- Accounts: ID numbers are unique ignoring case (migration 00003 suffixes older duplicates and logs
  each rename); a taken email or ID is a 422 at body.<field> ("Already used by another account") in
  register, setup, Add user, the import and the new admin edit (PATCH /admin/users/{id}, Edit
  account dialog). The role locks once an account owns a class, is enrolled in one or has a chat in
  one; suspending a teacher with classes lists them; Reactivate asks first. - Classes: an Ended
  class is read only for its teacher, who can still review chats, revise ICAP and extend the end
  date; reassigning a class copies the Private agents its tasks use to the new owner. - Agents:
  names are unique per scope (migration 00004), copies get " (2)"; a task's agent is Shared or the
  class owner's, and the task editor lists that set (GET /agents?class_id=). - AI settings (PRD flow
  9): only a tested connection can serve models; an edit of one in use is tested on save and refused
  if it fails. - Counting: chats with no student message are not counted in Chats (n), the Chats
  tab, My chats or the dashboards. - Default tutor prompt in the PRD p.25 style where unedited
  (00005). - Task panel opens over the chat below lg; English task dates; pending page and showcase
  texts; Suspended label on class students. - Analytics events retry 3 times (PRD p.36);
  .env.be.example jobs list and SCHOOL_TIMEZONE note; migrate logs migration NOTICEs.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>


## v4.0.0 (2026-12-22)

### Bug Fixes

- File each commit under the oldest release that contains it
  ([`db0d95e`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/db0d95e1c95c6d3e78a1fe0aaca9da553523b09d))

tools/release copied python-semantic-release's history walk: a commit went to the last tag `git log
  --topo-order` had passed. Once main (tagged v3.9.0) was merged into this branch, the walk listed
  v3.9.0 before the branch's own feat! commit, filed it as released, and the dry run said "no
  release". A commit now belongs to the oldest tag that contains it (`git rev-list tag --not <older
  tags>`), and commits no tag contains are unreleased; the order inside a release stays topo order.

PSR misfiled two commits the same way (b5e65ce under v1.0.3, bc8a756 under v3.5.0, each one release
  early). CHANGELOG.md keeps them there; the golden test moves them back as listed in psrMisfiled
  and fails if readHistory files them any other way.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

### Features

- Goose migrations in the Go binary and a Go release tool (WP-15)
  ([`578416b`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/578416bf51474fd9092032fe1021eaec724f1846))

No Python is left in the repo (D-033). The schema moves from Alembic to goose migrations embedded in
  the Go binary, run by `backend-go migrate`, and python-semantic-release is replaced by
  tools/release, a Go port that renders the same CHANGELOG and release notes.

- migrations/00001_baseline.sql is the schema at Alembic head c8f3a1d7e5b2, with its seeds; 00002
  drops alembic_version. - migrate takes an advisory lock; a database at the last Alembic revision
  is stamped (baseline recorded, not run), an older revision or a database with other tables is
  refused without changes. - The other commands check the goose version against the newest embedded
  file (utils.CheckSchema). - tools/release: next version from the commits, CHANGELOG.md, the
  release commit and tag, the GitHub Release; golden tests rebuild all 25 past releases byte for
  byte. - Compose and CI run migrate from the -api-go image; the -migrate image, src/backend,
  pyproject.toml and templates/ are removed.

BREAKING CHANGE: the -migrate image is no longer built. docker-compose.prod.yml now runs `migrate`
  from the -api-go image, and the API refuses to start without goose_db_version. Bring the database
  to Alembic revision c8f3a1d7e5b2 with the v3.8.0 images first, then take the new
  docker-compose.prod.yml (README, "Upgrading from Alembic").

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

### Breaking Changes

- The -migrate image is no longer built. docker-compose.prod.yml now runs `migrate` from the -api-go
  image, and the API refuses to start without goose_db_version. Bring the database to Alembic
  revision c8f3a1d7e5b2 with the v3.8.0 images first, then take the new docker-compose.prod.yml
  (README, "Upgrading from Alembic").


## v3.9.0 (2026-12-22)

### Features

- Visual pass, accessibility and access sweep (WP-13b)
  ([`0ee6363`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/0ee636344a73487cd9567ed1ab3109c9307b250e))

- Dialogs give focus back to the control that opened them (useReturnFocus), not only to a Radix
  Trigger. - Pages for one role (analytics, chat history, class create, literacy test and results)
  send other roles to /no-access through RequireRole; a 403 on class detail renders NoAccess
  (isForbidden). - FormControl and the Settings hints point aria-describedby only at ids that are
  rendered (axe found dangling ids). - Remaining empty states covered by tests; "No classes found"
  typo fixed. - Visual pass against canvas 1797820792-9fef: admin Dashboard attempts out of 100
  (D-034), D-042 Q-1 wordings (Admin Classes intro, "Remove this connection?", per-provider API key
  hints, class Materials note) and the student Materials note; results recorded in the WP-13 plan.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>


## v3.8.0 (2026-12-21)

### Features

- Ux, NFR and account-field pass (WP-13a)
  ([`0d0d603`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/0d0d6037e8b9c8ae396f0f11aedea590b4e9c1e9))

- Non-grader teachers get a read-only View of a literacy attempt (D-037 A): can_revise on the
  attempt, View link, lock notes. - "Suspended" is shown on every admin user screen (D-038 B). -
  Fix: a Failed essay graded by hand showed "AI grading in progress"; it now reads "No AI grade". -
  Login, 401 and set-password return to the page the user came from (?next=, same-origin paths
  only). - Refused pages show "You don't have access to this page." (/no-access). - Editing a task
  someone else just saved returns 409 with a Reload banner that keeps the typed changes
  (expected_updated_at). - A student removed mid-chat keeps the unsent text on screen. - Account
  fields follow the PRD in UI and API with the same words: name 2-100, User ID up to 32
  letters/digits/dashes, password letters and digits. - PRD empty states and image/file size texts.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>


## v3.7.1 (2026-12-21)

### Bug Fixes

- Gate every release image on one scan and refresh patches daily
  ([`4e12ab6`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/4e12ab60ae4bad056cc6402aa0d3ed05e2aef1df))

From the code review of PR #23: - release.yml scans all three images in one scan-images job that
  every build-and-push job needs, so one failed scan stops every push instead of leaving a Release
  with only some of its images - the apk/apt upgrade layer follows ARG CACHE_DATE, set to the day by
  CI, so the GHA cache cannot keep a stale patch layer past a day - the scan build writes the cache,
  so the push reuses the scanned amd64 layers - the gate also scans for secrets (vuln,secret), as
  the security-check skill says

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- Security updates for images and dependencies (WP-16)
  ([`d06fcba`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/d06fcba974f2ad0e5b1d428f23758540eedfe62c))

- Next.js 16.3.4 -> 16.4.6 and the image optimizer off, so /_next/image (unauthenticated RCE, SSRF)
  is not served - bun 1.4.5 and Alpine 3.24 base images with apk upgrade on build - Go modules:
  x/net v0.64.0, x/crypto v0.60.0, klauspost/compress v1.20.2 - migrate image: apt-get upgrade,
  newer setuptools, pip removed - MinIO and Redis pinned to current digests (dev, prod, CI) - Trivy
  scan in pr-validate and release: fails on a fixable CRITICAL or HIGH

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- Ship the scanned image digest and redo patches on a re-run
  ([`ae4959e`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/ae4959ee46c745a699aa85951325cd90f58a8b07))

From the second code review of PR #23: - release.yml builds once, scans, then tags: each build job
  pushes its image by digest only, Trivy scans that digest on amd64 and arm64, and tag-images gives
  X.Y.Z, X.Y, X and latest only after all three scans pass, so the image that ships is the image
  that was scanned - CACHE_DATE is the day plus the run attempt, so "Re-run failed jobs" redoes the
  apk/apt patch layer instead of restoring it from cache

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>


## v3.7.0 (2026-12-18)

### Features

- Record the PRD's analytics events (WP-11)
  ([`ba0ff70`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/ba0ff709865dcf8eb03ea987313c69d175644a43))

Every event in the PRD catalog (p.35-38, 43 events in 8 areas) is now recorded server-side into a
  new analytics_events table (Alembic c8f3a1d7e5b2), per D-040.

- events package: the catalog with each event's properties and types, closed code sets for
  content-like keys (reason, prompt, buckets), so no message text, answers, names or file names can
  be stored - Emit runs only after an action succeeds, in a goroutine with a 500 ms limit, and never
  fails or slows the request - one analytics:event task per event on the low queue (5 retries, ID
  from event_id); the worker re-validates and inserts with ON CONFLICT (event_id) DO NOTHING, so a
  retry never counts twice - access tokens carry a sid claim used as session_id; the auth middleware
  puts user, role and sid in the request context - the task end and its classification_queued record
  source scheduler - five success metrics as reference SQL in the Go README; no API or screen until
  a decision after the pilot

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>


## v3.6.0 (2026-12-18)

### Bug Fixes

- Spell month and weekday names in admin dates, not from the locale
  ([`45495d1`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/45495d1e918371ef364265023638316a7812002a))

CI's Linux (newer ICU) writes September as "Sept" in en-GB while macOS writes "Sep", so the user
  detail's "3 Sep" failed the frontend checks on PR #21. shortDate and whenLabel now take the day
  from Asia/Jakarta and spell the names themselves, so a date reads the same on every machine;
  shortDate also uses the school's day and year, as the rest of the admin dates do.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>


## v3.5.0 (2026-12-17)

### Features

- Admin Dashboard as the design, with the PRD figures in its API (WP-10, PRD A-1, DASH, SC-5, D-032,
  D-034)
  ([`c84f1ad`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/c84f1ad911c456c53eb78b5ffcb3f090196b999e))

The admin Dashboard shows the design's four cards and two panels (D-034): Users ("n approved, n
  pending"), Active classes ("This term"), Literacy attempts ("In the last 7 days") and Average
  score ("Best score per student", a dash while no score is final), then Pending registrations and
  Recent literacy attempts.

GET /admin/dashboard fills every PRD figure and no longer sends null (D-032):
  activity.chats_completed_7d (completed_at, by the student or the task end, last 7 school days);
  icap_mix (chats completed in the last 30 school days by effective_level, whole percents adding up
  to 100 by largest remainder, not_classified apart); needs_attention. failing_scheduler_jobs (jobs
  that ran in the last 24 hours whose last 3 finished runs failed, SC-5). It adds people.total and
  literacy (attempts_7d, average_score) for the design's cards. The screen does not show activity,
  icap_mix or needs_attention since D-034; the scheduler.alert log line stays.

The always-null icap field leaves the admin class student response and the frontend type, with its
  unused meter and legend (D-032 Q-4).

No schema change.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- Web search and fetch for tutors, Settings and user detail as the designs (WP-5b, PRD P-6, P-7,
  AGENT-FIELDS, D-035, D-036)
  ([`bc8a756`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/bc8a7560a6d6c5d714145adf12bf61d75e58c5c6))

Admin Settings follows the Admin-Settings design: two tabs, AI providers and Web search and fetch.
  Tutors can now search the web and read pages when both Settings and the task's agent have the tool
  on.

- Schema b6e2f9c4d8a1: web search and fetch columns on school_settings, web_search / web_fetch on
  tutor_agents, chat_histories.sources. - repository/web: Tavily, Brave, SerpAPI, Google
  Programmable Search and SearXNG; direct fetch or Jina / Firecrawl reader; public addresses only
  (DNS checked, re-checked on every redirect, no proxy), HTML or text only, size and timeout limits,
  robots.txt, allowed and blocked domains. - Settings: Web search and Web fetch cards, keys sealed
  and shown as a mask, Test search and Test fetch on the unsaved draft, one audit row per save. The
  literacy switch (P-0) moves to the admin Literacy test page, saved at once and audited; PUT
  /admin/settings no longer writes it. - Tutor replies: up to 3 tool rounds and 5 calls; what the
  tools returned is a system message after the context, and the reply streams without tools. Sources
  (fetched pages, then each search's top 3, at most 8) are saved, sent as an SSE event before done,
  and shown under the reply in the chat and the teacher's review. - Agents: Web search and Web fetch
  switches, disabled with a note while Settings has the tool off (GET /agents/web-tools); a class
  copy keeps them. - Admin user detail as the Admin-UserDetail design (D-036): label-left Account
  rows, role select that saves on change, Reset password shown inline once, Suspend / Reactivate at
  once, AI literacy N / 100 and General literacy "Not available yet", Open transcript opens the chat
  review. The API keeps refusing the last admin, a teacher with classes and an enrolled student's
  role change.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>


## v3.4.0 (2026-12-17)

### Features

- Student screens and tutor chat behaviour (WP-9, PRD S-7..S-11, SS-1..SS-5, CHAT, D-031)
  ([`bd94c23`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/bd94c23e9f907c57da3f6a0b37e5f2aa31c86502))

Students get the class's files, the Upcoming note and a Prompts column, and the tutor chat follows
  the PRD: replies stream as JSON events so markdown, code and maths render while streaming; a reply
  that fails or takes over 30 s keeps the student's message and offers Retry; Stop keeps the partial
  reply; messages are capped at 4,000 characters with a counter; offline sends wait and go once back
  online; students attach PNG/JPG images (5 MB, 3 per message) when the Chat model accepts them.

- schema a7d2c5e9b3f1: chat_images; chat_sessions.context_summary(_until) - API: POST
  /chat/sessions/:id/retry, POST /chat/sessions/:id/images, GET /chat-images/:id; full history (the
  50-message cap returned the oldest); long chats summarise their oldest turns once, stored and
  reused (D-031 Q-2); prompts_count and accepts_images on a session; class files readable by
  enrolled students; chat images removed with their class or task and swept when unattached -
  removed /chat/direct/* and the client system_prompt (D-031 Q-5) - web: useChat on the JSON events
  with Retry, composer counter, Attach, offline banner, images in messages and in the teacher
  review, maths delimiters normalised, task panel refetched after replies; student class page
  Materials tab, "Chats open on <day>", Prompts column

E2E 24/24 with real tutor replies (evidence/2026-12-16-wp9-student-chat).

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>


## v3.3.0 (2026-12-15)

### Features

- Ai essay grading for the literacy test (WP-7, PRD A-7..A-9, AS-6, P-5, D-029)
  ([`4b3424e`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/4b3424ee9a5c710e0cf58f56de374416d56145a3))

Schema f3c9a2d8e4b1: literacy_answers gains ai_model, ai_queued_at and ai_error, and an index for
  the sweep.

Submit queues every essay as grade_essay:<answer> (critical, 3 retries, 2 min) after its
  transaction; a queue that is down does not fail the submit. The worker sends the Essay grader
  prompt, model and connection from Admin Settings with the question as text, its rubric, the
  maximum score and the answer, and expects {"score", "feedback"}: 0 to the maximum, rounded with
  halves up, feedback non-empty and cut at 1,000 characters; anything else is retried. The grade is
  saved through UpdateAnswer, so the attempt's score and final flag move in the same transaction.
  After the last retry the essay is Failed (Needs manual grading); a grader's revision made while
  Pending stays Revised; no model keeps it Pending. A blank essay scores 0 with "No answer was
  given." and no AI call. essay_grading_check (every 15 min) re-queues essays still Pending an hour
  after they were queued. The student's API never carries AI fields, feedback or revisions
  (TestTestResponsePrivacy).

Known: a question's literacy images are not sent to the grader, only its text.

E2E: evidence/2026-12-15-essay-grading (16/16, one real grading on the free model; the grader's
  revision moves the total and keeps the AI grade).

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- Icap classification per chat and the teacher class detail with the Chats tab (WP-6, WP-8, PRD
  I-1..I-10, JOB, REV, TS-1..TS-7, D-028, D-030)
  ([`cc7f36a`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/cc7f36a0bd70b8c5a18f054e94805c1db0675939))

Schema e5b8c3d1f7a2: chat_sessions gains the ICAP record (ai_status, ai_level, ai_reason, ai_model,
  ai_prompt_version, ai_source_hash, ai_queued_at, ai_failed_at, ai_requeues, ai_error), the
  teacher's revision and effective_level (generated: the teacher's level, else the AI's);
  chat_classification_revisions keeps every save.

ICAP job (WP-6): a completed chat (Complete task or the task end) is queued as classify_chat:<chat>
  on critical with 3 retries. The worker sends the transcript, task title and instructions to the
  ICAP classifier model and prompt from Admin Settings and expects {"level", "reason"}; over 60,000
  characters it sends parts and keeps the level covering most student prompts. A failed job saves
  Failed and returns nil; no model keeps it Pending. ended_task_check re-queues chats Pending for
  over 1 h and Failed ones under 3 re-runs; a Settings save that changes icap.* re-queues every
  Failed chat. The per-prompt classifier, its goroutine and the /analytics/*/classifications routes
  are gone (D-028 Q-2); the admin Dashboard counts failing classification jobs.

Teacher class detail (WP-8): /classes/[classId] is one ClassDetailScreen for teachers and admins
  (header with Edit, Delete and Get Invitation Code; tabs Students, Tasks, Materials and Chats with
  counts). The owner routes (card, students, tasks, materials) reuse the admin catalog handlers
  behind an owner check (AdminCatalogService.ManagedClass). The Chats tab lists one row per chat
  (search, task picker, classifier filter, 10/20/50 a page); the review dialog shows the prompts,
  the transcript, the AI result and the teacher's revision, revised with a level and a 10-500
  character reason, while Pending too. Students never see ICAP. The old /tasks create and edit pages
  and /classes/[id]/edit only redirect.

E2E: evidence/2026-12-15-wp6-wp8 (27/27, real classifications) and
  evidence/2026-12-15-wp8-teacher-crud (22/22, New task, Edit, Delete, material upload and download,
  invitation code).

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>


## v3.2.0 (2026-12-14)

### Bug Fixes

- **backend-go**: Send a student's task status and chat in task responses (WP-3)
  ([`85a9878`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/85a987897712ddb2f7c66705c94bc362086b1304))

The task service filled each task's own status and chat for a student, but the task handler never
  copied them into the JSON, so my_status and my_chat_id were always missing and the class page
  showed no status chip. The list and the detail now go through taskViewResponse, pinned by a
  table-driven handler test. Found by the WP-3 E2E run.

Docs: one chat per task, the task end and the ended_task_check job in the Go CLAUDE.md and README;
  the frontend map without ChatHeader and with the task status pieces; the frontend README without
  auto-end. Plan marked built and verified.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

### Features

- Admin redesign: sidebar, dashboard, users, user detail, settings (WP-14, D-021, D-022)
  ([`30073fe`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/30073fe7e2b186beaeb71651a0f48b1005059788))

Follows the PRD on behaviour and the Admin-Dashboard, Admin-Users, Admin-UserDetail and
  Admin-Settings designs on look (D-021 = A).

- API: GET /admin/dashboard (PRD cards; null for data that does not exist yet), approve with an
  optional role (R-7, one transaction), admin create with a required ID and an optional typed
  password (PasswordFits), CSV optional password column, user detail literacy, recent chats and role
  options. - The approve route is now in withBody (its role was dropped); TestBodyReadersAreFlagged
  keeps every body-reading handler flagged. - Web: admin sidebar per PRD p.16, Dashboard, Users tabs
  and filters with the approve role dialog, Add user Generate or typed password, CSV password
  column, User detail redesign, /admin/settings General tab.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- Admin Settings AI providers, Chat model and versioned ICAP and essay prompts (WP-5a, PRD P-1..P-5,
  SAVE, D-027)
  ([`e8b72cd`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/e8b72cd61b13d2dbda5e8dc32e4b94eddab7c32f))

Schema d4a7e1b9c2f6: ai_connections (key encrypted, mask, last test), school_settings gains the Chat
  model (connection, model, temperature 0-1, max tokens 256-8192, multimodal) and the ICAP and essay
  connection and model, ai_prompts (version per kind) and settings_audit (field names only).

API: GET/POST /admin/ai-connections, PUT/DELETE

/admin/ai-connections/:id (in use: 409 with the jobs), POST /admin/ai-connections/:id/test (lists
  the provider's models: "Responded in N ms" or the host that could not be reached), GET/PUT
  /admin/settings (any of general, chat, icap, essay; a changed prompt is the next version; one
  audit row per save). Keys are sealed with ENCRYPTION_KEY (utils.SecretBox, AES-256-GCM) and never
  returned or logged; http:// only for LLM_INTERNAL_HOSTS. The tutor reads the Chat model on every
  reply (llm.NewService(cfg, ChatTarget)); the agent YAMLs lose model_config; JobTarget is ready for
  WP-6 and WP-7. The .env.be provider is imported once at the first start. The admin Dashboard
  counts unreachable connections.

Web app: Settings tabs General and AI providers on one draft and save bar, "Leave without saving?",
  the connections table with Test, Add/Edit (520 px) and Remove (460 px, typed confirm, blocked with
  the jobs named), Chat model, ICAP and Essay grader prompts with a character count, version and
  Reset to default.

Also the shared files of the three commits before it: main.go wiring, routes.go, routes.json and
  routes_test.go (teacher agent, literacy bank and settings routes), the CLAUDE.md files and
  READMEs, .env.be.example (ENCRYPTION_KEY is now required).

E2E: evidence/2026-12-15-settings-ai-providers (26/26, a real tutor reply through the Settings
  connection).

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- Literacy question bank, question editor and Graders tab (WP-7, PRD A-7, A-8, D-026)
  ([`6bd25ad`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/6bd25adde775deaad44d0af39d4b0a22301a3d08))

Schema c8f2a6d4b1e9: literacy_questions.title (backfilled, then NOT NULL) and literacy_images. The
  admin writes the bank: list with search, type filter and counts, create and edit in an 880 px
  dialog (CKEditor with block quotes, tables and images that need alt text; the type is fixed once
  saved), soft delete with "confirm" (GET/POST /admin/literacy/questions, GET/PUT/DELETE
  /admin/literacy/questions/:id, POST /admin/literacy/images, GET /literacy-images/:id). Question
  text goes through service.CleanQuestion; unattached images join the hourly sweep
  (service.ImageSweepers). The admin's Literacy page gets tabs Results, Question bank and Graders
  (GET /admin/literacy/teachers).

Fixed: alt text with a colon was dropped by the sanitiser, and a CKEditor table wrapped in <figure>
  was removed as an empty image.

The routes and main.go wiring land with the other shared files in the WP-5a commit.

E2E: evidence/2026-12-14-literacy-editor (33/33).

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- One chat per task, task status, Complete task and task end (WP-3, D-024)
  ([`35fc223`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/35fc22322ea87ed52cf8a9e900050b9c6e0bc3fa))

PRD p.6-7, S-4..S-6, SS-2..SS-4, flow 5, E-1..E-5.

- Schema (b6d4e9f0a1c3): a student's extra sessions on a task merge into the most recently active
  one (messages kept, renumbered); unique (student_id, task_id);
  chat_sessions.completed_at/completed_by (STUDENT final, TASK_END undone by an extension);
  tasks.ended_processed_at. - Status is derived: Not started until the first message, Completed once
  completed or the task ended, In progress otherwise. - A task ends at its due date, or 23:59 WIB on
  the class end date (E-1 as written). Every send re-checks the writer, enrolment, class state, task
  end and completion; teachers and admins read, never write. - Start chat opens the one chat (201
  new, 200 existing); Complete task (POST /chat/sessions/:id/complete) only In progress, once; the
  classify hook is a no-op until WP-6. - The ended-task check enqueues one task:end job per ended
  task; the worker locks chats with messages and marks the task processed. Moving a due date, or a
  class end date for tasks without one, into the future reopens chats locked by the end. - Removed:
  list per task, End, Resume, auto-end, Delete, session titles. - Web: status chips and actions on
  the student class and task pages, the Complete task dialog, read-only chat with its note, a
  refused send locks the composer.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- Student literacy test, gate and student dashboard (WP-7, D-019, D-020)
  ([`ba20a1c`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/ba20a1c1aafbf6c05194540c0216eeb9bfe876e7))

Students take the one-attempt literacy test in the app, and a student who has not submitted is held
  at it by the API itself (PRD S-1, G-1..G-4).

- Schema: single-row school_settings with require_literacy_test, default on (P-0, D-020 Q-1),
  revision a3f6c1d8e2b4. - Go: the gate runs in Auth.Require after the password check and is read on
  every request; it is inactive while the bank has no live question (D-020 Q-2). Other routes answer
  403 literacy_test_required and /auth/me carries literacy_test_required. New student routes for the
  test (view, start, save an answer, submit) and GET /student/dashboard; admin GET/PUT
  /admin/settings/literacy with gate_active and reason. Submit scores the choices and leaves every
  essay Pending; the student sees the essay score and total only once final (D-019). - Frontend:
  /literacy-test with the PRD gate message, a full-screen runner with no timer (D-015), saving as
  the student goes, Save and exit back to the card, a submit dialog naming the blanks, and the done
  screen with "Grading" until final. A held student is redirected there and sees only Literacy test
  in the sidebar; afterwards Dashboard and My classes (D-020 Q-3). New student Dashboard (tiles,
  Upcoming tasks, Recent chats) sharing DashboardPanel with the teacher's. The admin Students tab
  says "Literacy test not taken" (G-4).

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- Teacher sidebar and teacher Tutor agents (WP-8, PRD T-15, AS-4, D-025)
  ([`fa49a16`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/fa49a16ed45840f6b7e099ba9329ab6f7503c9f3))

Teachers get the designs' menu (Dashboard, Tutor agents, Literacy test, Classes) and a Tutor agents
  page: Shared agents to view and duplicate, their own Private agents to create, edit and delete
  (POST /agents, PUT/DELETE /agents/:id, POST /agents/:id/duplicate; a Shared agent 403, another
  teacher's 404, one a task uses 409). AdminAgentsScreen becomes AgentsScreen with an admin or
  teacher scope; the task editor's agent picker tags Shared and Private and links to the agents
  page. The delete dialog no longer claims tasks switch to the default agent: the API refuses, so
  Delete stays off (PRD p.8).

The routes are registered with the other shared files in the WP-5a commit (routes.go, routes.json).
  Also the draft WP-8 plan for the rest of the teacher screens.

E2E: evidence/2026-12-14-teacher-agents (31/31).

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- **frontend**: Align student, admin and teacher screens with the redesign canvas (WP-9)
  ([`20112a1`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/20112a16d70baa97a42c42eb4675a1fe4d3fb06b))

Student My classes (StudentClassesScreen, JoinClassDialog), the class page
  (StudentClassDetailScreen: Tasks and My chats) and the chat page's task panel (ChatTaskPanel) and
  disclaimer, built from the "AI Learning Platform Redesign" designs with the PRD's behaviour;
  student Dashboard tiles; layout fixes on admin Users, User detail and teacher Classes (the
  Literacy results screen changes in the literacy editor commit, which reworks it). Shared chips and
  segmented control; lib/studentClasses and lib/studentChats with table-driven tests.

E2E: evidence/2026-12-14-design-alignment (16/16).

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

### Refactoring

- **backend-go**: Run every AI call through voocel/litellm (WP-4, D-023)
  ([`c93de90`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/c93de90fbaa5738f75278852cedd5a589d866125))

PRD p.9: every AI call goes through Go LiteLLM, one client for every provider protocol. The
  hand-written clients (openai.go, anthropic.go and the HTTP/SSE/retry code in http.go) are replaced
  by an adapter over github.com/voocel/litellm v1.9.6 (Apache-2.0, no other dependencies). The
  package keeps its own Message/Params/Response/Event/Stream types and error wording, so nothing
  outside repository/llm changes.

- OpenAI, Gemini and custom go through litellm's compat provider, OpenRouter through its own (the
  "provider" routing object kept), Anthropic through its own (system turns joined, no default
  temperature). - Task images (D-012) become litellm image blocks: image_url data URLs for Chat
  Completions, base64 sources (images first) for Anthropic. - Retries: 429 and 5xx twice, 0.5 s
  doubling to 8 s, Retry-After up to 60 s. A dropped connection or a 409 is not retried, so a
  request the provider may have is never billed twice (D-023 Q-2). - Streams ask for usage and
  report the provider's counts; content chunks are counted only when a provider reports none. -
  DEFAULT_MAX_TOKENS=0 leaves max_tokens out (the vendor default).

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>


## v3.1.0 (2026-12-10)

### Features

- Copy class and the teacher Classes page (WP-2, D-017, D-018)
  ([`b757782`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/b757782b41e4db7f7f3974ab4791e0c0d1e6decf))

Teachers see every class in the school on /classes, with Copy on every card and Edit, Delete, Manage
  and the invitation code only on their own (PRD T-1..T-4). Copying a class (PRD p.6, TS-2, AS-5)
  makes a new class owned by the copier, or by the teacher an admin picks, with the description, the
  tasks in the source's order with due dates cleared, their tutor-agent links, and the task images
  and files as new objects of its own (MinIO CopyObject, so the copy keeps its files when the
  source's are deleted, PRD p.36). A Private agent the new owner cannot use is copied once as
  theirs. Students, invitation codes, chats and ICAP results are not copied.

- API: GET /classes/school, POST /classes/:class_id/copy and POST /classes/:class_id/invite-code
  (teachers and admins); ClassCopyService writes the objects first and removes them if the rows are
  refused (503 when storage fails); Store.Copy on MinIO and the in-memory store. - Web: ClassesBoard
  shared by the admin and teacher Classes pages; CopyClassDialog for teachers, ClassFormDialog's
  copy mode (prefilled "Copy of <name>") for admins. - The design-vs-PRD points are decided in D-017
  (PRD wins), the copy details in D-018.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

### Testing

- Make every unit test table-driven
  ([`aa60dfd`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/aa60dfd0523d5cd8a9a427e833fbc45fe790b2b5))

Every Go unit test is a slice of named cases run with t.Run, and every frontend unit test a cases
  array run with one it() per case. Multi-step flows became tables of steps over a fresh fixture
  each. Only the tests against a real Redis or MinIO stay scenario-style.

- api.test.ts: the redirect-guard cases no longer depend on the order they run in; each sets up the
  guard it needs. - New cases along the way: 400/403 from an LLM provider are not retried (and a
  retryable() table), three-byte UTF-8 file names, image sweep by age, null agent_id refused on task
  update. - service/fakes_test.go: small table helpers (valueIs, noErr, addUser).

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>


## v3.0.0 (2026-12-10)

### Chores

- **schema**: Sync uv.lock with version 2.0.0
  ([`639e1a5`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/639e1a56acda862234b6f1062ed0355ff70b8b74))

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

### Features

- Redis job queue, Asynq worker and scheduler service
  ([`a540c92`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/a540c929222dbea7f15763414e4bcd5d09313568))

WP-4's queue and scheduler slice (D-016). The Go image now runs three commands: api, worker and
  scheduler, plus `ping` to check the queue.

- queue: Asynq over Redis, queues critical/default/low (6/3/1), a task ID on every task (a duplicate
  is ErrAlreadyQueued, i.e. success), retries with backoff and timeouts per type, a "source" header.
  - worker: handlers for system:ping and task_images:sweep; the API's sweep goroutine is gone. -
  scheduler: a Redis leader lease (60 s, renewed every 30 s), each tick claimed once with SET NX,
  every run recorded in scheduler_runs (revision e5b8c2d94f17), no Asynq retry (the next tick is the
  retry), three failures in a row log scheduler.alert. Jobs: ended_task_check (stub, every 15 min)
  and task_image_sweep (hourly), in SCHOOL_TIMEZONE (Asia/Jakarta). SCHEDULER_PAUSED_JOBS pauses a
  job. - /health/ready reports checks.redis; the API still serves without Redis. - Compose (dev and
  prod): redis (password on stdin, AOF volume, no host port), worker and scheduler services. CI:
  test-queue-integration. - Unit tests are table-driven, the literacy ones included.

BREAKING CHANGE: every command needs REDIS_URL, and the compose files' redis service needs
  REDIS_PASSWORD in .env.be (see .env.be.example).

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- Teacher dashboard and literacy results with grading
  ([`e73fa1c`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/e73fa1cfe52d47b64b91459a3cd7b9de66b83f84))

The teacher dashboard (GET /teacher/dashboard: tiles, my classes, recent student chats) and the
  teacher literacy screens: results with filters, an attempt's answers, Revise and Restore AI grade
  for graders and admins, and the admin graders list. PRD rules over the designs (D-013, D-014): no
  "Reviewed" status, non-graders see scores only for their own classes.

Schema revision d7e3f1a95b20 adds the literacy tables; answers keep a snapshot of their question.
  The admin Students tab shows real literacy scores.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

### Breaking Changes

- Every command needs REDIS_URL, and the compose files' redis service needs REDIS_PASSWORD in
  .env.be (see .env.be.example).


## v2.0.0 (2026-12-09)

### Build System

- Go-only stack with MinIO in both compose files; storage job in CI
  ([`7061d85`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/7061d85160a84c5882e85444f4e6993c94a8611b))

- docker-compose.yml and docker-compose.prod.yml run migrate, the Go API and the frontend;
  docker-compose.go.yml is removed. MinIO (cgr.dev/chainguard/minio, pinned by digest) holds class
  files and task images; the API waits for it to be healthy. - CI builds the -migrate, -api-go and
  -frontend images and runs a new test-storage-integration job against a real MinIO. -
  .env.be.example documents the storage settings and DEFAULT_LLM_MULTIMODAL.

BREAKING CHANGE: the API needs object storage. Set MINIO_ROOT_USER, MINIO_ROOT_PASSWORD and
  S3_ENDPOINT (plus S3_BUCKET, S3_REGION, S3_USE_SSL if not the defaults) in .env.be; the API does
  not start without them. The prod compose file now runs a minio service.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

### Documentation

- Plans and project docs for the class-centric platform
  ([`719818d`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/719818d0bd3d1418aa875522ace43285c24fa03b))

Design plans for the course/class screens, the class-centric revision, retiring the Python API, file
  storage on MinIO and the task editor, each with the changes found while building. Root, Go and
  frontend CLAUDE.md, READMEs and the full-stack skills describe the Go-only stack, MinIO, sanitised
  task instructions and the multimodal setting.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

### Features

- **backend-go**: Classes per PRD, MinIO file storage, task images and a multimodal tutor
  ([`dc9005d`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/dc9005d87f3e34939d2a248861f88fc7f45f6b21))

- Classes (D-001, D-008): owner, dates, state from the dates in Asia/Jakarta (Upcoming, Active,
  Ended), 8-character invitation codes valid 10 minutes, join by code only (D-007), chats open only
  while Active. Admin catalog routes for classes, tasks, materials, students and chats. Course
  routes are removed. - Materials (PRD T-10, T-11): PDF, DOCX, PPTX, XLSX, TXT, PNG, JPG, up to 25
  MB each and 500 MB per class, stored in MinIO through repository/storage (minio-go). /health/ready
  checks the bucket. - Task instructions (D-009): sanitised HTML (bluemonday allowlist), required,
  at most 10 images. Task images (PNG, JPG, WebP by bytes, 5 MB) are uploaded with POST
  /classes/{id}/task-images, read with GET /task-images/{id} by the class's admin, owner and
  students, attached on save, deleted when an edit drops them, swept after 24 h unused, and removed
  with their task or class. - Tutor: the instructions as text, images as [Image n: caption]; with
  DEFAULT_LLM_MULTIMODAL=true the images go too (OpenAI image_url parts, Anthropic image blocks). -
  The parity suite against the Python API is removed with that API.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- **frontend**: Admin classes, class detail and the CKEditor task editor
  ([`270202a`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/270202a5ae1ac24dec0316beeefba2c20363808f))

- Admin Classes and class detail from the designs with the PRD's rules (D-008): cards with owner,
  dates and counts; Students, Tasks and Materials tabs; invitation code dialog; material upload and
  download. Courses pages are removed; students join with a code only. - Task editor (D-009, D-012):
  CKEditor 5 (GPL) in a 720 px modal for New task and Edit, and on the teacher's create and edit
  pages. Title, required instructions with images and captions, due day saved as 23:59 WIB,
  searchable agent picker; Save waits for title, instructions and agent; unsaved changes ask first.
  Balloons render inside the modal; AutoLink is off (it deleted a new link's text on Enter). -
  RichText shows instructions through an allowlist, never as raw HTML; task images load with the
  session as blob: URLs (CSP img-src blob:).

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- **schema**: Retire the Python API; class-centric schema, object storage, task images
  ([`a5584de`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/a5584de657278ad2b09cca01d153474c6424c095))

src/backend is now the schema only: SQLAlchemy models and Alembic revisions, shipped as the one-shot
  -migrate image (D-002). The FastAPI app, its services, agents, LLM clients and tests are removed.

New revisions: - 83c8d292c46e: course and class admin fields. - 5d2c7a91e4b3: class-centric (D-001,
  D-006). Courses are gone; each class gets an owner, start and end dates and its own copy of its
  course's tasks and files; chats move with them. - b81e4f0c3a6d: class_materials keeps an
  object_key and content_type instead of bytea (D-010). Refuses to run while the table has rows. -
  c4a9e2d17f58: task_images, and plain-text task instructions converted to <p> blocks (D-009,
  D-012); back to text on downgrade.

Migration tests cover each revision up and down.

BREAKING CHANGE: the Python API service and its image are removed; the Go API serves every route.
  Courses no longer exist: run the migrations to move their tasks and files into their classes.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

### Testing

- **frontend**: Test the sidebar menus without rendering a stubbed module
  ([`f964aa8`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/f964aa80a8a59b349bdf0650dae5a4aa921f0930))

The Sidebar render test failed in CI: other integration files stub @/components/layout/Sidebar with
  mock.module, and on Linux that stub leaked into Sidebar.test.tsx, which then rendered nothing
  (macOS passed with the same Bun and file order; reproduced in oven/bun:1.4.2-alpine).

The menus move to components/layout/navItems.ts, which Sidebar uses and a unit test checks (no
  Courses item for any role, each role's Classes link). The frontend CLAUDE.md notes the leak.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

### Breaking Changes

- The API needs object storage. Set MINIO_ROOT_USER, MINIO_ROOT_PASSWORD and S3_ENDPOINT (plus
  S3_BUCKET, S3_REGION, S3_USE_SSL if not the defaults) in .env.be; the API does not start without
  them. The prod compose file now runs a minio service.


## v1.6.0 (2026-12-07)

### Documentation

- Note that tutor agents, like approval, need the Go API
  ([`2aaab58`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/2aaab58ebdad7f973cd2eed8ba650587511d2996))

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

### Features

- **backend-go**: Tutor agents that decide how a task's tutor behaves
  ([`931a5f7`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/931a5f7cf195d9965fb767a87d56a04ca6f608c6))

Admins manage tutor agents (persona, teaching approach, guardrails, response style) under
  /admin/agents; a task names one with agent_id, and a student's session chat now sends that agent's
  prompt, with the course, task and instructions added, instead of the fixed direct_tutor prompt.

The Alembic revision seeds a Default assistant whose persona is the direct_tutor prompt word for
  word, so existing tasks behave as before; the parity test checks Go's prompt against Python's with
  the task context removed. Make default pins tasks that followed the old default; the default
  cannot be deleted; a deleted agent's tasks fall back to the default through ON DELETE SET NULL.
  Go-only, like account approval.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- **frontend**: Tutor agents screen and an agent picker on task forms
  ([`4191833`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/4191833dd20a33a666ce5017a8b211b0baed95d0))

Admins get /admin/agents (sidebar "Tutor agents"): search by name, description or prompt, a card
  grid with ID, Default and Shared/Private badges, owner and task count, 6/9/12 per page; a form
  with the four prompt sections, variable chips that insert at the caret of the section being
  edited, and a preview of the prompt the tutor receives; confirm dialogs for make default and
  duplicate; delete asks for the agent's ID.

Task create preselects the default agent; task edit shows the task's agent (or the default it
  follows) and sends agent_id only when changed. The picker mounts its Select only once the agents
  load: in Chrome a Radix Select first rendered with an empty value kept its placeholder, which hid
  the default on the edit page.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>


## v1.5.0 (2026-12-04)

### Bug Fixes

- **frontend**: Keep the users table's actions visible at every width
  ([`11d1f40`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/11d1f40313eacd61823b7ddbdc38177ff9288875))

The users table pushed its Manage link and status buttons out of the table's visible area: measured
  in Chrome, the All tab's table was 1175px in a 994px container at 1280px, and 21px too wide even
  at 1440px. The earlier width-capping fix only covered tabs whose rows carry one button pair;
  active and suspended rows stack two.

- Row status actions (approve, reject, suspend, reactivate, reset password) move into a per-row
  menu, so the Actions column is one narrow width whatever the status. Manage stays a link; the
  detail page and the overview keep their inline buttons, where there is room. - The Actions column
  is pinned to the right edge of the table's scroll area, so where the table still has to scroll
  (1024px) Manage and the menu stay on screen. - Name and Classes are capped tighter, and "No chat
  activity" may wrap.

Re-measured on the rebuilt image: no horizontal scroll at 1440 or 1280 on the All, Active and
  Waiting tabs; at 1024 the table scrolls under the pinned column, whose controls end inside the
  container.

Adds ui/dropdown-menu (from the radix-ui package already installed).

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- **seed**: Seed active accounts and an admin, and guard --reset
  ([`ce26cfc`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/ce26cfc4bf6f4e614665de141dbcf28968ec2252))

The seed script was untracked. It also could not produce a usable database for the Go API, which is
  the one the web app runs against:

- get_or_create_user never set status, so every seeded account fell to the model's PENDING server
  default and was refused at sign-in with a coded 403. The script only worked against the Python
  API, which ignores status. - No admin was seeded, so the admin screens were unreachable after a
  fresh seed without running the SETUP_CODE first-run flow by hand. - --reset TRUNCATEs ten tables
  including users, with no confirmation, against whatever DATABASE_URL points at.

Seeded accounts are now ACTIVE with must_change_password false, an admin is seeded and printed in
  the summary, and --reset refuses to run when ENVIRONMENT is production.

Note this does not repair rows an older run already created as PENDING; get_or_create_user leaves an
  existing account untouched by design, so a database seeded before this needs a --reset to pick it
  up.

Co-Authored-By: Claude Opus 5 <noreply@anthropic.com>

### Continuous Integration

- Test, build and publish the Go API
  ([`822511c`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/822511cbf52ec198c27c56312d2233fa9ce957d5))

src/backend-go had no CI gate and no production path at all: nothing in .github/ referenced it, and
  docker-compose.prod.yml had no service for it. Since it is the backend the web app must run
  against (it alone implements the admin role and account approval), anything built on it could not
  ship.

- test-unit.yml: a Backend Go job running go vet and go test. The tests/parity package needs no
  exclusion, its //go:build parity tag already keeps it out of ./... - pr-validate.yml:
  test-build-api-go, gated behind both test jobs, with its own GHA cache scope so the three image
  builds cannot clobber each other - release.yml: build and push ai-learning-platform-api-go, and
  add it to the Release-notes and summary steps, which list images explicitly -
  docker-compose.prod.yml: an api-go service, deliberately with no host port mapping, matching the
  api service

CLAUDE.md said the Go API was "not in CI yet" and that pr-validate builds "both images"; both are
  corrected, along with the branch-protection gap's list of required checks.

Co-Authored-By: Claude Opus 5 <noreply@anthropic.com>

### Documentation

- Add re-verified evidence and screenshots to the PR description
  ([`2558989`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/255898921e3cebcbabe3396fa3aebbcab45526bd))

Re-ran every suite on 314d0be and walked the admin screens in a real browser against rebuilt images.
  Records those outputs and links the screenshots (hosted on pr-assets/admin-overview-people,
  outside the diff).

Corrects one claim: the users table is not usable at 1280px. Manage and the action buttons sit
  outside the table's visible area on the All/Active tabs, so the earlier width-capping fix was only
  partial. It is now listed under "Not done" rather than verified.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- Add the PR description for the admin feature
  ([`04bd390`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/04bd39027671dd3bc30b4cf4518f49397aa1de6c))

Co-Authored-By: Claude Opus 5 <noreply@anthropic.com>

- Record the admin feature's design and implementation plan
  ([`e54a456`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/e54a45691409ea5fdf5bf1a5cc25e5bb75a50777))

The design and the task-by-task plan the work followed, kept because both carry decisions that are
  not recoverable from the diff: why the schema change lives in Alembic under a backend-go-only
  constraint, why AdminUserRow wraps UserResponse instead of extending it, why the CSV import has no
  transaction, and which planned tasks turned out to be unnecessary once the existing code was read.

Co-Authored-By: Claude Opus 5 <noreply@anthropic.com>

- Record the parity run and correct the Go CI coverage claim
  ([`314d0be`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/314d0be378467637f2332ff1aefe5d5071565f31))

make parity now passes on this branch (156 steps identical, 17 deliberate differences checked), so
  it moves from "not done" to the verified list in the PR description.

The root CLAUDE.md said test-integration surfaces a Go-backend check, but test-integration.yml has
  no Go job; only test-unit does. State what each job actually covers and that parity runs locally
  only.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- Record the users-table layout fix in the PR description
  ([`9c6d174`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/9c6d174307fcc94520b96e6aec0d494421c9c806))

Moves the 1280px layout problem from "not done" to fixed, with the before/after measurements, the
  new tests and after screenshots.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

### Features

- **backend-go**: Admin user detail, guarded role change and a status audit
  ([`6b558ad`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/6b558adda6a3e75a6ca79a3df0247badb9215535))

Adds what the admin screens need beyond the account actions that already existed, plus an audit
  trail for who performed them.

Schema (Alembic, in src/backend, which owns it per backend-go rule 2): revision 1195ce546d23 adds
  users.status_changed_by and status_changed_at, both nullable, FK ON DELETE SET NULL.
  utils.SchemaRevision is bumped to match — nothing asserts that constant, so it is easy to miss.

- ChangeStatus now records the acting admin and the time in the same statement that moves the
  status, so the audit cannot describe a different transition - GET /admin/users returns
  AdminUserRow: class_count, class_names and last_active alongside the user. A separate type, not
  extra fields on UserResponse, which /auth/me returns to every signed-in student. The aggregates
  are three batched queries, never one per row. - GET /admin/users/:user_id returns the account,
  class membership, the activity rollup reused from AnalyticsService.ForUser, and the audit
  attribution. Literacy is present and always null — there is no literacy backend, and null is not
  0, which would read as a real score. - PATCH /admin/users/:user_id/role, guarded. Unlike the
  status transitions this would have gone through a bare UPDATE with no checks, and a role change
  that orphans data leaves courses owned by a non-teacher. All four guards run inside the existing
  advisory lock: no demoting the last active admin, no self-demotion, no student with enrollments
  becoming a teacher, no teacher who owns courses becoming a student. teacher -> admin is allowed
  even with courses, because an admin manages every course, so nothing is orphaned.

Co-Authored-By: Claude Opus 5 <noreply@anthropic.com>

- **backend-go**: Bulk user import from CSV
  ([`8451492`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/84514929a24645e3d0e0fd3c7acb15c984cda848))

Two phases behind the admin screens' upload/preview/done wizard: POST /admin/users/import/validate
  is a dry run returning a per-row verdict, POST /admin/users/import creates the rows that pass.

The CSV arrives as a JSON string field rather than a multipart upload. There is no multipart
  handling anywhere in this service, and ParseBody already reads bodies up to 10MB and feeds the
  pydantic-shaped utils.Errors pipeline; a 500-row file is about 40KB. Adding multipart would have
  made this the only such path and bypassed all of that.

Parsing is a pure function over the text so it is fully unit testable. It handles the shapes real
  files arrive in: a UTF-8 BOM, which Excel on Windows writes and which otherwise makes the first
  header silently fail the column check, CRLF endings, and a trailing blank line. Role is teacher or
  student only; bulk admin creation is not offered. The 500-row cap is enforced here, not only in
  the UI.

Rows are created through the existing UserAdminService.Create, so an imported account is identical
  to one made singly: active, with a temporary password it must replace. Those passwords are
  returned once in the response and exist nowhere else — not persisted, not logged, and no endpoint
  can re-serve them.

There is deliberately no transaction. Rolling back would destroy accounts whose only password copy
  is in a response already sent. Instead created and skipped are counted from the rows after the
  work, so the report always matches what actually happened.

Known limit: bcrypt at cost 12 takes about 335ms per account, so 500 rows takes about 42 seconds
  even across a worker pool. If real imports approach the cap, lower it rather than lengthening
  timeouts.

Co-Authored-By: Claude Opus 5 <noreply@anthropic.com>

- **frontend**: Admin user detail, role change and CSV import
  ([`22c173a`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/22c173ac4a85e8568078becbc8910765172019c2))

Completes the admin screens against the new Go endpoints. The users table, its tabs, search, role
  filter, pagination and status actions already existed and are left alone.

- users table: a Classes column and a Last active column, plus a Manage link to the new detail page.
  The API sends class_count and class_names rather than a formatted string, so the wording lives
  here — an admin reads "All classes" from their role, a teacher a count, a student the first two
  class names and a +N remainder. - user detail: account, the status audit line, a guarded role
  change, password and access actions, and an activity summary linking to the existing per-student
  analytics page rather than rebuilding transcripts. Literacy reads "Not measured yet", never 0. -
  CSV import wizard: upload, a preview of per-row verdicts, then the result. The passwords are shown
  once and the download is built in the browser from that response, so no endpoint can re-serve
  them; closing the dialog unmounts the wizard, so a previous run cannot reappear. The dialog cannot
  be dismissed mid-import, because the backend does not roll back.

A 409 from the server is always surfaced verbatim. Those messages name the remedy ("This user still
  owns 3 courses. Reassign or delete them before changing the role."), so a generic failure would
  waste the admin's time. A refused role change also puts the select back to the role the account
  actually has, rather than leaving it on the attempted one as though it half-applied.

Two cells are width-capped. Without that the two new columns pushed the Actions column, Manage link
  included, off-screen at every desktop width — 229px of overflow at 1440. No test caught it,
  because happy-dom has no layout engine; it took a screenshot.

Co-Authored-By: Claude Opus 5 <noreply@anthropic.com>


## v1.4.0 (2026-12-03)

### Documentation

- Record the Go API and that account approval runs on it only
  ([`0f55039`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/0f55039607e2452dbd03a6491f5f9c1ec5b10173))

Adds src/backend-go and the docker-compose.go.yml overlay to the repo layout, and replaces the
  "teacher self-registration has no gate" deferred gap: approval now exists, enforced by the Go API
  only, so the web app must run against it until approval is ported to Python or the Python API is
  retired.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

### Features

- **backend-go**: Add a Go port of the API with admin approval of accounts
  ([`34a26e7`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/34a26e7cdd414f77de48848f401a9b560c0bd6d3))

A Go implementation of the API on the hexa-go layout (Echo, GORM, zerolog, viper), interchangeable
  with the Python backend on the same database: same routes, pydantic-shaped validation errors,
  cookies and SSE format. tests/parity runs one scenario against both backends on a throwaway
  database and requires identical responses apart from the deliberate differences listed in the
  README.

On top of the port, accounts get an admin role and approval (Go only):

- registration creates a pending account with the school ID, and no session; sign-in and every
  authenticated request refuse a pending, rejected or suspended account with a coded 403
  (account_pending|rejected|suspended) the web app routes on - first-run setup: whoever holds
  SETUP_CODE (or the code logged at start) creates the first admin; setup closes once an admin
  exists - /admin/users: list, summary, create (one-time temporary password), approve, reject,
  suspend, reactivate, reset password; an account with a temporary password gets 403
  password_change_required until it calls POST /auth/change-password - admins get the teacher view
  of every course, class, task, enrollment list and analytics page; creating a course as admin names
  the teacher - status changes and first-admin creation share an advisory lock, so two admins cannot
  suspend each other into having none, and two setup calls cannot both create an admin

docker-compose.go.yml is an opt-in dev overlay that runs this API on :8001 and points the frontend
  at it.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- **db**: Add admin role, account status and forced password change
  ([`a8beca0`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/a8beca0d2fcc2582d2fd9f5f6c585e715ac200d6))

Alembic owns the schema both backends share, so the columns account approval needs land here even
  though only the Go API enforces them:

- user_role_enum gains ADMIN - users.status (PENDING/ACTIVE/REJECTED/SUSPENDED): existing rows are
  backfilled ACTIVE, new rows default to PENDING, so an insert path that forgets the status still
  needs an approval - users.id_number, the school-issued ID an admin checks -
  users.must_change_password, set when an admin creates or resets an account

The downgrade refuses while admin accounts exist and rebuilds the role enum without ADMIN.

The Python model declares the columns, and RegisterRequest.role is pinned to student/teacher through
  its own enum, so nobody registers as an admin here and the 422 text stays identical to before. The
  Python API does not enforce approval or status (documented in its CLAUDE.md).

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

- **frontend**: Adopt the design system and add admin account approval
  ([`81a389e`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/81a389eae0753e92ce8a9d3ef07840540aac5c69))

Design system: the Foundations tokens (plum accent, warm neutrals, status colors, Figtree /
  Bricolage Grotesque / IBM Plex Mono via next/font) and the reusable components (button, badge,
  alert, table with pagination, tabs, confirm dialog, code block, empty state) applied across every
  page, the sidebar and chat.

Accounts, built from the sign-in, account-status, set-password and first-run setup designs:

- /login: role picker (wording and showcase panel per role) and the "Request an account" dialog with
  its sent state; /register opens it - registration is a request: school ID required, no session,
  the account waits for an admin - /account-status?state=pending|rejected|suspended, where a refused
  sign-in lands, and where the API interceptor sends a session that an admin suspended meanwhile;
  "Back to sign in" clears the cookie - /set-password for an admin-issued temporary password, with a
  live requirements checklist; the interceptor sends any password_change_required 403 there -
  /setup: first-run wizard (setup code, admin account, done); /login redirects to it while no admin
  exists - admin dashboard (counts, pending registrations with approve/reject) and /admin/users
  (status tabs with counts, search, role filter, approve, reject, suspend, reactivate, reset
  password, add user with a one-time temporary password), plus an admin menu with a pending badge -
  admins get the teacher view everywhere (lib/roles managesCourses) and pick the teacher when
  creating a course

Fixed along the way: the users page read ?status= through useSearchParams inside a Suspense
  boundary, which hydrated after the sidebar; when the sidebar's summary query had already finished,
  the tab counts rendered on the client but not in the server HTML (hydration mismatch). The server
  page now reads searchParams and passes the tab in.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>


## v1.3.0 (2026-09-24)

### Features

- **analytics**: Show student name instead of ID in teacher analytics
  ([`07d02e1`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/07d02e16a5bf54c20f959c43a43ecdb97723b77b))

The class/course/task classification endpoints now join users and return student_name alongside
  student_id. The teacher analytics table displays the name (falling back to the truncated ID),
  search matches name or ID, and the student detail page shows the name in its header.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>


## v1.2.2 (2026-09-20)

### Bug Fixes

- **auth**: Add COOKIE_DOMAIN so login works across subdomains
  ([`fbb667f`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/fbb667fdaccb17f91ea09b1ce8cf94280f43fe4f))

With the frontend and API on sibling subdomains, the access_token cookie had no Domain and was
  host-only to the API. The frontend's proxy.ts never saw it, so every login bounced back to /login.

Add an optional COOKIE_DOMAIN setting, applied to set_cookie on login/register and delete_cookie on
  logout. Empty keeps the previous host-only behaviour. Document it in the env template and READMEs,
  and add the other backend settings missing from the template (GEMINI_API_BASE, LOG_FILE,
  ENABLE_BANLIST_FILTER, BANNED_KEYWORDS).

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>

### Continuous Integration

- Add a branded release-notes template
  ([`41abc78`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/41abc78354a79635ad708d0a5f2e8afc70247a65))

Give every GitHub Release a consistent, on-brand template instead of semantic-release's plain
  default:

- templates/.release_notes.md.j2 is the file PSR now renders each release's GitHub Release body from
  — a branded header/footer wrapped around the same unmodified Features/Bug Fixes/Breaking Changes
  grouping logic PSR ships by default. - templates/CHANGELOG.md.j2 and templates/.components/* are
  byte-for-byte copies of PSR's own default templates, required because semantic-release treats a
  custom template directory as all-or-nothing: once any other template exists there, CHANGELOG.md
  generation stops using PSR's built-in default too and needs its own file present, or CHANGELOG.md
  would simply stop updating on release. Verified this doesn't change CHANGELOG.md's output by
  diffing a real render before/after. - .github/release.yml adds GitHub's own native label-based
  release-notes categorization, for the "Generate release notes" button/`--generate-notes` path
  outside the automated pipeline.

Verified end-to-end in an isolated git worktree by simulating a real version bump through the exact
  `semantic-release version` command release.yml runs, with the pinned CI version (9.21.2) —
  confirmed the custom template renders correctly on that code path, not just via the standalone
  `changelog` command.

Documents the all-or-nothing template-directory behavior in CLAUDE.md so a future stray .j2 file
  added to templates/ doesn't silently break CHANGELOG.md generation, and fixes two small
  pre-existing doc bugs found while editing nearby text: a stale README anchor reference, and a
  leftover `cp .env.example .env` command referencing a third env file Critical Rule 1 says
  shouldn't exist.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>

### Documentation

- Enrich backend and frontend project READMEs
  ([`dac4389`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/dac43896072a7c37edfbc675eff180a00a371aa0))

Both were accurate but terse — a project layout tree plus a handful of short reference sections.
  Expand them into comprehensive references for someone working in that project on its own:

Backend: an architecture diagram (request-flow layers, plus the chat side-path through agents/llm),
  a new section explaining the DirectTutor/ SocraticTutor agents and the exact nine
  prompt-classifier signals (with the asyncio.gather/create_task mechanism that gives zero added
  latency), a full LLM provider table, every Settings field with its default (cross-checked against
  core/config.py — including two things that look env-configurable but aren't), a complete
  per-resource API route table (verified against the actual route/function definitions), a Docker
  section, and a troubleshooting section drawn from CLAUDE.md's critical rules.

Frontend: a data-flow diagram (page -> hook -> service -> axios -> backend), an explanation of the
  route guard and runtime API URL resolution (why the same Docker image works unmodified across
  environments), how useChat's streaming bypasses the service layer, a richer Pages table with what
  each route actually does, and a troubleshooting section for the most likely real gotchas.

Also fixed two dangling cross-file links found while verifying every anchor in all three READMEs by
  script: both files still pointed at the root README's old "#getting-started" anchor, which the
  root README rewrite renamed to "Quick Start".

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>

- Rewrite root README as a marketing front page
  ([`612f5dc`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/612f5dc29daeb903919c26ec58ae6fe003a768fe))

The old README was a technical reference (env var tables, migration commands, troubleshooting)
  duplicated across the repo root and each project's own README. Rewrite it as the project's front
  door instead: a pitch that leads with the actual problem this platform solves (giving teachers
  visibility into how students prompt an AI, not just whether they used one), a features list, a
  two-audience "How It Works" walkthrough with a diagram, a dedicated Teacher Dashboard section, and
  a separate "Under the Hood" section for the technical flow. Detailed setup/reference content now
  lives only in CLAUDE.md and the backend/frontend READMEs, linked from here instead of duplicated.

Quick Start keeps both Docker paths (pull prebuilt images vs. build from source) the root README
  already had, simplified to match the new tone.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>


## v1.2.1 (2026-09-11)

### Refactoring

- **ci**: Rename test-suite-* files, add image refs to GitHub Release notes
  ([`1fb13c6`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/1fb13c649ee8e64eb54965dcfab3f4dff691bb89))

Renames test-suite-unit.yml -> test-unit.yml and test-suite-integration.yml -> test-integration.yml
  (git mv, history preserved) for brevity, updating every reference across the workflow files,
  CLAUDE.md, and the release skill.

Adds a new update-release-notes job to release.yml, running only after both build-api and
  build-frontend push successfully: appends a "## Images" section with the exact ghcr.io
  image:version references to the GitHub Release body semantic-release already created. The release
  exists before the images do (PSR creates it, then the build jobs run), so this is a follow-up `gh
  release edit` rather than part of the original creation - it preserves PSR's changelog-derived
  notes and appends to them, not replaces them.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>

- **ci**: Split test-suite.yml into unit/integration files, no more skipped jobs
  ([`5b17cc9`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/5b17cc9f3216998ed70108a5af06d5570eb30b5d))

test-suite.yml's scope input meant every call showed 2 of its 4 jobs as permanently skipped in the
  checks UI (whichever scope wasn't requested, gated via `if: inputs.scope == '...'`) — noisy, and
  not actually avoidable while all 4 job definitions lived in one reusable workflow.

Splits it into test-suite-unit.yml (backend+frontend unit jobs) and test-suite-integration.yml
  (backend+frontend integration jobs, the Postgres service container). Each caller (test.yml,
  pr-validate.yml, release.yml) now calls the specific file(s) it needs directly, with no scope
  input and no `if:` gating — every job a caller declares actually runs, so nothing shows as
  skipped.

Updates CLAUDE.md and the release skill to match.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>


## v1.2.0 (2026-09-11)

### Bug Fixes

- **frontend**: Reset the 401 redirect guard's module singleton between test files
  ([`98b6ba6`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/98b6ba640d12a45e277102025fbeafac6f987bf7))

pr-validate.yml's new full-suite test run (this branch's own CI change) immediately caught a real,
  pre-existing bug: src/lib/api.ts's isRedirecting flag is module-private state that's never reset,
  which is fine in production (a real redirect ends the page's JS context) but leaks across every
  test file in the same `bun test` process. tests/unit/api.test.ts's "redirects to /login on a 401
  when not already there" test only passed before because CI never ran the frontend suite at all,
  and locally it happened to run before any other file (useAuth/useCurrentUser/LoginForm's
  integration tests all trigger real 401s through the same shared api instance too) poisoned the
  flag first.

Adds a test-only __resetRedirectGuardForTests() export, called once in a beforeAll for api.test.ts's
  "api 401 redirect guard" describe block — this makes that block's own intentional internal
  test-ordering (documented in its existing comment) immune to whatever ran in other files before
  it, without touching the block's own sequencing.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>

### Chores

- Remove automated deploy workflow and deploy.sh
  ([`d08e10e`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/d08e10ef2e3f76413201deaf75199c269367c4bc))

There is no production host wired up for the SSH-based CD step
  (PROD_SSH_HOST/PROD_SSH_USER/PROD_SSH_KEY/PROD_DEPLOY_PATH/CR_PAT secrets), so deploy.yml was dead
  automation - it would only ever run manually or never fire meaningfully. deploy.sh has no other
  caller, so it goes with it. Deployment is now documented as the manual `docker compose -f
  docker-compose.prod.yml pull && up -d` path that already existed in the README, rather than a
  half-wired automated one.

Updates CLAUDE.md (drops Critical Rule 3 on deploy.sh's location, renumbers the remaining rules,
  documents the removal under "Known, deliberately deferred gaps"), README.md, and the release skill
  to match - container-build.yml now only builds and pushes images to GHCR, nothing deploys them
  further.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>

### Features

- **ci**: Split CI into test/PR-validate/release workflows, move release config to repo root
  ([`4e805f1`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/4e805f184b344d74d4063cc4d5d1efa3030e103f))

Replaces the single container-build.yml with four workflow files, each with one job:
  reusable-test.yml (shared test-backend/test-frontend jobs, called by the others, never triggered
  directly), test.yml (every push, any branch: tests only, fast feedback), pr-validate.yml (every PR
  into main: tests + a build-only Docker validation, no push, in parallel), and

release.yml (push to main: semantic-release -> if a version was cut, re-run the full test suite one
  more time against that exact commit -> only if that passes, build and push the final versioned
  images to GHCR). Previously nothing in CI ran pytest/bun test at all.

Moves python-semantic-release's [tool.semantic_release] config out of src/backend/pyproject.toml
  into a new repo-root pyproject.toml (no [project]/[build-system] table — it isn't a Python
  project, just a place for platform-level tool config that versions the whole repo, not just the
  backend). Also drops the two stray python-semantic-release entries from the backend's own
  dependency lists — it's a CI-installed tool (pip install python-semantic-release==9.* in
  release.yml), never a backend runtime or dev dependency.

Updates CLAUDE.md (repo layout, Critical Rule 3 no longer claims there's no CI test gate — it now
  documents that tests run but nothing enforces them via branch protection yet, Critical Rule 4's
  config path), backend CLAUDE.md, README.md, and the release skill to match.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>

- **ci**: Split test scope into unit/full, gate PR build on tests passing
  ([`b5ce9a0`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/b5ce9a039da9652e6053cda4e32d62987aa68476))

Revises the CI split from the previous commit per review:

- reusable-test.yml now takes a `scope: unit|full` input. Branch pushes (test.yml) use scope=unit
  (fast, no Postgres, no integration suite — genuinely separate jobs, not just a narrower pytest
  path, since a service container can't be made conditional). PRs (pr-validate.yml) and the
  post-release check (release.yml) use scope=full (unit + integration). - pr-validate.yml's
  build-api/build-frontend now `needs: [test]` instead of running in parallel with it — no point
  spending build minutes validating a Dockerfile change whose tests already fail. - Confirmed (via
  `gh api .../branches/main/protection`, 403) that this repo can't yet get a required-status-check
  rule regardless of workflow config — both classic branch protection and rulesets need GitHub
  Pro/Team for a private repo, and this repo is private on a plan without either. Documented as a
  real, unresolved gap in CLAUDE.md rather than left implicit.

Updates CLAUDE.md, README.md, and the release skill to match.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>

### Refactoring

- **ci**: True unit/integration split, fix GitHub Release creation, tidy workflows
  ([`4503943`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/450394356719cc957697c0e764e8954ba69f93a6))

Three changes on top of the previous CI-revamp commit:

- Splits reusable-test.yml's scope from unit/full into unit/integration (no combined scope):
  test.yml runs unit only on feature-branch pushes; pr-validate.yml calls both scopes separately on
  every PR, gating its Docker build on both passing; release.yml re-runs both scopes again
  post-release, gating the final image build on both — deliberately duplicating pr-validate.yml's
  checks, since nothing currently enforces those passing before a merge (no branch protection on
  this repo's GitHub plan), making this the real last gate before an image ships. - Fixes a real,
  separate bug: release.yml passed --no-vcs-release to `semantic-release version`, which suppresses
  GitHub Release creation — confirmed via `gh release list` returning empty despite 5 existing
  version tags. Removed the flag; `version` now tags, pushes, and creates the GitHub Release in one
  step. - Renames reusable-test.yml to test-suite.yml (git mv, history preserved) and trims comments
  across all four workflow files down to load-bearing "why" context, cutting restated/redundant
  explanation. - Renames pr-validate.yml's build-api/build-frontend jobs to
  test-build-api/test-build-frontend, dropping the "(validation only)"/ "(no push)" labels from job
  and step names.

Updates CLAUDE.md, README.md, and the release skill throughout to match.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>


## v1.1.0 (2026-09-11)

### Chores

- **frontend**: Make PORT/HOSTNAME runtime-only, fix dead build-arg
  ([`c3cba1b`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/c3cba1bb40e8e196a92d59b8614ed045481f73ae))

- Remove EXPOSE and the build-time ENV PORT=3000 default from the Dockerfile — PORT is now read at
  container start (entrypoint.sh, ${PORT:-3000}), not baked into the image. - HOSTNAME is force-set
  to 0.0.0.0 in entrypoint.sh rather than left as a "${HOSTNAME:-...}" fallback: Docker/Linux
  auto-populates HOSTNAME with the container ID before the entrypoint ever runs, so a fallback there
  never triggers. Verified live — this was actually binding the server to the container's bridge IP
  instead of all interfaces, making it unreachable from its own localhost (breaking the healthcheck
  below until fixed). - Add a HEALTHCHECK (curl added to the alpine runner stage). Verified via live
  build/boot on both the default port and an overridden one. - Remove docker-compose.yml's frontend
  build `args: NEXT_PUBLIC_API_URL` — the Dockerfile never declared a matching ARG, so it was
  silently inert; the `environment:` block (read by entrypoint.sh at runtime) is what actually
  works. - Fix a stale .dockerignore reference to the now-nonexistent .env.example. - Document PORT
  (optional) and the HOSTNAME non-option in .env.fe.example.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>

- **frontend**: Migrate to Bun, fix runtime env leak, harden auth and CSP
  ([`3f2f43d`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/3f2f43de817b679e065513cb39da82d62f126d48))

- Switch package manager/runtime from pnpm to Bun end-to-end (Dockerfile, entrypoint.sh, lockfile,
  docs); bump dependencies within current majors - Fix useChat.ts reading NEXT_PUBLIC_API_URL
  directly, which Next.js inlines at build time and broke chat streaming in prod containers where
  it's intentionally not set at build time; route through getApiUrl() instead, which resolves it at
  container runtime - Remove dead Zustand auth store (never wired to any auth state) - Fix route
  protection: the existing middleware.ts lived outside src/, so Next.js never loaded it and
  unauthenticated visitors were never redirected; replace with src/proxy.ts (Next 16 renamed the
  convention), a presence-only cookie check backed by the backend's own auth as the real
  authorization boundary - Add CSP and other security headers (X-Frame-Options, nosniff,
  Referrer-Policy, Permissions-Policy) in next.config.ts - Make PORT dynamic end-to-end via
  docker-compose, threading a root .env's API_PORT/FRONTEND_PORT into both the container env and the
  host port mapping so they can't drift out of sync - Drop the dead rewrites() proxy config and
  stale msw trustedDependencies entry; trim excess comments across src/

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>

### Features

- Add Claude Code skills for full-stack/backend/frontend workflows, backend ruff lint tooling
  ([`3c16132`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/3c161325b2b955c46cd3f17ac8b3e432c2c47b86))

Adds 4 new root-level orchestration skills (new-feature, open-pr, docs-sync-check, security-check)
  and 3 new backend skills (check, new-model, new-config-var), rounding out the three-tier Claude
  Code skill structure (root/backend/frontend) with the workflows this project's history shows are
  most needed — scaffolding a new model, catching declared-but-unread config toggles, and the
  commit/push/PR sequence already used twice manually.

Also introduces ruff as the backend's first static analysis tool (previously none existed). Rule set
  starts deliberately narrow (E/F/I/B) to surface correctness bugs without drowning in pre-existing
  style drift; fixes applied: - FastAPI's Depends(...)/RoleGuard(...) default-arg pattern configured
  as an immutable call so bugbear's B008 stops false-positiving on every route - dead `start_time`
  assignments (and now-unused `import time`) removed from both LLM provider files - two SQLAlchemy
  `== False` comparisons in user_repository.py annotated `# noqa: E712` (operator overload building
  a SQL expression, not a Python bool check — rewriting to `is not` would break the query) -
  alembic/env.py's deliberate `from backend.models import *` exempted from F403 - B904 (missing
  exception chaining, 74 pre-existing instances) deliberately left as a tracked ignore rather than
  mass-edited blind; `ruff format`'s 112-file reformat also deliberately not applied here, out of
  scope for this change

Full backend suite verified green (222/222) after these changes.

### Testing

- **frontend**: Add unit/integration test suite, Claude Code tooling, fix lint debt
  ([`4d2daea`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/4d2daeac7d2fe10441d379f644486be4ffadfe4f))

- Add a Bun test suite (unit/ + integration/, 109 tests) covering hooks, lib/proxy.ts, and the
  auth/chat/dashboard components, using MSW to mock the network boundary instead of mocking service
  modules - Add CLAUDE.md, README updates, and 12 Claude Code skills (dev-server, check, test,
  docker-smoke-test, new-page/component/hook/service, modularize, security-check,
  enrich-unit/integration-tests) - Fix a real accessibility bug found while testing LoginForm:
  FormControl wrapped a layout div instead of the input directly, breaking the password field's
  label association - Eliminate ~15 `any`-typed axios error handlers across the app into one typed
  helper (src/lib/errors.ts); type the remaining any usages in the analytics pages and useChat.ts -
  Fix set-state-in-effect errors in the course/class/task edit pages by initializing form state from
  the loaded record via lazy useState instead of syncing it in through a useEffect - Remove dead
  code found along the way (unused vars/imports, a duplicated formatDuration and PROMPT_TYPES table)

Lint: 0 errors (was 26). Build and full test suite verified green.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>


## v1.0.5 (2026-09-10)

### Refactoring

- **backend**: Restructure into src/backend, tidy Docker/deployment, cleanup
  ([`042ae05`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/042ae058e3581935a93b6bfbcbf240f1bc40276c))

- Move alembic/, alembic.ini, Dockerfile, .dockerignore, pyproject.toml, uv.lock into src/backend/
  so the backend is a self-contained uv project, matching the src/frontend/ layout. - Switch the
  backend Docker build from pip + requirements.txt to uv sync, fixing runtime deps (alembic,
  sqlalchemy, asyncpg, bcrypt, cryptography, python-multipart, email-validator) that were previously
  only covered by a stale, corrupted requirements.txt. - Rename all `src.backend.*` imports to
  `backend.*`; the Docker image now copies straight to /app/backend with no redundant src/ layer. -
  Add src/backend/entrypoint.sh wrapping migrations + uvicorn startup; simplify both docker-compose
  files accordingly. - Wire HOST/PORT fully to runtime with no build-time default (drop EXPOSE,
  which can't take a runtime value); add a real HEALTHCHECK against the existing /api/v1/health/live
  endpoint. - Split .env.example into .env.be.example / .env.fe.example. - Add
  docker-compose.prod.yml (registry-only) and restore docker-compose.yml as the local-build/dev
  file, matching README's existing documented convention. - Fix IMAGE_TAG never being applied in
  docker-compose.prod.yml (deploy.sh exported it but nothing read it); remove the alembic
  bind-mounts from prod compose (they overrode the image's baked-in migrations and broke the
  no-clone deploy path documented in README). - Remove excessive comments and confirmed-dead code
  across src/backend/ (core/constants.py, agents/registry/agent_factory.py, several unused
  repository methods and helpers), verified via repo-wide grep before removal.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>


## v1.0.4 (2026-08-24)

### Refactoring

- Add runtime env config for frontend
  ([`cc9b8ec`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/cc9b8ec71868f530c6dd5167ea3d6387c384ef4a))


## v1.0.3 (2026-06-24)

### Bug Fixes

- **workflow**: Python semantic release
  ([`d631fa6`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/d631fa640830ce06af0e389bcde4a0be2cb89e12))

### Chores

- Rename dockerfile
  ([`b5e65ce`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/b5e65cedb2a03b2a96f3c6d078c85992424c518a))


## v1.0.2 (2026-06-23)

### Bug Fixes

- Active session issue and minor bug
  ([`4d03604`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/4d0360439584f05e34711f73fc02f6434063c1bc))


## v1.0.1 (2026-06-22)

### Bug Fixes

- Change image docker tag to latest
  ([`9f74da5`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/9f74da563b791ad9cc7af3fd4bc8ea5b1370476d))

- Resolve active user session handling and update readme documentation
  ([`99e5242`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/99e5242f26874bb2641f18170c9135543d3865c2))

### Chores

- Test workflow
  ([`d9dc5d0`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/d9dc5d0faa16a00763a4169ced2bd0e9d200213f))

- Test workflow
  ([`5c6101c`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/5c6101cb8341f639ee09fd0f8b1895672ddad1cb))

- Update README.md for better documentation
  ([`976e04b`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/976e04baaf92324b74fa01b137229193aed5327e))


## v1.0.0 (2026-06-19)

### Bug Fixes

- Build frontend image workflow jobs
  ([`1270313`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/127031369e552ecd328e3b76eb3c56857cf745cc))

- Cant visualialize classificaion prompt analytics
  ([`57a65cf`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/57a65cfa29a5cba9cb8f38bedbcc826c522b95eb))

- Change tabl analytics layout and add code to edit task for teacher role
  ([`ad85593`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/ad85593f991d80f01969808b7357fc8773e47b99))

- Docker build error
  ([`8bbb112`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/8bbb112b2cbd179b5dac73f5ea15a66dc9f7ea82))

- Missinggreenlet errors when FastAPI serializes the response
  ([`4542dae`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/4542daef83fcbade3aaebcb3d2a7cf3681b2556a))

- Models be and fe library issues
  ([`7e94854`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/7e948546f8fcaa2e137b27d279ddf3cd45a669cd))

- Resolve chat session synchronization issue
  ([`1e3ce88`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/1e3ce88a558388a98172d4b079822bdd4ca12e6f))

### Chores

- Remove lib from git ignore and retry ghcr workflow
  ([`18e262e`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/18e262e5418de54079b83d26b2737303127168b4))
