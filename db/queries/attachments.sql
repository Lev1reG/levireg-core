-- name: CreateAttachment :exec
INSERT INTO attachment.attachments (key) VALUES ($1);

-- name: MarkAttachmentUsage :exec
-- Touches only rows whose state flipped: used again, or newly unused.
UPDATE attachment.attachments a
SET unused_since = CASE WHEN a.unused_since IS NULL THEN now() END
WHERE (a.unused_since IS NOT NULL) = EXISTS (
    SELECT 1 FROM content.blogs b WHERE attachment.used_in(a.key, b.body, b.cover_image_url));

-- name: ListExpiredAttachments :many
-- With key set, answers only whether that one is still expired.
SELECT a.key FROM attachment.attachments a, content.publish_state p
WHERE a.unused_since <= now() - interval '7 days' AND p.published_at > a.unused_since
    AND (sqlc.narg(key)::text IS NULL OR a.key = sqlc.narg(key))
ORDER BY a.unused_since;

-- name: DeleteAttachment :exec
DELETE FROM attachment.attachments WHERE key = $1;
