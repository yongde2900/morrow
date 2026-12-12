ALTER TABLE designers
    DROP CONSTRAINT designers_user_id_fkey,
    ADD CONSTRAINT designers_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE;

ALTER TABLE designer_applications
    DROP CONSTRAINT designer_applications_user_id_fkey,
    ADD CONSTRAINT designer_applications_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE;

DROP INDEX users_deletion_scheduled;

ALTER TABLE users
    DROP CONSTRAINT users_deletion_check,
    DROP COLUMN deletion_requested_at,
    DROP COLUMN deletion_scheduled_at;
