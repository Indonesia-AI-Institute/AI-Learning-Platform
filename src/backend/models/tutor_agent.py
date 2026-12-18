from backend.models.base import BaseModel
from sqlalchemy import (
    Boolean,
    Column,
    ForeignKey,
    Identity,
    Index,
    Integer,
    String,
    Text,
    false,
    text,
    true,
)
from sqlalchemy.dialects.postgresql import UUID as PGUUID


class TutorAgent(BaseModel):
    """
    A named set of instructions that decides how the AI tutor behaves in a
    task's chats. Managed by admins through the Go API (src/backend-go); the
    Python API only carries the schema.
    """

    __tablename__ = "tutor_agents"

    # Shown as AGT-0001 and typed by an admin to confirm a delete.
    number = Column(Integer, Identity(start=1), unique=True, nullable=False)

    name = Column(String(120), nullable=False)
    description = Column(String(300), nullable=True)

    persona = Column(Text, nullable=False)
    approach = Column(Text, nullable=False, server_default="")
    guardrails = Column(Text, nullable=False, server_default="")
    response_style = Column(Text, nullable=False, server_default="")

    # Null for the platform's own default agent.
    owner_id = Column(
        PGUUID(as_uuid=True),
        ForeignKey("users.id", ondelete="SET NULL"),
        nullable=True,
    )

    is_shared = Column(Boolean, nullable=False, server_default=true())
    is_default = Column(Boolean, nullable=False, server_default=false())
    # The per-agent web tools (PRD p.8, D-035); they work only while
    # Settings has them on.
    web_search = Column(Boolean, nullable=False, server_default=false())
    web_fetch = Column(Boolean, nullable=False, server_default=false())

    __table_args__ = (
        # At most one default agent.
        Index(
            "uq_tutor_agents_single_default",
            "is_default",
            unique=True,
            postgresql_where=text("is_default"),
        ),
    )
