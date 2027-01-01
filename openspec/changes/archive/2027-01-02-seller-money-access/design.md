## Context

`G` = `edge/gateway/internal/edge`. Checked at `0b4efec27`. Messages, permission, refusals and owners of files are in the design of `seller-money-contract`, which is right where the two differ.

- Each call of `PaymentService` has a forwarder by hand in `G/payment.go`: `callRead` repeats on `UNAVAILABLE` up to `RETRY_MAX`, `callWrite` tries once (`G/forward.go:256,264`).
- `adminProcedures` (`G/policy.go:36`) maps a call to its permission. `requireProcedureScope` runs before every forwarder: visitor 401, signed in without the permission 403, and a permission of staff counts only for a principal of type user. The map has 73 entries; the README says 72.
- `internalRPCs` (`G/rpc_classification_test.go:14`) lists what the edge must not route. `seller-money-contract` puts the five new calls there.
- `payment` refuses a visitor by itself: `auth.RequirePrincipal` answers UNAUTHENTICATED for none and for an anonymous one (`packages/go/pkg/auth/auth.go:94`).

## The calls at the edge

| Call | Forwarded | Gate at the edge | Who decides in `payment` |
|---|---|---|---|
| `CreateAdjustment` | once (`callWrite`) | `wallet.adjust` | `wallet.adjust`, not for the own wallet |
| `ListAdjustments`, `ListReconciliationItems` | read | `wallet.adjust` | `wallet.adjust` |
| `ListSellerDebts` | read | `wallet.view` | `wallet.view` |
| `GetOrderStatement` | read | none | a seller who has something of the order in the books, or `payment.view`; visitor UNAUTHENTICATED; everybody else NOT_FOUND |
| `ResolvePayout` | once, as today | `payout.decide`, as today | `payout.decide`, not for the own payout; the path of a service goes |
| `ListPayouts` | read, as today | `payout.view`, as today | the same |

What the caller gets:

| Case | HTTP | Calls to `payment` |
|---|---|---|
| Visitor at one of the four staff calls | 401 | 0 |
| Seller, buyer, `admin` without the permission, a service with the name of the permission | 403 | 0 |
| A member with the permission, for the own payout or the own wallet | 403 from `payment`, without a reason | 1 |
| Another refusal of `payment` | its code, message and reason (`ErrorInfo`) unchanged | 1 |
| `payment` down, a read | 503 | 1 + `RETRY_MAX` |
| `payment` down, `CreateAdjustment` or `ResolvePayout` | 503 | 1 |

For INTERNAL, UNKNOWN, DATA_LOSS, UNAVAILABLE and DEADLINE_EXCEEDED the caller gets a fixed text, and the text of `payment` goes into `edge.upstream_error` (`G/forward.go:395`), where only the id of the caller is cut out. So no error text of these calls in `payment`, INTERNAL included, repeats an id, an amount, a transfer code or a reference; the details go to the log of `payment` only. That rule is kept and tested in `payment`; the edge test uses an error without such a value.

503 or 504 on a correction means "not known", not "not done". The client sends the same `idempotency_key` again. The gateway makes no key and compares none.

## Code

`G/policy.go`, a block beside the other calls of `payment`:

```go
paymentv1connect.PaymentServiceCreateAdjustmentProcedure:        staffperm.WalletAdjust,
paymentv1connect.PaymentServiceListAdjustmentsProcedure:         staffperm.WalletAdjust,
paymentv1connect.PaymentServiceListReconciliationItemsProcedure: staffperm.WalletAdjust,
paymentv1connect.PaymentServiceListSellerDebtsProcedure:         staffperm.WalletView,
```

`G/payment.go`: five methods in the form of `ListPayouts` and `ResolvePayout`. No check of their own.

Tests:

| File | Change |
|---|---|
| `policy_test.go` | the four procedures in `TestAdminProceduresPinnedSet` and in the map of `TestPromotionAndStaffPolicyEntries`; `wallet.view` and `wallet.adjust` in the admin of `TestRequireProcedureScope` |
| `finance_policy_test.go` | the four in `financeProcedures`, the two permissions in `members` |
| `old_scopes_test.go` | `TestAServiceWithAStaffNameIsRefused` also sends the four staff calls of `payment` as a service with the name of their permission: 403 and no call |
| `write_once_test.go` | `ListAdjustments`, `ListReconciliationItems`, `ListSellerDebts`, `GetOrderStatement` in `repeatableReads`; `CreateAdjustment` and `ResolvePayout` in `moneyAndStockWrites`; the two permissions in the token |
| `rpc_classification_test.go` | the five calls leave `internalRPCs`; the two permissions in the token |
| `principal_all_rpcs_test.go` | the two permissions in the token and in the expected scopes |
| `payout_queue_test.go` | the decision of the forward test is FAILED with a `failure`, and the typed `reason` goes, so that the removal of this field needs no edit here |
| `seller_money_test.go` (new) | the calls of `payoutUpstream` for the five, and the three tests of the spec. The correction carries `also_settles` and an expected balance of 0, the statement `other_seller_ids`, and both arrive unchanged |

