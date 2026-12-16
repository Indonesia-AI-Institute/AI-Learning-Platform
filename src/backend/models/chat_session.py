import enum

from backend.models.base import BaseModel
from sqlalchemy import (
    Boolean,
    CheckConstraint,
    Column,
    Computed,
    DateTime,
    Enum,
    ForeignKey,
    Index,
    Integer,
    String,
    Text,
    UniqueConstraint,
)
from sqlalchemy.dialects.postgresql import UUID
from sqlalchemy.orm import relationship


class ChatCompletedBy(str, enum.Enum):
    """Who completed a chat (PRD p.7): the student, which is final, or the
    task end, which extending the end undoes (E-5, D-024)."""

    STUDENT = "student"
    TASK_END = "task_end"


ICAP_LEVELS = "('interactive', 'constructive', 'active', 'passive')"


class ChatSession(BaseModel):
    """The chat of one student on one task (PRD p.6: one chat per student
    per task, D-024). Its status is derived: Completed when completed_at is
    set or the task has ended, In progress once the student sent a message,
    else Not started. title, is_active and ended_at belong to the retired
    session model and are no longer written."""

    __tablename__ = "chat_sessions"

    student_id = Column(
        UUID(as_uuid=True), ForeignKey("users.id", ondelete="CASCADE"), nullable=False, index=True
    )

    task_id = Column(
        UUID(as_uuid=True), ForeignKey("tasks.id", ondelete="CASCADE"), nullable=False, index=True
    )

    title = Column(String(255), nullable=True)

    is_active = Column(Boolean, default=True, nullable=False)

    ended_at = Column(DateTime(timezone=True), nullable=True)

    completed_at = Column(DateTime(timezone=True), nullable=True)

    completed_by = Column(
        Enum(ChatCompletedBy, name="chat_completed_by"),
        nullable=True,
    )

    # ICAP record (PRD p.28-29 "Stored record per chat", WP-6, D-028). The
    # AI result and the teacher's revision live side by side; a revision is
    # never overwritten by a later AI run.
    ai_status = Column(String(10), server_default="pending", nullable=False)
    ai_level = Column(String(12), nullable=True)
    ai_reason = Column(Text, nullable=True)
    ai_model = Column(String(200), nullable=True)
    ai_prompt_version = Column(Integer, nullable=True)
    ai_at = Column(DateTime(timezone=True), nullable=True)
    # SHA-256 of the transcript the result came from: a re-run replaces the
    # AI level only when the chat changed.
    ai_source_hash = Column(String(64), nullable=True)
    ai_queued_at = Column(DateTime(timezone=True), nullable=True)
    ai_failed_at = Column(DateTime(timezone=True), nullable=True)
    # Re-queues of a Failed chat by the ended-task check, at most 3 (D-028 Q-3).
    ai_requeues = Column(Integer, server_default="0", nullable=False)
    ai_error = Column(String(40), nullable=True)
    teacher_level = Column(String(12), nullable=True)
    teacher_reason = Column(Text, nullable=True)
    revised_by = Column(
        UUID(as_uuid=True), ForeignKey("users.id", ondelete="SET NULL"), nullable=True
    )
    revised_at = Column(DateTime(timezone=True), nullable=True)
    effective_level = Column(
        String(12), Computed("coalesce(teacher_level, ai_level)", persisted=True)
    )

    # Summary of the turns that no longer fit the tutor's context (PRD p.35
    # "very long chats": oldest turns are summarised; WP-9, D-031 Q-2), with
    # the last message_index it covers. Made again only when more turns fall
    # out.
    context_summary = Column(Text, nullable=True)
    context_summary_until = Column(Integer, nullable=True)

    __table_args__ = (
        UniqueConstraint("student_id", "task_id", name="uq_chat_sessions_student_task"),
        CheckConstraint(
            "(completed_at IS NULL) = (completed_by IS NULL)",
            name="ck_chat_sessions_completed",
        ),
        CheckConstraint(
            "ai_status IN ('pending', 'ready', 'failed')", name="ck_chat_sessions_ai_status"
        ),
        CheckConstraint(f"ai_level IN {ICAP_LEVELS}", name="ck_chat_sessions_ai_level"),
        CheckConstraint(f"teacher_level IN {ICAP_LEVELS}", name="ck_chat_sessions_teacher_level"),
        CheckConstraint(
            "char_length(teacher_reason) BETWEEN 10 AND 500",
            name="ck_chat_sessions_teacher_reason",
        ),
        CheckConstraint(
            "(teacher_level IS NULL) = (teacher_reason IS NULL)",
            name="ck_chat_sessions_revision",
        ),
        Index("ix_chat_sessions_ai_status_queued", "ai_status", "ai_queued_at"),
    )

    student = relationship("User", back_populates="chat_sessions", foreign_keys=[student_id])

    task = relationship("Task", back_populates="chat_sessions", lazy="select")

    histories = relationship(
        "ChatHistory",
        back_populates="session",
        cascade="all, delete-orphan",
        order_by="ChatHistory.created_at",
    )

    analytics = relationship(
        "SessionAnalytics",
        back_populates="session",
        cascade="all, delete-orphan",
    )


class ChatClassificationRevision(BaseModel):
    """Every save of a teacher's ICAP revision (PRD p.29 revision rules: each
    save is kept in an audit history). The chat holds the latest one."""

    __tablename__ = "chat_classification_revisions"

    chat_id = Column(
        UUID(as_uuid=True), ForeignKey("chat_sessions.id", ondelete="CASCADE"), nullable=False
    )
    level = Column(String(12), nullable=False)
    reason = Column(Text, nullable=False)
    revised_by = Column(
        UUID(as_uuid=True), ForeignKey("users.id", ondelete="SET NULL"), nullable=True
    )

    __table_args__ = (
        CheckConstraint(f"level IN {ICAP_LEVELS}", name="ck_chat_classification_revisions_level"),
        CheckConstraint(
            "char_length(reason) BETWEEN 10 AND 500",
            name="ck_chat_classification_revisions_reason",
        ),
        Index("ix_chat_classification_revisions_chat", "chat_id", "created_at"),
    )
