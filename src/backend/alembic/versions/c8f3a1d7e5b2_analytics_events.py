"""Analytics events (PRD p.35–38, EVT, METRICS; WP-11, D-040).

- `analytics_events`: one row per event, written by a worker from the
  low-priority Redis queue. `event_id` is the producer's UUID (the primary
  key, so a retried task never counts twice); `occurred_at` is the time of
  the action; `user_id`, `role`, `class_id`, `task_id` and `session_id`
  may be empty; `source` is api, worker or scheduler; `properties` holds
  the event's own fields and never message text, answers or passwords.
  `class_id` and `task_id` have no foreign key, so a deleted class or task
  keeps its events; `user_id` does (users are never hard deleted).

A new table only, no data moves. Downgrade drops it.

Revision ID: c8f3a1d7e5b2
Revises: b6e2f9c4d8a1
Create Date: 2026-12-18 10:00:00.000000

"""

from typing import Sequence, Union

import sqlalchemy as sa
from sqlalchemy.dialects import postgresql

from alembic import op

# revision identifiers, used by Alembic.
revision: str = "c8f3a1d7e5b2"
down_revision: Union[str, Sequence[str], None] = "b6e2f9c4d8a1"
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None


def upgrade() -> None:
    op.create_table(
        "analytics_events",
        sa.Column("event_id", sa.UUID(), nullable=False),
        sa.Column("name", sa.String(length=64), nullable=False),
        sa.Column("occurred_at", sa.DateTime(timezone=True), nullable=False),
        sa.Column("user_id", sa.UUID(), nullable=True),
        sa.Column("role", sa.String(length=16), nullable=True),
        sa.Column("class_id", sa.UUID(), nullable=True),
        sa.Column("task_id", sa.UUID(), nullable=True),
        sa.Column("session_id", sa.UUID(), nullable=True),
        sa.Column("source", sa.String(length=16), nullable=False),
        sa.Column(
            "properties",
            postgresql.JSONB(astext_type=sa.Text()),
            server_default=sa.text("'{}'::jsonb"),
            nullable=False,
        ),
        sa.Column(
            "inserted_at",
            sa.DateTime(timezone=True),
            server_default=sa.text("now()"),
            nullable=False,
        ),
        sa.ForeignKeyConstraint(["user_id"], ["users.id"], ondelete="SET NULL"),
        sa.PrimaryKeyConstraint("event_id"),
    )
    op.create_index(
        "ix_analytics_events_name_occurred", "analytics_events", ["name", "occurred_at"]
    )
    op.create_index(
        "ix_analytics_events_class_occurred", "analytics_events", ["class_id", "occurred_at"]
    )
    op.create_index(
        "ix_analytics_events_user_occurred", "analytics_events", ["user_id", "occurred_at"]
    )


def downgrade() -> None:
    op.drop_index("ix_analytics_events_user_occurred", table_name="analytics_events")
    op.drop_index("ix_analytics_events_class_occurred", table_name="analytics_events")
    op.drop_index("ix_analytics_events_name_occurred", table_name="analytics_events")
    op.drop_table("analytics_events")
