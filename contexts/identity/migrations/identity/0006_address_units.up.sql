DELETE FROM user_addresses;

ALTER TABLE user_addresses
    DROP COLUMN ward,
    DROP COLUMN district,
    DROP COLUMN city,
    ADD COLUMN province_code INTEGER NOT NULL CHECK (province_code > 0),
    ADD COLUMN ward_code TEXT NOT NULL CHECK (ward_code ~ '^[0-9]{5}$');
