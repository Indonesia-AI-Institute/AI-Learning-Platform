"""feat: class-centric model, no courses (PRD, decisions D-001 and D-006)

A class owns its students, tasks, materials and chats; courses are gone.

Data moves as decided on 2026-12-08:
- classes.owner_id is the course's teacher.
- A course with no class becomes a class (its title, description and
  teacher), so its tasks and materials are kept.
- Class dates become DATE columns (Asia/Jakarta). Empty ones are filled:
  start = the day the class was created, end = start + 6 months.
- A course-wide task (class_id null) stays with the course's first class
  (lowest number) and is copied to every other class. A chat on it moves
  with the student: to the copy in the class of that course the student
  joined first, or to the first class if the student is in none.
  prompt_classifications and session_analytics follow their chat.
- Tasks with no agent get the default agent; agent_id becomes required
  and an agent in use can no longer be deleted (RESTRICT).
- Materials are copied to every class of their course, without the
  indexing columns (PRD T-11). Clashing names in one class get a numbered
  suffix: "notes.pdf", "notes (2).pdf".
- Saved agent instructions: {course_name} becomes {class_name}.
- Ordering by tasks.position and classes.is_active are dropped (PRD:
  newest first; state comes from the dates).

Downgrade restores the structure with one course per class. The original
grouping (one course with several classes) cannot be rebuilt.

Revision ID: 5d2c7a91e4b3
Revises: 83c8d292c46e
Create Date: 2026-12-08 10:00:00.000000

"""

from typing import Sequence, Union

import sqlalchemy as sa
from sqlalchemy.dialects import postgresql

from alembic import op

# revision identifiers, used by Alembic.
revision: str = "5d2c7a91e4b3"
down_revision: Union[str, Sequence[str], None] = "83c8d292c46e"
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None

TZ = "Asia/Jakarta"
AGENT_TEXT_COLUMNS = ("persona", "approach", "guardrails", "response_style")


def _replace_in_agents(old: str, new: str) -> None:
    sets = ", ".join(f"{c} = replace({c}, '{old}', '{new}')" for c in AGENT_TEXT_COLUMNS)
    where = " OR ".join(f"{c} LIKE '%{old}%'" for c in AGENT_TEXT_COLUMNS)
    op.execute(f"UPDATE tutor_agents SET {sets} WHERE {where}")


