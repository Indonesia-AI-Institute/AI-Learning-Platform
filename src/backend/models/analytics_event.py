"""One analytics event (PRD p.35–38, EVT; WP-11, D-040).

The API, the worker and the scheduler put each event on the low-priority
Redis queue; a worker writes it here. `event_id` comes from the producer,
so a retried task never counts twice. `properties` holds the event's own
fields from the catalog and never message text, answers or passwords.
Events are kept indefinitely (PRD p.33). `class_id` and `task_id` carry no
foreign key: a deleted class or task keeps its events.
"""

from backend.db.base import Base
from sqlalchemy import Column, DateTime, ForeignKey, Index, String, func, text
from sqlalchemy.dialects.postgresql import JSONB
from sqlalchemy.dialects.postgresql import UUID as PGUUID


class AnalyticsEvent(Base):
    __tablename__ = "analytics_events"
    __table_args__ = (
        Index("ix_analytics_events_name_occurred", "name", "occurred_at"),
        Index("ix_analytics_events_class_occurred", "class_id", "occurred_at"),
        Index("ix_analytics_events_user_occurred", "user_id", "occurred_at"),
    )

    event_id = Column(PGUUID(as_uuid=True), primary_key=True, nullable=False)
    name = Column(String(64), nullable=False)
    occurred_at = Column(DateTime(timezone=True), nullable=False)
    user_id = Column(
        PGUUID(as_uuid=True), ForeignKey("users.id", ondelete="SET NULL"), nullable=True
    )
    role = Column(String(16), nullable=True)
    class_id = Column(PGUUID(as_uuid=True), nullable=True)
    task_id = Column(PGUUID(as_uuid=True), nullable=True)
    session_id = Column(PGUUID(as_uuid=True), nullable=True)
    source = Column(String(16), nullable=False)
    properties = Column(JSONB, nullable=False, server_default=text("'{}'::jsonb"))
    inserted_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
