"""The school's settings: one row (PRD p.30, P-0; D-020 Q-1).

Only the literacy gate's switch lives here for now. WP-5 adds the other
Admin Settings as columns of the same row. The API reads it on every
student request, so a change applies at once (G-3).
"""

from backend.db.base import Base
from sqlalchemy import (
    Boolean,
    CheckConstraint,
    Column,
    DateTime,
    ForeignKey,
    SmallInteger,
    func,
    true,
)
from sqlalchemy.dialects.postgresql import UUID as PGUUID


class SchoolSettings(Base):
    __tablename__ = "school_settings"
    __table_args__ = (CheckConstraint("id = 1", name="ck_school_settings_single_row"),)

    id = Column(SmallInteger, primary_key=True, autoincrement=False, server_default="1")
    require_literacy_test = Column(Boolean, nullable=False, server_default=true())
    updated_by = Column(
        PGUUID(as_uuid=True),
        ForeignKey("users.id", name="school_settings_updated_by_fkey", ondelete="SET NULL"),
        nullable=True,
    )
    created_at = Column(DateTime(timezone=True), server_default=func.now(), nullable=False)
    updated_at = Column(DateTime(timezone=True), server_default=func.now(), nullable=False)
