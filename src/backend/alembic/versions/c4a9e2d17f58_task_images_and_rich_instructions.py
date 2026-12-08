"""Task images and rich-text instructions (decisions D-009, D-012).

- New table `task_images`: an image in a task's instructions. The bytes
  live in object storage (D-010); a row with no task_id was uploaded by an
  editor that has not saved yet.
- `tasks.description` becomes sanitised HTML (D-009). Existing plain text
  is turned into HTML (D-012, E-3 = A): escaped, each blank-line-separated
  block a <p>, single line breaks <br>. Empty text becomes NULL.
  Downgrade turns the HTML back into text: paragraphs and headings become
  blank-line-separated blocks, list items "- " lines, images
  "[Image: caption]".

Revision ID: c4a9e2d17f58
Revises: b81e4f0c3a6d
Create Date: 2026-12-08 18:00:00.000000

"""

import html
import re
from typing import Sequence, Union

import sqlalchemy as sa
from sqlalchemy.dialects import postgresql

from alembic import op

# revision identifiers, used by Alembic.
revision: str = "c4a9e2d17f58"
down_revision: Union[str, Sequence[str], None] = "b81e4f0c3a6d"
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None

# Text written by the rich editor always starts with one of its block tags.
_HTML_START = re.compile(r"^\s*<(p|h[2-4]|ul|ol|figure)[\s>]", re.I)


def text_to_html(text: str | None) -> str | None:
    if text is None or not text.strip():
        return None
    if _HTML_START.match(text):
        return text
    blocks = re.split(r"\n\s*\n", text.replace("\r\n", "\n").strip())
    return "".join(
        "<p>" + "<br>".join(html.escape(line, quote=False) for line in b.split("\n")) + "</p>"
        for b in blocks
        if b.strip()
    )


def _figure_text(m: re.Match) -> str:
    caption = re.search(r"<figcaption[^>]*>(.*?)</figcaption>", m.group(1), flags=re.S | re.I)
    label = re.sub(r"<[^>]+>", "", caption.group(1)).strip() if caption else ""
    return "\n\n[Image" + (": " + label if label else "") + "]\n\n"


def html_to_text(value: str | None) -> str | None:
    if value is None:
        return None
    s = value
    s = re.sub(r"<figure[^>]*>(.*?)</figure>", _figure_text, s, flags=re.S | re.I)
    s = re.sub(r"<img[^>]*>", "\n\n[Image]\n\n", s, flags=re.I)
    s = re.sub(r"<br\s*/?>", "\n", s, flags=re.I)
    s = re.sub(r"<li[^>]*>", "\n- ", s, flags=re.I)
    s = re.sub(r"</(p|h[2-4]|ul|ol)>", "\n\n", s, flags=re.I)
    s = re.sub(r"<[^>]+>", "", s)
    s = html.unescape(s)
    s = re.sub(r"\n{3,}", "\n\n", s).strip()
    return s or None


def _convert(convert) -> None:
    conn = op.get_bind()
    rows = conn.execute(
        sa.text("SELECT id, description FROM tasks WHERE description IS NOT NULL")
    ).fetchall()
    for task_id, description in rows:
        new = convert(description)
        if new != description:
            conn.execute(
                sa.text("UPDATE tasks SET description = :d WHERE id = :id"),
                {"d": new, "id": task_id},
            )


def upgrade() -> None:
    op.create_table(
        "task_images",
        sa.Column("class_id", postgresql.UUID(as_uuid=True), nullable=False),
        sa.Column("task_id", postgresql.UUID(as_uuid=True), nullable=True),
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
            ["class_id"], ["classes.id"], name="task_images_class_id_fkey", ondelete="CASCADE"
        ),
        sa.ForeignKeyConstraint(
            ["task_id"], ["tasks.id"], name="task_images_task_id_fkey", ondelete="CASCADE"
        ),
        sa.ForeignKeyConstraint(
            ["uploaded_by"], ["users.id"], name="task_images_uploaded_by_fkey", ondelete="SET NULL"
        ),
        sa.PrimaryKeyConstraint("id"),
    )
    op.create_index("ix_task_images_class_id", "task_images", ["class_id"])
    op.create_index("ix_task_images_task_id", "task_images", ["task_id"])
    op.create_index(
        "ix_task_images_unattached_created_at",
        "task_images",
        ["created_at"],
        postgresql_where=sa.text("task_id IS NULL"),
    )
    _convert(text_to_html)


def downgrade() -> None:
    # Images held in task_images rows have objects in the bucket that
    # outlive this downgrade; the bucket keeps them under task-images/.
    _convert(html_to_text)
    op.drop_index("ix_task_images_unattached_created_at", table_name="task_images")
    op.drop_index("ix_task_images_task_id", table_name="task_images")
    op.drop_index("ix_task_images_class_id", table_name="task_images")
    op.drop_table("task_images")
