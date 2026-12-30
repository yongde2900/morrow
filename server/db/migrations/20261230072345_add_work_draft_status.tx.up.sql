ALTER TABLE works DROP CONSTRAINT works_status_check;
ALTER TABLE works ADD CONSTRAINT works_status_check CHECK (status IN ('processing', 'failed', 'draft', 'published', 'hidden'));
