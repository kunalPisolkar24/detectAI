-- name: RegisterUser :exec
SELECT register_user(
    sqlc.arg(id),
    sqlc.arg(identity_id),
    sqlc.arg(email),
    sqlc.arg(password_hash),
    sqlc.arg(first_name),
    sqlc.arg(last_name),
    sqlc.arg(name),
    sqlc.arg(image),
    sqlc.arg(session_id),
    sqlc.arg(token_hash),
    sqlc.arg(expires_at)
);

-- name: RegisterOAuthUser :exec
SELECT register_oauth_user(
    sqlc.arg(id),
    sqlc.arg(identity_id),
    sqlc.arg(email),
    sqlc.arg(email_verified_at),
    sqlc.arg(first_name),
    sqlc.arg(last_name),
    sqlc.arg(name),
    sqlc.arg(image),
    sqlc.arg(provider),
    sqlc.arg(provider_account_id),
    sqlc.arg(session_id),
    sqlc.arg(token_hash),
    sqlc.arg(expires_at)
);

-- name: CreateSession :exec
SELECT sessions_create(sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(token_hash), sqlc.arg(expires_at));

-- name: GetSessionByID :one
SELECT s.id::uuid AS id,
       s.user_id::uuid AS user_id,
       s.token_hash::bytea AS token_hash,
       s.expires_at::timestamptz AS expires_at,
       s.revoked_at::timestamptz AS revoked_at,
       s.created_at::timestamptz AS created_at,
       s.updated_at::timestamptz AS updated_at,
       s.token_version::integer AS token_version
FROM sessions_get_by_id(sqlc.arg(id)) AS s;

-- name: RotateSession :one
SELECT sessions_rotate(
    sqlc.arg(id),
    sqlc.arg(new_hash),
    sqlc.arg(expected_version),
    sqlc.arg(new_expires_at)
);

-- name: RevokeSession :exec
SELECT sessions_revoke(sqlc.arg(id), sqlc.arg(user_id));

-- name: RevokeAllSessionsForUser :exec
SELECT sessions_revoke_all_for_user(sqlc.arg(user_id));

-- name: CleanupExpiredSessions :one
SELECT sessions_cleanup_expired(sqlc.arg(batch_limit));
