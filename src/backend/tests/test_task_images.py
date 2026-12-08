"""Revision c4a9e2d17f58: task images and rich-text instructions (D-009,
D-012). Plain-text instructions become HTML paragraphs, and come back as
text on downgrade."""

import uuid

from helpers import command, run_sql
from test_class_centric import ID, PREV, SEED

STORAGE = "b81e4f0c3a6d"
REV = "c4a9e2d17f58"


def _desc(db_url: str, task: str):
    return run_sql(db_url, f"SELECT description FROM tasks WHERE id = '{ID[task]}'")[0][0]


def test_instructions_become_html_and_back(clean_db, alembic_cfg, db_url):
    command.upgrade(alembic_cfg, PREV)
    run_sql(db_url, *SEED)
    command.upgrade(alembic_cfg, "5d2c7a91e4b3")
    run_sql(db_url, "DELETE FROM class_materials")  # b81e4f0c3a6d refuses rows
    command.upgrade(alembic_cfg, STORAGE)
    run_sql(
        db_url,
        "UPDATE tasks SET description = :d WHERE id = :id",
        params={"d": "Read p. 12 & answer:\nis a < b?\n\nShow your work.", "id": ID["TA"]},
    )
    run_sql(
        db_url,
        "UPDATE tasks SET description = :d WHERE id = :id",
        params={"d": "  \n ", "id": ID["TK2"]},
    )
    already = "<p>Already <strong>rich</strong>.</p>"
    run_sql(
        db_url,
        "UPDATE tasks SET description = :d WHERE id = :id",
        params={"d": already, "id": ID["TB"]},
    )

    command.upgrade(alembic_cfg, REV)
    assert (
        _desc(db_url, "TA")
        == "<p>Read p. 12 &amp; answer:<br>is a &lt; b?</p><p>Show your work.</p>"
    )
    assert _desc(db_url, "TK2") is None
    assert _desc(db_url, "TB") == already

    # An image row attaches to a task and goes with it.
    image = str(uuid.uuid4())
    run_sql(
        db_url,
        "INSERT INTO task_images (id, class_id, task_id, object_key, content_type, size_bytes) "
        f"VALUES ('{image}', '{ID['K1']}', '{ID['TA']}', 'task-images/k/i', 'image/png', 10)",
    )
    run_sql(
        db_url,
        "UPDATE tasks SET description = :d WHERE id = :id",
        params={
            "d": "<h2>Ramp</h2><ul><li>One</li><li>Two</li></ul>"
            f'<figure class="image"><img src="/task-images/{image}" alt="ramp"><figcaption>A 30° ramp</figcaption></figure>',
            "id": ID["TB"],
        },
    )

    command.downgrade(alembic_cfg, STORAGE)
    assert _desc(db_url, "TA") == "Read p. 12 & answer:\nis a < b?\n\nShow your work."
    assert _desc(db_url, "TB") == "Ramp\n\n- One\n- Two\n\n[Image: A 30° ramp]"
    assert run_sql(db_url, "SELECT to_regclass('public.task_images')") == [(None,)]

    command.upgrade(alembic_cfg, REV)
    assert (
        _desc(db_url, "TA")
        == "<p>Read p. 12 &amp; answer:<br>is a &lt; b?</p><p>Show your work.</p>"
    )
