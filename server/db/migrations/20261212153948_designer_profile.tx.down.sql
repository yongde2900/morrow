DROP TABLE designer_services;

ALTER TABLE designers
    DROP COLUMN line_id,
    DROP COLUMN phone,
    DROP COLUMN booking_url,
    DROP COLUMN hidden_at;
