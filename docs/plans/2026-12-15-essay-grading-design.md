# WP-7: AI essay grading for the literacy test — design and plan

**Date:** 2026-12-15
**Status:** approved 2026-12-15 (D-029, every question = A)
**WP:** WP-7, last slice (`/Users/Project/IAII/docs/roadmap.md`, schedule day E7)
**Sources:**
- PRD pages: p.9 (job queue: essay grading), p.15 (flow 8; the score is
  final once no essay is Pending or Failed; flow 9: each essay grade
  stores its prompt version), p.16–17 (A-8, AI essay grading table),
  p.18 (AS-6), p.17–18 (DASH Needs attention: attempts waiting for
  grading), p.31–32 (P-5 Essay grader prompt with its own connection and
  model), p.37 (essay events: WP-11).
- Design prototypes: none new. The attempt page, Needs manual grading and
  the revision form exist (v3.0.0, D-013, D-014).
- Decisions: D-013 (A), D-014, D-015 (one attempt, no timer), D-019,
  D-020, D-026 (question bank: rubric and maximum score per essay),
  D-027 (essay connection, model and versioned prompt in Settings;
  `JobTarget("essay")`), D-016 (queue `critical`).

What exists (v3.2.0): `LiteracyTestService.Submit`
(`service/literacy_student.go`) scores choices and sets each essay
`PENDING`; `literacy_answers` already has `ai_score`, `ai_feedback`,
`ai_prompt_version`, `ai_graded_at`, `grading_status` (`PENDING`,
`AI_GRADED`, `REVISED`, `FAILED`); `LiteracyService.Revise` and
`Restore` (graders, reason 10–500, allowed on Pending and Failed);
`LiteracyRepository.UpdateAnswer` saves one answer and recomputes the
attempt's score and final flag (`model.ScoreAnswers`) in one
transaction; the attempt page shows AI score, feedback and status, and
Failed as "Needs manual grading". Nothing grades an essay yet: in dev,
attempts are seeded (`tools/e2e/literacy-seed.sh`).

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| Trigger | The student submits; each essay answer becomes one job in the async queue | `Submit` enqueues `grade_essay:<answer id>` per essay after the transaction commits | Q-2 |
| Instant scoring | Multiple choice scored on submit, no AI | Exists | — |
| Input | Essay grader prompt from Settings, the question, its rubric and maximum score, the student's answer | `JobTarget("essay")`; the question as text (`InstructionsText`: images as "[Image n: caption]"), the rubric snapshot `q_rubric`, `q_max_score`, the essay | — |
| Output | JSON `{score, feedback}`; score 0..max; invalid output retried up to 3 times | Same validation; Asynq `MaxRetry 3` | Q-1 |
| Status | Pending, AI graded, Revised, Failed (after retries; shown as Needs manual grading) | `AI_GRADED` on success, `FAILED` on the last retry; a grader's revision made while Pending stays `REVISED` and the AI score fills in beside it | — |
| Revision | New score and reason 10–500; replaces the AI score in the total | Exists (`Revise`); unchanged | — |
| Final score | Final when no essay is Pending or Failed; recalculated after any revision | Exists (`ScoreAnswers` in `UpdateAnswer`); the job saves through `UpdateAnswer`, so the attempt becomes final when its last essay is graded | — |
| Visibility | Students see only "submitted" and, once final, their score; never feedback, reasoning or revision reasons | Exists; a test checks the student responses never carry `ai_*` or revision fields | — |
| A-8 | Essays first graded by AI in an async job; graders review and can revise | Same | — |
| AS-6 | Attempt page: AI score, AI feedback, status; revise with a reason; final when every essay is AI graded or revised | Exists; now filled by the job | — |
| flow 9, SAVE | Each essay grade stores the prompt version it used | `ai_prompt_version` from `JobTarget`; `ai_model` added | — |
| P-5 | Essay grader prompt with its own connection and model | Read per job | — |
| ARCH-Q | Redis queue for essay grading with retries and unique task IDs | Queue `critical`, ID from the answer ID | — |
| DASH | Needs attention: attempts waiting for grading | Exists; it now drains as the job runs | — |

**Out of scope here** (with the WP that takes it):
- `essay_graded`, `essay_grading_failed`, `essay_revised` events: WP-11.
- Re-grading after a prompt change: not in the PRD (graders have the
  final say).

## Decisions needed from the user

