CREATE SCHEMA attachment;

CREATE TABLE attachment.attachments (
    key          TEXT        PRIMARY KEY,
    uploaded_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    unused_since TIMESTAMPTZ
);
