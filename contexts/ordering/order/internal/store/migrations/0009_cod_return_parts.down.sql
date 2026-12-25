DROP INDEX order_returns_xu_return_owed_idx;
DROP INDEX order_returns_unvalued_approved_idx;

ALTER TABLE order_returns
    DROP CONSTRAINT order_returns_valued_status_check,
    DROP CONSTRAINT order_returns_parts_check,
    DROP COLUMN xu_return_owed,
    DROP COLUMN valued_at,
    DROP COLUMN voucher_part,
    DROP COLUMN xu_part,
    DROP COLUMN cash_part;
