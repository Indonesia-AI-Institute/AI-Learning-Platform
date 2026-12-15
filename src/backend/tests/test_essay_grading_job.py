"""Revision f3c9a2d8e4b1: the grade_essay job's fields on literacy_answers
(WP-7, D-029). Existing answers keep their grades and get empty job
fields; downgrade removes the columns and the index."""

import uuid

from helpers import command, run_sql

PREV = "e5b8c3d1f7a2"
REV = "f3c9a2d8e4b1"


def _seed(db_url: str) -> str:
    student, attempt, answer = (str(uuid.uuid4()) for _ in range(3))
    run_sql(
        db_url,
        "INSERT INTO users (id, full_name, email, hashed_password, role, is_deleted, status) "
        f"VALUES ('{student}', 'S', '{student}@x.id', 'h', 'STUDENT', false, 'ACTIVE')",
        "INSERT INTO literacy_attempts (id, student_id, status, submitted_at) "
        f"VALUES ('{attempt}', '{student}', 'SUBMITTED', now())",
        "INSERT INTO literacy_answers (id, attempt_id, position, q_type, q_prompt, q_max_score, "
        "essay_text, grading_status, ai_score, ai_feedback, ai_prompt_version) "
        f"VALUES ('{answer}', '{attempt}', 1, 'ESSAY', '<p>Why?</p>', 5, 'Because.', "
        "'AI_GRADED', 4, 'Good.', 2)",
    )
    return answer


def _columns(db_url: str) -> set[str]:
    rows = run_sql(
        db_url,
        "SELECT column_name FROM information_schema.columns WHERE table_name = 'literacy_answers'",
    )
    return {r[0] for r in rows}


def _index(db_url: str) -> list:
    return run_sql(
        db_url,
        "SELECT indexname FROM pg_indexes WHERE indexname = 'ix_literacy_answers_grading_queued'",
    )


def test_job_fields_round_trip(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, PREV)
    answer = _seed(db_url)
    command.upgrade(alembic_cfg, REV)

    # The grade stays; the job fields start empty.
    assert run_sql(
        db_url,
        "SELECT grading_status, ai_score, ai_prompt_version, ai_model, ai_queued_at, ai_error "
        f"FROM literacy_answers WHERE id = '{answer}'",
    ) == [("AI_GRADED", 4, 2, None, None, None)]
    assert _index(db_url) == [("ix_literacy_answers_grading_queued",)]
    run_sql(
        db_url,
        "UPDATE literacy_answers SET ai_model = 'm', ai_queued_at = now(), "
        f"ai_error = 'invalid_output' WHERE id = '{answer}'",
    )

    command.downgrade(alembic_cfg, PREV)
    assert not {"ai_model", "ai_queued_at", "ai_error"} & _columns(db_url)
    assert _index(db_url) == []
    assert run_sql(db_url, f"SELECT ai_score FROM literacy_answers WHERE id = '{answer}'") == [(4,)]

    command.upgrade(alembic_cfg, REV)
    assert {"ai_model", "ai_queued_at", "ai_error"} <= _columns(db_url)
