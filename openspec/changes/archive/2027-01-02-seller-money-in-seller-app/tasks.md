Needs `seller-money-contract`. Runs beside changes 2 to 6 and 8, and is merged at any time after change 1. Work only in `apps/seller`, and run the formatter only from there. Each task is red first.

## 1. Calls

- [x] 1.1 Red: `lib/gateway/payment.test.ts`: the debt with and without a cause, a ledger page with its cursor and the order of a line, each new field of a payout, a failed read of each rejects; `getOrderStatement` with totals, entries and cash, a rate of 250 bps, amounts up to 2^53, NOT_FOUND as `none`, UNAVAILABLE and the limit of 2 s as `unavailable` (unit)
- [x] 1.2 Red: `payment.contract.test.ts` `getOrderStatement reads a generated GetOrderStatementResponse` (contract)
- [x] 1.3 `lib/gateway/payment.ts`; `getOrderSettlement` and `throwOnError` go

## 2. Wallet

- [x] 2.1 Red: `WalletDebtCard.test.tsx` with the table of section 5 (component, axe)
- [x] 2.2 Red: `domain/payout.test.ts` over the enums; `payoutHistory.test.tsx` with a paid, a failed, a returned and a rejected payout and one in PROCESSING (unit, component, axe)
- [x] 2.3 Red: `wallet.test.tsx`: a debt of which a part was written off beside its line, second page, link of a line, both addresses, a refused cursor, the failed balance without a debt, a foreign seller id in the address. `accounts.test.tsx` `slices the ledger by ?page= and links neighbours` goes; the mocks of the four wallet tests follow the new types (component, axe)
- [x] 2.4 `WalletEntryTable`, `WalletLedgerCard`, `WalletDebtCard`, `PayoutHistoryCard`, the page. The block with the amounts has no difference in `git diff`

## 3. Order

- [x] 3.1 Red: `OrderStatementCard.test.tsx` with each part of section 5, and an order that has only a correction; `orders/[id]/page.test.tsx`, `page.route.test.tsx` and `loading.test.tsx` with the new read (component, axe)
- [x] 3.2 `OrderStatementCard.tsx`, the page, the skeleton; `OrderSettlementCard.tsx` and its test go

## 4. Inbox

- [x] 4.1 Red then green: `/seller/wallet` in `notificationLinks.contract.test.ts`; the description in `notifications/page.test.tsx`

## 5. Docs and proof

- [x] 5.1 `FEATURES.yaml`: one entry for each scenario of the delta, and the entries of the scenarios that go are removed; README: the rows for `wallet`, `orders/[id]` and `notifications`
- [x] 5.2 `grep -rn "getOrderSettlement\|OrderSettlement\|resolutionReason" apps/seller/src` and `grep -rn "throwOnError" apps/seller/src/lib/gateway/payment.ts apps/seller/src/app/seller/wallet` are empty
- [x] 5.3 `npm run check` and `next build` in `apps/seller`
- [x] 5.4 `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

## 6. For `seller-money-e2e-and-removals`

No e2e code is written here. Section 2 of that change is in the same PR as this one and proves on the pages of this one:

- `admin/payout_queue.feature` `Payout queue: An admin completes one payout and rejects the other`: the transfer code and the reason, in the table "Lịch sử rút tiền"
- `admin/wallet_corrections.feature` `Wallet corrections: A correction opens a debt and a write-off closes it`: the card `wallet-debt`, and its absence
- `seller/order_statement.feature` `Order statement: A cash order says what the seller has in hand`: the card `order-statement-card`
