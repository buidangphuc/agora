## MODIFIED Requirements

### Requirement: A return asks for at most what the order still allows

A `CreateReturnRequest` of kind GOODS SHALL name units and no amount, and `order` SHALL compute its amount (`undo-record`). One of kind REFUND_ONLY
SHALL name an amount and no units, and `order` SHALL refuse it with `INVALID_ARGUMENT` and reason `REFUND_AMOUNT_INVALID` when the amount exceeds the order's
returnable remainder: the goods of the order that are not undone (`undo-record`) and not reserved by its returns that are
`PENDING` or `APPROVED`, whatever its reason is, and not reserved by an open hold (`dispute-holds`). The shipping fee SHALL NOT be part of it. A ruling on a rejected return SHALL give at most what is left beside the open returns and the holds that were opened before its own, and SHALL be refused when nothing is or open returns and earlier holds have all the goods that are left (`order-dispute-refund`).

- A request SHALL name a kind, a reason that fits it by `contracts/testdata/return-asks.json` and a request key; one that does not, or that
  names an amount with GOODS or units with REFUND_ONLY, SHALL fail with `INVALID_ARGUMENT`.
- A return of goods SHALL fail with `FAILED_PRECONDITION` and reason `CLAIMED_WITHOUT_GOODS` while a claim without goods of the buyer on the
  order is `PENDING`, `APPROVED` or `REFUND_DECIDED`, whatever units it names. A rejected or closed claim and a goodwill refund SHALL NOT block it, unless a dispute holds the rejected one.
- A request that would give nothing SHALL fail with `FAILED_PRECONDITION` and reason `NOTHING_TO_RETURN`, except a return of goods that vouchers
  paid wholly: it has the value 0 and is decided like every other.
- A claim without goods on an order whose goods vouchers paid SHALL therefore always fail with `NOTHING_TO_RETURN`.
- The checks SHALL be serialised per order, so concurrent requests never exceed the order value.
- A rejected return SHALL free its units and its amount for later returns, unless a dispute holds it, and again when the buyer lost the dispute.
- A held return SHALL NOT reduce a return that is already open when that one is decided.

`payment` SHALL book the undo of a return with exactly the value that `order` decided, whatever other undos of the order are booked, or refuse it with a code (`undo-booking`). It SHALL NOT cut it.

#### Scenario: A return above the order's remaining returnable amount is refused

- **WHEN** a paid order of 500000 has an open claim without goods of 300000 and the buyer requests a second one of 300000
- **THEN** the call fails with `INVALID_ARGUMENT`
- **AND** a second one of 200000 is accepted
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_refund_test.go` `TestCreateReturnRequest_Cap`

#### Scenario: A rejected return frees its amount for a new return

- **WHEN** a paid order of 500000 has a return of all its goods that the seller rejects, and the buyer then requests the
  same return with a new request key
- **THEN** the new return is accepted as `PENDING`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_refund_test.go` `TestCreateReturnRequest_Cap`

#### Scenario: Concurrent return requests cannot exceed the order total

- **WHEN** the buyer of a paid order of 500000 sends eight concurrent claims without goods of 100000
- **THEN** exactly five are accepted and three fail with `INVALID_ARGUMENT`
- **AND** the order has five returns totalling 500000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_cas_test.go` `TestReturnRepoContract_Postgres`

#### Scenario: Goodwill: A return can ask only for what a goodwill refund left

- **WHEN** 100000 of a shipped order of 500000 was given back and the buyer requests a return
- **THEN** a claim without goods of 500000 is refused, a return of all goods asks for 400000, and a ruling on a return of all goods that was rejected before the refund gives 400000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAReturnCanAskOnlyForWhatAGoodwillRefundLeft`

#### Scenario: Return lines: A request is made once

- **WHEN** the same request with one key arrives twice, eight times at once, and once more after the return window closed and the claim was decided
- **THEN** one claim with one `ReturnChanged` exists, and every call answers it
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestARequestIsMadeOnce`

#### Scenario: Return lines: A key stands for its claim

- **WHEN** a used key is sent with other units, with another reason, with the other kind and with only another note, and for another order
- **THEN** the first three fail with `ALREADY_EXISTS` and reason `REQUEST_KEY_TAKEN`, the fourth answers the stored claim, and the last makes a claim on its own order
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestAKeyStandsForItsClaim`

#### Scenario: Return lines: A malformed claim is refused before anything is read

- **WHEN** a request has no kind, NOT_RECEIVED with goods, CHANGED_MIND without goods, no reason, an amount beside lines, lines beside REFUND_ONLY, no line, 201 lines, a line twice, 0 units, a line of another order, no note for OTHER, a note of 501 characters, and a key that is missing or has a space
- **THEN** each fails with `INVALID_ARGUMENT` and no claim exists
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_lines_test.go` `TestAMalformedClaimIsRefused`

#### Scenario: Return lines: Only the buyer claims

- **WHEN** a visitor, the seller, another buyer, a member with `return.decide` and a service ask for a return with a correct line
- **THEN** the visitor gets `UNAUTHENTICATED`, the others `PERMISSION_DENIED`, and no claim exists
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_lines_test.go` `TestOnlyTheBuyerClaims`

#### Scenario: Return lines: Goods that vouchers paid can come back

- **WHEN** a platform voucher of 100000 paid both units of an order with 30000 shipping, and the buyer returns one unit and then the other out of a change of mind
- **THEN** both are accepted with the value 0, the second undo takes the voucher of 100000 back and no shipping, and both wait for the seller's word about the stock
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestGoodsThatVouchersPaidCanComeBack`

#### Scenario: Return lines: A claim without goods blocks a return

- **WHEN** the buyer of the worked order claims 100000 without goods, and asks for a return of one unit while the claim is pending, approved and decided, and on equal orders after it was rejected, after a goodwill refund online and after one in cash
- **THEN** the first three fail with `FAILED_PRECONDITION` and reason `CLAIMED_WITHOUT_GOODS`, a second claim without goods of 297000 is accepted each time and one of 297001 is refused, and the last three returns are accepted
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestAClaimWithoutGoodsBlocksAReturn`

#### Scenario: Return lines: A return and a claim without goods at once

- **WHEN** a return of one of three units and a claim of 397000 without goods arrive at the same time for the worked order, many times, and in another case the claim asks for 314604 after the return was accepted
- **THEN** one of the first two is accepted, and the other fails with `REFUND_AMOUNT_INVALID` or `CLAIMED_WITHOUT_GOODS`; in the other case both are accepted, and both decisions give 397000 goods and no shipping in either order
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestAReturnAndAClaimWithoutGoodsAtOnce`

#### Scenario: Return lines: A claim that finds nothing left still ends

- **WHEN** 100000 of the worked order were given back as goodwill, returns of one of three units and of the rest out of a change of mind are both approved, and the second is decided first
- **THEN** it gives 297000 goods, the first is REFUND_DECIDED with an undo of the value 0, the asked value 82396 and the state NOTHING_TO_SEND, `payment` books it without a transfer, and the order is not held open by it
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestAClaimThatFindsNothingStillEnds`

#### Scenario: Return lines: A fee that is gone still counts as asked

- **WHEN** vouchers paid both units of an order with 30000 shipping, a return of each unit as defective is open, the first is decided, the second is approved, Agora gives the 30000 back as goodwill, and the second is decided
- **THEN** its undo has the value 0 and the asked value 30000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestAFeeThatIsGoneStillCountsAsAsked`

#### Scenario: Return lines: The goods are refunded and the fee is not

- **WHEN** the seller gave 100000 of goodwill for an order of one unit of 100000 with 30000 shipping, and the buyer returns the unit out of a change of mind, and then as defective
- **THEN** the first fails with `NOTHING_TO_RETURN` although the unit is free, and the second is accepted with 0 goods and 30000 shipping
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestTheGoodsAreRefundedAndTheFeeIsNot`

#### Scenario: Dispute hold: A new return cannot take what is disputed

- **GIVEN** an order of 500000 with a rejected claim without goods of 300000
- **WHEN** the buyer disputes it and then claims 200001 and 200000 without goods, and on an equal order claims 500000 without goods first and disputes after it
- **THEN** the first fails with `INVALID_ARGUMENT` and the second is accepted, and on the other order the hold is refused with `DISPUTE_NOT_ALLOWED` and the claim of 500000 can be decided in full
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestANewReturnCannotTakeWhatIsDisputed`
