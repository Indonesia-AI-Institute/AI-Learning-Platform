"""Revision b81e4f0c3a6d: class materials move to object storage (D-010).

It must refuse, both ways, while class_materials holds rows: their bytes
cannot move between Postgres and the bucket inside a migration.
"""

import uuid

import pytest
from helpers import command, run_sql
from test_class_centric import ID, PREV, SEED
from test_class_centric import REV as CLASS_CENTRIC

REV = "b81e4f0c3a6d"


def _columns(db_url: str) -> set[str]:
    rows = run_sql(
        db_url,
        "SELECT column_name FROM information_schema.columns WHERE table_name = 'class_materials'",
    )
    return {r[0] for r in rows}


def test_refuses_while_materials_exist_then_moves_the_columns(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, PREV)
    run_sql(db_url, *SEED)
    command.upgrade(alembic_cfg, CLASS_CENTRIC)
    assert run_sql(db_url, "SELECT count(*) FROM class_materials")[0][0] > 0

    with pytest.raises(RuntimeError, match="would lose their files"):
        command.upgrade(alembic_cfg, REV)
    assert "content" in _columns(db_url)

    run_sql(db_url, "DELETE FROM class_materials")
    command.upgrade(alembic_cfg, REV)
    cols = _columns(db_url)
    assert {"object_key", "content_type"} <= cols and "content" not in cols

    run_sql(
        db_url,
        "INSERT INTO class_materials (id, class_id, file_name, file_type, size_bytes, object_key, "
        "content_type, created_at, updated_at) VALUES "
        f"('{uuid.uuid4()}', '{ID['K1']}', 'a.pdf', 'pdf', 3, 'materials/x/y', 'application/pdf', now(), now())",
    )
    with pytest.raises(RuntimeError, match="would lose their files"):
        command.downgrade(alembic_cfg, CLASS_CENTRIC)

    run_sql(db_url, "DELETE FROM class_materials")
    command.downgrade(alembic_cfg, CLASS_CENTRIC)
    cols = _columns(db_url)
    assert "content" in cols and "object_key" not in cols
