## Context

`P` = `contexts/payment/payment/internal`. Since `undo-answers` no code of `payment` names an old table of refunds or of the wallet: the comparison left them with `undo-reconciliation`, the wallet with `balanced-ledger`, the writers with `undo-answers`. `order` still fills `refunded_returns` and `valued_returns` of `OrderMoney`, which nobody reads.

The migration also closes the open items of the two rules that no longer exist.

## Migration `contexts/payment/migrations/payment/0009_old_books.up.sql`

```sql
UPDATE reconciliation_items SET resolved_at = now() WHERE resolved_at IS NULL AND rule IN ('return_refund', 'refund_entry');
ALTER TABLE payout_requests DROP COLUMN ledger_entry_id;
DROP TABLE wallet_ledger;
DROP TABLE cod_share_reversals;
DROP TABLE payment_refunds;
DROP TABLE wallet_transactions;
DROP TABLE seller_wallets;
```

`idx_payout_requests_ledger_entry_id` goes with its column. Stays: `cod_sales`, the only record of the cash of a sale, which the xu income and `cod_share` read; `released_orders`; `payment_transactions.refunded_amount` and `refunded_xu` with their CHECK against giving back too much.
Down: the tables, columns, checks and indexes of 0001, 0004, 0005 and 0006, empty.

## Contract

| File | Goes |
|---|---|
| `order.proto` | `RefundedReturn`, `ValuedReturn`; in `OrderMoney` `reserved 10, 12; reserved "refunded_returns", "valued_returns";` |
| `payment.proto` | `PAYMENT_REFUND_SOURCE_LEGACY`: `reserved 4; reserved "PAYMENT_REFUND_SOURCE_LEGACY";` |
| `contracts/buf.yaml` | `platform/payment/v1/payment.proto` joins `ENUM_VALUE_NO_DELETE`; `order.proto` is in `FIELD_NO_DELETE` and `MESSAGE_NO_DELETE` already |

Every value of `WalletTransactionType` stays: the list of a wallet still uses it (`balanced-ledger`). `SellerWallet` and `GetSellerWallet` stay, the gateway routes them. The message `WalletTransaction` has no user and goes; `payment.proto` is in `MESSAGE_NO_DELETE` already.

## Docs

- `docs/architecture/DATA_ARCHITECTURE.md` (payment tables, released orders, `undo_*`), `CONTEXT_MAP.md:32,90`, `ARCHITECTURE.md:72`: two types on `payment.events`, one more on `order.events`.
- `docs/adr/0009-payment-order-event-integration.md:67,74`: one line, `payment.events` carries `PaymentSettled` and `UndoMoneyChanged` (ADR-0029).
- `plans/money-flows/plan.md`: section 5 gets the names of the columns that were built; `run/wave-4.md` is written by the build. Its "Open" names at least: a release that got lost is sent again by hand; an undo that is wrong itself needs a release of `order` and a one-off command; xu and stock are not compared yet.

## Decisions

- The removal is a change of its own and the last one: a table is dropped only after a search over the merged code of all others finds no reader.
- The data goes with the tables. There is no production, and the development data of `order` and `payment` is reset with the step.
