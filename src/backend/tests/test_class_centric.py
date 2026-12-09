"""Data moves of revision 5d2c7a91e4b3 (class-centric, D-001 and D-006).

The seed is written against the revision before it (83c8d292c46e):

- course A (teacher T1) with classes K1 (first) and K2; a course-wide task
  TA, and a task TK2 that already belongs to K2; both without an agent;
- course B (teacher T2) with no class, one task and one material;
- students S1 in K1, S2 in K2, S3 in neither, each with a chat on TA;
  S2's chat has a session_analytics row;
- course A has two "notes.pdf" files and one "slides.pptx";
- an agent whose persona uses {course_name}.
"""

import uuid

from helpers import command, run_sql

PREV = "83c8d292c46e"
REV = "5d2c7a91e4b3"

ID = {name: str(uuid.uuid4()) for name in (
    "T1", "T2", "S1", "S2", "S3", "A", "B", "K1", "K2", "TA", "TK2", "TB",
    "C1", "C2", "C3", "AN", "M1", "M2", "M3", "MB", "AG",
)}


def _user(key: str, role: str) -> str:
    return (
        "INSERT INTO users (id, full_name, email, hashed_password, role, is_deleted, status) "
        f"VALUES ('{ID[key]}', '{key}', '{key.lower()}@test.local', 'x', '{role}', false, 'ACTIVE')"
    )


SEED = [
    _user("T1", "TEACHER"),
    _user("T2", "TEACHER"),
    _user("S1", "STUDENT"),
    _user("S2", "STUDENT"),
    _user("S3", "STUDENT"),
    f"""INSERT INTO courses (id, title, description, teacher_id, is_active, created_at) VALUES
        ('{ID['A']}', 'Physics', 'Mechanics', '{ID['T1']}', true, '2026-01-01T00:00:00Z'),
        ('{ID['B']}', 'Biology', NULL, '{ID['T2']}', true, '2026-03-10T20:00:00Z')""",
    f"""INSERT INTO classes (id, course_id, name, is_active, created_at, starts_at, ends_at, number) VALUES
        ('{ID['K1']}', '{ID['A']}', 'Physics 7A', true, '2026-01-02T00:00:00Z',
         '2026-07-12T17:00:00Z', '2026-12-20T17:00:00Z', 101),
        ('{ID['K2']}', '{ID['A']}', 'Physics 7B', true, '2026-01-03T00:00:00Z', NULL, NULL, 102)""",
    f"""INSERT INTO tasks (id, course_id, class_id, title, is_active, created_at) VALUES
        ('{ID['TA']}', '{ID['A']}', NULL, 'Free fall', true, '2026-02-01T00:00:00Z'),
        ('{ID['TK2']}', '{ID['A']}', '{ID['K2']}', 'Only 7B', true, '2026-02-02T00:00:00Z'),
        ('{ID['TB']}', '{ID['B']}', NULL, 'Cells', true, '2026-03-11T00:00:00Z')""",
    f"""INSERT INTO enrollments (id, student_id, class_id) VALUES
        ('{uuid.uuid4()}', '{ID['S1']}', '{ID['K1']}'),
        ('{uuid.uuid4()}', '{ID['S2']}', '{ID['K2']}')""",
    f"""INSERT INTO chat_sessions (id, student_id, task_id, is_active) VALUES
        ('{ID['C1']}', '{ID['S1']}', '{ID['TA']}', true),
        ('{ID['C2']}', '{ID['S2']}', '{ID['TA']}', true),
        ('{ID['C3']}', '{ID['S3']}', '{ID['TA']}', true)""",
    f"""INSERT INTO session_analytics (id, chat_session_id, user_id, task_id, prompt_tokens,
            completion_tokens, total_tokens, total_prompts, avg_prompt_length, session_duration_seconds)
        VALUES ('{ID['AN']}', '{ID['C2']}', '{ID['S2']}', '{ID['TA']}', 1, 1, 2, 1, 1.0, 1)""",
    f"""INSERT INTO course_materials (id, course_id, file_name, file_type, size_bytes, content, created_at) VALUES
        ('{ID['M1']}', '{ID['A']}', 'notes.pdf', 'pdf', 3, 'abc', '2026-02-01T00:00:00Z'),
        ('{ID['M2']}', '{ID['A']}', 'notes.pdf', 'pdf', 3, 'def', '2026-02-02T00:00:00Z'),
        ('{ID['M3']}', '{ID['A']}', 'slides.pptx', 'pptx', 3, 'ghi', '2026-02-03T00:00:00Z'),
        ('{ID['MB']}', '{ID['B']}', 'cells.txt', 'txt', 3, 'jkl', '2026-03-12T00:00:00Z')""",
    f"""INSERT INTO tutor_agents (id, name, persona, is_shared, is_default) VALUES
        ('{ID['AG']}', 'Course tutor', 'You tutor {{course_name}} on {{task_title}}.', true, false)""",
]


