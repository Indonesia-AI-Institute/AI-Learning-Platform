from backend.models.base import BaseModel
from sqlalchemy import BigInteger, Column, ForeignKey, Index, String, text
from sqlalchemy.dialects.postgresql import UUID as PGUUID


class ChatImage(BaseModel):
    """An image a student attaches to a chat message (PRD p.24 "Images from
    students": only when the chat model accepts images, PNG or JPG up to
    5 MB; WP-9, D-031). The bytes live in object storage under
    `object_key` (D-010). It uploads before the message is sent, so it has
    no message until a send uses it (message_id NULL); unattached images
    older than a day are swept with the task images."""

    __tablename__ = "chat_images"
    __table_args__ = (
        Index(
            "ix_chat_images_unattached_created_at",
            "created_at",
            postgresql_where=text("message_id IS NULL"),
        ),
    )

    # The class, so a class delete collects the objects before the cascade.
    class_id = Column(
        PGUUID(as_uuid=True),
        ForeignKey("classes.id", ondelete="CASCADE"),
        nullable=False,
        index=True,
    )
    session_id = Column(
        PGUUID(as_uuid=True),
        ForeignKey("chat_sessions.id", ondelete="CASCADE"),
        nullable=False,
        index=True,
    )
    message_id = Column(
        PGUUID(as_uuid=True),
        ForeignKey("chat_histories.id", ondelete="CASCADE"),
        nullable=True,
        index=True,
    )
    object_key = Column(String(255), nullable=False, unique=True)
    # image/png or image/jpeg, from the file's first bytes.
    content_type = Column(String(32), nullable=False)
    size_bytes = Column(BigInteger, nullable=False)
