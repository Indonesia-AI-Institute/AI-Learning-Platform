"""add status change audit to users

Revision ID: 1195ce546d23
Revises: 0b4656e6c1bd
Create Date: 2026-12-03 08:31:02.304630

"""
from typing import Sequence, Union

from alembic import op
import sqlalchemy as sa


# revision identifiers, used by Alembic.
revision: str = '1195ce546d23'
down_revision: Union[str, Sequence[str], None] = '0b4656e6c1bd'
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None


# Autogenerate emitted this FK as create_foreign_key(None, ...) /
# drop_constraint(None, ...), which cannot be downgraded — Alembic has no
# name to drop. Named explicitly, matching the Postgres default this schema
# already uses elsewhere (enrollments_class_id_fkey, tasks_course_id_fkey).
FK_STATUS_CHANGED_BY = "users_status_changed_by_fkey"


def upgrade() -> None:
    """Upgrade schema."""
    op.add_column('users', sa.Column('status_changed_by', sa.UUID(), nullable=True))
    op.add_column('users', sa.Column('status_changed_at', sa.DateTime(timezone=True), nullable=True))
    op.create_foreign_key(
        FK_STATUS_CHANGED_BY, 'users', 'users',
        ['status_changed_by'], ['id'], ondelete='SET NULL',
    )


def downgrade() -> None:
    """Downgrade schema."""
    op.drop_constraint(FK_STATUS_CHANGED_BY, 'users', type_='foreignkey')
    op.drop_column('users', 'status_changed_at')
    op.drop_column('users', 'status_changed_by')
