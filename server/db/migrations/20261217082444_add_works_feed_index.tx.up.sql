CREATE INDEX works_feed ON works (published_at DESC, id DESC)
    WHERE status = 'published' AND owner_hidden_at IS NULL;
