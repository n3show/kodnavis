-- name: GetSchemaMetadata :one
SELECT id, created_at
FROM schema_metadata
ORDER BY created_at DESC
LIMIT 1;
