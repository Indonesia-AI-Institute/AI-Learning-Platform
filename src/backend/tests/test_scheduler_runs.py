"""Revision e5b8c2d94f17: the scheduler's run log (SC-4)."""

import uuid

import pytest
from helpers import command, run_sql
from sqlalchemy.exc import IntegrityError

REV = "e5b8c2d94f17"


def test_scheduler_runs(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, REV)
    run_sql(
        db_url,
        "INSERT INTO scheduler_runs (id, job_name, started_at, status) "
        f"VALUES ('{uuid.uuid4()}', 'ended_task_check', now(), 'running')",
    )
    row = run_sql(db_url, "SELECT items_found, items_enqueued, finished_at FROM scheduler_runs")
    assert row == [(0, 0, None)]
    # Only the four run statuses.
    with pytest.raises(IntegrityError):
        run_sql(db_url, "UPDATE scheduler_runs SET status = 'done'")

    command.downgrade(alembic_cfg, "d7e3f1a95b20")
    assert run_sql(db_url, "SELECT to_regclass('public.scheduler_runs')") == [(None,)]
