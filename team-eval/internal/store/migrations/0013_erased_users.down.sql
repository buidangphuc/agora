DROP INDEX IF EXISTS eval_review_items_user_idx;
ALTER TABLE eval_review_items DROP COLUMN IF EXISTS user_hmac;
DROP TABLE IF EXISTS eval_erased_users;
