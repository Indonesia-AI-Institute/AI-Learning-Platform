from backend.models.base import BaseModel
from sqlalchemy import BigInteger, Column, ForeignKey, Index, String, text
from sqlalchemy.dialects.postgresql import UUID as PGUUID


class TaskImage(BaseModel):
    """An image in a task's instructions (PRD p.7: PNG, JPG or WebP, up to
    5 MB, at most 10 per task). The bytes live in object storage under
    `object_key` (D-009, D-010). It uploads while the editor is open, so it
    has no task until a save uses it (task_id NULL); unattached images
    older than a day are swept (D-012)."""

    __tablename__ = "task_images"
    __table_args__ = (
        Index(
            "ix_task_images_unattached_created_at",
            "created_at",
            postgresql_where=text("task_id IS NULL"),
        ),
    )

    class_id = Column(
        PGUUID(as_uuid=True),
        ForeignKey("classes.id", ondelete="CASCADE"),
        nullable=False,
        index=True,
    )
    task_id = Column(
        PGUUID(as_uuid=True),
        ForeignKey("tasks.id", ondelete="CASCADE"),
        nullable=True,
        index=True,
    )
    object_key = Column(String(255), nullable=False)
    # image/png, image/jpeg or image/webp, from the file's first bytes.
    content_type = Column(String(32), nullable=False)
    size_bytes = Column(BigInteger, nullable=False)
    uploaded_by = Column(
        PGUUID(as_uuid=True),
        ForeignKey("users.id", ondelete="SET NULL"),
        nullable=True,
    )