**Q-1. A score that is not a whole number.** Maximum scores are whole
numbers and `ai_score` is an integer; the PRD says "score: number".
- **A. (recommended)** Accept any number from 0 to the maximum and round
  to the nearest whole number (halves up); outside 0..max is invalid
  output and retried.
- B. Only whole numbers are valid; 3.5 is invalid output and retried
  (spends calls on a usable answer).
- C. Store decimals (`ai_score` and revised scores become numeric; the
  screens show one decimal).

**Q-2. A blank essay.** Today a blank essay is Pending like any other
(D-019 plan: "the grader has the final say").
- **A. (recommended)** No AI call: the job sets `AI_GRADED`, score 0,
  feedback "No answer was given.", the prompt version left empty. A
  grader can still revise it.
- B. Send it to the model like any other answer.

**Stuck and failed essays (no question: the PRD is clear).** Like the
ICAP sweep, a scheduler job re-queues essays Pending for over 1 hour (a
lost enqueue, Redis down at submit, a missing essay model). Failed
essays are not retried: they wait for a grader as Needs manual grading.

## Data

Alembic revision after WP-6's (or after `d4a7e1b9c2f6` if this lands
first): `literacy_answers` gains `ai_model varchar(200)`,
`ai_queued_at timestamptz`, `ai_error varchar(40)` (code only). Index
`(grading_status, ai_queued_at)`. Downgrade drops them. With Q-1 C,
`ai_score` and `revised_score` become `numeric(6,1)` and the attempt
scores too (a larger change).

## Rules

- **Enqueue.** `queue.TypeGradeEssay = "grade_essay"`, payload
  `{answer_id}`, ID `grade_essay:<answer id>`, queue `critical`,
  `MaxRetry 3`, timeout 2 min. An `EssayQueuer` (do-nothing by default,
  like `ChatQueuer`) is called by `Submit` after commit for each essay;
  it sets `ai_queued_at`. A failure to enqueue is logged; the sweep
  re-queues.
- **Job.** Load the answer and its attempt. Do nothing when the essay
  already has an AI score (`ai_graded_at` set) or the attempt is not
  submitted. Blank essay per Q-2. Otherwise call `JobTarget("essay")`
  through the job helper built in WP-6 (`service/aijob.go`): system =
  the essay prompt; user = "Question:", the question text, "Rubric:",
  the rubric, "Maximum score: n", "Student's answer:", the essay.
