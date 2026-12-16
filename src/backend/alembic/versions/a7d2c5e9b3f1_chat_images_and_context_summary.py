"""Student chat images and the stored context summary (PRD p.24 "Images
from students", p.35 very long chats; WP-9, D-031).

- `chat_images`: one row per image a student attaches to a message, the
  bytes in object storage (D-010). `message_id` is NULL until a send uses
  it; a partial index serves the sweep of unattached ones.
- `chat_sessions` gains `context_summary` and `context_summary_until`
  (the last message_index the summary covers).

New table and nullable columns only, no data moves. Downgrade drops them;
objects of dropped rows are left in the bucket.

Revision ID: a7d2c5e9b3f1
Revises: f3c9a2d8e4b1
Create Date: 2026-12-16 10:00:00.000000

"""

from typing import Sequence, Union

import sqlalchemy as sa
from sqlalchemy.dialects import postgresql

from alembic import op

# revision identifiers, used by Alembic.
revision: str = "a7d2c5e9b3f1"
down_revision: Union[str, Sequence[str], None] = "f3c9a2d8e4b1"
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None


def upgrade() -> None:
    op.create_table(
        "chat_images",
        sa.Column("class_id", postgresql.UUID(as_uuid=True), nullable=False),
        sa.Column("session_id", postgresql.UUID(as_uuid=True), nullable=False),
        sa.Column("message_id", postgresql.UUID(as_uuid=True), nullable=True),
        sa.Column("object_key", sa.String(length=255), nullable=False),
        sa.Column("content_type", sa.String(length=32), nullable=False),
        sa.Column("size_bytes", sa.BigInteger(), nullable=False),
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
        sa.ForeignKeyConstraint(
            ["class_id"], ["classes.id"], name="chat_images_class_id_fkey", ondelete="CASCADE"
        ),
        sa.ForeignKeyConstraint(
            ["session_id"],
            ["chat_sessions.id"],
            name="chat_images_session_id_fkey",
            ondelete="CASCADE",
        ),
        sa.ForeignKeyConstraint(
            ["message_id"],
            ["chat_histories.id"],
            name="chat_images_message_id_fkey",
            ondelete="CASCADE",
        ),
        sa.PrimaryKeyConstraint("id"),
        sa.UniqueConstraint("object_key", name="chat_images_object_key_key"),
    )
    op.create_index("ix_chat_images_class_id", "chat_images", ["class_id"])
    op.create_index("ix_chat_images_session_id", "chat_images", ["session_id"])
    op.create_index("ix_chat_images_message_id", "chat_images", ["message_id"])
    op.create_index(
        "ix_chat_images_unattached_created_at",
        "chat_images",
        ["created_at"],
        postgresql_where=sa.text("message_id IS NULL"),
    )
    op.add_column("chat_sessions", sa.Column("context_summary", sa.Text(), nullable=True))
    op.add_column("chat_sessions", sa.Column("context_summary_until", sa.Integer(), nullable=True))


def downgrade() -> None:
    op.drop_column("chat_sessions", "context_summary_until")
    op.drop_column("chat_sessions", "context_summary")
    op.drop_index("ix_chat_images_unattached_created_at", table_name="chat_images")
    op.drop_index("ix_chat_images_message_id", table_name="chat_images")
    op.drop_index("ix_chat_images_session_id", table_name="chat_images")
    op.drop_index("ix_chat_images_class_id", table_name="chat_images")
    op.drop_table("chat_images")
