## Context

After all other changes of step M7, and after M6 when it is merged. Checked against `main` at `0b4efec27`; the line numbers are those of `main`. `O` = `contexts/ordering/order/internal`, `E` = `contexts/community/engagement/internal`, `V` = `packages/web/contract/src/views`. One lane. It is built last, because each row below still has a reader until its lane is merged.

## What goes

| Where | What | Reserved |
|---|---|---|
| `engagement/v1/events.proto` | message `DisputeResolved` | - |
| `engagement/v1/engagement.proto` | `CreateDisputeRequest` 2 `defendant_id` | number and name |
| `order/v1/order.proto` | `OrderReturn` 10 `can_escalate` with its comment | number and name |
| `contracts/buf.yaml` | - | `MESSAGE_NO_DELETE` gets `platform/engagement/v1/events.proto`, `FIELD_NO_DELETE` gets `platform/engagement/v1/engagement.proto` |
| `O/rpc/return.go` | `wireReturn` with its `GetOrder`: `toWireOrderReturn` is enough; the branch `isServiceWithScope(principal, "order.read")` of `GetReturnRequest` (line 77). `GetOrder` keeps its own | |
| `O/order/return.go` | both `CanEscalate` (lines 126 to 134) | |
| `V/orders.ts` | `ViewOrderReturn.canEscalate` and its mapping (lines 171 and 189) | |

`store.CanEscalate` stays as what it is since this step: a row of `MayDispute`. It is a function of `order` and no answer. The tests in `O/order` and `O/store` that call `ordering.CanEscalate` call the one of the store.

## What only names it

| File | Change |
|---|---|
| `contracts/platform/engagement/v1/trust_compat_test.go` | both tests about `DisputeResolved` go; `CreateDisputeRequest` without 2 |
| `contracts/platform/order/v1/lifecycle_compat_test.go`, `undo_contract_test.go` | the field 10 in the shapes and the row of its comment go |
| `contracts/platform/order/v1/one_decider_contract_test.go` | "DisputeResolved is gone before M7" goes |
| `contracts/platform/audit/v1/wire_gate_test.go` | `DisputeChanged` instead of `DisputeResolved` |
| `e2e/tests/e2e/features/order/dispute_refund.feature:3` | the description says "order consumes DisputeChanged from engagement.events". The scenario stays |
| `contracts/gen_lifecycle_contract_test.sh` | the three lines about the field go |
| `O/rpc/can_escalate_test.go`, `O/rpc/cod_claims_test.go`, `O/rpc/undo_actions_pg_test.go` | read DISPUTE from `ListOrderUndos`. The names of the tests stay, because the specs name them. `TestCanEscalateOnDecideReturnResponse` and `TestCreateReturnIgnoresClientCanEscalate` go with the field |
| `O/rpc/order_return_read_test.go` | `TestGetReturnRequestServicePrincipalOrderRead` becomes `TestGetReturnRequestServicePrincipalDenied`; `TestGetReturnRequestServiceWithoutScopeDenied` goes; `TestGetReturnRequestServiceUnknownNotFound` becomes `TestGetReturnRequestUnknownNotFound` with a buyer |
| `O/events/dispute_test.go`, `E/store/facts_pg_test.go` | a test that proves "the older type is passed over" or "not written" uses `ReviewHidden`, or counts all envelopes of the dispute |
| `E/rpc/{authz,disputes_escalation}_test.go` | no request with a defendant |
| `contexts/analytics/analytics/internal/events/handlers_test.go` | `DisputeChanged` is the type without a fact. The handler does not change |
| `edge/gateway/internal/edge/policy_edge_disputes_test.go:175` | the body without `defendant_id` |
| `V/orders.test.ts`, `apps/seller/src/features/seller/returnActions.test.ts` | the field goes from the fixtures, with both tests about it |

## Requirements that name what goes

