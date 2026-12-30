UPDATE works SET status = 'processing' WHERE status = 'draft';
ALTER TABLE works DROP CONSTRAINT works_status_check;
ALTER TABLE works ADD CONSTRAINT works_status_check CHECK (status IN ('processing', 'failed', 'published', 'hidden'));
