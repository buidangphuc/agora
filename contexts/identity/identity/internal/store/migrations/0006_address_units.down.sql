DELETE FROM user_addresses;

ALTER TABLE user_addresses
    DROP COLUMN province_code,
    DROP COLUMN ward_code,
    ADD COLUMN ward TEXT NOT NULL DEFAULT '',
    ADD COLUMN district TEXT NOT NULL DEFAULT '',
    ADD COLUMN city TEXT NOT NULL;
