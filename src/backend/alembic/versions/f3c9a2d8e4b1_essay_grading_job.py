"""AI essay grading job fields (PRD p.16-17 AI essay grading, flow 8 and 9;
WP-7, D-029).

- `literacy_answers` gains `ai_model` (the model that graded it, beside
  `ai_prompt_version`), `ai_queued_at` (when the grade_essay job was
  queued, so the essay_grading_check sweep can queue stuck ones again)
  and `ai_error` (a code such as `no_model` or `invalid_output`, never
  message text).
- Index `(grading_status, ai_queued_at)` for the sweep.

Nullable columns only, no data moves. Downgrade drops them.

Revision ID: f3c9a2d8e4b1
Revises: e5b8c3d1f7a2
Create Date: 2026-12-15 16:00:00.000000

"""

from typing import Sequence, Union

import sqlalchemy as sa

from alembic import op

# revision identifiers, used by Alembic.
revision: str = "f3c9a2d8e4b1"
down_revision: Union[str, Sequence[str], None] = "e5b8c3d1f7a2"
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None


def upgrade() -> None:
    op.add_column("literacy_answers", sa.Column("ai_model", sa.String(200), nullable=True))
    op.add_column(
        "literacy_answers", sa.Column("ai_queued_at", sa.DateTime(timezone=True), nullable=True)
    )
    op.add_column("literacy_answers", sa.Column("ai_error", sa.String(40), nullable=True))
    op.create_index(
        "ix_literacy_answers_grading_queued",
        "literacy_answers",
        ["grading_status", "ai_queued_at"],
    )


def downgrade() -> None:
    op.drop_index("ix_literacy_answers_grading_queued", table_name="literacy_answers")
    for name in ("ai_error", "ai_queued_at", "ai_model"):
        op.drop_column("literacy_answers", name)
