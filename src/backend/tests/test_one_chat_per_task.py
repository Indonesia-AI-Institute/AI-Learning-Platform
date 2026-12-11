"""Revision b6d4e9f0a1c3: one chat per student per task (D-024 Q-1), the
completion columns and the task end marker. A student's extra sessions on a
task merge into the most recently active one: no message is lost, the
order is by time and the index is renumbered; classifications follow."""

import uuid

import pytest
from helpers import command, run_sql
from sqlalchemy.exc import IntegrityError

PREV = "a3f6c1d8e2b4"
REV = "b6d4e9f0a1c3"

U = {k: str(uuid.uuid4()) for k in ("student", "other", "teacher")}
ID = {k: str(uuid.uuid4()) for k in ("agent", "class", "task", "old", "new", "solo")}


def _user(uid: str, role: str) -> str:
    return (
        "INSERT INTO users (id, full_name, email, hashed_password, role, is_deleted, status) "
        f"VALUES ('{uid}', 'U {uid[:4]}', '{uid}@x.id', 'h', '{role}', false, 'ACTIVE')"
    )


def _session(sid: str, student: str, updated: str) -> str:
    return (
        "INSERT INTO chat_sessions (id, student_id, task_id, is_active, created_at, updated_at) "
        f"VALUES ('{sid}', '{student}', '{ID['task']}', true, '{updated}', '{updated}')"
    )


def _msg(mid: str, sid: str, idx: int, at: str, role: str = "USER") -> str:
    return (
        "INSERT INTO chat_histories (id, session_id, role, content, message_index, status, "
        "input_tokens, output_tokens, latency_ms, created_at, updated_at) "
        f"VALUES ('{mid}', '{sid}', '{role}', 'm {at}', {idx}, 'COMPLETED', 0, 0, 0, '{at}', '{at}')"
    )


def _classified(mid: str, sid: str, student: str) -> str:
    flags = ", ".join(["false"] * 9)
    return (
        "INSERT INTO prompt_classifications (id, chat_history_id, session_id, student_id, task_id, "
        "is_direct_answer, is_explanation, is_step_by_step, is_example, is_rewrite, is_feedback, "
        "is_summary, is_translation, is_brainstorm) "
        f"VALUES ('{uuid.uuid4()}', '{mid}', '{sid}', '{student}', '{ID['task']}', {flags})"
    )


def _seed(db_url: str) -> dict:
    m = {k: str(uuid.uuid4()) for k in ("o1", "o2", "n1", "n2", "s1")}
    run_sql(
        db_url,
        _user(U["student"], "STUDENT"),
        _user(U["other"], "STUDENT"),
        _user(U["teacher"], "TEACHER"),
        "INSERT INTO tutor_agents (id, number, name, persona) "
        f"VALUES ('{ID['agent']}', 9001, 'A', 'p')",
        "INSERT INTO classes (id, number, name, owner_id, start_date, end_date) "
        f"VALUES ('{ID['class']}', 9001, 'C', '{U['teacher']}', '2026-12-01', '2026-12-31')",
        "INSERT INTO tasks (id, class_id, title, is_active, agent_id) "
        f"VALUES ('{ID['task']}', '{ID['class']}', 'T', true, '{ID['agent']}')",
        # Two sessions of one student; "new" is the more recent. Their
        # messages interleave in time.
        _session(ID["old"], U["student"], "2026-12-02T10:00:00Z"),
        _session(ID["new"], U["student"], "2026-12-03T10:00:00Z"),
        _session(ID["solo"], U["other"], "2026-12-02T10:00:00Z"),
        _msg(m["o1"], ID["old"], 1, "2026-12-02T10:00:00Z"),
        _msg(m["n1"], ID["new"], 1, "2026-12-02T11:00:00Z"),
        _msg(m["o2"], ID["old"], 2, "2026-12-02T12:00:00Z", "ASSISTANT"),
        _msg(m["n2"], ID["new"], 2, "2026-12-03T10:00:00Z", "ASSISTANT"),
        _msg(m["s1"], ID["solo"], 1, "2026-12-02T10:00:00Z"),
        _classified(m["o1"], ID["old"], U["student"]),
        _classified(m["n1"], ID["new"], U["student"]),
        "INSERT INTO session_analytics (id, chat_session_id, user_id, task_id, prompt_tokens, "
        "completion_tokens, total_tokens, total_prompts, avg_prompt_length, session_duration_seconds) "
        f"VALUES ('{uuid.uuid4()}', '{ID['new']}', '{U['student']}', '{ID['task']}', 1, 1, 2, 1, 1, 1)",
    )
    return m


