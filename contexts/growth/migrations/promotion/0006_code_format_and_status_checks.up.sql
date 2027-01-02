WITH cleaned AS (
    SELECT id, regexp_replace(upper(code), '[^A-Z0-9]', '', 'g') AS code
    FROM vouchers
    WHERE code !~ '^[A-Z0-9]{3,32}$'
), ranked AS (
    SELECT id, code, count(*) OVER (PARTITION BY code) AS twins
    FROM cleaned
)
UPDATE vouchers v
SET code = CASE
        WHEN r.twins = 1 AND r.code ~ '^[A-Z0-9]{3,32}$' AND NOT EXISTS (SELECT 1 FROM vouchers o WHERE o.code = r.code) THEN r.code
        ELSE 'V' || upper(substr(md5(v.id), 1, 31))
    END,
    updated_at = now()
FROM ranked r
WHERE v.id = r.id;
ALTER TABLE vouchers ADD CONSTRAINT vouchers_code_format_check CHECK (code ~ '^[A-Z0-9]{3,32}$');

UPDATE voucher_reservations SET status = 'released' WHERE status NOT IN ('reserved', 'committed', 'released');
ALTER TABLE voucher_reservations ADD CONSTRAINT voucher_reservations_status_check CHECK (status IN ('reserved', 'committed', 'released'));

UPDATE flash_sale_holds SET status = 'released', released_at = COALESCE(released_at, now()) WHERE status NOT IN ('reserved', 'committed', 'released');
ALTER TABLE flash_sale_holds ADD CONSTRAINT flash_sale_holds_status_check CHECK (status IN ('reserved', 'committed', 'released'));

UPDATE seller_subscriptions SET status = 'expired' WHERE status NOT IN ('active', 'expired', 'cancelled');
ALTER TABLE seller_subscriptions ADD CONSTRAINT seller_subscriptions_status_check CHECK (status IN ('active', 'expired', 'cancelled'));

UPDATE promotion_account_status SET status = 'active' WHERE status NOT IN ('active', 'restricted', 'suspended', 'banned');
ALTER TABLE promotion_account_status ADD CONSTRAINT promotion_account_status_status_check CHECK (status IN ('active', 'restricted', 'suspended', 'banned'));

UPDATE promotion_shop_status SET status = 'active' WHERE status NOT IN ('active', 'closed', 'suspended');
ALTER TABLE promotion_shop_status ADD CONSTRAINT promotion_shop_status_status_check CHECK (status IN ('active', 'closed', 'suspended'));

UPDATE new_user_voucher_state SET verdict = '' WHERE verdict NOT IN ('', 'attributed', 'rejected');
ALTER TABLE new_user_voucher_state ADD CONSTRAINT new_user_voucher_state_verdict_check CHECK (verdict IN ('', 'attributed', 'rejected'));

UPDATE ad_campaigns SET status = 3 WHERE status NOT IN (1, 2, 3, 4);
ALTER TABLE ad_campaigns ADD CONSTRAINT ad_campaigns_status_check CHECK (status IN (1, 2, 3, 4));
