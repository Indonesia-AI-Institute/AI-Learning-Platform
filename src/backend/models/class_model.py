import uuid

from backend.db.base import Base
from sqlalchemy import (
    CheckConstraint,
    Column,
    Date,
    DateTime,
    ForeignKey,
    Identity,
    Integer,
    String,
    Text,
)
from sqlalchemy.dialects.postgresql import UUID
from sqlalchemy.orm import relationship
from sqlalchemy.sql import func


class Class(Base):
    """The unit of everything (PRD p.5): it owns its students, tasks,
    materials and chats. Its state (Upcoming / Active / Ended) is computed
    from the dates in Asia/Jakarta, never stored."""

    __tablename__ = "classes"
    __table_args__ = (CheckConstraint("end_date >= start_date", name="ck_classes_dates"),)

    id = Column(UUID(as_uuid=True), primary_key=True, default=uuid.uuid4)

    # Shown as CLS-0001.
    number = Column(Integer, Identity(start=1), unique=True, nullable=False)

    owner_id = Column(
        UUID(as_uuid=True),
        ForeignKey("users.id", ondelete="RESTRICT"),
        nullable=False,
        index=True,
    )

    name = Column(String(255), nullable=False)
    description = Column(Text, nullable=True)

    start_date = Column(Date, nullable=False)
    end_date = Column(Date, nullable=False)

    # 8 characters, valid 10 minutes (PRD C-1, C-2).
    invite_code = Column(String(8), unique=True, nullable=True)
    invite_expires_at = Column(DateTime(timezone=True), nullable=True)

    created_at = Column(DateTime(timezone=True), server_default=func.now())

    owner = relationship("User", back_populates="owned_classes")
    task = relationship("Task", back_populates="classes")
    materials = relationship("ClassMaterial", cascade="all, delete-orphan")
    enrollments = relationship(
        "Enrollment",
        back_populates="classes",
        cascade="all, delete-orphan",
    )
