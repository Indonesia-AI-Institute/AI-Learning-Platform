"""Revision c8f3a1d7e5b2: the analytics events table (WP-11, D-040).
An event's ID counts once, the actor and the class may be empty, a user's
removal keeps their events, and downgrade drops the table."""

import uuid

import pytest
from helpers import command, run_sql
from sqlalchemy.exc import DBAPIError

PREV = "b6e2f9c4d8a1"
REV = "c8f3a1d7e5b2"


def _insert(db_url: str, event_id: str, user_id: str | None = None, **cols: str) -> None:
    user = f"'{user_id}'" if user_id else "NULL"
    extra_names = "".join(f", {k}" for k in cols)
    extra_values = "".join(f", {v}" for v in cols.values())
    run_sql(
        db_url,
        "INSERT INTO analytics_events (event_id, name, occurred_at, user_id, source"
        f"{extra_names}) VALUES ('{event_id}', 'user_logged_in', now(), {user}, 'api'"
        f"{extra_values}) ON CONFLICT (event_id) DO NOTHING",
    )


def test_defaults_and_empty_actor(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, REV)
    event = str(uuid.uuid4())
    _insert(db_url, event)
    assert run_sql(
        db_url,
        "SELECT user_id, role, class_id, task_id, session_id, properties, "
        "inserted_at IS NOT NULL FROM analytics_events",
    ) == [(None, None, None, None, None, {}, True)]


def test_event_id_counts_once(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, REV)
    event = str(uuid.uuid4())
    _insert(db_url, event)
    _insert(db_url, event)
    assert run_sql(db_url, "SELECT count(*) FROM analytics_events") == [(1,)]


@pytest.mark.parametrize("column", ["name", "occurred_at", "source"])
def test_required_columns(clean_db, alembic_cfg, db_url, column):
    command.upgrade(alembic_cfg, REV)
    values = {"name": "'user_logged_in'", "occurred_at": "now()", "source": "'api'"}
    values[column] = "NULL"
    with pytest.raises(DBAPIError):
        run_sql(
            db_url,
            "INSERT INTO analytics_events (event_id, name, occurred_at, source) VALUES "
            f"(gen_random_uuid(), {values['name']}, {values['occurred_at']}, {values['source']})",
        )


def test_user_removal_keeps_the_event(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, REV)
    user = str(uuid.uuid4())
    run_sql(
        db_url,
        "INSERT INTO users (id, full_name, email, hashed_password, role, is_deleted, status) "
        f"VALUES ('{user}', 'S', '{user}@x.id', 'h', 'STUDENT', false, 'ACTIVE')",
    )
    event = str(uuid.uuid4())
    _insert(
        db_url, event, user, class_id=f"'{uuid.uuid4()}'", properties="""'{"role": "student"}'"""
    )
    run_sql(db_url, f"DELETE FROM users WHERE id = '{user}'")
    assert run_sql(db_url, "SELECT user_id, properties->>'role' FROM analytics_events") == [
        (None, "student")
    ]


def test_downgrade_drops_the_table(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, REV)
    _insert(db_url, str(uuid.uuid4()))
    command.downgrade(alembic_cfg, PREV)
    assert run_sql(db_url, "SELECT to_regclass('public.analytics_events') IS NULL") == [(True,)]
    command.upgrade(alembic_cfg, REV)
