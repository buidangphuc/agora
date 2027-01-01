## Context

`E` = `contexts/community/engagement/internal`, checked on `main` at `d87e2b595`. `dispute-contract/design.md` is binding: messages, numbers, tables, the hold, the table of rulings, stages, notices and words stand there and are not repeated. This file says how `engagement` keeps its part.

What is there today:

| Fact | Where |
|---|---|
| Two calls to `order` before the insert, each up to 2 s | `E/rpc/disputes.go:36,55` |
| `return_id` is optional; the seller is sent by the client and compared | `E/rpc/disputes.go:47-54` |
| The reason is trimmed and refused only after the calls; it has no upper limit; links are not checked | `E/engagement/dispute.go:67-77` |
| The dispute id is made in the repository, the insert has no transaction and no event | `E/store/dispute.go:118-146` |
| INVESTIGATING writes no event; the two final ones write `DisputeResolved` with the dispute id as key | `E/engagement/dispute.go:203-231`, `E/store/dispute.go:209` |
| The envelope of each fact names the caller, also for a dispute | `E/store/outbox.go:13`, `E/events/envelope.go:33,64` |
| The seller gets reason, links and resolution from `GetDispute` and `ListOrderDisputes` | `E/rpc/disputes.go` `toWireDispute` |
| A ruling number that the contract does not know is accepted | `E/engagement/dispute.go:178` asks only for "not UNSPECIFIED" |

## Files

All of `contexts/community/**` belongs to this lane. Neither M6 nor M8 changes it.

| File | What |
|---|---|
| `contexts/community/migrations/engagement/0002_dispute_awards.{up,down}.sql` | new |
| `E/engagement/dispute_input.go` | new: `DisputeInput`, `checkDispute` |
| `E/engagement/dispute.go` | `CreateDispute` with the hold, `ResolveDispute` with the award |
| `E/upstream/dispute_hold.go` | new: `OpenDisputeHold` and its sentinels |
| `E/upstream/order.go` | `GetReturn` goes |
| `E/store/dispute.go` | columns, insert with event, `HasOpenDispute`, one `UpdateDispute`; `ResolveWithEvent` goes |
| `E/store/storetest/dispute.go` | the same rules in memory; it keeps the events it would write |
| `E/rpc/disputes.go`, `E/rpc/engagement.go` | the handler maps and nothing more; `ReturnReader` goes; the error rows |
| `E/app/app.go` | the order client goes into `NewDisputeService` |
| `E/events/dispute_changed.go` | made by `dispute-contract`, called here, not changed |
| `README.md`, `FEATURES.yaml` of `engagement` | |
| `contracts/testdata/refusal-reasons.json` | three rows at the top, before `REVIEW_TEXT_REFUSED`: the file is sorted by domain and reason. Order adds rows in the block `order`, so the two do not touch |

## Migration `0002_dispute_awards`

Up: as in the design of the step. Down:

```sql
DROP INDEX uq_disputes_open_return;
ALTER TABLE disputes
    DROP CONSTRAINT disputes_award_check,
    DROP CONSTRAINT disputes_return_check,
    DROP COLUMN version,
    DROP COLUMN award_fixed,
    DROP COLUMN award_limit,
    DROP COLUMN awarded_value,
    ALTER COLUMN return_id SET DEFAULT '';
CREATE UNIQUE INDEX uq_disputes_open_return ON disputes (return_id)
    WHERE return_id <> '' AND status IN ('OPEN', 'INVESTIGATING');
```

Every row that is written after Up names its `award_limit`, because the column has no default. A test seeds such rows with a limit.
No index is added. The list by status keeps `idx_disputes_status_created`.
Closed disputes from before keep limit and award 0, also one ruled for the buyer: the CHECK allows it, and nobody rules on them again.

## Opening a dispute

```go
type DisputeInput struct {
	OrderID, ReturnID, BuyerID, Reason string
	EvidenceURLs                       []string
}

type DisputeHolds interface {
	OpenDisputeHold(ctx context.Context, returnID, orderID, disputeID, buyerID string) (sellerID string, awardLimit int64, awardFixed bool, err error)
}

func NewDisputeService(repo store.DisputeRepository, holds DisputeHolds, gate *auditx.Gate, logger *slog.Logger) *DisputeService
func (s *DisputeService) CreateDispute(ctx context.Context, in DisputeInput) (store.Dispute, error)
```

`DisputeHolds` is declared where it is used, as `OrderVerifier` is for reviews, and `upstream.OrderClient` implements it.

