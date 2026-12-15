"""Revision e5b8c3d1f7a2: the ICAP record per chat and the revision history
(PRD p.28-29, WP-6, D-028). Existing chats start Pending, the effective
level is the teacher's when set, the levels and the reason length are
enforced, and downgrade removes it all."""

import uuid

import pytest
from helpers import command, run_sql
from sqlalchemy.exc import DBAPIError

PREV = "d4a7e1b9c2f6"
REV = "e5b8c3d1f7a2"

U = {k: str(uuid.uuid4()) for k in ("student", "teacher", "admin")}
ID = {k: str(uuid.uuid4()) for k in ("agent", "class", "task", "chat")}


def _user(uid: str, role: str) -> str:
    return (
        "INSERT INTO users (id, full_name, email, hashed_password, role, is_deleted, status) "
        f"VALUES ('{uid}', 'U {uid[:4]}', '{uid}@x.id', 'h', '{role}', false, 'ACTIVE')"
    )


def _seed(db_url: str) -> None:
    run_sql(
        db_url,
        _user(U["student"], "STUDENT"),
        _user(U["teacher"], "TEACHER"),
        _user(U["admin"], "ADMIN"),
        "INSERT INTO tutor_agents (id, number, name, persona) "
        f"VALUES ('{ID['agent']}', 9101, 'A', 'p')",
        "INSERT INTO classes (id, number, name, owner_id, start_date, end_date) "
        f"VALUES ('{ID['class']}', 9101, 'C', '{U['teacher']}', '2026-12-01', '2026-12-31')",
        "INSERT INTO tasks (id, class_id, title, is_active, agent_id) "
        f"VALUES ('{ID['task']}', '{ID['class']}', 'T', true, '{ID['agent']}')",
        "INSERT INTO chat_sessions (id, student_id, task_id, is_active) "
        f"VALUES ('{ID['chat']}', '{U['student']}', '{ID['task']}', true)",
    )


def _chat(db_url: str, cols: str):
    return run_sql(db_url, f"SELECT {cols} FROM chat_sessions WHERE id = '{ID['chat']}'")[0]


def test_existing_chats_start_pending(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, PREV)
    _seed(db_url)
    command.upgrade(alembic_cfg, REV)
    assert _chat(db_url, "ai_status, ai_level, effective_level, ai_requeues") == (
        "pending",
        None,
        None,
        0,
    )


@pytest.mark.parametrize(
    "ai, teacher, want",
    [
        ("NULL", "NULL", None),
        ("'active'", "NULL", "active"),
        ("'active'", "'interactive'", "interactive"),
        ("NULL", "'passive'", "passive"),
    ],
)
def test_effective_level(clean_db, alembic_cfg, db_url, ai, teacher, want):
    command.upgrade(alembic_cfg, REV)
    _seed(db_url)
    reason = "NULL" if teacher == "NULL" else "'ten chars at least'"
    run_sql(
        db_url,
        f"UPDATE chat_sessions SET ai_level = {ai}, teacher_level = {teacher}, "
        f"teacher_reason = {reason} WHERE id = '{ID['chat']}'",
    )
    assert _chat(db_url, "effective_level") == (want,)


@pytest.mark.parametrize(
    "statement",
    [
        "UPDATE chat_sessions SET ai_status = 'done'",
        "UPDATE chat_sessions SET ai_level = 'Interactive'",
        "UPDATE chat_sessions SET teacher_level = 'other', teacher_reason = 'ten chars at least'",
        "UPDATE chat_sessions SET teacher_level = 'active', teacher_reason = 'too short'",
        "UPDATE chat_sessions SET teacher_level = 'active', teacher_reason = repeat('x', 501)",
        "UPDATE chat_sessions SET teacher_level = 'active'",
        "UPDATE chat_sessions SET effective_level = 'active'",
        "INSERT INTO chat_classification_revisions (id, chat_id, level, reason) "
        f"VALUES (gen_random_uuid(), '{ID['chat']}', 'active', 'short')",
        "INSERT INTO chat_classification_revisions (id, chat_id, level, reason) "
        f"VALUES (gen_random_uuid(), '{ID['chat']}', 'none', 'ten chars at least')",
    ],
)
def test_limits(clean_db, alembic_cfg, db_url, statement):
    command.upgrade(alembic_cfg, REV)
    _seed(db_url)
    with pytest.raises(DBAPIError):
        run_sql(db_url, statement)


def test_revisions_follow_the_chat_and_keep_after_the_reviser_goes(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, REV)
    _seed(db_url)
    run_sql(
        db_url,
        "INSERT INTO chat_classification_revisions (id, chat_id, level, reason, revised_by) "
        f"VALUES (gen_random_uuid(), '{ID['chat']}', 'active', 'ten chars at least', "
        f"'{U['admin']}')",
        f"UPDATE chat_sessions SET teacher_level = 'active', teacher_reason = 'ten chars at least', "
        f"revised_by = '{U['admin']}' WHERE id = '{ID['chat']}'",
        f"DELETE FROM users WHERE id = '{U['admin']}'",
    )
    assert run_sql(db_url, "SELECT revised_by FROM chat_classification_revisions") == [(None,)]
    assert _chat(db_url, "revised_by, teacher_level") == (None, "active")
    run_sql(db_url, f"DELETE FROM chat_sessions WHERE id = '{ID['chat']}'")
    assert run_sql(db_url, "SELECT count(*) FROM chat_classification_revisions") == [(0,)]


def test_downgrade(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, REV)
    _seed(db_url)
    command.downgrade(alembic_cfg, PREV)
    cols = run_sql(
        db_url,
        "SELECT column_name FROM information_schema.columns "
        "WHERE table_name = 'chat_sessions' AND (column_name LIKE 'ai_%' "
        "OR column_name LIKE 'teacher_%' OR column_name IN ('effective_level', 'revised_by'))",
    )
    assert cols == []
    assert run_sql(db_url, "SELECT to_regclass('chat_classification_revisions')") == [(None,)]
    command.upgrade(alembic_cfg, REV)
