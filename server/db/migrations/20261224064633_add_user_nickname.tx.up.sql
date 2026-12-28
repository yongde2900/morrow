ALTER TABLE users ADD COLUMN nickname text;
UPDATE users SET nickname = left(split_part(email, '@', 1), 30);
ALTER TABLE users ALTER COLUMN nickname SET NOT NULL;
