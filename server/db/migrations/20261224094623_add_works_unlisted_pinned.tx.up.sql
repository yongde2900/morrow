ALTER TABLE works ADD COLUMN unlisted_at timestamptz;
ALTER TABLE works ADD COLUMN pinned_at timestamptz;
-- 設計師頁和作品管理頁先取置頂的作品。
CREATE INDEX works_pinned ON works (designer_id, pinned_at DESC) WHERE pinned_at IS NOT NULL;
DROP INDEX works_feed;
CREATE INDEX works_feed ON works (published_at DESC, id DESC)
    WHERE status = 'published' AND unlisted_at IS NULL AND owner_hidden_at IS NULL;
