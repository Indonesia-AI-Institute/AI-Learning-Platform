"""The school literacy test (PRD p.7, p.16–17, AS-6).

Questions are authored by an admin (WP-7). Each student takes the test once
(A-9): one attempt, with one answer per question drawn. An answer keeps a
snapshot of its question, so editing or deleting a question never changes
a past attempt. Choices are scored on submit; essays are graded by AI in
the background and a grader can revise the grade with a reason.
"""

from backend.db.base import Base
from backend.models.base import BaseModel
from sqlalchemy import (
    BigInteger,
    Boolean,
    CheckConstraint,
    Column,
    DateTime,
    ForeignKey,
    Identity,
    Index,
    Integer,
    String,
    Text,
    UniqueConstraint,
    false,
    text,
)
from sqlalchemy.dialects.postgresql import JSONB
from sqlalchemy.dialects.postgresql import UUID as PGUUID
from sqlalchemy.sql import func


class LiteracyQuestion(BaseModel):
    """A question in the bank: multiple choice (MCQ) or essay (ESSAY)."""

    __tablename__ = "literacy_questions"
    __table_args__ = (
        CheckConstraint("type IN ('MCQ', 'ESSAY')", name="ck_literacy_questions_type"),
        CheckConstraint("max_score > 0", name="ck_literacy_questions_max_score"),
    )

    # Shown as Q-1001.
    number = Column(Integer, Identity(start=1001), unique=True, nullable=False)
    # How the admin finds it in the bank (D-026 Q-3); students never see it.
    title = Column(String(120), nullable=False)
    type = Column(String(8), nullable=False)
    # Sanitised HTML, the same allowlist as task instructions.
    prompt = Column(Text, nullable=False)
    # MCQ only: the choices (strings) and the index of the right one.
    options = Column(JSONB, nullable=True)
    correct_index = Column(Integer, nullable=True)
    # ESSAY only: what full marks look like, given to the AI grader.
    rubric = Column(Text, nullable=True)
    max_score = Column(Integer, nullable=False)
    is_deleted = Column(Boolean, nullable=False, server_default=false())
    created_by = Column(
        PGUUID(as_uuid=True), ForeignKey("users.id", ondelete="SET NULL"), nullable=True
    )


class LiteracyGrader(Base):
    """A teacher an admin approved to review essays and revise grades (A-8)."""

    __tablename__ = "literacy_graders"

    user_id = Column(
        PGUUID(as_uuid=True),
        ForeignKey("users.id", ondelete="CASCADE"),
        primary_key=True,
    )
    added_by = Column(
        PGUUID(as_uuid=True), ForeignKey("users.id", ondelete="SET NULL"), nullable=True
    )
    added_at = Column(DateTime(timezone=True), server_default=func.now(), nullable=False)


class LiteracyAttempt(BaseModel):
    """A student's one attempt (A-9). The score columns are kept up to date
    whenever a grade changes: the total counts each essay's revised score,
    or its AI score; it is final once no essay is Pending or Failed."""

    __tablename__ = "literacy_attempts"
    __table_args__ = (
        CheckConstraint(
            "status IN ('IN_PROGRESS', 'SUBMITTED')", name="ck_literacy_attempts_status"
        ),
        Index("ix_literacy_attempts_submitted_at", text("submitted_at DESC")),
    )

    student_id = Column(
        PGUUID(as_uuid=True),
        ForeignKey("users.id", ondelete="CASCADE"),
        nullable=False,
        unique=True,
    )
    started_at = Column(DateTime(timezone=True), server_default=func.now(), nullable=False)
    deadline_at = Column(DateTime(timezone=True), nullable=True)
    submitted_at = Column(DateTime(timezone=True), nullable=True)
    status = Column(String(16), nullable=False, server_default="IN_PROGRESS")
    mc_score = Column(Integer, nullable=False, server_default="0")
    mc_max = Column(Integer, nullable=False, server_default="0")
    essay_score = Column(Integer, nullable=False, server_default="0")
    essay_max = Column(Integer, nullable=False, server_default="0")
    is_final = Column(Boolean, nullable=False, server_default=false())
    final_at = Column(DateTime(timezone=True), nullable=True)


