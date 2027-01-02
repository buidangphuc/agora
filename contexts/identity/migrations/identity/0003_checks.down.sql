ALTER TABLE staff_group_permissions DROP CONSTRAINT staff_group_permissions_permission_check;
ALTER TABLE staff_groups DROP CONSTRAINT staff_groups_name_check, DROP CONSTRAINT staff_groups_description_check;
ALTER TABLE handoff_codes DROP CONSTRAINT handoff_codes_target_app_check;
ALTER TABLE account_mails DROP CONSTRAINT account_mails_purpose_check;
ALTER TABLE consents DROP CONSTRAINT consents_purpose_check, DROP CONSTRAINT consents_source_check;
ALTER TABLE user_addresses
    DROP CONSTRAINT user_addresses_phone_check,
    DROP CONSTRAINT user_addresses_recipient_name_check,
    DROP CONSTRAINT user_addresses_street_check;
ALTER TABLE users
    DROP CONSTRAINT users_roles_check,
    DROP CONSTRAINT users_status_reason_check,
    DROP CONSTRAINT users_display_name_check;
