"""Literacy question editor (A-7, D-026).

- `literacy_questions.title`: a short name the admin finds a question by in
  the bank (D-026 Q-3); students never see it. Existing rows get the first
  120 characters of their question text, or "Question <number>" when the
  text is empty (an image only).
- New table `literacy_images`: an image in a question's text (D-026 Q-4).
  The bytes live in object storage (D-010) under `object_key`. It uploads
  while the editor is open, so it has no question until a save uses it
  (question_id NULL); unattached images older than a day are swept. An
  image is never detached again: answer snapshots may still show it after
  the question changes or is deleted.

Downgrade drops both; objects in the bucket stay under literacy-images/.

Revision ID: c8f2a6d4b1e9
Revises: b6d4e9f0a1c3
Create Date: 2026-12-14 18:00:00.000000

"""

from typing import Sequence, Union

import sqlalchemy as sa
from sqlalchemy.dialects import postgresql

from alembic import op

# revision identifiers, used by Alembic.
revision: str = "c8f2a6d4b1e9"
down_revision: Union[str, Sequence[str], None] = "b6d4e9f0a1c3"
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None

# The question's text without tags, entities decoded, spaces collapsed.
_PLAIN = r"""
btrim(regexp_replace(
  replace(replace(replace(replace(replace(replace(
    regexp_replace(prompt, '<[^>]*>', ' ', 'g'),
  '&nbsp;', ' '), '&lt;', '<'), '&gt;', '>'), '&quot;', '"'), '&#39;', ''''), '&amp;', '&'),
  '\s+', ' ', 'g'))
"""


def upgrade() -> None:
    op.add_column("literacy_questions", sa.Column("title", sa.String(length=120), nullable=True))
    op.execute(
        f"""
        UPDATE literacy_questions
        SET title = CASE WHEN {_PLAIN} = '' THEN 'Question ' || number
                         ELSE left({_PLAIN}, 120) END
        """
    )
    op.alter_column("literacy_questions", "title", nullable=False)

    op.create_table(
        "literacy_images",
        sa.Column("question_id", postgresql.UUID(as_uuid=True), nullable=True),
        sa.Column("object_key", sa.String(length=255), nullable=False),
        sa.Column("content_type", sa.String(length=32), nullable=False),
        sa.Column("size_bytes", sa.BigInteger(), nullable=False),
        sa.Column("uploaded_by", postgresql.UUID(as_uuid=True), nullable=True),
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
            ["question_id"],
            ["literacy_questions.id"],
            name="literacy_images_question_id_fkey",
            ondelete="SET NULL",
        ),
        sa.ForeignKeyConstraint(
            ["uploaded_by"],
            ["users.id"],
            name="literacy_images_uploaded_by_fkey",
            ondelete="SET NULL",
        ),
        sa.PrimaryKeyConstraint("id"),
    )
    op.create_index("ix_literacy_images_question_id", "literacy_images", ["question_id"])
    op.create_index(
        "ix_literacy_images_unattached_created_at",
        "literacy_images",
        ["created_at"],
        postgresql_where=sa.text("question_id IS NULL"),
    )


def downgrade() -> None:
    op.drop_index("ix_literacy_images_unattached_created_at", table_name="literacy_images")
    op.drop_index("ix_literacy_images_question_id", table_name="literacy_images")
    op.drop_table("literacy_images")
    op.drop_column("literacy_questions", "title")
