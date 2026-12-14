import enum

from backend.models.base import BaseModel
from sqlalchemy import (
    Boolean,
    CheckConstraint,
    Column,
    DateTime,
    Enum,
    ForeignKey,
    String,
    UniqueConstraint,
)
from sqlalchemy.dialects.postgresql import UUID
from sqlalchemy.orm import relationship


class ChatCompletedBy(str, enum.Enum):
    """Who completed a chat (PRD p.7): the student, which is final, or the
    task end, which extending the end undoes (E-5, D-024)."""

    STUDENT = "student"
    TASK_END = "task_end"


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

    __table_args__ = (
        UniqueConstraint("student_id", "task_id", name="uq_chat_sessions_student_task"),
        CheckConstraint(
            "(completed_at IS NULL) = (completed_by IS NULL)",
            name="ck_chat_sessions_completed",
        ),
    )

    student = relationship("User", back_populates="chat_sessions")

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
