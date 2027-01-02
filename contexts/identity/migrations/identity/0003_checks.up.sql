UPDATE users SET roles = ARRAY(SELECT r FROM unnest(roles) AS r WHERE r IN ('admin', 'buyer', 'labeler', 'seller', 'staff'))
WHERE NOT roles <@ ARRAY['admin', 'buyer', 'labeler', 'seller', 'staff']::text[];
UPDATE users SET status_reason = 'other'
WHERE status_reason NOT IN ('policy_violation', 'fraud', 'counterfeit', 'abuse', 'scam', 'spam', 'other', 'employment_ended', 'employment_restored', 'suspension_expired');
UPDATE users SET display_name = left(display_name, 100) WHERE char_length(display_name) > 100;

UPDATE user_addresses SET phone = regexp_replace(phone, '[ .()-]', '', 'g')
WHERE phone ~ '[ .()-]';
UPDATE user_addresses SET phone = regexp_replace(phone, '^(\+84|0084|84|0)([0-9]{9})$', '+84\2')
WHERE phone ~ '^(0084|84|0)[0-9]{9}$';
UPDATE user_addresses SET
    recipient_name = btrim(left(btrim(regexp_replace(recipient_name, '[[:cntrl:]]', ' ', 'g')), 80)),
    street = btrim(left(btrim(regexp_replace(street, '[[:cntrl:]]', ' ', 'g')), 200))
WHERE recipient_name <> btrim(left(btrim(regexp_replace(recipient_name, '[[:cntrl:]]', ' ', 'g')), 80))
   OR street <> btrim(left(btrim(regexp_replace(street, '[[:cntrl:]]', ' ', 'g')), 200));
DELETE FROM user_addresses WHERE phone !~ '^\+84[35789][0-9]{8}$' OR recipient_name = '' OR street = '';
UPDATE user_addresses SET is_default = true
WHERE id IN (
    SELECT DISTINCT ON (a.user_id) a.id FROM user_addresses a
    WHERE NOT EXISTS (SELECT 1 FROM user_addresses d WHERE d.user_id = a.user_id AND d.is_default)
    ORDER BY a.user_id, a.created_at DESC, a.id
);

DELETE FROM consents
WHERE purpose NOT IN ('ANALYTICS', 'MARKETING', 'PERSONALIZATION', 'TERMS', 'PRIVACY_POLICY', 'SELLER_TERMS')
   OR source NOT IN ('banner', 'register', 'account', 'seller_onboarding');
DELETE FROM account_mails WHERE purpose NOT IN ('VERIFY_EMAIL', 'RESET_PASSWORD');
DELETE FROM handoff_codes WHERE target_app NOT IN ('HANDOFF_APP_BUYER', 'HANDOFF_APP_SELLER');
UPDATE staff_groups SET name = left(name, 60), description = left(description, 300)
WHERE char_length(name) > 60 OR char_length(description) > 300;
DELETE FROM staff_group_permissions WHERE permission NOT IN ('audit.view', 'campaign.edit', 'campaign.view', 'cod_flag.decide', 'cod_flag.view', 'dispute.decide', 'dispute.view', 'eval.admin', 'eval.label', 'insight.view', 'kyc.decide', 'kyc.open_document', 'kyc.view', 'moderation.decide', 'moderation.view', 'order.edit', 'order.force_cancel', 'order.view', 'payment.refund', 'payment.view', 'payout.decide', 'payout.view', 'plan.view', 'referral.decide', 'referral.view', 'refund.decide', 'refund.view', 'report.decide', 'report.view', 'return.decide', 'return.view', 'review.hide', 'review.view', 'shipment.edit', 'shipment.view', 'shop.suspend', 'shop.view', 'user.set_status', 'user.view', 'voucher.edit', 'voucher.view', 'wallet.adjust', 'wallet.view', 'xu.view');

ALTER TABLE users
    ADD CONSTRAINT users_roles_check CHECK (roles <@ ARRAY['admin', 'buyer', 'labeler', 'seller', 'staff']::text[]),
    ADD CONSTRAINT users_status_reason_check CHECK (status_reason IN ('policy_violation', 'fraud', 'counterfeit', 'abuse', 'scam', 'spam', 'other', 'employment_ended', 'employment_restored', 'suspension_expired')),
    ADD CONSTRAINT users_display_name_check CHECK (char_length(display_name) <= 100);
ALTER TABLE user_addresses
    ADD CONSTRAINT user_addresses_phone_check CHECK (phone ~ '^\+84[35789][0-9]{8}$'),
    ADD CONSTRAINT user_addresses_recipient_name_check CHECK (char_length(recipient_name) BETWEEN 1 AND 80 AND recipient_name !~ '[[:cntrl:]]'),
    ADD CONSTRAINT user_addresses_street_check CHECK (char_length(street) BETWEEN 1 AND 200 AND street !~ '[[:cntrl:]]');
ALTER TABLE consents
    ADD CONSTRAINT consents_purpose_check CHECK (purpose IN ('ANALYTICS', 'MARKETING', 'PERSONALIZATION', 'TERMS', 'PRIVACY_POLICY', 'SELLER_TERMS')),
    ADD CONSTRAINT consents_source_check CHECK (source IN ('banner', 'register', 'account', 'seller_onboarding'));
ALTER TABLE account_mails
    ADD CONSTRAINT account_mails_purpose_check CHECK (purpose IN ('VERIFY_EMAIL', 'RESET_PASSWORD'));
ALTER TABLE handoff_codes
    ADD CONSTRAINT handoff_codes_target_app_check CHECK (target_app IN ('HANDOFF_APP_BUYER', 'HANDOFF_APP_SELLER'));
ALTER TABLE staff_groups
    ADD CONSTRAINT staff_groups_name_check CHECK (char_length(name) <= 60),
    ADD CONSTRAINT staff_groups_description_check CHECK (char_length(description) <= 300);
ALTER TABLE staff_group_permissions
    ADD CONSTRAINT staff_group_permissions_permission_check CHECK (permission IN ('audit.view', 'campaign.edit', 'campaign.view', 'cod_flag.decide', 'cod_flag.view', 'dispute.decide', 'dispute.view', 'eval.admin', 'eval.label', 'insight.view', 'kyc.decide', 'kyc.open_document', 'kyc.view', 'moderation.decide', 'moderation.view', 'order.edit', 'order.force_cancel', 'order.view', 'payment.refund', 'payment.view', 'payout.decide', 'payout.view', 'plan.view', 'referral.decide', 'referral.view', 'refund.decide', 'refund.view', 'report.decide', 'report.view', 'return.decide', 'return.view', 'review.hide', 'review.view', 'shipment.edit', 'shipment.view', 'shop.suspend', 'shop.view', 'user.set_status', 'user.view', 'voucher.edit', 'voucher.view', 'wallet.adjust', 'wallet.view', 'xu.view'));
