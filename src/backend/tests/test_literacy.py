"""Revision d7e3f1a95b20: the literacy test tables. One attempt per student
(A-9), answers go with their attempt, and a deleted question leaves past
answers intact (they hold a snapshot)."""

import uuid

import pytest
from helpers import command, run_sql
from sqlalchemy.exc import IntegrityError

REV = "d7e3f1a95b20"


def _user(uid: str, role: str) -> str:
    return (
        "INSERT INTO users (id, full_name, email, hashed_password, role, is_deleted, status) "
        f"VALUES ('{uid}', 'U {uid[:4]}', '{uid}@x.id', 'h', '{role}', false, 'ACTIVE')"
    )


def test_literacy_tables(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, REV)
    student, teacher = str(uuid.uuid4()), str(uuid.uuid4())
    question, attempt = str(uuid.uuid4()), str(uuid.uuid4())
    run_sql(
        db_url,
        _user(student, "STUDENT"),
        _user(teacher, "TEACHER"),
        f"INSERT INTO literacy_graders (user_id) VALUES ('{teacher}')",
        "INSERT INTO literacy_questions (id, type, prompt, rubric, max_score) "
        f"VALUES ('{question}', 'ESSAY', '<p>Why?</p>', 'Two reasons.', 5)",
        "INSERT INTO literacy_attempts (id, student_id, status, submitted_at) "
        f"VALUES ('{attempt}', '{student}', 'SUBMITTED', now())",
        "INSERT INTO literacy_answers (id, attempt_id, position, question_id, q_type, q_prompt, "
        "q_rubric, q_max_score, essay_text, grading_status) "
        f"VALUES ('{uuid.uuid4()}', '{attempt}', 1, '{question}', 'ESSAY', '<p>Why?</p>', "
        "'Two reasons.', 5, 'Because.', 'PENDING')",
    )
    assert run_sql(db_url, "SELECT number FROM literacy_questions") == [(1001,)]

    # A-9: a second attempt for the same student is refused.
    with pytest.raises(IntegrityError):
        run_sql(
            db_url,
            f"INSERT INTO literacy_attempts (id, student_id) VALUES ('{uuid.uuid4()}', '{student}')",
        )
    # Only the four PRD grading statuses.
    with pytest.raises(IntegrityError):
        run_sql(db_url, "UPDATE literacy_answers SET grading_status = 'REVIEWED'")

    # Deleting the question keeps the answer and its snapshot.
    run_sql(db_url, f"DELETE FROM literacy_questions WHERE id = '{question}'")
    assert run_sql(db_url, "SELECT question_id, q_prompt FROM literacy_answers") == [
        (None, "<p>Why?</p>")
    ]
    # Answers go with their attempt.
    run_sql(db_url, f"DELETE FROM literacy_attempts WHERE id = '{attempt}'")
    assert run_sql(db_url, "SELECT count(*) FROM literacy_answers") == [(0,)]

    command.downgrade(alembic_cfg, "c4a9e2d17f58")
    assert run_sql(db_url, "SELECT to_regclass('public.literacy_attempts')") == [(None,)]
