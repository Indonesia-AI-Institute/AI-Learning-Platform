-- A database stamped from Alembic still has alembic_version; a new one
-- never had it. Dropping it makes both the same (WP-15, D-033).

-- +goose Up
DROP TABLE IF EXISTS public.alembic_version;

-- +goose Down
-- Nothing to restore: Alembic no longer manages this schema.
SELECT 1;
