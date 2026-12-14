-- name: CreateUser :one
INSERT INTO users (email, password_hash, role)
VALUES (sqlc.arg(email), sqlc.arg(password_hash), sqlc.arg(role))
RETURNING id, email, password_hash, role, is_active, created_at;

-- name: GetUserByEmail :one
SELECT id, email, password_hash, role, is_active, created_at
FROM users
WHERE lower(email) = lower(sqlc.arg(email));

-- name: GetUserByID :one
SELECT id, email, password_hash, role, is_active, created_at
FROM users
WHERE id = sqlc.arg(id);

-- name: UpdateUserPassword :exec
UPDATE users
SET password_hash = sqlc.arg(password_hash)
WHERE id = sqlc.arg(id);

-- name: CreateSession :one
INSERT INTO sessions (user_id, token_hash, expires_at, ip, user_agent)
VALUES (
    sqlc.arg(user_id),
    sqlc.arg(token_hash),
    sqlc.arg(expires_at),
    NULLIF(sqlc.arg(ip), '')::inet,
    sqlc.arg(user_agent)
)
RETURNING id, user_id, token_hash, expires_at, created_at, ip::text AS ip, user_agent;

-- name: GetSessionByHash :one
SELECT s.id AS session_id, u.id AS user_id, u.email, u.role, u.is_active
FROM sessions s JOIN users u ON u.id = s.user_id
WHERE s.token_hash = sqlc.arg(token_hash)
  AND s.expires_at > now()
  AND u.is_active;

-- name: DeleteSessionByHash :exec
DELETE FROM sessions WHERE token_hash = sqlc.arg(token_hash);

-- name: DeleteSessionByHashForUser :exec
DELETE FROM sessions
WHERE token_hash = sqlc.arg(token_hash)
  AND user_id = sqlc.arg(user_id);

-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id = sqlc.arg(user_id);

-- name: DeleteExpiredSessions :execrows
DELETE FROM sessions WHERE expires_at <= now();
