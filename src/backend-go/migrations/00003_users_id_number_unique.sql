-- PRD p.3 and AS-1: a user ID number is unique. Uniqueness ignores case,
-- like connection names. Before the index can exist, existing duplicates
-- are renamed (WP-17, D-043 plan Q-1 = A): the oldest account keeps its
-- ID, each later one gets "-2", "-3" ... and a NOTICE names it, so the
-- admin can correct it with Edit account. An empty ID becomes NULL.

-- +goose Up
-- +goose StatementBegin
DO $$
DECLARE
    r record;
BEGIN
    UPDATE users SET id_number = NULL WHERE btrim(id_number) = '';

    FOR r IN
        SELECT id, id_number, n FROM (
            SELECT id, id_number,
                   ROW_NUMBER() OVER (PARTITION BY lower(id_number) ORDER BY created_at, id) AS n
            FROM users
            WHERE id_number IS NOT NULL
        ) d
        WHERE n > 1
        ORDER BY lower(id_number), n
    LOOP
        UPDATE users
           SET id_number = left(r.id_number, 32 - length('-' || r.n)) || '-' || r.n,
               updated_at = now()
         WHERE id = r.id;
        RAISE NOTICE 'duplicate ID number % on user %: now %', r.id_number, r.id,
            left(r.id_number, 32 - length('-' || r.n)) || '-' || r.n;
    END LOOP;
END
$$;
-- +goose StatementEnd

CREATE UNIQUE INDEX uq_users_id_number ON users (lower(id_number));

-- +goose Down
-- The renamed duplicates keep their suffix: nothing records the old value
-- apart from the migration log.
DROP INDEX IF EXISTS uq_users_id_number;
