"""One run of a scheduled job (PRD p.27, SC-4).

The scheduler service writes a row when a job's tick starts and completes
it when the job has found its due items and enqueued them. Three failed
runs in a row raise the Scheduler alert (SC-5, shown in WP-10).
"""

import uuid

from backend.db.base import Base
from sqlalchemy import CheckConstraint, Column, DateTime, Index, Integer, String, Text, text
from sqlalchemy.dialects.postgresql import UUID as PGUUID


class SchedulerRun(Base):
    __tablename__ = "scheduler_runs"
    __table_args__ = (
        CheckConstraint(
            "status IN ('running', 'succeeded', 'failed', 'paused')",
            name="ck_scheduler_runs_status",
        ),
        Index("ix_scheduler_runs_job_started", "job_name", text("started_at DESC")),
    )

    id = Column(PGUUID(as_uuid=True), primary_key=True, default=uuid.uuid4, nullable=False)
    job_name = Column(String(64), nullable=False)
    started_at = Column(DateTime(timezone=True), nullable=False)
    finished_at = Column(DateTime(timezone=True), nullable=True)
    items_found = Column(Integer, nullable=False, server_default=text("0"))
    items_enqueued = Column(Integer, nullable=False, server_default=text("0"))
    status = Column(String(16), nullable=False)
    error = Column(Text, nullable=True)
