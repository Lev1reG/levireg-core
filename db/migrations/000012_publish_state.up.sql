-- Exactly one row: id is pinned to true. version counts Content writes;
-- published_version is the version the last Publish saw. A counter, not
-- timestamps, so app/DB clock skew cannot hide a change.
CREATE TABLE content.publish_state (
    id                BOOLEAN     PRIMARY KEY DEFAULT true CHECK (id),
    version           BIGINT      NOT NULL DEFAULT 1,
    published_version BIGINT      NOT NULL DEFAULT 0,
    changed_at        TIMESTAMPTZ,
    published_at      TIMESTAMPTZ
);

INSERT INTO content.publish_state DEFAULT VALUES;

CREATE FUNCTION content.touch_publish_state() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE content.publish_state SET version = version + 1, changed_at = now();
    RETURN NULL;
END;
$$;

-- Statement-level so a reorder bumps once, not once per row.
CREATE TRIGGER touch_publish_state AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE ON content.hero
    FOR EACH STATEMENT EXECUTE FUNCTION content.touch_publish_state();
CREATE TRIGGER touch_publish_state AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE ON content.work_experiences
    FOR EACH STATEMENT EXECUTE FUNCTION content.touch_publish_state();
CREATE TRIGGER touch_publish_state AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE ON content.education
    FOR EACH STATEMENT EXECUTE FUNCTION content.touch_publish_state();
CREATE TRIGGER touch_publish_state AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE ON content.projects
    FOR EACH STATEMENT EXECUTE FUNCTION content.touch_publish_state();
CREATE TRIGGER touch_publish_state AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE ON content.milestones
    FOR EACH STATEMENT EXECUTE FUNCTION content.touch_publish_state();