| Step | What | It fails with |
|---|---|---|
| 0 | handler: scope `engagement:write` | `UNAUTHENTICATED`, `PERMISSION_DENIED` |
| 1 | `checkDispute(in)`, pure; gives back the trimmed input | `INVALID_ARGUMENT` |
| 2 | `repo.HasOpenDispute(ctx, returnID, buyerID)` | `ALREADY_EXISTS`, DISPUTE_OPEN |
| 3 | `uuid.NewString()`, then `holds.OpenDisputeHold` on `own := context.WithoutCancel(ctx)` | the table below |
| 4 | `repo.CreateDispute` on `context.WithTimeout(own, 2*time.Second)` | `ALREADY_EXISTS` from `uq_disputes_open_return`, `DEADLINE_EXCEEDED` after the 2 s, else `INTERNAL` |

- Step 2 asks for the caller's own dispute only. A stranger who names a disputed return goes on to step 3 and gets the `NOT_FOUND` of `order`, so he does not learn that there is a dispute.
- Steps 1 and 2 run on the context of the caller: who has left by then holds nothing. Steps 3 and 4 go on when he leaves. Otherwise a buyer who closes the page while `order` waits for a lock, or right after the hold, would leave money held until staff close it. `own` has no deadline either, so the 2 s of the SDK (`upstream.DefaultTimeout`) bound step 3, and step 4 has its own 2 s.
- The values of the context stay, so the envelope has the request id. It has no principal: `DisputeChangedRow` leaves it empty, because the caller of OPEN is the buyer, and no erasure reaches the outbox or the topic.
- When step 4 fails with anything but the unique index: `slog` ERROR "the dispute is not stored, its hold stays open" with `return_id` and `dispute_id`. The buyer reads "thử lại sau", and his next try takes the hold over.
- `claimant = defendant` and an empty defendant are no longer refusals: nobody can buy his own listing (`OWN_LISTING`), and after the hold a refusal would be the fault that this change removes.

### Checks of the input

| Field | Rule | Sentinel, text |
|---|---|---|
| `order_id`, `return_id` | trimmed, 1 to 64 characters; the columns are `VARCHAR(64)` | `ErrEmptyOrderID`, `ErrEmptyReturnID` "return_id is required", `ErrDisputeIDTooLong` "order_id and return_id must be at most 64 characters" |
| `reason` | trimmed, 1 to 1000 characters, counted as `utf8.RuneCountInString` | `ErrEmptyReason`, `ErrDisputeReasonTooLong` "reason must be at most 1000 characters" |
| `evidence_urls` | blank ones left out as today; then at most 10 | `ErrTooManyEvidenceLinks` "at most 10 evidence_urls are allowed" |
| each link | at most 500 characters; `url.Parse`, scheme http or https, a host | `ErrEvidenceLinkInvalid` "evidence_urls must be http or https addresses of at most 500 characters" |
| all of them | valid UTF-8 and no NUL character, which Postgres refuses in every text | `ErrDisputeTextInvalid` "text must be valid UTF-8 without NUL characters" |

No text repeats what was typed. The buyer app checks the length of the reason itself and sends no links, so these need no reason code.

### The answer of `order`

`OpenDisputeHold` runs on `sdkupstream.WithServicePrincipal(ctx, "service-engagement", "order.dispute_hold")`, which wins over the scope of the connection for this one call.

| Code of `order` | Sentinel in `E/upstream` | To the caller |
|---|---|---|
| OK with a seller and a limit of 1 or more | - | go on |
| `NOT_FOUND` | `ErrReturnNotFound` | `NOT_FOUND` "return not found" |
| `ALREADY_EXISTS` | `ErrDisputeOpen` | `ALREADY_EXISTS` DISPUTE_OPEN |
| `FAILED_PRECONDITION` | `ErrDisputeNotAllowed` | `FAILED_PRECONDITION` DISPUTE_NOT_ALLOWED |
| everything else, a timeout, no seller, a limit below 1 | `ErrHoldUnavailable`, with an ERROR line: return id and gRPC code | `UNAVAILABLE` |

`order` has one reason per code for this call, so the code is enough. The error of gRPC is not wrapped with `%w`: a timeout of this call would otherwise read as one of the whole request (`grpcx.Status` looks for `DeadlineExceeded` first).
`order` refuses a claim that could bring nothing with DISPUTE_NOT_ALLOWED and never answers a limit of 0. Only closed disputes from before the migration have one.

### Where it can stop

The table of the design of the step, with the test for each row (`E/rpc/dispute_hold_pg_test.go`, Postgres, and an `order` in memory that takes over an unconfirmed hold and refuses a confirmed one):

