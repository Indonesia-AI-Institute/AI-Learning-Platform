"""Revision c8f2a6d4b1e9: the literacy question editor (A-7, D-026).
Existing questions get a title from their text; images attach to a
question and stay when it is deleted."""

import uuid

import pytest
from helpers import command, run_sql

PREV = "b6d4e9f0a1c3"
REV = "c8f2a6d4b1e9"


def _q(qid: str, prompt: str) -> str:
    return (
        "INSERT INTO literacy_questions (id, type, prompt, rubric, max_score) "
        f"VALUES ('{qid}', 'ESSAY', '{prompt}', 'r', 5)"
    )


@pytest.mark.parametrize(
    "prompt, want",
    [
        ("<p>Explain  how <strong>rivers</strong>\n flow.</p>", "Explain how rivers flow."),
        ("<p>Tom &amp; Sari&#39;s &lt;plan&gt;</p>", "Tom & Sari's <plan>"),
        ('<figure><img src="/literacy-images/x" alt="a"></figure>', "Question 1001"),
        ("<p>" + "a" * 200 + "</p>", "a" * 120),
    ],
)
def test_title_backfill(clean_db, alembic_cfg, db_url, prompt, want):
    command.upgrade(alembic_cfg, PREV)
    run_sql(db_url, _q(str(uuid.uuid4()), prompt.replace("'", "''")))
    command.upgrade(alembic_cfg, REV)
    assert run_sql(db_url, "SELECT title FROM literacy_questions") == [(want,)]


def test_images_and_downgrade(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, REV)
    qid, img = str(uuid.uuid4()), str(uuid.uuid4())
    run_sql(
        db_url,
        "INSERT INTO literacy_questions (id, title, type, prompt, rubric, max_score) "
        f"VALUES ('{qid}', 'Rivers', 'ESSAY', '<p>Why?</p>', 'r', 5)",
        "INSERT INTO literacy_images (id, question_id, object_key, content_type, size_bytes) "
        f"VALUES ('{img}', '{qid}', 'literacy-images/{img}', 'image/png', 10)",
    )
    # Questions are soft deleted; a hard delete still leaves the image.
    run_sql(db_url, f"DELETE FROM literacy_questions WHERE id = '{qid}'")
    assert run_sql(db_url, "SELECT question_id FROM literacy_images") == [(None,)]

    command.downgrade(alembic_cfg, PREV)
    assert run_sql(db_url, "SELECT to_regclass('public.literacy_images')") == [(None,)]
    cols = run_sql(
        db_url,
        "SELECT column_name FROM information_schema.columns "
        "WHERE table_name = 'literacy_questions' AND column_name = 'title'",
    )
    assert cols == []
    command.upgrade(alembic_cfg, REV)
