## Decisions

- Payout debit reference: `payout:` + sha256 hex of `seller_id|key` (71 chars, under the 96-char reference column); the raw key lives only in `payout_requests.idempotency_key` with a unique index on `(seller_id, idempotency_key)`. The debit and the payout row are inserted in one transaction, so a key present in `payout_requests` always has its debit.
- REJECTED resolve: the original debit entry becomes REJECTED and a +amount `PAYOUT` entry (status REJECTED, reference `payout-reject:<payout_id>`) is appended; this reuses the sign rule that already allows a positive REJECTED `PAYOUT` row, so no sign-check change is needed for it. Balance stays `SUM(amount)`.
- Clawback share is derived, not stored: `ORDER_SETTLEMENT.amount - payment.amount`. Rounding reuses the reversal function shape (`round_half_up`, capped at the share).
- Settle precondition lives at the single settle step after the order re-read, so every settle path shares it. A CANCELLED order keeps its existing void behaviour.
- E2E: `ResolvePayout` has no gateway route, so its end-to-end proof is the Docker-backed Postgres integration tests listed in the scenarios.