| Spec | Delta |
|---|---|
| `trust-contract` "Return disputes, rulings and DisputeResolved" | removed and said again as "Return disputes and their rulings": two scenarios go, which a MODIFIED block may not do |
| `order-receipt-completion` "One rule says whether the buyer can dispute a return" | removed and said again as "One rule offers a dispute and accepts it"; the scenario about a value sent by a client goes |
| `return-read-access` "GetReturnRequest accepts a service principal with order.read" | removed and said again as "GetReturnRequest answers only the parties and staff" |
| `order-staff-access` "Each order RPC asks for its own staff permission" | a service with `order.read` reaches `GetOrder` and not `GetReturnRequest`. The block also has `ListOrderUndos` with `dispute.view` and `CloseDisputeHold`, which come with `dispute-holds-in-order` |
| `undo-contract`, `order-lifecycle-contract`, `cash-refund-claims`, `order-dispute-refund`, `order-service-runtime`, `analytics-service-runtime`, `dispute-escalation`, `dispute-and-qa-access`, `undo-screens` | the sentences that name it |

Most of these blocks stand on the text of another change of the step, and "One list shows everything that takes back an order" is changed by M6 too. So this change is archived last, and task 1.1 copies each block again from the then present text. Until `dispute-holds-in-order` and `disputes-hold-first` are archived, `openspec validate` says for two blocks that the archive would refuse them; this is expected.

## Proof that nobody reads them

`contracts/platform/order/v1/dispute_removal_contract_test.go` `TestTheOlderDisputeIsGone` reads the descriptors and the reserved ranges, and searches `apps`, `contexts`, `edge`, `packages`, `e2e` and `tools/seed` with `namesInTheCode`:

| Files | Searched |
|---|---|
| Go | `DisputeResolved`, `GetCanEscalate` |
| TypeScript, Python, features | `DisputeResolved`, `canEscalate`, `can_escalate` |

`defendant_id` cannot be searched: `Dispute` keeps a field of this name. The descriptor and the compilers of Go and TypeScript prove it. `e2e` has one hit for the first name today, the description of `dispute_refund.feature`; it stands in the table above. Python has no compiler, so task 1.1 reads each use in `e2e` by hand; the e2e lane of `disputes-in-apps` takes them out.

`V/no-own-rules.test.ts` gets one rule, for `buyer` and `seller` only: a comparison or a `case` with the name of a dispute status that is open, `/(?:[=!]==?|\bcase)\s*(?:DisputeStatus\.|"(?:OPEN|INVESTIGATING)")/`. Today its only hit is `apps/buyer/src/features/dispute/domain/allowedActions.ts:4`, which `disputes-in-apps` deletes. The admin app has the steps of a dispute and is left out by name.

## Docs

- `docs/architecture/CONTEXT_MAP.md:112`: "Customer/supplier; `OpenDisputeHold` holds the money before a dispute is stored, `DisputeChanged` flows back". `DATA_ARCHITECTURE.md` names the topic and its groups, which do not change; only a sentence about the key of `engagement.events` is checked.
- `docs/adr/0029`: "As built (point 6)": the hold counts from its opening and the stage from its confirmation; `notification` does not read `DisputeChanged`.
- `plans/money-flows/plan.md`: section 8 (`DisputeChanged` has one reader, `cash_debt` is not a field of `UndoProgressed`), section 9 (the texts as built), section 12 (row M7), findings 4 and 5 done.
- `plans/money-flows/run/`: the record of the wave, as for the waves before.
- `docs/legal/cau-hoi-dpo-phap-che.check.md:63` points to the rule in `undo_actions.go` by line; the line is checked.
- READMEs of `order` (the paragraph about rights, rows `GetReturnRequest`, "Claims on cash returns"), `engagement` and `analytics` (the example of a type that is skipped).

## Decisions

1. **`buf.yaml` needs two exceptions.** The contract design names only `events.proto`. The rule `FILE` refuses a deleted field too, and `engagement.proto` is not in the list of `FIELD_NO_DELETE` yet.
2. **The right of services to read a return goes as well.** The contract design lists only the client in `engagement`. A right without a reader is a way to the note of every buyer.
3. **`store.CanEscalate` keeps its name**, so that M6, which also works in `undo_actions.go`, has no conflict for a mere name.
