"""Admin Settings: AI providers, chat model, prompts (PRD P-1..P-5, SAVE;
WP-5a, D-027).

- New table `ai_connections`: the AI services the platform can call. The
  key is stored encrypted (`api_key_enc`: key ID, nonce, ciphertext;
  AES-256-GCM under ENCRYPTION_KEY) and never returned; `key_mask` is what
  the screen shows. Names are unique ignoring case.
- `school_settings` gains the Chat model (connection, model ID,
  temperature 0..1 default 1, max output tokens 256..8192 default 1024,
  multimodal default on) and the connection and model of the ICAP
  classifier and the essay grader. A connection a job uses cannot be
  deleted (RESTRICT).
- New table `ai_prompts`: the ICAP and essay grader system prompts, one row
  per saved version. The API inserts version 1 (its default text) when a
  kind has none.
- New table `settings_audit`: who changed which settings fields, and when
  (field names only, never values).

New tables and nullable or defaulted columns only, no data moves. Downgrade
drops them.

Revision ID: d4a7e1b9c2f6
Revises: c8f2a6d4b1e9
Create Date: 2026-12-14 21:00:00.000000

"""

from typing import Sequence, Union

import sqlalchemy as sa
from sqlalchemy.dialects import postgresql

from alembic import op

# revision identifiers, used by Alembic.
revision: str = "d4a7e1b9c2f6"
down_revision: Union[str, Sequence[str], None] = "c8f2a6d4b1e9"
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None

_JOBS = ("chat", "icap", "essay")


def _timestamps() -> list[sa.Column]:
    return [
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
    ]


def upgrade() -> None:
    op.create_table(
        "ai_connections",
        sa.Column("name", sa.String(length=60), nullable=False),
        sa.Column("type", sa.String(length=16), nullable=False),
        sa.Column("base_url", sa.String(length=500), nullable=False),
        sa.Column("api_key_enc", sa.LargeBinary(), nullable=True),
        sa.Column("key_mask", sa.String(length=16), nullable=True),
        sa.Column("status", sa.String(length=16), server_default="not_tested", nullable=False),
        sa.Column("status_message", sa.String(length=300), nullable=True),
        sa.Column("tested_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("created_by", postgresql.UUID(as_uuid=True), nullable=True),
        sa.Column("updated_by", postgresql.UUID(as_uuid=True), nullable=True),
        sa.Column("id", postgresql.UUID(as_uuid=True), nullable=False),
        *_timestamps(),
        sa.CheckConstraint(
            "type IN ('openai', 'gemini', 'claude', 'openrouter', 'compatible')",
            name="ck_ai_connections_type",
        ),
        sa.CheckConstraint(
            "status IN ('not_tested', 'connected', 'unreachable')",
            name="ck_ai_connections_status",
        ),
        sa.ForeignKeyConstraint(
            ["created_by"], ["users.id"], name="ai_connections_created_by_fkey", ondelete="SET NULL"
        ),
        sa.ForeignKeyConstraint(
            ["updated_by"], ["users.id"], name="ai_connections_updated_by_fkey", ondelete="SET NULL"
        ),
        sa.PrimaryKeyConstraint("id"),
    )
    op.create_index(
        "uq_ai_connections_name", "ai_connections", [sa.text("lower(name)")], unique=True
    )

    for job in _JOBS:
        op.add_column(
            "school_settings",
            sa.Column(f"{job}_connection_id", postgresql.UUID(as_uuid=True), nullable=True),
        )
        op.add_column(
            "school_settings", sa.Column(f"{job}_model", sa.String(length=200), nullable=True)
        )
        op.create_foreign_key(
            f"school_settings_{job}_connection_id_fkey",
            "school_settings",
            "ai_connections",
            [f"{job}_connection_id"],
            ["id"],
            ondelete="RESTRICT",
        )
    op.add_column(
        "school_settings",
        sa.Column("chat_temperature", sa.Numeric(3, 2), server_default="1", nullable=False),
    )
    op.add_column(
        "school_settings",
        sa.Column("chat_max_tokens", sa.Integer(), server_default="1024", nullable=False),
    )
    op.add_column(
        "school_settings",
        sa.Column("chat_multimodal", sa.Boolean(), server_default=sa.true(), nullable=False),
    )
    op.create_check_constraint(
        "ck_school_settings_chat_temperature",
        "school_settings",
        "chat_temperature >= 0 AND chat_temperature <= 1",
    )
    op.create_check_constraint(
        "ck_school_settings_chat_max_tokens",
        "school_settings",
        "chat_max_tokens >= 256 AND chat_max_tokens <= 8192",
    )

    op.create_table(
        "ai_prompts",
        sa.Column("kind", sa.String(length=16), nullable=False),
        sa.Column("version", sa.Integer(), nullable=False),
        sa.Column("text", sa.Text(), nullable=False),
        sa.Column("created_by", postgresql.UUID(as_uuid=True), nullable=True),
        sa.Column("id", postgresql.UUID(as_uuid=True), nullable=False),
        *_timestamps(),
        sa.CheckConstraint("kind IN ('icap', 'essay')", name="ck_ai_prompts_kind"),
        sa.CheckConstraint("version > 0", name="ck_ai_prompts_version"),
        sa.ForeignKeyConstraint(
            ["created_by"], ["users.id"], name="ai_prompts_created_by_fkey", ondelete="SET NULL"
        ),
        sa.PrimaryKeyConstraint("id"),
        sa.UniqueConstraint("kind", "version", name="uq_ai_prompts_kind_version"),
    )

    op.create_table(
        "settings_audit",
        sa.Column("actor_id", postgresql.UUID(as_uuid=True), nullable=True),
        sa.Column("area", sa.String(length=16), nullable=False),
        sa.Column("subject", sa.String(length=60), nullable=True),
        sa.Column("fields", postgresql.ARRAY(sa.String(length=60)), nullable=False),
        sa.Column("id", postgresql.UUID(as_uuid=True), nullable=False),
        *_timestamps(),
        sa.CheckConstraint("area IN ('settings', 'connection')", name="ck_settings_audit_area"),
        sa.ForeignKeyConstraint(
            ["actor_id"], ["users.id"], name="settings_audit_actor_id_fkey", ondelete="SET NULL"
        ),
        sa.PrimaryKeyConstraint("id"),
    )
    op.create_index("ix_settings_audit_created_at", "settings_audit", [sa.text("created_at DESC")])


def downgrade() -> None:
    op.drop_index("ix_settings_audit_created_at", table_name="settings_audit")
    op.drop_table("settings_audit")
    op.drop_table("ai_prompts")
    op.drop_constraint("ck_school_settings_chat_max_tokens", "school_settings", type_="check")
    op.drop_constraint("ck_school_settings_chat_temperature", "school_settings", type_="check")
    for col in ("chat_multimodal", "chat_max_tokens", "chat_temperature"):
        op.drop_column("school_settings", col)
    for job in reversed(_JOBS):
        op.drop_constraint(
            f"school_settings_{job}_connection_id_fkey", "school_settings", type_="foreignkey"
        )
        op.drop_column("school_settings", f"{job}_model")
        op.drop_column("school_settings", f"{job}_connection_id")
    op.drop_index("uq_ai_connections_name", table_name="ai_connections")
    op.drop_table("ai_connections")
