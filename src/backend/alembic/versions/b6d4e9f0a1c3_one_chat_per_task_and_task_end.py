"""One chat per student per task; Complete task and the task end (WP-3, D-024).

PRD p.6–7 and E-1..E-6:
- Extra sessions of a student on a task are merged into the most recently
  active one (D-024 Q-1): their messages move over in time order and are
  renumbered from 1, their prompt classifications follow their messages,
  and the stale session analytics are dropped (rebuilt when the chat is
  completed). Then `uq_chat_sessions_student_task` makes it one chat for good.
- `chat_sessions.completed_at` / `completed_by` (`STUDENT` is final,
  `TASK_END` is undone when the end moves into the future), both set or
  both null.
- `tasks.ended_processed_at`: set once the ended-task check's job has
  locked the task's chats.

Downgrade drops the columns, the enum and the unique index; merged
sessions are not split again.

Revision ID: b6d4e9f0a1c3
Revises: a3f6c1d8e2b4
Create Date: 2026-12-11 16:00:00.000000

"""

from typing import Sequence, Union

import sqlalchemy as sa
from sqlalchemy.dialects import postgresql

from alembic import op

# revision identifiers, used by Alembic.
revision: str = "b6d4e9f0a1c3"
down_revision: Union[str, Sequence[str], None] = "a3f6c1d8e2b4"
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None

COMPLETED_BY = ("STUDENT", "TASK_END")


def upgrade() -> None:
    # The kept chat of each student and task: the latest message, else the
    # latest update, wins; the id breaks a tie so the result is stable.
    op.execute(
        """
        CREATE TEMP TABLE chat_keep ON COMMIT DROP AS
        SELECT DISTINCT ON (s.student_id, s.task_id)
               s.id AS keep_id, s.student_id, s.task_id
        FROM chat_sessions s
        LEFT JOIN LATERAL (
            SELECT max(h.created_at) AS last FROM chat_histories h WHERE h.session_id = s.id
        ) l ON true
        ORDER BY s.student_id, s.task_id,
                 coalesce(l.last, s.updated_at, s.created_at) DESC, s.id
        """
    )
    op.execute(
        """
        CREATE TEMP TABLE chat_moves ON COMMIT DROP AS
        SELECT s.id AS from_id, k.keep_id
        FROM chat_sessions s
        JOIN chat_keep k ON k.student_id = s.student_id AND k.task_id = s.task_id
        WHERE s.id <> k.keep_id
        """
    )
    op.execute(
        "UPDATE chat_histories h SET session_id = m.keep_id "
        "FROM chat_moves m WHERE h.session_id = m.from_id"
    )
    op.execute(
        "UPDATE prompt_classifications c SET session_id = m.keep_id "
        "FROM chat_moves m WHERE c.session_id = m.from_id"
    )
    op.execute(
        """
        UPDATE chat_histories h SET message_index = r.n
        FROM (
            SELECT id, row_number() OVER (
                PARTITION BY session_id
                ORDER BY created_at, message_index NULLS LAST, id
            ) AS n
            FROM chat_histories
            WHERE session_id IN (SELECT keep_id FROM chat_moves)
        ) r
        WHERE h.id = r.id
        """
    )
    op.execute(
        "DELETE FROM session_analytics WHERE chat_session_id IN "
        "(SELECT keep_id FROM chat_moves UNION SELECT from_id FROM chat_moves)"
    )
    op.execute("DELETE FROM chat_sessions WHERE id IN (SELECT from_id FROM chat_moves)")

    op.create_unique_constraint(
        "uq_chat_sessions_student_task", "chat_sessions", ["student_id", "task_id"]
    )

    completed_by = postgresql.ENUM(*COMPLETED_BY, name="chat_completed_by")
    completed_by.create(op.get_bind(), checkfirst=True)
    op.add_column(
        "chat_sessions", sa.Column("completed_at", sa.DateTime(timezone=True), nullable=True)
    )
    op.add_column(
        "chat_sessions",
        sa.Column(
            "completed_by",
            postgresql.ENUM(*COMPLETED_BY, name="chat_completed_by", create_type=False),
            nullable=True,
        ),
    )
    op.create_check_constraint(
        "ck_chat_sessions_completed",
        "chat_sessions",
        "(completed_at IS NULL) = (completed_by IS NULL)",
    )
    op.add_column(
        "tasks", sa.Column("ended_processed_at", sa.DateTime(timezone=True), nullable=True)
    )


def downgrade() -> None:
    op.drop_column("tasks", "ended_processed_at")
    op.drop_constraint("ck_chat_sessions_completed", "chat_sessions", type_="check")
    op.drop_column("chat_sessions", "completed_by")
    op.drop_column("chat_sessions", "completed_at")
    postgresql.ENUM(name="chat_completed_by").drop(op.get_bind(), checkfirst=True)
    op.drop_constraint("uq_chat_sessions_student_task", "chat_sessions", type_="unique")
