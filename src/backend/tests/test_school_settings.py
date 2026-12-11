"""Revision a3f6c1d8e2b4: the school's settings row (P-0, D-020 Q-1)."""

import pytest
from helpers import command, run_sql
from sqlalchemy.exc import IntegrityError

REV = "a3f6c1d8e2b4"


def test_school_settings(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, REV)
    # One row, the gate on by default (P-0).
    rows = run_sql(db_url, "SELECT id, require_literacy_test, updated_by FROM school_settings")
    assert rows == [(1, True, None)]
    # Never a second row.
    with pytest.raises(IntegrityError):
        run_sql(db_url, "INSERT INTO school_settings (id) VALUES (2)")

    command.downgrade(alembic_cfg, "e5b8c2d94f17")
    assert run_sql(db_url, "SELECT to_regclass('public.school_settings')") == [(None,)]
    command.upgrade(alembic_cfg, REV)
    assert run_sql(db_url, "SELECT count(*) FROM school_settings") == [(1,)]
