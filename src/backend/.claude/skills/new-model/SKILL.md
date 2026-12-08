---
name: new-model
description: Add a brand-new table to the shared schema — the SQLAlchemy model, its relationships, registering it for Alembic, and the migration. Use when asked to add a new database table. The Go API (src/backend-go) then gets its own model for the table.
---

# New backend model

`src/backend` is schema-only: the models exist so Alembic can see the
tables. The Go API (`src/backend-go`) is the only API and has its own
model structs for the same tables.

Read `src/backend/CLAUDE.md` first if you haven't already this session.

## Steps

1. **Create the model** in `src/backend/models/<resource>.py`, extending
   `BaseModel` (`src/backend/models/base.py`) — it already provides a
   UUID primary key and `created_at`/`updated_at`. Add `SoftDeleteMixin`
   too only if this resource genuinely needs soft-delete (most don't;
   check a sibling model before assuming it does). Use
   `sqlalchemy.dialects.postgresql.UUID(as_uuid=True)` for any foreign
   key — this codebase's models are Postgres-specific by design (see
   `src/backend/CLAUDE.md`'s note that tests need real Postgres, not
   SQLite, for exactly this reason). Follow `models/task.py` as the
   template for column and `relationship(..., back_populates=...)` style.

2. **Register the model in `src/backend/models/__init__.py`** — add an
   `from .<resource> import <Resource>` line. **This step is easy to
   forget and fails silently**: Alembic's `revision --autogenerate`
   detects new tables by importing everything `models/__init__.py`
   imports, not by scanning the `models/` directory. Skip this and
   `db-migrate`'s autogenerate step will produce an empty migration for
   your new table with no error explaining why.

3. **Add the reverse side of any relationship** on the model(s) it
   references (a `relationship(..., back_populates="...")` on both ends,
   not just the new model's side) — check every model named in a
   `ForeignKey(...)` call and add the matching relationship there too.

4. **Generate and review the initial migration** — use the `db-migrate`
   skill now that the model is registered. Confirm the generated
   migration actually creates the new table (if it comes back empty,
   step 2 was likely missed).

5. **Mirror the table in Go**: a struct in `src/backend-go/model/` with
   the same column names, then the repository, service and handler there.

## Before finishing

Confirm `alembic upgrade head` applies cleanly against a fresh database,
not just an already-migrated one — a new model with a bad `ForeignKey`
target (wrong table name, typo) fails at migration-apply time, not at
Python-import time, so a clean `import` doesn't prove the schema is
correct.
