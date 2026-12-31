## Why

After `undo-reconciliation`, `balanced-ledger`, `undo-answers` and `transfer-answers` nothing reads or writes the old tables of refunds and of the wallet, and two lists of `OrderMoney` have no reader. A second set of books that nobody keeps would mislead the next person who looks for the truth. This is the last part of step M4 of
`plans/money-flows/plan.md` (sections 5 and 8).

## What Changes

- **BREAKING** (contract, no production): `OrderMoney.refunded_returns` and `valued_returns` with their messages go, and `PAYMENT_REFUND_SOURCE_LEGACY`.
- The tables `payment_refunds`, `cod_share_reversals`, `wallet_ledger`, `seller_wallets` and `wallet_transactions` and the column `payout_requests.ledger_entry_id` are dropped with their data.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `undo-contract`: the two fields of `OrderMoney` that go.
- `payment-user-erasure`: the column that goes.

## Impact

`contexts/payment/payment/internal/store` (`LedgerEntryID`), `contexts/payment/migrations/payment/0008_old_books`, `contracts/platform/{order,payment}/v1`, `contracts/buf.yaml`, `contexts/ordering/order` (`store/order_money.go`, `rpc/order_money.go`), `packages/web/contract`, the three apps (the word of the source LEGACY), `docs`, `e2e`.

## Non-goals

- `GetOrderSettlement` and `GetSellerWallet`: they stay, on the new ledger (M8).
- Renaming `PAYMENT_METHOD_MOCK_MOMO`, which section 12 of the plan does not name.

## Non-functional requirements

- `buf breaking` passes with named exceptions only; every removed number and name is reserved.
- A search over `apps`, `contexts`, `edge`, `packages`, `e2e`, `infra` and `docs` finds no removed name outside of ADRs, plans and archived changes.

## Data classification

personal data: none is added. The dropped tables held ids of sellers and orders of development data.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Data | Tampering: a table is dropped that something still reads | The search of task 2.2, `sqlguard`, and the whole test run on the migrated schema |

## Rollout and rollback

The last pull request part of the step, in the same release. The data of `payment_db` and `order_db` is reset with it on the owner's word: old rows are not copied, and no code reads them. The down file creates empty tables, for tests. No way back (owner, 2026-12-31).
