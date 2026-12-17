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
    LargeBinary,
    Numeric,
    SmallInteger,
    String,
    Text,
    false,
    func,
    true,
)
from sqlalchemy.dialects.postgresql import ARRAY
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
        CheckConstraint(
            "web_search_provider IN ('tavily', 'brave', 'serpapi', 'google', 'searxng')",
            name="ck_school_settings_web_search_provider",
        ),
        CheckConstraint(
            "web_search_results BETWEEN 1 AND 10", name="ck_school_settings_web_search_results"
        ),
        CheckConstraint(
            "web_fetch_mode IN ('direct', 'reader')", name="ck_school_settings_web_fetch_mode"
        ),
        CheckConstraint(
            "web_fetch_reader IN ('jina', 'firecrawl')", name="ck_school_settings_web_fetch_reader"
        ),
        CheckConstraint(
            "web_fetch_timeout BETWEEN 1 AND 30", name="ck_school_settings_web_fetch_timeout"
        ),
        CheckConstraint(
            "web_fetch_max_mb BETWEEN 1 AND 5", name="ck_school_settings_web_fetch_max_mb"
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
    # Web search and fetch (P-6, P-7; WP-5b, D-035). Keys are sealed like
    # provider keys (*_key_enc) and only their mask is ever shown.
    web_search_enabled = Column(Boolean, nullable=False, server_default=false())
    web_search_provider = Column(String(16), nullable=False, server_default="tavily")
    web_search_key_enc = Column(LargeBinary, nullable=True)
    web_search_key_mask = Column(String(16), nullable=True)
    web_search_engine_id = Column(String(200), nullable=True)
    web_search_url = Column(String(500), nullable=True)
    web_search_results = Column(SmallInteger, nullable=False, server_default="5")
    web_search_safe = Column(Boolean, nullable=False, server_default=true())
    web_search_blocked = Column(ARRAY(Text), nullable=False, server_default="{}")
    web_fetch_enabled = Column(Boolean, nullable=False, server_default=false())
    web_fetch_mode = Column(String(8), nullable=False, server_default="direct")
    web_fetch_reader = Column(String(16), nullable=False, server_default="jina")
    web_fetch_key_enc = Column(LargeBinary, nullable=True)
    web_fetch_key_mask = Column(String(16), nullable=True)
    web_fetch_timeout = Column(SmallInteger, nullable=False, server_default="15")
    web_fetch_max_mb = Column(SmallInteger, nullable=False, server_default="2")
    web_fetch_robots = Column(Boolean, nullable=False, server_default=true())
    web_fetch_allowed = Column(ARRAY(Text), nullable=False, server_default="{}")
    updated_by = Column(
        PGUUID(as_uuid=True),
        ForeignKey("users.id", name="school_settings_updated_by_fkey", ondelete="SET NULL"),
        nullable=True,
    )
    created_at = Column(DateTime(timezone=True), server_default=func.now(), nullable=False)
    updated_at = Column(DateTime(timezone=True), server_default=func.now(), nullable=False)
