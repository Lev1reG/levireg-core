-- The one rule for "this Blog uses that Attachment".
CREATE FUNCTION attachment.used_in(key TEXT, body TEXT, cover_image_url TEXT) RETURNS BOOLEAN
    LANGUAGE sql IMMUTABLE AS $$ SELECT position(key IN body) > 0 OR position(key IN cover_image_url) > 0 $$;

-- The daily cleanup cannot see an Attachment used and dropped again between two
-- runs, so the write itself restarts its unused period.
CREATE FUNCTION attachment.keep_used() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE attachment.attachments SET unused_since = NULL
    WHERE unused_since IS NOT NULL
        AND attachment.used_in(key, NEW.body, NEW.cover_image_url);
    RETURN NULL;
END;
$$;

CREATE TRIGGER keep_used_attachments AFTER INSERT OR UPDATE OF body, cover_image_url ON content.blogs
    FOR EACH ROW EXECUTE FUNCTION attachment.keep_used();