def upgrade() -> None:
    """Upgrade schema."""
    # 1. Owner, and a class for every course that has none.
    op.add_column("classes", sa.Column("owner_id", postgresql.UUID(as_uuid=True), nullable=True))
    op.execute(
        """
        INSERT INTO classes (id, course_id, name, description, created_at, is_active)
        SELECT gen_random_uuid(), c.id, left(c.title, 80), c.description,
               COALESCE(c.created_at, now()), true
        FROM courses c
        WHERE NOT EXISTS (SELECT 1 FROM classes k WHERE k.course_id = c.id)
        """
    )
    op.execute(
        "UPDATE classes AS k SET owner_id = c.teacher_id FROM courses AS c WHERE c.id = k.course_id"
    )

    # 2. Dates only, in the school's time zone; empty ones filled.
    op.add_column("classes", sa.Column("start_date", sa.Date(), nullable=True))
    op.add_column("classes", sa.Column("end_date", sa.Date(), nullable=True))
    op.execute(
        f"""
        UPDATE classes SET
          start_date = COALESCE((starts_at AT TIME ZONE '{TZ}')::date,
                                (COALESCE(created_at, now()) AT TIME ZONE '{TZ}')::date)
        """
    )
    op.execute(
        f"""
        UPDATE classes SET
          end_date = GREATEST(
            COALESCE((ends_at AT TIME ZONE '{TZ}')::date, (start_date + interval '6 months')::date),
            start_date)
        """
    )
    op.alter_column("classes", "start_date", nullable=False)
    op.alter_column("classes", "end_date", nullable=False)
    op.create_check_constraint("ck_classes_dates", "classes", "end_date >= start_date")
    op.drop_column("classes", "starts_at")
    op.drop_column("classes", "ends_at")

    # 3. Course-wide tasks: keep on the first class, copy to the others,
    #    and move each chat to the student's own class.
    op.execute(
        """
        CREATE TEMP TABLE first_class ON COMMIT DROP AS
        SELECT DISTINCT ON (course_id) course_id, id AS class_id
        FROM classes ORDER BY course_id, number
        """
    )
    op.execute(
        """
        CREATE TEMP TABLE task_map ON COMMIT DROP AS
        SELECT t.id AS old_id, k.id AS class_id,
               CASE WHEN k.id = f.class_id THEN t.id ELSE gen_random_uuid() END AS new_id
        FROM tasks t
        JOIN classes k ON k.course_id = t.course_id
        JOIN first_class f ON f.course_id = t.course_id
        WHERE t.class_id IS NULL
        """
    )
    op.execute(
        """
        CREATE TEMP TABLE session_map ON COMMIT DROP AS
        SELECT s.id AS session_id, s.task_id AS old_id,
               COALESCE(
                 (SELECT e.class_id FROM enrollments e JOIN classes k ON k.id = e.class_id
                  WHERE e.student_id = s.student_id AND k.course_id = t.course_id
                  ORDER BY e.enrolled_at NULLS LAST, k.number LIMIT 1),
                 f.class_id) AS class_id
        FROM chat_sessions s
        JOIN tasks t ON t.id = s.task_id
        JOIN first_class f ON f.course_id = t.course_id
        WHERE t.class_id IS NULL
        """
    )
    op.execute(
        """
        INSERT INTO tasks (id, course_id, class_id, title, description, due_date, is_active,
                           agent_id, position, created_at, updated_at)
        SELECT m.new_id, t.course_id, m.class_id, t.title, t.description, t.due_date, t.is_active,
               t.agent_id, t.position, t.created_at, t.updated_at
        FROM task_map m JOIN tasks t ON t.id = m.old_id
        WHERE m.new_id <> m.old_id
        """
    )
    op.execute(
        """
        UPDATE tasks AS t SET class_id = m.class_id
        FROM task_map m WHERE m.old_id = t.id AND m.new_id = t.id
        """
    )
    op.execute(
        """
        UPDATE chat_sessions AS s SET task_id = m.new_id
        FROM session_map sm JOIN task_map m ON m.old_id = sm.old_id AND m.class_id = sm.class_id
        WHERE s.id = sm.session_id AND s.task_id <> m.new_id
        """
    )
    op.execute(
        """
        UPDATE prompt_classifications AS p SET task_id = s.task_id
        FROM chat_sessions s WHERE s.id = p.session_id AND p.task_id <> s.task_id
        """
    )
    op.execute(
        """
        UPDATE session_analytics AS a SET task_id = s.task_id
        FROM chat_sessions s WHERE s.id = a.chat_session_id AND a.task_id <> s.task_id
        """
    )

    # 4. Tasks: class required, agent required, no course, no manual order.
    op.execute(
        """
        UPDATE tasks SET agent_id = (SELECT id FROM tutor_agents WHERE is_default LIMIT 1)
        WHERE agent_id IS NULL
        """
    )
    op.execute(
        """
        DO $$ BEGIN
          IF EXISTS (SELECT 1 FROM tasks WHERE agent_id IS NULL) THEN
            RAISE EXCEPTION 'tasks without an agent and no default agent to give them';
          END IF;
        END $$
        """
    )
    op.alter_column("tasks", "class_id", nullable=False)
    op.alter_column("tasks", "agent_id", nullable=False)
    op.drop_constraint("tasks_agent_id_fkey", "tasks", type_="foreignkey")
    op.create_foreign_key(
        "tasks_agent_id_fkey", "tasks", "tutor_agents", ["agent_id"], ["id"], ondelete="RESTRICT"
    )
    op.drop_index("ix_tasks_course_id", table_name="tasks")
    op.drop_constraint("tasks_course_id_fkey", "tasks", type_="foreignkey")
    op.drop_column("tasks", "course_id")
    op.drop_column("tasks", "position")
    op.create_index("ix_tasks_class_created", "tasks", ["class_id", "created_at"])

    # 5. Materials belong to the class; download only.
    op.create_table(
        "class_materials",
        sa.Column("class_id", postgresql.UUID(as_uuid=True), nullable=False),
        sa.Column("file_name", sa.String(length=255), nullable=False),
        sa.Column("file_type", sa.String(length=8), nullable=False),
        sa.Column("size_bytes", sa.BigInteger(), nullable=False),
        sa.Column("content", sa.LargeBinary(), nullable=False),
        sa.Column("uploaded_by", postgresql.UUID(as_uuid=True), nullable=True),
        sa.Column("id", postgresql.UUID(as_uuid=True), nullable=False),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.text("now()"), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True), server_default=sa.text("now()"), nullable=False),
        sa.ForeignKeyConstraint(
            ["class_id"], ["classes.id"], name="class_materials_class_id_fkey", ondelete="CASCADE"
        ),
        sa.ForeignKeyConstraint(
            ["uploaded_by"], ["users.id"], name="class_materials_uploaded_by_fkey", ondelete="SET NULL"
        ),
        sa.PrimaryKeyConstraint("id"),
    )
    op.execute(
        r"""
        INSERT INTO class_materials (id, class_id, file_name, file_type, size_bytes, content,
                                     uploaded_by, created_at, updated_at)
        SELECT gen_random_uuid(), x.class_id,
               CASE WHEN x.n = 1 THEN x.file_name
                    WHEN x.file_name ~ '\.[^./]+$'
                      THEN regexp_replace(x.file_name, '(\.[^./]+)$', ' (' || x.n || ')\1')
                    ELSE x.file_name || ' (' || x.n || ')' END,
               x.file_type, x.size_bytes, x.content, x.uploaded_by, x.created_at, x.updated_at
        FROM (
          SELECT k.id AS class_id, m.*,
                 row_number() OVER (PARTITION BY k.id, m.file_name ORDER BY m.created_at, m.id) AS n
          FROM course_materials m JOIN classes k ON k.course_id = m.course_id
        ) x
        """
    )
    op.create_index("ix_class_materials_class_id", "class_materials", ["class_id"])
    op.create_unique_constraint(
        "uq_class_materials_class_file_name", "class_materials", ["class_id", "file_name"]
    )
    op.drop_table("course_material_chunks")
    op.drop_table("course_materials")

    # 6. Classes: no course, no manual on/off; 8-character codes.
    op.drop_constraint("classes_course_id_fkey", "classes", type_="foreignkey")
    op.drop_column("classes", "course_id")
    op.drop_column("classes", "is_active")
    op.alter_column("classes", "owner_id", nullable=False)
    op.create_foreign_key(
        "classes_owner_id_fkey", "classes", "users", ["owner_id"], ["id"], ondelete="RESTRICT"
    )
    op.create_index("ix_classes_owner_id", "classes", ["owner_id"])
    op.execute("UPDATE classes SET invite_code = NULL, invite_expires_at = NULL")
    op.alter_column(
        "classes", "invite_code", type_=sa.String(length=8), existing_type=sa.String(length=7)
    )

    # 7. Agent placeholders, then the courses themselves.
    _replace_in_agents("{course_name}", "{class_name}")
    op.drop_table("courses")


