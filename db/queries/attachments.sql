-- name: CreateAttachment :exec
INSERT INTO attachment.attachments (key) VALUES ($1);