## README of `gateway`

- The paragraph of `ListPayouts` and `ResolvePayout` gets the four staff calls with their permission and "one attempt" for `CreateAdjustment`; a sentence says that `GetOrderStatement` is a read without a gate and that `payment` decides.
- `PaymentService` `ResolvePayout` leaves the list of calls that answer 501. It is routed since `admin-payout-queue`.
- The number of gated calls is counted from the map at the merge (77 from this change alone; M7 adds one) and the four names join the list.

## README of `identity`

No code: a token takes its permissions from the groups, the owner has the whole catalogue (`contexts/identity/identity/internal/authz/scopes.go`), and a group with a permission but without its view is refused for every entry of the catalogue.

| Place | What it says |
|---|---|
| `StaffService.CreateStaffGroup` | `wallet.adjust` needs `wallet.view`. No group gets it by a migration: only an owner has it until he gives it. The person who decides payouts should not hold it too, while no second person is asked for (D6). Nobody corrects the own wallet or decides about the own payout, so an owner who also sells needs another member with `payout.decide` |
| `RequestAccountDeletion` | `WALLET_DEBT` ends when new sales cover the debt, or when staff with `wallet.adjust` book a repayment or a write-off in `payment`; a write-off waits until the seller has no open payout. A payout that is approved and not yet transferred counts as pending; one that failed is money in the wallet again |
| Account erasure | the same for a request that waits: the next tick after the debt ended erases the account. A bank that returns a payout later does not come back to `identity`; `payment` keeps that money apart |

## Tests and entries in `payment`

The delta of `finance-staff-access` is here, and its tests stand in files of other lanes. Each lane also edits the entry of its scenario in `contexts/payment/payment/FEATURES.yaml`, in its own block. So this change can be merged at any time after change 1 and is archived only after 2, 3 and 4.

| Lane | Tests |
|---|---|
| `payout-states` | `finance_rights_test.go`: `TestNoServiceResolvesAPayout` (`payment:write`, and a service with the name `payout.decide`, every outcome and `release_banned`), `TestNobodyDecidesTheOwnPayout`, `TestThePayoutHistoryIsMaskedForStaff` with five states, and the three older ones |
| `wallet-corrections` | `adjustment_test.go`, `debts_test.go` |
| `order-statement-and-loose-money` | `order_statement_test.go` |

## Files shared with M6 and M7

| File | Other step | At the merge |
|---|---|---|
| `policy.go`, `policy_test.go`, README count | M7: `CloseDisputeHold` with `dispute.decide` | keep both blocks, count again |
| `rpc_classification_test.go` | M7: its two calls of holds; M6: `RecordGoodsBack`, `ReturnStock` | each takes out only its own |
| `write_once_test.go` | M7: `CloseDisputeHold`; M6: `RecordGoodsBack` | keep all lines |
| `order.go` | M6 and M7 | M8 does not touch it |

## Decisions

- **No gate and no sign-in check for `GetOrderStatement`.** A gate would have to know whose order it is. `GetOrderSettlement` has a check for visitors at the edge (`G/payment.go:209`), but `payment` answers the same UNAUTHENTICATED, as for the reads of undos in `order`. One rule in one place.
- **`ListAdjustments` needs `wallet.adjust`, not `wallet.view`.** The list names what was corrected for which seller and is read before a correction is confirmed. `ListReconciliationItems` has the same permission: who cannot correct has no use for it. Who only reads wallets sees the corrections as lines of the wallet.
- **The requirement about finance rights no longer names `GetOrderSettlement`.** It states what holds at the end of the step. The older call keeps its rule and its test until the removals delete both.
- **The own payout is refused in `payment` and not at the edge.** The request names a payout and not its seller, so the edge would have to ask first. The role `admin` has the scopes of a seller and the whole catalogue, so the case is real: a return that never happened would pay the person twice.
- **No rule against holding `payout.decide` and `wallet.adjust` together.** There may be one person for money today. Neither permission works for the own money. The README warns; D6 is the real guard.

## Owner questions

None of its own. Q4 (the buyer does not read the statement) and Q5 (nobody decides about the own payout) are settled in `seller-money-contract` and kept in `payment`.
