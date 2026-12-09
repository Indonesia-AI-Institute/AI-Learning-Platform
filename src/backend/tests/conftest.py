"""Shared fixtures for the migration tests.

These tests drop and recreate the whole schema, so they refuse to run
unless the database name in DATABASE_URL contains "test".
"""

from pathlib import Path

import pytest
from backend.core.config import settings
from helpers import run_sql
from sqlalchemy.engine import make_url

from alembic.config import Config

INI = Path(__file__).resolve().parents[1] / "alembic.ini"


@pytest.fixture(scope="session")
def db_url() -> str:
    url = make_url(settings.DATABASE_URL)
    if "test" not in (url.database or ""):
        pytest.exit(
            f"Refusing to run: database {url.database!r} is not a test database "
            "(its name must contain 'test'). These tests drop every table.",
            returncode=2,
        )
    return settings.DATABASE_URL


@pytest.fixture()
def alembic_cfg(db_url) -> Config:
    cfg = Config(str(INI))
    cfg.set_main_option("script_location", str(INI.parent / "alembic"))
    return cfg


@pytest.fixture()
def clean_db(db_url, alembic_cfg):
    """An empty database: everything dropped, alembic_version included."""
    run_sql(
        db_url,
        "DROP SCHEMA public CASCADE",
        "CREATE SCHEMA public",
    )
    yield
    run_sql(db_url, "DROP SCHEMA public CASCADE", "CREATE SCHEMA public")

