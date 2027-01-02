-- The daily cleanup cannot see an Attachment used and dropped again between two
-- runs, so the write itself restarts its unused period.
CREATE FUNCTION attachment.keep_used() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE attachment.attachments SET unused_since = NULL
    WHERE unused_since IS NOT NULL
        AND (position(key IN NEW.body) > 0 OR position(key IN NEW.cover_image_url) > 0);
    RETURN NULL;
END;
$$;

CREATE TRIGGER keep_used_attachments AFTER INSERT OR UPDATE OF body, cover_image_url ON content.blogs
    FOR EACH ROW EXECUTE FUNCTION attachment.keep_used();
