"""Helpers for the migration tests (imported as `helpers`: pytest puts
this folder on sys.path)."""

import asyncio

from sqlalchemy import text
from sqlalchemy.ext.asyncio import create_async_engine

from alembic import command  # noqa: F401  (re-exported for the tests)


def run_sql(db_url: str, *statements: str, params: dict | None = None):
    """Run statements in one transaction; return the rows of the last one."""

    async def go():
        engine = create_async_engine(db_url)
        try:
            async with engine.begin() as conn:
                rows = None
                for st in statements:
                    res = await conn.execute(text(st), params or {})
                    rows = res.fetchall() if res.returns_rows else None
                return rows
        finally:
            await engine.dispose()

    return asyncio.run(go())