def downgrade() -> None:
    """Downgrade schema: one course per class."""
    _replace_in_agents("{class_name}", "{course_name}")

    op.create_table(
        "courses",
        sa.Column("title", sa.String(length=255), nullable=False),
        sa.Column("description", sa.String(), nullable=True),
        sa.Column("id", postgresql.UUID(as_uuid=True), nullable=False),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.text("now()"), nullable=True),
        sa.Column("teacher_id", postgresql.UUID(as_uuid=True), nullable=False),
        sa.Column("is_active", sa.Boolean(), nullable=True),
        sa.Column("number", sa.Integer(), sa.Identity(always=False), nullable=False),
        sa.ForeignKeyConstraint(
            ["teacher_id"], ["users.id"], name="courses_teacher_id_fkey", ondelete="CASCADE"
        ),
        sa.PrimaryKeyConstraint("id"),
        sa.UniqueConstraint("number", name="courses_number_key"),
    )

    # Classes: a course each, back to timestamps and 7-character codes.
    op.add_column("classes", sa.Column("course_id", postgresql.UUID(as_uuid=True), nullable=True))
    op.add_column("classes", sa.Column("is_active", sa.Boolean(), nullable=True))
    op.add_column("classes", sa.Column("starts_at", sa.DateTime(timezone=True), nullable=True))
    op.add_column("classes", sa.Column("ends_at", sa.DateTime(timezone=True), nullable=True))
    op.execute("UPDATE classes SET course_id = gen_random_uuid(), is_active = true")
    op.execute(
        """
        INSERT INTO courses (id, title, description, created_at, teacher_id, is_active)
        SELECT course_id, name, description, created_at, owner_id, true FROM classes
        ORDER BY number
        """
    )
    op.execute(
        f"""
        UPDATE classes SET starts_at = start_date::timestamp AT TIME ZONE '{TZ}',
                           ends_at = end_date::timestamp AT TIME ZONE '{TZ}'
        """
    )
    op.alter_column("classes", "course_id", nullable=False)
    op.create_foreign_key(
        "classes_course_id_fkey", "classes", "courses", ["course_id"], ["id"], ondelete="CASCADE"
    )
    op.execute("UPDATE classes SET invite_code = NULL, invite_expires_at = NULL")
    op.alter_column(
        "classes", "invite_code", type_=sa.String(length=7), existing_type=sa.String(length=8)
    )
    op.drop_index("ix_classes_owner_id", table_name="classes")
    op.drop_constraint("classes_owner_id_fkey", "classes", type_="foreignkey")
    op.drop_column("classes", "owner_id")
    op.drop_constraint("ck_classes_dates", "classes", type_="check")
    op.drop_column("classes", "start_date")
    op.drop_column("classes", "end_date")

    # Tasks: course and position back, agent optional again.
    op.drop_index("ix_tasks_class_created", table_name="tasks")
    op.add_column("tasks", sa.Column("course_id", postgresql.UUID(as_uuid=True), nullable=True))
    op.add_column("tasks", sa.Column("position", sa.Integer(), nullable=True))
    op.execute("UPDATE tasks AS t SET course_id = k.course_id FROM classes k WHERE k.id = t.class_id")
    op.execute(
        """
        UPDATE tasks AS t SET position = o.n
        FROM (SELECT id, row_number() OVER (PARTITION BY course_id ORDER BY created_at, id) AS n
              FROM tasks) AS o
        WHERE t.id = o.id
        """
    )
    op.alter_column("tasks", "course_id", nullable=False)
    op.create_foreign_key(
        "tasks_course_id_fkey", "tasks", "courses", ["course_id"], ["id"], ondelete="CASCADE"
    )
    op.create_index("ix_tasks_course_id", "tasks", ["course_id"])
    op.alter_column("tasks", "class_id", nullable=True)
    op.alter_column("tasks", "agent_id", nullable=True)
    op.drop_constraint("tasks_agent_id_fkey", "tasks", type_="foreignkey")
    op.create_foreign_key(
        "tasks_agent_id_fkey", "tasks", "tutor_agents", ["agent_id"], ["id"], ondelete="SET NULL"
    )

    # Materials back under the course, with the indexing columns (queued).
    op.create_table(
        "course_materials",
        sa.Column("course_id", postgresql.UUID(as_uuid=True), nullable=False),
        sa.Column("file_name", sa.String(length=255), nullable=False),
        sa.Column("file_type", sa.String(length=8), nullable=False),
        sa.Column("size_bytes", sa.BigInteger(), nullable=False),
        sa.Column("content", sa.LargeBinary(), nullable=False),
        sa.Column("status", sa.String(length=12), server_default="QUEUED", nullable=False),
        sa.Column("error", sa.Text(), nullable=True),
        sa.Column("chunk_count", sa.Integer(), server_default="0", nullable=False),
        sa.Column("uploaded_by", postgresql.UUID(as_uuid=True), nullable=True),
        sa.Column("indexed_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("id", postgresql.UUID(as_uuid=True), nullable=False),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.text("now()"), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True), server_default=sa.text("now()"), nullable=False),
        sa.ForeignKeyConstraint(
            ["course_id"], ["courses.id"], name="course_materials_course_id_fkey", ondelete="CASCADE"
        ),
        sa.ForeignKeyConstraint(
            ["uploaded_by"], ["users.id"], name="course_materials_uploaded_by_fkey", ondelete="SET NULL"
        ),
        sa.PrimaryKeyConstraint("id"),
    )
    op.create_index(
        op.f("ix_course_materials_course_id"), "course_materials", ["course_id"], unique=False
    )
    op.create_table(
        "course_material_chunks",
        sa.Column("material_id", postgresql.UUID(as_uuid=True), nullable=False),
        sa.Column("chunk_index", sa.Integer(), nullable=False),
        sa.Column("content", sa.Text(), nullable=False),
        sa.Column("id", postgresql.UUID(as_uuid=True), nullable=False),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.text("now()"), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True), server_default=sa.text("now()"), nullable=False),
        sa.ForeignKeyConstraint(
            ["material_id"], ["course_materials.id"],
            name="course_material_chunks_material_id_fkey", ondelete="CASCADE",
        ),
        sa.PrimaryKeyConstraint("id"),
        sa.UniqueConstraint(
            "material_id", "chunk_index", name="uq_course_material_chunks_material_index"
        ),
    )
    op.execute(
        """
        INSERT INTO course_materials (id, course_id, file_name, file_type, size_bytes, content,
                                      uploaded_by, created_at, updated_at)
        SELECT m.id, k.course_id, m.file_name, m.file_type, m.size_bytes, m.content,
               m.uploaded_by, m.created_at, m.updated_at
        FROM class_materials m JOIN classes k ON k.id = m.class_id
        """
    )
    op.drop_table("class_materials")