def test_sessions_merge_into_one_chat(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, PREV)
    m = _seed(db_url)
    command.upgrade(alembic_cfg, REV)

    sessions = run_sql(db_url, "SELECT id::text FROM chat_sessions ORDER BY id")
    assert sorted(r[0] for r in sessions) == sorted([ID["new"], ID["solo"]])

    cases = [
        (
            "merged chat keeps every message in time order, renumbered",
            ID["new"],
            [(m["o1"], 1), (m["n1"], 2), (m["o2"], 3), (m["n2"], 4)],
        ),
        ("a single session is untouched", ID["solo"], [(m["s1"], 1)]),
    ]
    for name, sid, want in cases:
        got = run_sql(
            db_url,
            f"SELECT id::text, message_index FROM chat_histories WHERE session_id = '{sid}' "
            "ORDER BY message_index",
        )
        assert got == want, name

    moved = run_sql(db_url, "SELECT DISTINCT session_id::text FROM prompt_classifications")
    assert moved == [(ID["new"],)], "classifications follow their messages"
    assert run_sql(db_url, "SELECT count(*) FROM session_analytics") == [(0,)], (
        "stale analytics dropped"
    )


def test_constraints(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, PREV)
    _seed(db_url)
    command.upgrade(alembic_cfg, REV)

    run_sql(db_url, f"UPDATE tasks SET ended_processed_at = now() WHERE id = '{ID['task']}'")
    run_sql(
        db_url,
        f"UPDATE chat_sessions SET completed_at = now(), completed_by = 'TASK_END' WHERE id = '{ID['new']}'",
    )
    refused = [
        (
            "a second chat for the same student and task",
            _session(str(uuid.uuid4()), U["student"], "2026-12-04T00:00:00Z"),
        ),
        (
            "completed_at without completed_by",
            f"UPDATE chat_sessions SET completed_at = now() WHERE id = '{ID['solo']}'",
        ),
        (
            "completed_by without completed_at",
            f"UPDATE chat_sessions SET completed_by = 'STUDENT' WHERE id = '{ID['solo']}'",
        ),
        (
            "an unknown completer",
            f"UPDATE chat_sessions SET completed_at = now(), completed_by = 'TEACHER' WHERE id = '{ID['solo']}'",
        ),
    ]
    for name, statement in refused:
        with pytest.raises(Exception) as err:
            run_sql(db_url, statement)
        assert isinstance(err.value, IntegrityError) or "invalid input value" in str(err.value), (
            name
        )


def test_downgrade_and_upgrade_again(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, PREV)
    _seed(db_url)
    command.upgrade(alembic_cfg, REV)
    command.downgrade(alembic_cfg, PREV)

    cols = run_sql(
        db_url,
        "SELECT column_name FROM information_schema.columns WHERE "
        "(table_name = 'chat_sessions' AND column_name IN ('completed_at', 'completed_by')) "
        "OR (table_name = 'tasks' AND column_name = 'ended_processed_at')",
    )
    assert cols == []
    assert run_sql(db_url, "SELECT to_regtype('chat_completed_by')") == [(None,)]
    # The unique rule is gone, so a second session is allowed again.
    run_sql(db_url, _session(str(uuid.uuid4()), U["student"], "2026-12-05T00:00:00Z"))
    # Upgrading again merges it.
    command.upgrade(alembic_cfg, REV)
    assert run_sql(
        db_url, f"SELECT count(*) FROM chat_sessions WHERE student_id = '{U['student']}'"
    ) == [(1,)]
