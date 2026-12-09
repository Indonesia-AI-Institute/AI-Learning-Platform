"""Literacy test: questions, graders, attempts and answers (PRD p.7,
p.16–17, A-7..A-9, AS-6; D-013, D-014).

- `literacy_questions`: the bank an admin authors (MCQ or ESSAY).
- `literacy_graders`: teachers an admin approved to revise essay grades.
- `literacy_attempts`: one per student (A-9: `student_id` is unique),
  with the score kept up to date on every grade change.
- `literacy_answers`: one per drawn question, with a snapshot of the
  question, the student's answer and, for an essay, its grading.

New tables only, no data moves. Downgrade drops them.

Revision ID: d7e3f1a95b20
Revises: c4a9e2d17f58
Create Date: 2026-12-09 10:00:00.000000

"""

from typing import Sequence, Union

import sqlalchemy as sa
from sqlalchemy.dialects import postgresql

from alembic import op

# revision identifiers, used by Alembic.
revision: str = "d7e3f1a95b20"
down_revision: Union[str, Sequence[str], None] = "c4a9e2d17f58"
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None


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
        "literacy_questions",
        sa.Column("number", sa.Integer(), sa.Identity(always=False, start=1001), nullable=False),
        sa.Column("type", sa.String(length=8), nullable=False),
        sa.Column("prompt", sa.Text(), nullable=False),
        sa.Column("options", postgresql.JSONB(astext_type=sa.Text()), nullable=True),
        sa.Column("correct_index", sa.Integer(), nullable=True),
        sa.Column("rubric", sa.Text(), nullable=True),
        sa.Column("max_score", sa.Integer(), nullable=False),
        sa.Column("is_deleted", sa.Boolean(), server_default=sa.false(), nullable=False),
        sa.Column("created_by", postgresql.UUID(as_uuid=True), nullable=True),
        sa.Column("id", postgresql.UUID(as_uuid=True), nullable=False),
        *_timestamps(),
        sa.CheckConstraint("type IN ('MCQ', 'ESSAY')", name="ck_literacy_questions_type"),
        sa.CheckConstraint("max_score > 0", name="ck_literacy_questions_max_score"),
        sa.ForeignKeyConstraint(
            ["created_by"],
            ["users.id"],
            name="literacy_questions_created_by_fkey",
            ondelete="SET NULL",
        ),
        sa.PrimaryKeyConstraint("id"),
        sa.UniqueConstraint("number"),
    )

    op.create_table(
        "literacy_graders",
        sa.Column("user_id", postgresql.UUID(as_uuid=True), nullable=False),
        sa.Column("added_by", postgresql.UUID(as_uuid=True), nullable=True),
        sa.Column(
            "added_at",
            sa.DateTime(timezone=True),
            server_default=sa.text("now()"),
            nullable=False,
        ),
        sa.ForeignKeyConstraint(
            ["user_id"], ["users.id"], name="literacy_graders_user_id_fkey", ondelete="CASCADE"
        ),
        sa.ForeignKeyConstraint(
            ["added_by"], ["users.id"], name="literacy_graders_added_by_fkey", ondelete="SET NULL"
        ),
        sa.PrimaryKeyConstraint("user_id"),
    )

    op.create_table(
        "literacy_attempts",
        sa.Column("student_id", postgresql.UUID(as_uuid=True), nullable=False),
        sa.Column(
            "started_at",
            sa.DateTime(timezone=True),
            server_default=sa.text("now()"),
            nullable=False,
        ),
        sa.Column("deadline_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("submitted_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("status", sa.String(length=16), server_default="IN_PROGRESS", nullable=False),
        sa.Column("mc_score", sa.Integer(), server_default="0", nullable=False),
        sa.Column("mc_max", sa.Integer(), server_default="0", nullable=False),
        sa.Column("essay_score", sa.Integer(), server_default="0", nullable=False),
        sa.Column("essay_max", sa.Integer(), server_default="0", nullable=False),
        sa.Column("is_final", sa.Boolean(), server_default=sa.false(), nullable=False),
        sa.Column("final_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("id", postgresql.UUID(as_uuid=True), nullable=False),
        *_timestamps(),
        sa.CheckConstraint(
            "status IN ('IN_PROGRESS', 'SUBMITTED')", name="ck_literacy_attempts_status"
        ),
        sa.ForeignKeyConstraint(
            ["student_id"],
            ["users.id"],
            name="literacy_attempts_student_id_fkey",
            ondelete="CASCADE",
        ),
        sa.PrimaryKeyConstraint("id"),
        sa.UniqueConstraint("student_id"),
    )
    op.create_index(
        "ix_literacy_attempts_submitted_at",
        "literacy_attempts",
        [sa.text("submitted_at DESC")],
    )

    op.create_table(
        "literacy_answers",
        sa.Column("attempt_id", postgresql.UUID(as_uuid=True), nullable=False),
        sa.Column("position", sa.Integer(), nullable=False),
        sa.Column("question_id", postgresql.UUID(as_uuid=True), nullable=True),
        sa.Column("q_type", sa.String(length=8), nullable=False),
        sa.Column("q_prompt", sa.Text(), nullable=False),
        sa.Column("q_options", postgresql.JSONB(astext_type=sa.Text()), nullable=True),
        sa.Column("q_correct_index", sa.Integer(), nullable=True),
        sa.Column("q_rubric", sa.Text(), nullable=True),
        sa.Column("q_max_score", sa.Integer(), nullable=False),
        sa.Column("chosen_index", sa.Integer(), nullable=True),
        sa.Column("essay_text", sa.Text(), nullable=True),
        sa.Column("auto_score", sa.Integer(), nullable=True),
        sa.Column("grading_status", sa.String(length=16), nullable=True),
        sa.Column("ai_score", sa.Integer(), nullable=True),
        sa.Column("ai_feedback", sa.Text(), nullable=True),
        sa.Column("ai_prompt_version", sa.Integer(), nullable=True),
        sa.Column("ai_graded_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("revised_score", sa.Integer(), nullable=True),
        sa.Column("revision_reason", sa.Text(), nullable=True),
        sa.Column("revised_by", postgresql.UUID(as_uuid=True), nullable=True),
        sa.Column("revised_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("id", postgresql.UUID(as_uuid=True), nullable=False),
        *_timestamps(),
        sa.CheckConstraint("q_type IN ('MCQ', 'ESSAY')", name="ck_literacy_answers_q_type"),
        sa.CheckConstraint(
            "grading_status IS NULL OR grading_status IN "
            "('PENDING', 'AI_GRADED', 'REVISED', 'FAILED')",
            name="ck_literacy_answers_grading_status",
        ),
        sa.ForeignKeyConstraint(
            ["attempt_id"],
            ["literacy_attempts.id"],
            name="literacy_answers_attempt_id_fkey",
            ondelete="CASCADE",
        ),
        sa.ForeignKeyConstraint(
            ["question_id"],
            ["literacy_questions.id"],
            name="literacy_answers_question_id_fkey",
            ondelete="SET NULL",
        ),
        sa.ForeignKeyConstraint(
            ["revised_by"],
            ["users.id"],
            name="literacy_answers_revised_by_fkey",
            ondelete="SET NULL",
        ),
        sa.PrimaryKeyConstraint("id"),
        sa.UniqueConstraint("attempt_id", "position", name="uq_literacy_answers_attempt_position"),
    )
    op.create_index("ix_literacy_answers_attempt_id", "literacy_answers", ["attempt_id"])


def downgrade() -> None:
    op.drop_index("ix_literacy_answers_attempt_id", table_name="literacy_answers")
    op.drop_table("literacy_answers")
    op.drop_index("ix_literacy_attempts_submitted_at", table_name="literacy_attempts")
    op.drop_table("literacy_attempts")
    op.drop_table("literacy_graders")
    op.drop_table("literacy_questions")
