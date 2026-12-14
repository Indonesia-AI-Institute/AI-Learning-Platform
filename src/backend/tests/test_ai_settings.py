"""Revision d4a7e1b9c2f6: Admin Settings for AI (P-1..P-5, D-027).
Defaults and limits on the settings row, unique connection names, a
connection in use cannot be deleted, prompt versions, and downgrade."""

import uuid

import pytest
from helpers import command, run_sql
from sqlalchemy.exc import DBAPIError

PREV = "c8f2a6d4b1e9"
REV = "d4a7e1b9c2f6"


def _conn(cid: str, name: str) -> str:
    return (
        "INSERT INTO ai_connections (id, name, type, base_url) "
        f"VALUES ('{cid}', '{name}', 'openrouter', 'https://openrouter.ai/api/v1')"
    )


def test_settings_row_defaults(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, REV)
    row = run_sql(
        db_url,
        "SELECT chat_connection_id, chat_model, chat_temperature, chat_max_tokens, chat_multimodal "
        "FROM school_settings",
    )
    assert [tuple(map(str, r)) for r in row] == [("None", "None", "1.00", "1024", "True")]
    status = run_sql(
        db_url, _conn(str(uuid.uuid4()), "OpenRouter"), "SELECT status FROM ai_connections"
    )
    assert status == [("not_tested",)]


@pytest.mark.parametrize(
    "statement",
    [
        "UPDATE school_settings SET chat_temperature = 1.5",
        "UPDATE school_settings SET chat_temperature = -0.1",
        "UPDATE school_settings SET chat_max_tokens = 255",
        "UPDATE school_settings SET chat_max_tokens = 8193",
        "INSERT INTO ai_connections (id, name, type, base_url) VALUES (gen_random_uuid(), 'x', 'azure', 'https://a')",
        "INSERT INTO ai_connections (id, name, type, base_url, status) "
        "VALUES (gen_random_uuid(), 'x', 'openai', 'https://a', 'ok')",
        "INSERT INTO ai_prompts (id, kind, version, text) VALUES (gen_random_uuid(), 'chat', 1, 't')",
        "INSERT INTO ai_prompts (id, kind, version, text) VALUES (gen_random_uuid(), 'icap', 0, 't')",
        "INSERT INTO settings_audit (id, area, fields) VALUES (gen_random_uuid(), 'users', '{name}')",
    ],
)
def test_limits(clean_db, alembic_cfg, db_url, statement):
    command.upgrade(alembic_cfg, REV)
    with pytest.raises(DBAPIError):
        run_sql(db_url, statement)


def test_names_unique_ignoring_case(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, REV)
    run_sql(db_url, _conn(str(uuid.uuid4()), "OpenRouter"))
    with pytest.raises(DBAPIError):
        run_sql(db_url, _conn(str(uuid.uuid4()), "openrouter"))


def test_connection_in_use_cannot_be_deleted(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, REV)
    cid = str(uuid.uuid4())
    run_sql(
        db_url,
        _conn(cid, "OpenRouter"),
        f"UPDATE school_settings SET essay_connection_id = '{cid}'",
    )
    with pytest.raises(DBAPIError):
        run_sql(db_url, f"DELETE FROM ai_connections WHERE id = '{cid}'")
    run_sql(
        db_url,
        "UPDATE school_settings SET essay_connection_id = NULL",
        f"DELETE FROM ai_connections WHERE id = '{cid}'",
    )
    assert run_sql(db_url, "SELECT count(*) FROM ai_connections") == [(0,)]


def test_prompt_versions_unique_per_kind(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, REV)
    ins = (
        "INSERT INTO ai_prompts (id, kind, version, text) VALUES (gen_random_uuid(), '{}', {}, 't')"
    )
    run_sql(db_url, ins.format("icap", 1), ins.format("essay", 1), ins.format("icap", 2))
    with pytest.raises(DBAPIError):
        run_sql(db_url, ins.format("icap", 2))


def test_downgrade(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, REV)
    cid = str(uuid.uuid4())
    run_sql(
        db_url,
        _conn(cid, "OpenRouter"),
        f"UPDATE school_settings SET chat_connection_id = '{cid}', chat_model = 'm'",
        "INSERT INTO settings_audit (id, area, fields) VALUES (gen_random_uuid(), 'settings', '{chat_model}')",
    )
    command.downgrade(alembic_cfg, PREV)
    tables = run_sql(
        db_url,
        "SELECT to_regclass('public.ai_connections'), to_regclass('public.ai_prompts'), "
        "to_regclass('public.settings_audit')",
    )
    assert tables == [(None, None, None)]
    cols = run_sql(
        db_url,
        "SELECT count(*) FROM information_schema.columns "
        "WHERE table_name = 'school_settings' AND column_name LIKE 'chat_%'",
    )
    assert cols == [(0,)]
    assert run_sql(db_url, "SELECT require_literacy_test FROM school_settings") == [(True,)]
    command.upgrade(alembic_cfg, REV)
