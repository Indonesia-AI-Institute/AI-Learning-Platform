"""Revision a7d2c5e9b3f1: student chat images and the stored context summary
(WP-9, D-031). Existing chats keep their rows and get an empty summary; an
image goes with its chat; downgrade removes the table and the columns."""

import uuid

from helpers import command, run_sql

PREV = "f3c9a2d8e4b1"
REV = "a7d2c5e9b3f1"


def _seed(db_url: str) -> dict[str, str]:
    ids = {
        k: str(uuid.uuid4()) for k in ("student", "teacher", "agent", "cls", "task", "chat", "msg")
    }
    run_sql(
        db_url,
        "INSERT INTO users (id, full_name, email, hashed_password, role, is_deleted, status) VALUES "
        f"('{ids['student']}', 'S', '{ids['student']}@x.id', 'h', 'STUDENT', false, 'ACTIVE'), "
        f"('{ids['teacher']}', 'T', '{ids['teacher']}@x.id', 'h', 'TEACHER', false, 'ACTIVE')",
        "INSERT INTO tutor_agents (id, number, name, persona) "
        f"VALUES ('{ids['agent']}', 9201, 'A', 'p')",
        "INSERT INTO classes (id, number, name, owner_id, start_date, end_date) "
        f"VALUES ('{ids['cls']}', 9201, 'C', '{ids['teacher']}', '2026-12-01', '2026-12-31')",
        "INSERT INTO tasks (id, class_id, title, is_active, agent_id) "
        f"VALUES ('{ids['task']}', '{ids['cls']}', 'T', true, '{ids['agent']}')",
        "INSERT INTO chat_sessions (id, student_id, task_id, is_active) "
        f"VALUES ('{ids['chat']}', '{ids['student']}', '{ids['task']}', true)",
        "INSERT INTO chat_histories (id, session_id, user_id, role, content, message_index, "
        "status, input_tokens, output_tokens, latency_ms) "
        f"VALUES ('{ids['msg']}', '{ids['chat']}', '{ids['student']}', 'USER', 'Hi', 0, "
        "'COMPLETED', 0, 0, 0)",
    )
    return ids


def _columns(db_url: str) -> set[str]:
    rows = run_sql(
        db_url,
        "SELECT column_name FROM information_schema.columns WHERE table_name = 'chat_sessions'",
    )
    return {r[0] for r in rows}


def _has_table(db_url: str) -> bool:
    return bool(run_sql(db_url, "SELECT 1 FROM pg_tables WHERE tablename = 'chat_images'"))


def test_chat_images_round_trip(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, PREV)
    ids = _seed(db_url)
    command.upgrade(alembic_cfg, REV)

    assert run_sql(
        db_url,
        "SELECT context_summary, context_summary_until FROM chat_sessions "
        f"WHERE id = '{ids['chat']}'",
    ) == [(None, None)]

    img, loose = str(uuid.uuid4()), str(uuid.uuid4())
    run_sql(
        db_url,
        "INSERT INTO chat_images (id, class_id, session_id, message_id, object_key, content_type, "
        f"size_bytes) VALUES ('{img}', '{ids['cls']}', '{ids['chat']}', '{ids['msg']}', "
        f"'chat-images/{img}', 'image/png', 10), "
        f"('{loose}', '{ids['cls']}', '{ids['chat']}', NULL, 'chat-images/{loose}', "
        "'image/jpeg', 20)",
    )
    # The sweep's partial index is there.
    assert run_sql(
        db_url,
        "SELECT indexname FROM pg_indexes WHERE indexname = 'ix_chat_images_unattached_created_at'",
    ) == [("ix_chat_images_unattached_created_at",)]

    # Deleting the message deletes its image; deleting the chat the rest.
    run_sql(db_url, f"DELETE FROM chat_histories WHERE id = '{ids['msg']}'")
    assert run_sql(db_url, "SELECT id::text FROM chat_images") == [(loose,)]
    run_sql(db_url, f"DELETE FROM chat_sessions WHERE id = '{ids['chat']}'")
    assert run_sql(db_url, "SELECT count(*) FROM chat_images") == [(0,)]

    command.downgrade(alembic_cfg, PREV)
    assert not _has_table(db_url)
    assert not {"context_summary", "context_summary_until"} & _columns(db_url)

    command.upgrade(alembic_cfg, REV)
    assert _has_table(db_url)
    assert {"context_summary", "context_summary_until"} <= _columns(db_url)
