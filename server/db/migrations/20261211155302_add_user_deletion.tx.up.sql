ALTER TABLE users
    ADD COLUMN deletion_requested_at timestamptz,
    ADD COLUMN deletion_scheduled_at timestamptz,
    ADD CONSTRAINT users_deletion_check CHECK ((deletion_requested_at IS NULL) = (deletion_scheduled_at IS NULL));

CREATE INDEX users_deletion_scheduled ON users (deletion_scheduled_at) WHERE deletion_scheduled_at IS NOT NULL;

-- 刪除帳號要由各領域自己刪資料，不靠 cascade。
ALTER TABLE designer_applications
    DROP CONSTRAINT designer_applications_user_id_fkey,
    ADD CONSTRAINT designer_applications_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id);

ALTER TABLE designers
    DROP CONSTRAINT designers_user_id_fkey,
    ADD CONSTRAINT designers_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id);
