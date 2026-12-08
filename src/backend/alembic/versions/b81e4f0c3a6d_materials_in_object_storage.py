"""Class materials move to object storage (MinIO, decision D-010).

The file bytes leave Postgres: `class_materials.content` (bytea) is
replaced by `object_key`, the object's key in the storage bucket, and
`content_type`, sent back on download.

`class_materials` was added by 5d2c7a91e4b3 and was never released, so no
database is expected to hold rows. This revision refuses to run, in
either direction, when the table has rows: their bytes cannot be moved
between Postgres and the bucket from here, and dropping them silently
would lose files.

Revision ID: b81e4f0c3a6d
Revises: 5d2c7a91e4b3
Create Date: 2026-12-08 16:00:00.000000

"""

from typing import Sequence, Union

import sqlalchemy as sa

from alembic import op

# revision identifiers, used by Alembic.
revision: str = "b81e4f0c3a6d"
down_revision: Union[str, Sequence[str], None] = "5d2c7a91e4b3"
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None


def _refuse_if_rows(direction: str) -> None:
    rows = op.get_bind().execute(sa.text("SELECT count(*) FROM class_materials")).scalar()
    if rows:
        raise RuntimeError(
            f"class_materials has {rows} row(s); {direction} would lose their files. "
            "Move them by hand first (see revision b81e4f0c3a6d)."
        )


def upgrade() -> None:
    _refuse_if_rows("upgrade")
    op.add_column("class_materials", sa.Column("object_key", sa.String(255), nullable=False))
    op.add_column("class_materials", sa.Column("content_type", sa.String(100), nullable=False))
    op.drop_column("class_materials", "content")


def downgrade() -> None:
    _refuse_if_rows("downgrade")
    op.add_column("class_materials", sa.Column("content", sa.LargeBinary(), nullable=False))
    op.drop_column("class_materials", "content_type")
    op.drop_column("class_materials", "object_key")
