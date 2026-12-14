"""The school's settings: one row (PRD p.30, P-0; D-020 Q-1).

The literacy gate's switch (P-0), and which connection and model each AI
job uses (P-4, P-5; WP-5a, D-027). The API reads the row on every request
that needs it, so a change applies at once (G-3).
"""

from backend.db.base import Base
from sqlalchemy import (
    Boolean,
    CheckConstraint,
    Column,
    DateTime,
    ForeignKey,
    Integer,
    Numeric,
    SmallInteger,
    String,
    func,
    true,
)
from sqlalchemy.dialects.postgresql import UUID as PGUUID


class SchoolSettings(Base):
    __tablename__ = "school_settings"
    __table_args__ = (
        CheckConstraint("id = 1", name="ck_school_settings_single_row"),
        CheckConstraint(
            "chat_temperature >= 0 AND chat_temperature <= 1",
            name="ck_school_settings_chat_temperature",
        ),
        CheckConstraint(
            "chat_max_tokens >= 256 AND chat_max_tokens <= 8192",
            name="ck_school_settings_chat_max_tokens",
        ),
    )

    id = Column(SmallInteger, primary_key=True, autoincrement=False, server_default="1")
    require_literacy_test = Column(Boolean, nullable=False, server_default=true())
    # A connection a job uses cannot be deleted (P-3).
    chat_connection_id = Column(
        PGUUID(as_uuid=True),
        ForeignKey(
            "ai_connections.id", name="school_settings_chat_connection_id_fkey", ondelete="RESTRICT"
        ),
        nullable=True,
    )
    chat_model = Column(String(200), nullable=True)
    icap_connection_id = Column(
        PGUUID(as_uuid=True),
        ForeignKey(
            "ai_connections.id", name="school_settings_icap_connection_id_fkey", ondelete="RESTRICT"
        ),
        nullable=True,
    )
    icap_model = Column(String(200), nullable=True)
    essay_connection_id = Column(
        PGUUID(as_uuid=True),
        ForeignKey(
            "ai_connections.id",
            name="school_settings_essay_connection_id_fkey",
            ondelete="RESTRICT",
        ),
        nullable=True,
    )
    essay_model = Column(String(200), nullable=True)
    chat_temperature = Column(Numeric(3, 2), nullable=False, server_default="1")
    chat_max_tokens = Column(Integer, nullable=False, server_default="1024")
    chat_multimodal = Column(Boolean, nullable=False, server_default=true())
    updated_by = Column(
        PGUUID(as_uuid=True),
        ForeignKey("users.id", name="school_settings_updated_by_fkey", ondelete="SET NULL"),
        nullable=True,
    )
    created_at = Column(DateTime(timezone=True), server_default=func.now(), nullable=False)
    updated_at = Column(DateTime(timezone=True), server_default=func.now(), nullable=False)
