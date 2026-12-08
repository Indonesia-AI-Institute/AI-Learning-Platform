from backend.models.base import BaseModel
from sqlalchemy import BigInteger, Column, ForeignKey, String, UniqueConstraint
from sqlalchemy.dialects.postgresql import UUID as PGUUID


class ClassMaterial(BaseModel):
    """A file in a class's Materials tab: download only, not used by the
    tutor in this release (PRD T-11). The bytes live in object storage
    (MinIO, D-010) under `object_key`; Postgres keeps only the metadata.
    A clashing name gets a numbered suffix, so names are unique per class."""

    __tablename__ = "class_materials"
    __table_args__ = (
        UniqueConstraint("class_id", "file_name", name="uq_class_materials_class_file_name"),
    )

    class_id = Column(
        PGUUID(as_uuid=True),
        ForeignKey("classes.id", ondelete="CASCADE"),
        nullable=False,
        index=True,
    )
    file_name = Column(String(255), nullable=False)
    # The extension: pdf, docx, pptx, xlsx, txt, png, jpg.
    file_type = Column(String(8), nullable=False)
    size_bytes = Column(BigInteger, nullable=False)
    object_key = Column(String(255), nullable=False)
    content_type = Column(String(100), nullable=False)
    uploaded_by = Column(
        PGUUID(as_uuid=True),
        ForeignKey("users.id", ondelete="SET NULL"),
        nullable=True,
    )
