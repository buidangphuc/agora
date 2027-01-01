## Why

`seller-money-contract` adds five calls about the seller's money. Until `gateway` forwards them, the two apps get 501, and until the edge names a permission for the four staff calls, only `payment` stands between a stranger and a correction of a wallet.
Step M8 of `plans/money-flows/plan.md`, sections 8 and 9: who may call, seen from the edge, and the one place that says who of the staff reads and decides on money.

initiative: money-flows

## What Changes

- `gateway` forwards `CreateAdjustment` once and never again, and `ListAdjustments`, `ListReconciliationItems`, `ListSellerDebts` and `GetOrderStatement` as reads that may be repeated.
- The edge asks for `wallet.adjust` at the first three and for `wallet.view` at the fourth. `GetOrderStatement` is shared by sellers and staff, so it has no gate at the edge and `payment` decides.
- The main requirement about finance rights says what holds after the step: who corrects a wallet, who reads debts and statements, that a payout is decided by a person and by no service, that nobody decides about the own payout or corrects the own wallet, and for which payouts staff see the full account number.
- The READMEs of `gateway` and `identity`. `gateway` lists `ResolvePayout` among the calls that answer 501, which is wrong today. `identity` says who holds `wallet.adjust` and what ends a wallet debt that stops a deletion.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `edge-route-policy`: the four staff calls in the policy, the routes of all five, the decisions of a payout with their new facts.
- `finance-staff-access`: corrections, debts and the statement; no service resolves a payout, and no member the own one.

## Impact

`edge/gateway/internal/edge/{payment,policy}.go` and tests, `edge/gateway/{README.md,FEATURES.yaml}`, `contexts/identity/identity/README.md`. No code and no migration of `identity`, no setting, no topic, no new upstream.

## Non-goals

- The rules inside `payment`: states of a payout (`payout-states`), corrections and debts (`wallet-corrections`), the statement (`order-statement-and-loose-money`).
- The permission `wallet.adjust` itself and its labels (`seller-money-contract`); the pages and the menu (`seller-money-in-admin-app`).
- Removing `GetOrderSettlement` from the edge (`seller-money-e2e-and-removals`).
- A second person for a correction (D6), and a rule that one person may not hold both `payout.decide` and `wallet.adjust`.

## Non-functional requirements

- A correction reaches `payment` at most once for each request of a client, also when `payment` answers `UNAVAILABLE` and the gateway may repeat reads 2 times.
- A refusal at the edge costs no call to `payment`.
- The gateway writes no bank reference, seller id or amount of these calls into a log line.

## Data classification

personal data: ids of sellers, buyers and orders pass through, as today. The bank reference of a repayment and the transfer code of a payout pass through in a request or an answer. The gateway stores none of it and logs none of it.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Seller's wallet | Elevation of privilege: a member who reads wallets, a seller or a service token corrects a wallet | `wallet.adjust` at the edge and again in `payment`; a permission of staff never opens a call for a principal of type service |
| Seller's wallet | Tampering: a lost answer makes the gateway send a correction twice | One attempt. The client repeats with the same key, and `payment` answers the first correction |
| Seller's wallet | Elevation of privilege: a member who also sells approves the own payout, or records a return by the bank that never happened and gets the money twice | `payment` refuses the own payout for every outcome, as it refuses a correction of the own wallet; the edge does not know whose payout it is and passes the refusal on |
| What a seller earns | Information disclosure: a buyer or another seller reads the statement of an order | No decision at the edge that could differ: `payment` gives each of them the same NOT_FOUND, and the gateway passes it on unchanged |
| Bank reference, transfer code | Information disclosure through logs | The log line has the method, the code and a fingerprint; a test searches it for the texts |
| Finance rights | Elevation of privilege: a new staff call is forwarded and nobody thinks of its gate | The set of gated calls is pinned, and each call of the contract is either routed or listed as internal |

## Rollout and rollback

In one release with the step, `gateway` together with `payment` and the two apps. A gateway before `payment` passes on UNIMPLEMENTED (501), as before this change. Nothing is stored, so there is nothing to migrate. A fault is fixed forward.
A member gets `wallet.adjust` with the next token after the owner gave it to a group: at the next refresh or sign-in.