| It stops | After it | The next try | Test |
|---|---|---|---|
| after the hold, before its answer | no row, no event | takes over as d2 | `TestAHoldWithoutADisputeIsTakenOver/answer_lost` |
| before step 4 | the same | the same | the same test, `/stopped` |
| in step 4, at the row or at the event | rolled back as a whole | the same | the same test, `/row_refused`, `/event_refused` |
| after step 4, before the answer | d1 and its event | step 2 refuses; no second call | `TestALostAnswerStoresNoSecondDispute` |
| two tries hold before either stores | one row, one event | - | `TestTwoTriesAtOnceStoreOneDispute` |
| the caller leaves before step 3 | nothing: the read of step 2 fails with `CANCELED` and `order` is not called | opens it as the first | `TestACallerWhoLeavesStillGetsHisDispute/before_the_hold` |
| the caller leaves while `order` works on the hold | d1 and its event | step 2 refuses | the same test, `/during_the_hold` |
| the caller leaves after the hold | the same | the same | the same test, `/after_the_hold` |

In the race `order` may have heard d2 last while d1 is stored. That is right: `order` confirms by `return_id` and takes the id of the event.

## Changing a dispute

```go
UpdateDispute(ctx context.Context, d Dispute, prev DisputeStatus, resolverID string) (Dispute, error)
```

It replaces the present `UpdateDispute` and `ResolveWithEvent`, which differ only in the event.

```sql
UPDATE disputes SET status = $1, resolution = $2, ruling = $3, awarded_value = $4, version = version + $5, updated_at = $6
WHERE id = $7 AND status = $8 RETURNING <columns>
```

`$5` is 1 when the status changes and 0 for a new note. With 1 the same transaction enqueues `events.DisputeChangedRow`. The store builds the message from the row that the statement gave back, for a new dispute from the row it inserted, so event and row cannot differ:

| Field | From |
|---|---|
| `previous_status` | `prev`; UNSPECIFIED for OPEN |
| `version`, `ruling`, `awarded_value` | the row |
| `whole_award` | the row: a ruling for the buyer and `awarded_value` = `award_limit`. Always true when `award_fixed`; false for every other status and ruling |
| `resolver_id` | the member who acted; empty for OPEN. It is the only person in the record, because the envelope has no principal |
| `changed_at` | `updated_at`, for a new dispute `created_at`. The store cuts its clock to microseconds, because Postgres keeps no more and the event must equal the row |

| Change | `version` | Event | Audit entry |
|---|---|---|---|
| opened | 1 | OPEN | none: an act of the buyer |
| OPEN to INVESTIGATING | + 1 | INVESTIGATING | `dispute.resolve` |
| INVESTIGATING, new note | same | none | `dispute.resolve` |
| to RESOLVED or REJECTED | + 1 | RESOLVED or REJECTED | `dispute.resolve` |

Two changes of one dispute wait for each other at its row, and a dispute is stored before it can be changed, so the `seq` of their outbox rows follows the version. The relayer keeps that order per aggregate, which is now the order id.

### Checks of a ruling

In this order, all before the audit entry: the dispute exists; it is not closed; the transition is allowed; no ruling without RESOLVED; RESOLVED with a ruling for the buyer or the seller and no other number; the award.

| Status, ruling | `awarded_value` that is accepted |
|---|---|
| RESOLVED, BUYER_FAVOUR, `award_fixed` false | 1 to `award_limit` |
| RESOLVED, BUYER_FAVOUR, `award_fixed` true | `award_limit`, when it is above 0 |
| everything else | 0 |

Anything else is `*AwardError{Limit int64; Fixed bool}`, which unwraps to `ErrAwardInvalid` "awarded_value is outside what can be awarded". `fail` puts its rule with the metadata `award_limit` (decimal) and `award_fixed` ("true" or "false") before the table, as `aboveRestRefusal` of `order` does.
The unknown ruling matters now: `order` would do nothing with it, and the money would stay held.
The metadata of `dispute.resolve` gets `awarded_value`, decimal with a ruling for the buyer, else empty.

A ruling does not ask `order` again. The limit is the one of the opening, and `order` keeps it reserved while the hold is open. With `whole_award` it gives all that the claim can get at that moment; a part it cuts when it no longer fits. So staff can rule while `order` is down.

## Reads

`toWireDispute` gets the fields 13 to 16 for every reader: the buyer sees the same amounts in `ListOrderUndos`. Who may read a dispute does not change, but what he reads does:

| Reader | RPC | `reason`, `evidence_urls`, `resolution` |
|---|---|---|
| the buyer | `CreateDispute`, `GetDispute` (`claimant_id`), `ListOrderDisputes` (the buyer that `order` names) | as stored |
| staff with `dispute.view`, also when he is the seller | `GetDispute`, `ListOrderDisputes`, `ListDisputes` | as stored |
| staff with `dispute.decide` | the answer of `ResolveDispute` | as stored |
| the seller | `GetDispute`, `ListOrderDisputes` | empty |

