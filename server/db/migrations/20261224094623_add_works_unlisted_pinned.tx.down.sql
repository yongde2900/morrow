DROP INDEX works_feed;
CREATE INDEX works_feed ON works (published_at DESC, id DESC)
    WHERE status = 'published' AND owner_hidden_at IS NULL;
DROP INDEX works_pinned;
ALTER TABLE works DROP COLUMN pinned_at;
ALTER TABLE works DROP COLUMN unlisted_at;
