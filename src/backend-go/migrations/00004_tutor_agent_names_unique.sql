-- PRD p.8 (AGENT-FIELDS): a tutor agent's name is unique within its
-- visibility (WP-17, D-043 Q-e): Shared agents among Shared ones, a
-- teacher's Private agents among that teacher's. Case and outer spaces
-- are ignored. Existing duplicates stop the migration with their names
-- instead of renaming them: the app never made any before this release
-- except through a class copy, and the release check lists them first.

-- +goose Up
-- +goose StatementBegin
DO $$
DECLARE
    dup text;
BEGIN
    SELECT string_agg(format('%s (%s)', name, scope), ', ') INTO dup FROM (
        SELECT min(name) AS name,
               CASE WHEN is_shared THEN 'Shared' ELSE 'Private of ' || scope_owner::text END AS scope
        FROM (SELECT name, is_shared, CASE WHEN is_shared THEN NULL ELSE owner_id END AS scope_owner
              FROM tutor_agents) a
        GROUP BY is_shared, scope_owner, lower(btrim(name))
        HAVING count(*) > 1
    ) d;
    IF dup IS NOT NULL THEN
        RAISE EXCEPTION 'tutor agent names are not unique per visibility: %. Rename them, then run migrate again.', dup;
    END IF;
END
$$;
-- +goose StatementEnd

CREATE UNIQUE INDEX uq_tutor_agents_shared_name ON tutor_agents (lower(btrim(name))) WHERE is_shared;
CREATE UNIQUE INDEX uq_tutor_agents_private_name ON tutor_agents (owner_id, lower(btrim(name))) WHERE NOT is_shared;

-- +goose Down
DROP INDEX IF EXISTS uq_tutor_agents_private_name;
DROP INDEX IF EXISTS uq_tutor_agents_shared_name;
