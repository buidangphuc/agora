INSERT INTO erased_accounts (user_id) SELECT DISTINCT seller_id FROM payout_requests WHERE account_number = 'Đã xóa' AND account_name = 'Đã xóa' ON CONFLICT DO NOTHING;
UPDATE payout_requests SET account_number = '', account_name = '' WHERE seller_id IN (SELECT user_id FROM erased_accounts);
UPDATE payout_requests SET transfer_code = 'AGR' || upper(left(replace(gen_random_uuid()::text, '-', ''), 12)),
    approved_at = COALESCE(resolved_at, created_at), paid_at = COALESCE(resolved_at, created_at) WHERE status = 3 AND transfer_code = '';
UPDATE payout_requests SET reject_reason = 'other' WHERE status = 4 AND reject_reason = '';
ALTER TABLE payout_requests
    DROP COLUMN resolution_reason,
    ADD CONSTRAINT payout_requests_amount_check CHECK (amount > 0),
    ADD CONSTRAINT payout_requests_status_check CHECK (status IN (1, 2, 3, 4, 20)),
    ADD CONSTRAINT payout_requests_code_check CHECK ((status IN (2, 3, 20)) = (transfer_code <> '')
        AND (transfer_code = '' OR transfer_code ~ '^AGR[0-9A-HJKMNP-TV-Z]{12}$')),
    ADD CONSTRAINT payout_requests_paid_check CHECK (status <> 3 OR paid_at IS NOT NULL),
    ADD CONSTRAINT payout_requests_approved_check CHECK ((status IN (2, 3, 20)) = (approved_at IS NOT NULL)),
    ADD CONSTRAINT payout_requests_failure_check CHECK ((status = 20) = (failure <> '')),
    ADD CONSTRAINT payout_requests_reject_check CHECK ((status = 4) = (reject_reason <> '')),
    ADD CONSTRAINT payout_requests_unclaimed_check CHECK (NOT unclaimed OR status IN (4, 20));
