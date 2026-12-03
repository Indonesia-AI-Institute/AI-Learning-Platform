"""feat: admin role, account status and forced password change

Adds what account approval needs: an ADMIN role, an account status
(PENDING until an admin approves a registration), the school-issued ID a
registration carries for the admin to check, and a flag that makes a user
set a new password after an admin created or reset their account.

The approval flow itself is implemented by the Go backend (src/backend-go)
only; the Python API keeps working against this schema but does not enforce
it (see src/backend/CLAUDE.md).

Revision ID: 0b4656e6c1bd
Revises: c9905c328b95
Create Date: 2026-12-02 08:00:00.000000

"""

from typing import Sequence, Union

import sqlalchemy as sa
from sqlalchemy.dialects import postgresql

from alembic import op

# revision identifiers, used by Alembic.
revision: str = "0b4656e6c1bd"
down_revision: Union[str, Sequence[str], None] = "c9905c328b95"
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None

STATUS_VALUES = ("PENDING", "ACTIVE", "REJECTED", "SUSPENDED")


def upgrade() -> None:
    """Upgrade schema."""
    # Postgres 12+ accepts ADD VALUE inside a transaction as long as the new
    # value is not used in the same transaction, which this migration does
    # not do.
    op.execute("ALTER TYPE user_role_enum ADD VALUE IF NOT EXISTS 'ADMIN'")

    user_status = postgresql.ENUM(*STATUS_VALUES, name="user_status_enum")
    user_status.create(op.get_bind(), checkfirst=True)

    # Accounts that exist before this revision were already in use, so they
    # are backfilled as ACTIVE; from then on a new row defaults to PENDING,
    # so any insert path that forgets the status still needs an approval.
    op.add_column(
        "users",
        sa.Column(
            "status",
            postgresql.ENUM(*STATUS_VALUES, name="user_status_enum", create_type=False),
            nullable=False,
            server_default="ACTIVE",
        ),
    )
    op.alter_column("users", "status", server_default="PENDING")
    op.create_index(op.f("ix_users_status"), "users", ["status"], unique=False)

    op.add_column("users", sa.Column("id_number", sa.String(length=64), nullable=True))
    op.add_column(
        "users",
        sa.Column(
            "must_change_password",
            sa.Boolean(),
            nullable=False,
            server_default=sa.false(),
        ),
    )


def downgrade() -> None:
    """Downgrade schema."""
    bind = op.get_bind()
    admins = bind.execute(sa.text("SELECT count(*) FROM users WHERE role = 'ADMIN'")).scalar()
    if admins:
        raise RuntimeError(
            f"{admins} admin account(s) exist; the previous schema has no admin role. "
            "Delete them or change their role before downgrading."
        )

    op.drop_column("users", "must_change_password")
    op.drop_column("users", "id_number")
    op.drop_index(op.f("ix_users_status"), table_name="users")
    op.drop_column("users", "status")
    postgresql.ENUM(name="user_status_enum").drop(bind, checkfirst=True)

    # Postgres cannot remove a value from an enum type: rebuild it.
    op.execute("ALTER TYPE user_role_enum RENAME TO user_role_enum_old")
    op.execute("CREATE TYPE user_role_enum AS ENUM ('STUDENT', 'TEACHER')")
    op.execute(
        "ALTER TABLE users ALTER COLUMN role TYPE user_role_enum USING role::text::user_role_enum"
    )
    op.execute("DROP TYPE user_role_enum_old")
