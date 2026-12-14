"""
Tambah kolom is_active yang sebelumnya tidak ada.
Ini adalah root cause dari semua bug:
- Task list hilang (500 dari auto_deactivate_overdue)
- Create task gagal (TypeError: is_active invalid keyword)
- Toggle active/inactive tidak berfungsi
"""

from backend.models.base import BaseModel
from sqlalchemy import Boolean, Column, DateTime, ForeignKey, Index, String, Text
from sqlalchemy.dialects.postgresql import UUID as PGUUID
from sqlalchemy.orm import relationship


class Task(BaseModel):
    __tablename__ = "tasks"

    class_id = Column(
        PGUUID(as_uuid=True),
        ForeignKey("classes.id", ondelete="CASCADE"),
        nullable=False,
        index=True,
    )

    title = Column(String(255), nullable=False)

    description = Column(Text, nullable=True)

    due_date = Column(DateTime(timezone=True), nullable=True)

    # Kolom yang hilang — ini root cause semua bug
    is_active = Column(Boolean, default=True, nullable=False)

    # Required (PRD); an agent in use cannot be deleted.
    agent_id = Column(
        PGUUID(as_uuid=True),
        ForeignKey("tutor_agents.id", ondelete="RESTRICT"),
        nullable=False,
        index=True,
    )

    # Set by the ended-task check's job once the task's chats are locked
    # (E-2..E-4); cleared when its end moves into the future (E-5).
    ended_processed_at = Column(DateTime(timezone=True), nullable=True)

    # Newest first in every list (PRD: no manual ordering).
    __table_args__ = (Index("ix_tasks_class_created", "class_id", "created_at"),)

    classes = relationship(
        "Class",
        back_populates="task",
        lazy="joined",
    )

    chat_sessions = relationship(
        "ChatSession",
        back_populates="task",
        cascade="all, delete-orphan",
    )
