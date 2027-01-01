## MODIFIED Requirements

### Requirement: A return asks for at most what the order still allows

`order` SHALL refuse a `CreateReturnRequest` with `INVALID_ARGUMENT` when its refund amount exceeds the order's
returnable remainder: the value of the order minus what is undone of it (`undo-record`), minus the amounts of its returns that are
`PENDING` or `APPROVED`, and minus what its open holds reserve (`dispute-holds`). A ruling on a rejected return SHALL give at most what is left beside the open returns and the holds that were opened before its own, and SHALL be refused only when that is 0 or open returns and earlier holds have all the goods that are left (`order-dispute-refund`).

- A request without an amount SHALL default to the remainder. A remainder of 0 SHALL refuse the request with
  `FAILED_PRECONDITION`.
- The check SHALL be serialised per order, so concurrent requests never exceed the order value.
- A rejected return SHALL free its amount for later returns until the buyer disputes it, and again when he lost the dispute.
- A held return SHALL NOT reduce a return that is already open when that one is decided.

`payment` SHALL book the undo of a return with exactly the value that `order` decided, whatever other undos of the order are booked, or refuse it with a code (`undo-booking`). It SHALL NOT cut it.

#### Scenario: A return above the order's remaining returnable amount is refused

- **WHEN** a paid order of 500000 has an open return of 300000 and the buyer requests a second return of 300000
- **THEN** the call fails with `INVALID_ARGUMENT`
- **AND** a second return of 200000 is accepted
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_refund_test.go` `TestCreateReturnRequest_Cap`

#### Scenario: A rejected return frees its amount for a new return

- **WHEN** a paid order of 500000 has a return of 500000 that the seller rejects, and the buyer then requests a return
  of 500000
- **THEN** the new return is accepted as `PENDING`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_refund_test.go` `TestCreateReturnRequest_Cap`

#### Scenario: Concurrent return requests cannot exceed the order total

- **WHEN** the buyer of a paid order of 500000 sends eight concurrent return requests of 100000
- **THEN** exactly five are accepted and three fail with `INVALID_ARGUMENT`
- **AND** the order has five returns totalling 500000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_cas_test.go` `TestReturnRepoContract_Postgres`

#### Scenario: Goodwill: A return can ask only for what a goodwill refund left

- **WHEN** 100000 of a shipped order of 500000 was given back and the buyer requests a return
- **THEN** a return of 500000 is refused, one without an amount asks for 400000, and a ruling on a return of 500000 that was rejected before the refund gives 400000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAReturnCanAskOnlyForWhatAGoodwillRefundLeft`

#### Scenario: Dispute hold: A new return cannot take what is disputed

- **GIVEN** an order of 500000 with a rejected return of 300000
- **WHEN** the buyer disputes it and then asks for 200001 and for 200000, and on an equal order asks for 500000 first and disputes after it
- **THEN** the first fails with `INVALID_ARGUMENT` and the second is accepted, and on the other order the hold is refused with `DISPUTE_NOT_ALLOWED` and the return of 500000 can be decided in full
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestANewReturnCannotTakeWhatIsDisputed`