def _one(db_url, sql):
    rows = run_sql(db_url, sql)
    assert rows is not None and len(rows) == 1, rows
    return rows[0]


def test_class_centric_data_moves(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, PREV)
    run_sql(db_url, *SEED)
    command.upgrade(alembic_cfg, REV)

    # Courses are gone; course B became a class owned by its teacher.
    assert run_sql(db_url, "SELECT to_regclass('public.courses')") == [(None,)]
    owner, name, start, end = _one(
        db_url, f"SELECT owner_id::text, name, start_date, end_date FROM classes WHERE owner_id = '{ID['T2']}'"
    )
    assert name == "Biology"
    assert str(start) == "2026-03-11"  # created 20:00 UTC = 11 Mar in Jakarta
    assert str(end) == "2026-09-11"  # + 6 months
    kb = _one(db_url, f"SELECT id::text FROM classes WHERE owner_id = '{ID['T2']}'")[0]

    # K1 keeps its dates (Jakarta days); K2 gets created + 6 months; both owned by T1.
    k1 = _one(db_url, f"SELECT owner_id::text, start_date, end_date FROM classes WHERE id = '{ID['K1']}'")
    assert k1[0] == ID["T1"] and str(k1[1]) == "2026-07-13" and str(k1[2]) == "2026-12-21"
    k2 = _one(db_url, f"SELECT start_date, end_date FROM classes WHERE id = '{ID['K2']}'")
    assert str(k2[0]) == "2026-01-03" and str(k2[1]) == "2026-07-03"

    # TA stays with K1 (first class) and is copied to K2; TK2 untouched.
    assert _one(db_url, f"SELECT class_id::text FROM tasks WHERE id = '{ID['TA']}'")[0] == ID["K1"]
    copy_id, copy_created = _one(
        db_url,
        f"SELECT id::text, created_at FROM tasks WHERE class_id = '{ID['K2']}' AND title = 'Free fall'",
    )
    assert copy_id != ID["TA"]
    assert _one(db_url, f"SELECT class_id::text FROM tasks WHERE id = '{ID['TK2']}'")[0] == ID["K2"]
    assert _one(db_url, f"SELECT class_id::text FROM tasks WHERE id = '{ID['TB']}'")[0] == kb

    # Every task now has the default agent.
    default_agent = _one(db_url, "SELECT id::text FROM tutor_agents WHERE is_default")[0]
    assert run_sql(db_url, "SELECT DISTINCT agent_id::text FROM tasks") == [(default_agent,)]

    # Chats follow the student: S1 → K1 (original), S2 → K2 copy, S3 → first class.
    assert _one(db_url, f"SELECT task_id::text FROM chat_sessions WHERE id = '{ID['C1']}'")[0] == ID["TA"]
    assert _one(db_url, f"SELECT task_id::text FROM chat_sessions WHERE id = '{ID['C2']}'")[0] == copy_id
    assert _one(db_url, f"SELECT task_id::text FROM chat_sessions WHERE id = '{ID['C3']}'")[0] == ID["TA"]
    assert _one(db_url, f"SELECT task_id::text FROM session_analytics WHERE id = '{ID['AN']}'")[0] == copy_id

    # Materials copied to both classes of A, with numbered duplicates; B's to its new class.
    for k in ("K1", "K2"):
        names = [r[0] for r in run_sql(
            db_url, f"SELECT file_name FROM class_materials WHERE class_id = '{ID[k]}' ORDER BY file_name"
        )]
        assert names == ["notes (2).pdf", "notes.pdf", "slides.pptx"], (k, names)
    assert run_sql(db_url, f"SELECT file_name FROM class_materials WHERE class_id = '{kb}'") == [("cells.txt",)]
    assert run_sql(db_url, "SELECT to_regclass('public.course_material_chunks')") == [(None,)]

    # Agent placeholder renamed.
    assert _one(db_url, f"SELECT persona FROM tutor_agents WHERE id = '{ID['AG']}'")[0] == (
        "You tutor {class_name} on {task_title}."
    )

    # Downgrade: one course per class, placeholders back, then up again.
    command.downgrade(alembic_cfg, PREV)
    assert _one(db_url, "SELECT count(*) FROM courses")[0] == 3
    assert _one(db_url, f"SELECT persona FROM tutor_agents WHERE id = '{ID['AG']}'")[0] == (
        "You tutor {course_name} on {task_title}."
    )
    assert _one(db_url, "SELECT count(*) FROM course_materials")[0] == 7
    command.upgrade(alembic_cfg, REV)
    assert _one(db_url, "SELECT count(*) FROM classes")[0] == 3
    assert _one(db_url, "SELECT count(*) FROM tasks")[0] == 4
    assert copy_created is not None
