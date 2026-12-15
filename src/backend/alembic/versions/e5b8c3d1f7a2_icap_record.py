"""ICAP record per chat and the teacher revision history (PRD p.28-29,
I-1..I-10, JOB, REC, REV; WP-6, D-003, D-028).

- `chat_sessions` gains the AI result (`ai_status` pending/ready/failed,
  default pending; `ai_level`, `ai_reason`, `ai_model`,
  `ai_prompt_version`, `ai_at`), what the job needs to run it again only
  when the chat changed (`ai_source_hash`) and to re-queue stuck or failed
  chats (`ai_queued_at`, `ai_failed_at`, `ai_requeues`, `ai_error`: a code,
  never message text), the teacher's revision (`teacher_level`,
  `teacher_reason`, `revised_by`, `revised_at`) and `effective_level`, a
  stored generated column: the teacher's level when set, else the AI's.
- New table `chat_classification_revisions`: every save of a revision.

Existing chats start Pending; the ended-task check queues the completed
ones. Nullable or defaulted columns and a new table only, no data moves.
Downgrade drops them.

Revision ID: e5b8c3d1f7a2
Revises: d4a7e1b9c2f6
Create Date: 2026-12-15 10:00:00.000000

"""

from typing import Sequence, Union

import sqlalchemy as sa
from sqlalchemy.dialects import postgresql

from alembic import op

# revision identifiers, used by Alembic.
revision: str = "e5b8c3d1f7a2"
down_revision: Union[str, Sequence[str], None] = "d4a7e1b9c2f6"
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None

_LEVELS = "('interactive', 'constructive', 'active', 'passive')"


def upgrade() -> None:
    cols = [
        sa.Column("ai_status", sa.String(length=10), server_default="pending", nullable=False),
        sa.Column("ai_level", sa.String(length=12), nullable=True),
        sa.Column("ai_reason", sa.Text(), nullable=True),
        sa.Column("ai_model", sa.String(length=200), nullable=True),
        sa.Column("ai_prompt_version", sa.Integer(), nullable=True),
        sa.Column("ai_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("ai_source_hash", sa.String(length=64), nullable=True),
        sa.Column("ai_queued_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("ai_failed_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("ai_requeues", sa.Integer(), server_default="0", nullable=False),
        sa.Column("ai_error", sa.String(length=40), nullable=True),
        sa.Column("teacher_level", sa.String(length=12), nullable=True),
        sa.Column("teacher_reason", sa.Text(), nullable=True),
        sa.Column("revised_by", postgresql.UUID(as_uuid=True), nullable=True),
        sa.Column("revised_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column(
            "effective_level",
            sa.String(length=12),
            sa.Computed("coalesce(teacher_level, ai_level)", persisted=True),
            nullable=True,
        ),
    ]
    for c in cols:
        op.add_column("chat_sessions", c)
    op.create_foreign_key(
        "chat_sessions_revised_by_fkey",
        "chat_sessions",
        "users",
        ["revised_by"],
        ["id"],
        ondelete="SET NULL",
    )
    op.create_check_constraint(
        "ck_chat_sessions_ai_status", "chat_sessions", "ai_status IN ('pending', 'ready', 'failed')"
    )
    op.create_check_constraint(
        "ck_chat_sessions_ai_level", "chat_sessions", f"ai_level IN {_LEVELS}"
    )
    op.create_check_constraint(
        "ck_chat_sessions_teacher_level", "chat_sessions", f"teacher_level IN {_LEVELS}"
    )
    op.create_check_constraint(
        "ck_chat_sessions_teacher_reason",
        "chat_sessions",
        "char_length(teacher_reason) BETWEEN 10 AND 500",
    )
    op.create_check_constraint(
        "ck_chat_sessions_revision",
        "chat_sessions",
        "(teacher_level IS NULL) = (teacher_reason IS NULL)",
    )
    op.create_index(
        "ix_chat_sessions_ai_status_queued", "chat_sessions", ["ai_status", "ai_queued_at"]
    )

    op.create_table(
        "chat_classification_revisions",
        sa.Column("chat_id", postgresql.UUID(as_uuid=True), nullable=False),
        sa.Column("level", sa.String(length=12), nullable=False),
        sa.Column("reason", sa.Text(), nullable=False),
        sa.Column("revised_by", postgresql.UUID(as_uuid=True), nullable=True),
        sa.Column("id", postgresql.UUID(as_uuid=True), nullable=False),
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
        sa.CheckConstraint(f"level IN {_LEVELS}", name="ck_chat_classification_revisions_level"),
        sa.CheckConstraint(
            "char_length(reason) BETWEEN 10 AND 500",
            name="ck_chat_classification_revisions_reason",
        ),
        sa.ForeignKeyConstraint(["chat_id"], ["chat_sessions.id"], ondelete="CASCADE"),
        sa.ForeignKeyConstraint(["revised_by"], ["users.id"], ondelete="SET NULL"),
        sa.PrimaryKeyConstraint("id"),
    )
    op.create_index(
        "ix_chat_classification_revisions_chat",
        "chat_classification_revisions",
        ["chat_id", "created_at"],
    )


def downgrade() -> None:
    op.drop_index(
        "ix_chat_classification_revisions_chat", table_name="chat_classification_revisions"
    )
    op.drop_table("chat_classification_revisions")
    op.drop_index("ix_chat_sessions_ai_status_queued", table_name="chat_sessions")
    for name in (
        "ck_chat_sessions_revision",
        "ck_chat_sessions_teacher_reason",
        "ck_chat_sessions_teacher_level",
        "ck_chat_sessions_ai_level",
        "ck_chat_sessions_ai_status",
    ):
        op.drop_constraint(name, "chat_sessions", type_="check")
    op.drop_constraint("chat_sessions_revised_by_fkey", "chat_sessions", type_="foreignkey")
    for name in (
        "effective_level",
        "revised_at",
        "revised_by",
        "teacher_reason",
        "teacher_level",
        "ai_error",
        "ai_requeues",
        "ai_failed_at",
        "ai_queued_at",
        "ai_source_hash",
        "ai_at",
        "ai_prompt_version",
        "ai_model",
        "ai_reason",
        "ai_level",
        "ai_status",
    ):
        op.drop_column("chat_sessions", name)
