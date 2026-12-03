import enum

from backend.models.base import BaseModel, SoftDeleteMixin
from sqlalchemy import Boolean, Column, Enum, String, false
from sqlalchemy.orm import relationship


class UserRole(str, enum.Enum):
    STUDENT = "student"
    TEACHER = "teacher"
    # Admins, account approval and forced password changes are implemented by
    # the Go backend (src/backend-go) only. These declarations keep this
    # model in step with the schema (so autogenerate doesn't try to drop the
    # columns and admin rows still load); this API never creates an admin —
    # RegisterRequest only accepts student/teacher.
    ADMIN = "admin"


class UserStatus(str, enum.Enum):
    PENDING = "pending"
    ACTIVE = "active"
    REJECTED = "rejected"
    SUSPENDED = "suspended"


class User(BaseModel, SoftDeleteMixin):
    __tablename__ = "users"

    full_name = Column(String(255), nullable=False)

    email = Column(
        String(255),
        unique=True,
        index=True,
        nullable=False
    )

    hashed_password = Column(String(255), nullable=False)

    role = Column(
        Enum(UserRole, name="user_role_enum"),
        nullable=False
    )

    status = Column(
        Enum(UserStatus, name="user_status_enum"),
        nullable=False,
        index=True,
        server_default=UserStatus.PENDING.name,
    )

    # School-issued teacher/student/admin ID, checked by the admin who
    # approves a registration.
    id_number = Column(String(64), nullable=True)

    must_change_password = Column(Boolean, nullable=False, server_default=false())

    # Teacher → courses
    course = relationship(
        "Course",
        back_populates="teacher",
        cascade="all, delete-orphan"
    )

    # Student → enroll
    enrollments = relationship(
        "Enrollment",
        back_populates="student",
        cascade="all, delete-orphan"
    )

    # Student → chat
    chat_sessions = relationship(
        "ChatSession",
        back_populates="student",
        cascade="all, delete-orphan"
    )