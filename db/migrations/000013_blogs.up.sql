CREATE TABLE content.blogs (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    slug            TEXT        NOT NULL CONSTRAINT blogs_slug_key UNIQUE,
    title           TEXT        NOT NULL CHECK (title <> ''),
    tldr            TEXT        NOT NULL,
    body            TEXT        NOT NULL,
    tags            TEXT[]      NOT NULL,
    cover_image_url TEXT        NOT NULL,
    cover_image_alt TEXT        NOT NULL,
    reading_minutes INTEGER     CHECK (reading_minutes >= 1),
    published_on    DATE,
    status          TEXT        NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'ready')),
    first_ready_at  TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT blogs_ready_complete CHECK (status = 'draft' OR (
        tldr <> '' AND body <> '' AND reading_minutes IS NOT NULL AND published_on IS NOT NULL
        AND first_ready_at IS NOT NULL AND (cover_image_url = '' OR cover_image_alt <> '')))
);

-- Row-level, unlike the other Content: a change that stays within Draft must not count.
CREATE TRIGGER touch_publish_state_insert AFTER INSERT ON content.blogs
    FOR EACH ROW WHEN (NEW.status = 'ready') EXECUTE FUNCTION content.touch_publish_state();
CREATE TRIGGER touch_publish_state_update AFTER UPDATE ON content.blogs
    FOR EACH ROW WHEN (OLD.status = 'ready' OR NEW.status = 'ready') EXECUTE FUNCTION content.touch_publish_state();
CREATE TRIGGER touch_publish_state_delete AFTER DELETE ON content.blogs
    FOR EACH ROW WHEN (OLD.status = 'ready') EXECUTE FUNCTION content.touch_publish_state();
CREATE TRIGGER touch_publish_state_truncate AFTER TRUNCATE ON content.blogs
    FOR EACH STATEMENT EXECUTE FUNCTION content.touch_publish_state();
