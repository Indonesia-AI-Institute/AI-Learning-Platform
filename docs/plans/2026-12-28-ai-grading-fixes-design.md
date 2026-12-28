# WP-18: ICAP and essay grading job fixes — design and plan

**Date:** 2026-12-28
**Status:** built 2026-12-28, in review (asked by the user 2026-12-28: "perbaiki 3 bug sisanya")
**WP:** WP-18 (`/Users/Project/IAII/docs/roadmap.md`)
**Sources:**
- PRD pages: p.17 (AI essay grading), p.27–29 (classification job, ended-task check)
- Decisions: D-016, D-028 Q-3, D-029

## PRD trace

| PRD ID | Rule | Bug found in the review of 28 Dec | Fix | Decision |
|---|---|---|---|---|
| JOB | A Failed chat is queued again at most 3 times | `ai_requeues` grows on every attempt of a job, so one re-queue (4 attempts) uses up the limit | Count a re-queue on the job's first attempt only | D-028 Q-3 |
| ARCH-Q, SC-6, E-6 | One job per item; stuck items are queued again after 1 hour | A job whose last attempt times out, crashes or cannot reach the database is archived by Asynq, and its ID blocks every later enqueue for up to 90 days; the item stays Pending | 1. `queue.Client.Enqueue` replaces an archived task with the same ID. 2. The AI call stops 15 s before the job's timeout, so the outcome can still be saved. 3. `grade_essay` timeout 2 → 5 min, because one call may take 3 × `DEFAULT_TIMEOUT` (180 s) | D-016, D-029 |
| A-8, p.17 Input | The grader gets the question | Question images vanish (caption and alt text too), tables run together (`Jan10Feb20`) or vanish inside CKEditor's figure, and quote paragraphs are glued | `QuestionText`: images as `[Image n: caption (alt text)]`, one line per table row with ` \| ` between cells, quote paragraphs apart | D-029 plan ("images as [Image n: caption]") |

**Out of scope here:**
- Claude connections for the two jobs (`max_tokens` is not sent): not
  implemented yet, by the user's word on 28 Dec.
- Sending the question's pictures themselves to the grader: it needs an
  "Accepts images" switch for the essay model, a product decision.
- Prompt injection, temperature and measuring accuracy (review notes).

## Data, API, Frontend

No migration, no route and no screen changes. `InstructionsText` (the
tutor's text) gives the same output as before for task instructions.

## Tests

- **Go (table-driven):** `TestICAPRequeueCount`, `TestJobsSaveBeforeTimeout`,
  `TestEnqueueOverArchived`, `TestEnqueuedTask` (both AI jobs),
  `TestQuestionText`, and a question case in `TestGradeEssay`.
- **E2E:** none planned; it needs Docker, temporary accounts and real LLM
  calls (ask first).

## Docs to update

- Go README (queue rules, re-runs, grading job) and Go `CLAUDE.md` rule 12.
- Workspace: `status.md` (JOB, ARCH-Q, A-7..A-9), `roadmap.md`, `schedule.md`, `worklog.md`.
