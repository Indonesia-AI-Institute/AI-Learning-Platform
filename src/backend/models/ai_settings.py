"""Admin Settings for AI (PRD P-1..P-5, SAVE; WP-5a, D-027).

A connection is an AI service the platform can call. Its key is stored
encrypted by the Go API (AES-256-GCM under ENCRYPTION_KEY) and never
returned. Which connection and model each job uses lives on
`school_settings`. The ICAP and essay grader prompts are versioned: each
saved change is a new row, and results store the version they used.
"""

from backend.models.base import BaseModel
from sqlalchemy import (
    CheckConstraint,
    Column,
    DateTime,
    ForeignKey,
    Index,
    Integer,
    LargeBinary,
    String,
    Text,
    UniqueConstraint,
    func,
    text,
)
from sqlalchemy.dialects.postgresql import ARRAY
from sqlalchemy.dialects.postgresql import UUID as PGUUID


class AIConnection(BaseModel):
    __tablename__ = "ai_connections"
    __table_args__ = (
        CheckConstraint(
            "type IN ('openai', 'gemini', 'claude', 'openrouter', 'compatible')",
            name="ck_ai_connections_type",
        ),
        CheckConstraint(
            "status IN ('not_tested', 'connected', 'unreachable')",
            name="ck_ai_connections_status",
        ),
        Index("uq_ai_connections_name", func.lower(text("name")), unique=True),
    )

    name = Column(String(60), nullable=False)
    type = Column(String(16), nullable=False)
    base_url = Column(String(500), nullable=False)
    # Key ID byte, nonce, ciphertext. NULL: an OpenAI-compatible server
    # without a key.
    api_key_enc = Column(LargeBinary, nullable=True)
    key_mask = Column(String(16), nullable=True)
    status = Column(String(16), nullable=False, server_default="not_tested")
    status_message = Column(String(300), nullable=True)
    tested_at = Column(DateTime(timezone=True), nullable=True)
    created_by = Column(
        PGUUID(as_uuid=True),
        ForeignKey("users.id", name="ai_connections_created_by_fkey", ondelete="SET NULL"),
        nullable=True,
    )
    updated_by = Column(
        PGUUID(as_uuid=True),
        ForeignKey("users.id", name="ai_connections_updated_by_fkey", ondelete="SET NULL"),
        nullable=True,
    )


class AIPrompt(BaseModel):
    __tablename__ = "ai_prompts"
    __table_args__ = (
        CheckConstraint("kind IN ('icap', 'essay')", name="ck_ai_prompts_kind"),
        CheckConstraint("version > 0", name="ck_ai_prompts_version"),
        UniqueConstraint("kind", "version", name="uq_ai_prompts_kind_version"),
    )

    kind = Column(String(16), nullable=False)
    version = Column(Integer, nullable=False)
    text = Column(Text, nullable=False)
    created_by = Column(
        PGUUID(as_uuid=True),
        ForeignKey("users.id", name="ai_prompts_created_by_fkey", ondelete="SET NULL"),
        nullable=True,
    )


class SettingsAudit(BaseModel):
    """One save of Admin Settings, or one change to a connection: who, when
    and the names of the fields that changed (never their values)."""

    __tablename__ = "settings_audit"
    __table_args__ = (
        CheckConstraint("area IN ('settings', 'connection')", name="ck_settings_audit_area"),
        Index("ix_settings_audit_created_at", text("created_at DESC")),
    )

    actor_id = Column(
        PGUUID(as_uuid=True),
        ForeignKey("users.id", name="settings_audit_actor_id_fkey", ondelete="SET NULL"),
        nullable=True,
    )
    area = Column(String(16), nullable=False)
    subject = Column(String(60), nullable=True)
    fields = Column(ARRAY(String(60)), nullable=False)
