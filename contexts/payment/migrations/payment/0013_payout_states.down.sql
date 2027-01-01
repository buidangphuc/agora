ALTER TABLE payout_requests
    DROP CONSTRAINT payout_requests_unclaimed_check,
    DROP CONSTRAINT payout_requests_reject_check,
    DROP CONSTRAINT payout_requests_failure_check,
    DROP CONSTRAINT payout_requests_approved_check,
    DROP CONSTRAINT payout_requests_paid_check,
    DROP CONSTRAINT payout_requests_code_check,
    DROP CONSTRAINT payout_requests_status_check,
    DROP CONSTRAINT payout_requests_amount_check,
    ADD COLUMN resolution_reason VARCHAR(200);
UPDATE payout_requests SET account_number = 'Đã xóa', account_name = 'Đã xóa' WHERE seller_id IN (SELECT user_id FROM erased_accounts);