class LiteracyAnswer(BaseModel):
    """One drawn question of an attempt, with the student's answer and, for
    an essay, its grading: Pending, AI graded, Revised or Failed."""

    __tablename__ = "literacy_answers"
    __table_args__ = (
        UniqueConstraint("attempt_id", "position", name="uq_literacy_answers_attempt_position"),
        CheckConstraint("q_type IN ('MCQ', 'ESSAY')", name="ck_literacy_answers_q_type"),
        CheckConstraint(
            "grading_status IS NULL OR grading_status IN "
            "('PENDING', 'AI_GRADED', 'REVISED', 'FAILED')",
            name="ck_literacy_answers_grading_status",
        ),
        Index("ix_literacy_answers_grading_queued", "grading_status", "ai_queued_at"),
    )

    attempt_id = Column(
        PGUUID(as_uuid=True),
        ForeignKey("literacy_attempts.id", ondelete="CASCADE"),
        nullable=False,
        index=True,
    )
    position = Column(Integer, nullable=False)
    question_id = Column(
        PGUUID(as_uuid=True),
        ForeignKey("literacy_questions.id", ondelete="SET NULL"),
        nullable=True,
    )
    # The question as it was when drawn.
    q_type = Column(String(8), nullable=False)
    q_prompt = Column(Text, nullable=False)
    q_options = Column(JSONB, nullable=True)
    q_correct_index = Column(Integer, nullable=True)
    q_rubric = Column(Text, nullable=True)
    q_max_score = Column(Integer, nullable=False)
    # The student's answer.
    chosen_index = Column(Integer, nullable=True)
    essay_text = Column(Text, nullable=True)
    # MCQ: scored on submit.
    auto_score = Column(Integer, nullable=True)
    # ESSAY: grading.
    grading_status = Column(String(16), nullable=True)
    ai_score = Column(Integer, nullable=True)
    ai_feedback = Column(Text, nullable=True)
    ai_prompt_version = Column(Integer, nullable=True)
    ai_graded_at = Column(DateTime(timezone=True), nullable=True)
    # The grade_essay job (WP-7, D-029): the model that graded it, when it
    # was queued (the sweep queues stuck ones again) and an error code.
    ai_model = Column(String(200), nullable=True)
    ai_queued_at = Column(DateTime(timezone=True), nullable=True)
    ai_error = Column(String(40), nullable=True)
    revised_score = Column(Integer, nullable=True)
    revision_reason = Column(Text, nullable=True)
    revised_by = Column(
        PGUUID(as_uuid=True), ForeignKey("users.id", ondelete="SET NULL"), nullable=True
    )
    revised_at = Column(DateTime(timezone=True), nullable=True)


class LiteracyImage(BaseModel):
    """An image in a literacy question's text (D-026 Q-4; PNG, JPG or WebP,
    up to 5 MB, as task images). The bytes live in object storage under
    `object_key` (D-010). It uploads while the editor is open, so it has no
    question until a save uses it (question_id NULL); unattached images
    older than a day are swept. Answer snapshots can show an image after its
    question changed or was deleted, so it is never detached again."""

    __tablename__ = "literacy_images"
    __table_args__ = (
        Index(
            "ix_literacy_images_unattached_created_at",
            "created_at",
            postgresql_where=text("question_id IS NULL"),
        ),
    )

    question_id = Column(
        PGUUID(as_uuid=True),
        ForeignKey("literacy_questions.id", ondelete="SET NULL"),
        nullable=True,
        index=True,
    )
    object_key = Column(String(255), nullable=False)
    content_type = Column(String(32), nullable=False)
    size_bytes = Column(BigInteger, nullable=False)
    uploaded_by = Column(
        PGUUID(as_uuid=True),
        ForeignKey("users.id", ondelete="SET NULL"),
        nullable=True,
    )
