"""Scheduler runs (PRD p.27, SC-4; WP-4, D-016).

- `scheduler_runs`: one row per scheduled job run, with what it found and
  enqueued, its status and any error. The scheduler service writes it.

A new table only, no data moves. Downgrade drops it.

Revision ID: e5b8c2d94f17
Revises: d7e3f1a95b20
Create Date: 2026-12-09 14:00:00.000000

"""

from typing import Sequence, Union

import sqlalchemy as sa
from sqlalchemy.dialects import postgresql

from alembic import op

# revision identifiers, used by Alembic.
revision: str = "e5b8c2d94f17"
down_revision: Union[str, Sequence[str], None] = "d7e3f1a95b20"
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None


def upgrade() -> None:
    op.create_table(
        "scheduler_runs",
        sa.Column("id", postgresql.UUID(as_uuid=True), nullable=False),
        sa.Column("job_name", sa.String(length=64), nullable=False),
        sa.Column("started_at", sa.DateTime(timezone=True), nullable=False),
        sa.Column("finished_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("items_found", sa.Integer(), server_default=sa.text("0"), nullable=False),
        sa.Column("items_enqueued", sa.Integer(), server_default=sa.text("0"), nullable=False),
        sa.Column("status", sa.String(length=16), nullable=False),
        sa.Column("error", sa.Text(), nullable=True),
        sa.CheckConstraint(
            "status IN ('running', 'succeeded', 'failed', 'paused')",
            name="ck_scheduler_runs_status",
        ),
        sa.PrimaryKeyConstraint("id"),
    )
    op.create_index(
        "ix_scheduler_runs_job_started",
        "scheduler_runs",
        ["job_name", sa.text("started_at DESC")],
    )


def downgrade() -> None:
    op.drop_index("ix_scheduler_runs_job_started", table_name="scheduler_runs")
    op.drop_table("scheduler_runs")
