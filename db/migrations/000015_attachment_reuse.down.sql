DROP TRIGGER keep_used_attachments ON content.blogs;
DROP FUNCTION attachment.keep_used();
DROP FUNCTION attachment.used_in(TEXT, TEXT, TEXT);