`withoutTypedText(*engagementv1.Dispute)` in `E/rpc/disputes.go` empties the three. Both handlers call it for everyone who is neither the buyer nor staff, so a reader who is added later gets no text by default. The seller app does not read a dispute today, so no page loses anything.

`HasOpenDispute` writes the two open statuses as text built from the constants, as `OpenReportSQL` does, because a parameter would keep a generic plan from using the partial index:

| Query | Index | Plan test |
|---|---|---|
| `SELECT EXISTS (SELECT 1 FROM disputes WHERE return_id = $1 AND claimant_id = $2 AND status IN (...))` | `uq_disputes_open_return` | `E/store/dispute_award_pg_test.go` `TestTheLookupOfAnOpenDisputeUsesItsPartialIndex`, generic plan |
| list by status, by user, by order | as today | as today |

`engagement` gets no list of all open disputes, no age and no metric. The queue, its age and both alerts count the open holds in `order`. A metric here would fall silent when a dispute is closed while its ruling was not applied, and that is the case that holds money.

## Erasure

The statements do not change. A dispute of an erased person can still be ruled; its event names neither party, in the payload or in the envelope. `reason` and links are blanked in every status, so staff may have to rule without them.

## Tests that change

| Test | Change |
|---|---|
| `TestCreateDisputeEscalatesRejectedReturn`, `TestCreateDisputeReturnForeignOrderNoReturnRead`, `TestCreateDisputeUniqueOpenPerReturnConcurrent` | keep their names: specs and manifests of `order` and of the apps name them |
| `TestCreateDisputeWithoutReturnUnchanged`, `TestCreateDisputeReturnWrongDefendantInvalid`, `TestDisputeWithoutReturnReadsBackEmpty`, `TestCreateDisputeWithoutReturnIDNeverCollides`, `TestInMemoryDisputesWithoutReturnNeverCollide`, `TestResolveDisputeWithoutReturnNoRulingNeeded`, `TestGetReturn_*` | go with the behaviour |
| `TestResolveDisputeInvestigatingWritesNoFact` | becomes `TestResolveDisputeInvestigatingIsAnnounced` |
| `TestResolveWithEventEnqueuesOneDisputeResolved` | becomes `TestARulingEnqueuesOneDisputeChanged` |
| `TestReturnCallCarriesServicePrincipal` | becomes `TestTheHoldCallCarriesItsOwnScope` |
| `TestCreateDisputeVerifiesTheOrder`, `gates_test.go`, `erase_pg_test.go`, `pgtest_dispute_user_test.go`, `facts_pg_test.go`, `broker_test.go` | their seeds and requests get a return; rulings for the buyer an award and a limit |
| `TestInitialMigrationFilesAndDown` | the list of files has 0002 |
| the winner's id as principal in `facts_pg_test.go` | becomes: no principal, and `resolver_id` is the winner |
| `TestListOrderDisputesPartiesNewestFirst`, `TestGetDisputeOnlyForPartiesAndAdmin` | stay; the texts have their own test, `TestTheSellerGetsNoTypedText` |
| `TestErrorTableKeepsDomainCodes` | the rows of the new sentinels |

**Red alone, green together.** `contracts/event_types_contract_test.go` wants a producer for each event type that a service reads. In this lane alone `order` still reads `DisputeResolved`, which nobody writes any more; in the lane of `order` alone `DisputeChanged` has no writer yet. The comparison of `refusal-reasons.json` with the words of the apps waits for the app lanes in the same way. Both are checked on the merged branch.

## Decisions

1. **The client of `GetReturnRequest` goes here** and not in `disputes-removals`: nothing calls it after this change, and its tests pin the scope that the hold no longer uses.
2. **Hold and write go on when the caller leaves**, as the design of the step says. What is left is a stop of the process or a lost answer of `order`.
3. **An unknown ruling number is refused.** Not in the design of the step; today it is stored as a ruling.
4. **`awarded_value` is in the metadata of `dispute.resolve`.** The design of the step names it only for `return.dispute_refund`. A ruling that `order` cannot apply would otherwise leave no record of the amount.
5. **Messages stay** ("return cannot be escalated", "return verification unavailable") and get reason codes beside them, because the apps read the codes. "order not found" goes from `CreateDispute`: `order` gives one answer for return, order and buyer.
6. **No end date for stored disputes.** Free text stays until the account is erased, as today (N-43).
