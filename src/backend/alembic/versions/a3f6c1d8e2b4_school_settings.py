"""School settings (PRD p.30, P-0; WP-7, D-019, D-020 Q-1).

- `school_settings`: one row (`id = 1`), with `require_literacy_test`
  (default on, as P-0 says). The revision inserts the row, so the API can
  always read it.

A new table only, no data moves. Downgrade drops it.

Revision ID: a3f6c1d8e2b4
Revises: e5b8c2d94f17
Create Date: 2026-12-11 10:00:00.000000

"""

from typing import Sequence, Union

import sqlalchemy as sa
from sqlalchemy.dialects import postgresql

from alembic import op

# revision identifiers, used by Alembic.
revision: str = "a3f6c1d8e2b4"
down_revision: Union[str, Sequence[str], None] = "e5b8c2d94f17"
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None


def upgrade() -> None:
    op.create_table(
        "school_settings",
        sa.Column("id", sa.SmallInteger(), server_default="1", autoincrement=False, nullable=False),
        sa.Column("require_literacy_test", sa.Boolean(), server_default=sa.true(), nullable=False),
        sa.Column("updated_by", postgresql.UUID(as_uuid=True), nullable=True),
        sa.Column(
            "created_at",
            sa.DateTime(timezone=True),
            server_default=sa.text("now()"),
            nullable=False,
        ),
        sa.Column(
            "updated_at",
            sa.DateTime(timezone=True),
            server_default=sa.text("now()"),
            nullable=False,
        ),
        sa.CheckConstraint("id = 1", name="ck_school_settings_single_row"),
        sa.ForeignKeyConstraint(
            ["updated_by"],
            ["users.id"],
            name="school_settings_updated_by_fkey",
            ondelete="SET NULL",
        ),
        sa.PrimaryKeyConstraint("id"),
    )
    op.execute("INSERT INTO school_settings (id) VALUES (1)")


def downgrade() -> None:
    op.drop_table("school_settings")