- **Validation.** JSON object (a ```json fence allowed) with a numeric
  `score` (Q-1) between 0 and `q_max_score`, and a non-empty `feedback`
  (trimmed, cut at 1,000 characters). Anything else is invalid output →
  error → Asynq retries with backoff.
- **Outcome.** Valid: through `UpdateAnswer` set `ai_score`,
  `ai_feedback`, `ai_prompt_version`, `ai_model`, `ai_graded_at`,
  `ai_error = null`, and `grading_status = AI_GRADED` unless it is
  already `REVISED` (the revision keeps counting; the AI grade shows
  beside it and Restore works). The attempt's score and final flag are
  recomputed in the same transaction. On the last retry: `FAILED` with
  `ai_error`. No essay model or connection (`llm.ConfigError`): stays
  `PENDING`, `ai_error = no_model`, `SkipRetry`; the sweep tries again.
- **Sweep.** New scheduler job `essay_grading_check`, every 15 minutes:
  re-queue essays `PENDING`, with no AI grade, queued (or submitted) over
  1 hour ago. Recorded in `scheduler_runs`; pausable with the existing
  flag (SC-7).
- **Visibility.** Unchanged: student routes return the status and, when
  final, the score only.

## API

No new routes. `GET /literacy/attempts/:attempt_id` returns what it
returns today, now filled by the job (`ai_score`, `ai_feedback`,
`grading_status`). `routes.json` unchanged; `SchemaRevision` bumped.

## Frontend

No new screens. Small checks only:
- The attempt page shows "Pending" for an essay still waiting, the AI
  score and feedback once graded, and "Needs manual grading" for Failed
  (exists; verified in the E2E).
- The results list's "Grading" state turns into the score once final
  (exists).

## Tests

- **Schema (pytest):** the revision applies and downgrades.
- **Go (table-driven, `-race`):**
  - validation: integer, decimal (Q-1), negative, above max, string
    score, missing feedback, fenced JSON, not JSON.
  - job: AI graded and the attempt becomes final when it was the last
    essay; still not final with another essay Pending; a revised essay
    keeps `REVISED` and gains the AI grade; already graded → no call;
    blank essay (Q-2); last retry → `FAILED`; ConfigError → Pending, no
    retry; prompt version and model stored.
  - `Submit` enqueues one job per essay, none for choices; a failing
    queue does not fail the submit.
  - sweep: Pending > 1 h re-queued, < 1 h not, Failed never.
  - privacy: the student test responses carry no `ai_*` or revision
    fields.
- **Frontend:** no new tests unless a screen changes.
- **E2E (Playwright)** into `evidence/2026-12-1x-essay-grading/`:
  1. Admin sets the Essay grader connection and model (OpenRouter free
     model) if not set; the bank has at least one choice question and
     two essays (`literacy-seed.sh questions`).
  2. Student takes the test: answers the choice, writes one essay,
     leaves one blank (Q-2), submits; sees "submitted" without a score.
  3. Worker grades the written essay (one real call) and the blank one.
  4. Grader (teacher) opens the attempt: AI score and feedback, status
     AI graded; the score is final in the results list.
  5. Grader revises one essay with a reason; the total changes; the AI
     grade stays visible.
  6. Student sees the final score only; the API has no feedback.
  Accounts (only after your OK): `e2e-essay-admin`,
  `e2e-essay-grader`, `e2e-essay-student`; deleted after with the seeded
  questions, `left_over = 0`. Real LLM calls: 1 per run (free model).

## Order of work

1. Migration and model fields; schema tests.
2. `EssayGradingService` (prompt, validation per Q-1, blank per Q-2,
   save through `UpdateAnswer`) and the `grade_essay` handler, on WP-6's
   job helper; Go tests with a stub model.
3. `EssayQueuer` in `Submit`; wired in `main.go` for API and worker.
4. `essay_grading_check` scheduler job; tests.
5. `full-stack-check`; dev stack rebuilt; E2E after your OK; docs;
   `/log-work`.

## Docs to update

- Repo: root `CLAUDE.md` ("Known, deliberately deferred gaps": essays no
  longer stay Pending until WP-7), Go `CLAUDE.md` (the job and the
  scheduler job) and README, `tools/e2e/README.md` if the seed changes.
- Workspace: `docs/status.md` rows A-7..A-9, AS-6, P-1..P-5, SAVE,
  ARCH-Q; `docs/roadmap.md` WP-7 (done once merged); `docs/worklog.md`;
  `docs/schedule.md` E7; `docs/decisions.md` D-029 with the answers.

## As built (2026-12-15, not yet committed)

On branch `feat/icap-pipeline`, after WP-6 and WP-8 (they share
`queue`, `worker`, `scheduler` and `main.go`).

- Schema: revision `f3c9a2d8e4b1` (`ai_model`, `ai_queued_at`,
  `ai_error`, index `ix_literacy_answers_grading_queued`);
  `tests/test_essay_grading_job.py`. Schema `pytest` 47 pass (one fixture
  timeout on the first run, clean on rerun); `alembic check` clean.
- Go: `queue.GradeEssay` (`grade_essay:<answer>`, `critical`, 3 retries,
  2 min); `repository.EssayRepository` (saves through `UpdateAnswer`,
  which now writes the `ai_*` fields too); `service.EssayGradingService`
  and `EssayQueue`; `LiteracyTestService.SetEssayQueuer` (Submit queues
  after the commit; a queue error is logged, not returned);
  `scheduler.EssayGradingCheck` (`*/15`); `worker.EssayGrader`.
  `go vet` clean, `go test -race ./...` 1,714 pass.
- Tests: `TestGradeEssay` (17 cases), `TestParseEssayReply` (17),
  `TestEssayQueue`, `TestSubmitQueuesEssays`, `TestEssayGradingCheckJob`,
  `TestTestResponsePrivacy` (the student response has no `ai_*`,
  feedback, rubric or revision key), worker mux cases.
- Frontend: no change; the attempt page already shows the AI grade,
  feedback and status.
- Seen, not changed: the question goes to the model as text
  (`InstructionsText`); its literacy images are left out (the helper only
  names task images), tables and quotes become plain text.
- E2E: `evidence/2026-12-15-essay-grading/` (E2E 16/16, one real grading), spec
  `tools/e2e/specs/2026-12-15-essay-grading.js` (`RESUME=1` goes on
  from a submitted attempt): one real grading call (5/5 with feedback),
  the blank essay 0 with no call, final 24%, the revision to 33% with the
  AI grade kept, no AI field in the student's API.
