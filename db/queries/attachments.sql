-- name: CreateAttachment :exec
INSERT INTO attachment.attachments (key) VALUES ($1);

-- name: MarkAttachmentUsage :exec
-- Touches only rows whose state flipped: used again, or newly unused.
UPDATE attachment.attachments a
SET unused_since = CASE WHEN a.unused_since IS NULL THEN now() END
WHERE (a.unused_since IS NOT NULL) = EXISTS (
    SELECT 1 FROM content.blogs b
    WHERE position(a.key IN b.body) > 0 OR position(a.key IN b.cover_image_url) > 0);

-- name: ListExpiredAttachments :many
SELECT a.key FROM attachment.attachments a, content.publish_state p
WHERE a.unused_since <= now() - interval '7 days' AND p.published_at > a.unused_since
ORDER BY a.unused_since;

-- name: IsAttachmentUsed :one
SELECT EXISTS (
    SELECT 1 FROM content.blogs
    WHERE position(sqlc.arg(key)::text IN body) > 0 OR position(sqlc.arg(key)::text IN cover_image_url) > 0);

-- name: DeleteAttachment :exec
DELETE FROM attachment.attachments WHERE key = $1;
