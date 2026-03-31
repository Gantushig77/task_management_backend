-- name: CreateEmailVerificationToken :one
INSERT INTO email_verification_tokens (user_id, token_hash, expires_at)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetEmailVerificationTokenByHash :one
SELECT * FROM email_verification_tokens
WHERE token_hash = $1
LIMIT 1;

-- name: MarkEmailVerificationTokenUsed :one
UPDATE email_verification_tokens
SET used_at = now()
WHERE id = $1
RETURNING *;

-- name: VerifyUserEmail :one
UPDATE users
SET email_verified_at = now(), updated_at = now()
WHERE id = $1
RETURNING *;

