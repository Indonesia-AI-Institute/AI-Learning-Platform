"""Revision b6e2f9c4d8a1: web search and fetch settings, the per-agent
switches and the sources of a tutor reply (WP-5b, D-035). Existing rows get
everything off and no sources; the limits hold; downgrade removes it all."""

import uuid

import pytest
from helpers import command, run_sql
from sqlalchemy.exc import DBAPIError

PREV = "a7d2c5e9b3f1"
REV = "b6e2f9c4d8a1"


def _seed(db_url: str) -> dict[str, str]:
    ids = {k: str(uuid.uuid4()) for k in ("student", "teacher", "agent", "cls", "task", "chat")}
    run_sql(
        db_url,
        "INSERT INTO school_settings (id) VALUES (1) ON CONFLICT DO NOTHING",
        "INSERT INTO users (id, full_name, email, hashed_password, role, is_deleted, status) VALUES "
        f"('{ids['student']}', 'S', '{ids['student']}@x.id', 'h', 'STUDENT', false, 'ACTIVE'), "
        f"('{ids['teacher']}', 'T', '{ids['teacher']}@x.id', 'h', 'TEACHER', false, 'ACTIVE')",
        "INSERT INTO tutor_agents (id, number, name, persona) "
        f"VALUES ('{ids['agent']}', 9301, 'A', 'p')",
        "INSERT INTO classes (id, number, name, owner_id, start_date, end_date) "
        f"VALUES ('{ids['cls']}', 9301, 'C', '{ids['teacher']}', '2026-12-01', '2026-12-31')",
        "INSERT INTO tasks (id, class_id, title, is_active, agent_id) "
        f"VALUES ('{ids['task']}', '{ids['cls']}', 'T', true, '{ids['agent']}')",
        "INSERT INTO chat_sessions (id, student_id, task_id, is_active) "
        f"VALUES ('{ids['chat']}', '{ids['student']}', '{ids['task']}', true)",
        "INSERT INTO chat_histories (id, session_id, user_id, role, content, message_index, "
        "status, input_tokens, output_tokens, latency_ms) "
        f"VALUES (gen_random_uuid(), '{ids['chat']}', '{ids['student']}', 'USER', 'Hi', 0, "
        "'COMPLETED', 0, 0, 0)",
    )
    return ids


def _columns(db_url: str, table: str) -> set[str]:
    rows = run_sql(
        db_url,
        f"SELECT column_name FROM information_schema.columns WHERE table_name = '{table}'",
    )
    return {r[0] for r in rows}


def test_defaults_on_existing_rows(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, PREV)
    ids = _seed(db_url)
    command.upgrade(alembic_cfg, REV)

    assert run_sql(
        db_url,
        "SELECT web_search_enabled, web_search_provider, web_search_results, web_search_safe, "
        "web_search_blocked, web_fetch_enabled, web_fetch_mode, web_fetch_reader, "
        "web_fetch_timeout, web_fetch_max_mb, web_fetch_robots, web_fetch_allowed, "
        "web_search_key_enc, web_fetch_key_enc FROM school_settings",
    ) == [(False, "tavily", 5, True, [], False, "direct", "jina", 15, 2, True, [], None, None)]
    assert run_sql(
        db_url, f"SELECT web_search, web_fetch FROM tutor_agents WHERE id = '{ids['agent']}'"
    ) == [(False, False)]
    assert run_sql(
        db_url, f"SELECT sources FROM chat_histories WHERE session_id = '{ids['chat']}'"
    ) == [(None,)]


@pytest.mark.parametrize(
    "statement",
    [
        "UPDATE school_settings SET web_search_provider = 'bing'",
        "UPDATE school_settings SET web_search_results = 0",
        "UPDATE school_settings SET web_search_results = 11",
        "UPDATE school_settings SET web_fetch_mode = 'proxy'",
        "UPDATE school_settings SET web_fetch_reader = 'scrapy'",
        "UPDATE school_settings SET web_fetch_timeout = 0",
        "UPDATE school_settings SET web_fetch_timeout = 31",
        "UPDATE school_settings SET web_fetch_max_mb = 0",
        "UPDATE school_settings SET web_fetch_max_mb = 6",
    ],
)
def test_limits(clean_db, alembic_cfg, db_url, statement):
    command.upgrade(alembic_cfg, REV)
    run_sql(db_url, "INSERT INTO school_settings (id) VALUES (1) ON CONFLICT DO NOTHING")
    with pytest.raises(DBAPIError):
        run_sql(db_url, statement)


def test_sources_round_trip_and_downgrade(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, PREV)
    ids = _seed(db_url)
    command.upgrade(alembic_cfg, REV)
    run_sql(
        db_url,
        "UPDATE chat_histories SET sources = "
        """'[{"kind": "fetch", "title": "Newton", "url": "https://example.org/n"}]'::jsonb """
        f"WHERE session_id = '{ids['chat']}'",
    )
    assert run_sql(
        db_url, f"SELECT sources->0->>'url' FROM chat_histories WHERE session_id = '{ids['chat']}'"
    ) == [("https://example.org/n",)]

    command.downgrade(alembic_cfg, PREV)
    assert not {c for c in _columns(db_url, "school_settings") if c.startswith("web_")}
    assert {"web_search", "web_fetch"}.isdisjoint(_columns(db_url, "tutor_agents"))
    assert "sources" not in _columns(db_url, "chat_histories")
    command.upgrade(alembic_cfg, REV)
