DROP FUNCTION IF EXISTS sessions_cleanup_expired(integer);
DROP FUNCTION IF EXISTS sessions_delete_expired(uuid);
DROP FUNCTION IF EXISTS sessions_revoke_all_for_user(uuid);
DROP FUNCTION IF EXISTS sessions_revoke(uuid, uuid);
DROP FUNCTION IF EXISTS sessions_rotate(uuid, bytea, integer, timestamptz);
DROP FUNCTION IF EXISTS sessions_get_by_id(uuid);
DROP FUNCTION IF EXISTS sessions_create(uuid, uuid, bytea, timestamptz);
DROP FUNCTION IF EXISTS register_user(uuid, text, text, text, text, text, text, uuid, bytea, timestamptz);

DROP TABLE IF EXISTS sessions;
