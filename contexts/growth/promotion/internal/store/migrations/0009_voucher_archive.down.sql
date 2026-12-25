ALTER TABLE voucher_reservations
    DROP CONSTRAINT voucher_reservations_voucher_id_fkey,
    ADD CONSTRAINT voucher_reservations_voucher_id_fkey FOREIGN KEY (voucher_id) REFERENCES vouchers (id) ON DELETE CASCADE;

ALTER TABLE vouchers DROP COLUMN archived_at;
