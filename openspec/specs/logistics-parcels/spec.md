# logistics-parcels Specification

## Purpose
The logistics service makes one parcel per shipped order, lets staff move it through the allowed states with an audit entry, and shows its tracking to the buyer and the seller.

## Requirements

### Requirement: The moves of a parcel

The service SHALL allow only the moves of one table, and `allowed_moves` and a move SHALL read the same table.

#### Scenario: Logistics parcels: Only the listed moves happen
- **WHEN** any move from any state to any state is asked
- **THEN** it happens only when the table lists it, and every other one is refused
- **VERIFIED BY**: `contexts/logistics/logistics/internal/parcel/moves_test.go` `TestEveryPairOfStates`

#### Scenario: Logistics parcels: Another province goes through transit
- **WHEN** a picked up parcel for another province is asked to go out for delivery
- **THEN** the move is not allowed
- **VERIFIED BY**: `contexts/logistics/logistics/internal/parcel/moves_test.go` `TestPickedUpGoesStraightOutOnlyInOneProvince`

#### Scenario: Logistics parcels: A failure needs a reason
- **WHEN** a failed delivery or a cancel names no reason
- **THEN** the move is refused with reason required
- **VERIFIED BY**: `contexts/logistics/logistics/internal/parcel/moves_test.go` `TestAFailedMoveNeedsAReason`

#### Scenario: Logistics parcels: The third failed attempt ends retries
- **WHEN** a delivery failed for the third time
- **THEN** only returning, lost and damaged are offered
- **VERIFIED BY**: `contexts/logistics/logistics/internal/parcel/moves_test.go` `TestTheThirdFailedAttemptEndsRetries`

### Requirement: One transaction for a move

A move SHALL compare the state and version, and write the event, the cash and the outbox row together or not at all.

#### Scenario: Logistics parcels: Two moves at once
- **WHEN** two admins move one parcel from the same version
- **THEN** one move happens and the other gets version changed
- **VERIFIED BY**: `contexts/logistics/logistics/internal/store/store_test.go` `TestTwoMovesAtOnceOneWins`

#### Scenario: Logistics parcels: A repeated request changes nothing
- **WHEN** a move is sent again with its request key, then the key is used for another move
- **THEN** the first repeat answers the parcel and the other move is refused
- **VERIFIED BY**: `contexts/logistics/logistics/internal/store/store_test.go` `TestARepeatedRequestKeyChangesNothing`

#### Scenario: Logistics parcels: A refused move writes nothing
- **WHEN** a move is missing its parcel, version, permission of the table or reason
- **THEN** no event or outbox row is written
- **VERIFIED BY**: `contexts/logistics/logistics/internal/store/store_test.go` `TestARefusedMoveWritesNothing`

#### Scenario: Logistics parcels: Cash is recorded at delivery
- **WHEN** a parcel with an amount to collect and one without are delivered
- **THEN** only the first has a cash row, with that amount
- **VERIFIED BY**: `contexts/logistics/logistics/internal/store/store_test.go` `TestCashIsWrittenAtDelivery`

#### Scenario: Logistics parcels: The event tells what happened
- **WHEN** the event of a move is built twice
- **THEN** it carries the version, state and reason, is keyed by order id and keeps one event id
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/consumers_test.go` `TestParcelMovedCarriesTheParcel`

### Requirement: A parcel comes from a shipped order

The service SHALL make one parcel to the buyer for each shipped order that carries the fields of a parcel.

#### Scenario: Logistics parcels: A shipped order makes a parcel
- **WHEN** an `OrderShipped` with shop, provinces, amounts and currency is read
- **THEN** a parcel to the buyer is made with the tracking code as its code
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/consumers_test.go` `TestAShippedOrderMakesAParcel`

#### Scenario: Logistics parcels: One parcel for each order
- **WHEN** the event arrives twice, or a second event names the same order
- **THEN** there is one parcel, one history row and one outbox row
- **VERIFIED BY**: `contexts/logistics/logistics/internal/store/store_test.go` `TestOneParcelPerOrder`

#### Scenario: Logistics parcels: An event without parcel fields is skipped
- **WHEN** an `OrderShipped` with none of the parcel fields, or another event, is read
- **THEN** no parcel is made and the record is acknowledged
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/consumers_test.go` `TestAnEventOfTodayIsSkipped`

#### Scenario: Logistics parcels: A half-filled event goes to the dead letters
- **WHEN** an `OrderShipped` has some parcel fields but lacks the shop, a province or the currency
- **THEN** no parcel is made and it is refused without retries
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/consumers_test.go` `TestAHalfFilledShippedEventIsDeadLettered`

#### Scenario: Logistics parcels: An unreadable event goes to the dead letters
- **WHEN** a record cannot be read or has no tracking code
- **THEN** it is refused without retries
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/consumers_test.go` `TestAnUnreadableShippedEventIsDeadLettered`

#### Scenario: Logistics parcels: The new parcel is announced
- **WHEN** the running service reads a shipped order
- **THEN** one `ParcelMoved` reaches `logistics.events`
- **VERIFIED BY**: `contexts/logistics/logistics/internal/app/app_test.go` `TestAShippedOrderBecomesAParcelThatIsAnnounced`

#### Scenario: Logistics parcels: The event of order makes a parcel
- **WHEN** the `OrderShipped` events that `order` produces, cash on delivery and paid online, are read
- **THEN** each makes a parcel to the buyer with the code, parties, provinces, amounts, currency and promised time of the event
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/order_contract_test.go` `TestOrderShippedOfOrderMakesAParcel`; `contexts/ordering/order/internal/events/order_shipped_contract_test.go` `TestTheHandOverMatchesTheGoldenFile`

### Requirement: Staff rights and audit

Every staff call SHALL need its permission, and a move SHALL be audited before anything changes.

#### Scenario: Logistics parcels: A call without the permission is refused
- **WHEN** a visitor, a buyer or a viewer calls a staff call that they have no right for
- **THEN** it is `UNAUTHENTICATED` or `PERMISSION_DENIED` and nothing is audited
- **VERIFIED BY**: `contexts/logistics/logistics/internal/rpc/handler_test.go` `TestStaffRPCsNeedTheirPermission`

#### Scenario: Logistics parcels: A move is audited
- **WHEN** an admin moves a parcel with a note
- **THEN** the audit event names the admin, the parcel, the target state, the expected version and the request key, and not the note
- **VERIFIED BY**: `contexts/logistics/logistics/internal/rpc/handler_test.go` `TestAMoveIsAuditedAndAnswersTheParcel`

#### Scenario: Logistics parcels: Audit down moves nothing
- **WHEN** the audit trail cannot be written
- **THEN** the call is `UNAVAILABLE` and no parcel changes
- **VERIFIED BY**: `contexts/logistics/logistics/internal/rpc/handler_test.go` `TestAuditDownMovesNothing`

#### Scenario: Logistics parcels: Each move of many has its result
- **WHEN** several moves are sent, some of them refused
- **THEN** each has the parcel or its refusal
- **VERIFIED BY**: `contexts/logistics/logistics/internal/rpc/handler_test.go` `TestMovesAnswerARefusalEach`

#### Scenario: Logistics parcels: A bad request is refused
- **WHEN** a move has no key, a key over 255 bytes, an unknown state, a note over 200 characters, or there are over 50 moves
- **THEN** it is `INVALID_ARGUMENT` before the audit
- **VERIFIED BY**: `contexts/logistics/logistics/internal/rpc/handler_test.go` `TestBadMovesAreRefusedBeforeTheAudit`

### Requirement: Lists and tracking

The service SHALL list and count parcels for staff, and show the way of a parcel only to its buyer, its seller and staff.

#### Scenario: Logistics parcels: Filters and counts
- **WHEN** staff filter by state, late, stuck, shop, province, date, code or order id
- **THEN** only matching parcels are listed and the counts agree
- **VERIFIED BY**: `contexts/logistics/logistics/internal/store/store_test.go` `TestListFiltersAndStats`

#### Scenario: Logistics parcels: Pages of parcels
- **WHEN** the list is read page by page, or with a bad token
- **THEN** each parcel appears once, newest first, and a bad token is `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/logistics/logistics/internal/rpc/handler_test.go` `TestListAndStats`

#### Scenario: Logistics parcels: A stranger sees nothing
- **WHEN** another signed in user asks for the code or order of a parcel
- **THEN** the call is `NOT_FOUND`, and the parties see the steps without note or actor
- **VERIFIED BY**: `contexts/logistics/logistics/internal/rpc/handler_test.go` `TestTrackingIsForThePartiesOnly`

### Requirement: Erasure

The service SHALL replace the id of an erased user with its hash, as buyer, seller and actor of a move.

#### Scenario: Logistics parcels: An erased user leaves only a hash
- **WHEN** a buyer, seller or staff member who moved a parcel is erased, and a parcel for the buyer arrives later
- **THEN** no row holds the id
- **VERIFIED BY**: `contexts/logistics/logistics/internal/store/store_test.go` `TestErasureHashesTheUserEverywhere`

#### Scenario: Logistics parcels: A move waits for the erasure of its actor
- **WHEN** a staff member moves a parcel while that account is being erased
- **THEN** the move waits, and its history row holds only the hash
- **VERIFIED BY**: `contexts/logistics/logistics/internal/store/store_test.go` `TestAMoveWaitsForTheErasureOfItsActor`

#### Scenario: Logistics parcels: An erasure without a user id is refused
- **WHEN** `UserErased` names a user, or no user
- **THEN** the first reaches the store and the second is refused
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/consumers_test.go` `TestAnErasedUserReachesTheStore`

### Requirement: The gateway gates the calls of staff

The gateway SHALL route the six calls, SHALL refuse the five staff calls without their permission, and SHALL send a move once.

#### Scenario: Logistics parcels: Staff calls need their permission at the edge
- **WHEN** an anonymous caller, a buyer or a service asks a staff call
- **THEN** the gateway refuses it, and a user with the permission reaches the service
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_test.go` `TestRequireProcedureScope`

#### Scenario: Logistics parcels: A move is sent once
- **WHEN** the service is unavailable for a read and for a move
- **THEN** the gateway retries the read and sends the move once
- **VERIFIED BY**: `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`

### Requirement: No shipped order is given up

The service SHALL try an `OrderShipped` again without end while the error is not permanent, SHALL park only a record that can never be stored, and SHALL make every such refusal visible to an operator.

#### Scenario: Logistics parcels: A long outage parks nothing
- **WHEN** an OrderShipped arrives while the database is down for longer than the retry budget of other consumers
- **THEN** the event is not parked and the parcel appears when the database is back
- **VERIFIED BY**: `contexts/logistics/logistics/internal/app/orders_outage_test.go` `TestAShippedOrderWaitsOutALongOutage`

#### Scenario: Logistics parcels: A bad record does not stop the next one
- **WHEN** the database refuses the data of one OrderShipped and another one follows
- **THEN** the first is parked and the second becomes a parcel
- **VERIFIED BY**: `contexts/logistics/logistics/internal/app/orders_outage_test.go` `TestABadShippedOrderDoesNotStopTheNextOne`

#### Scenario: Logistics parcels: A refused shipped order is counted
- **WHEN** an OrderShipped is refused for good
- **THEN** the counter of refused events grows, and a parcel, another event or an outage leave it alone
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/refused_test.go` `TestARefusedShippedOrderIsCounted`

#### Scenario: Logistics parcels: A refused shipped order raises an alert
- **WHEN** the counter of refused events grows
- **THEN** ParcelNotCreated fires and names the runbook
- **VERIFIED BY**: `infra/observability/tests/test_parcel_alert.py` `test_a_refused_shipped_order_fires`

### Requirement: A waiting hand-over is visible

The service SHALL give up an attempt on an `OrderShipped` after 30 seconds, SHALL report the age of the event that fails now and 0 when none does, and SHALL raise an alert when that age stays above 900 seconds.

#### Scenario: Logistics parcels: A waiting shipped order is measured
- **WHEN** the store fails for an OrderShipped, then stores it, or a record is refused for good
- **THEN** `logistics.parcel_event_age` is above 0 only during the outage
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/waiting_test.go` `TestAWaitingShippedOrderIsMeasured`

#### Scenario: Logistics parcels: A panic ends the wait
- **WHEN** the handler panics for an OrderShipped that was waiting
- **THEN** the age is 0
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/waiting_test.go` `TestAPanicEndsTheWaitOfAShippedOrder`

#### Scenario: Logistics parcels: A blocked store is given up and measured
- **WHEN** the store does not answer
- **THEN** the attempt ends after 30 seconds with an error that is tried again, and the age is reported
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/waiting_test.go` `TestABlockedShippedOrderIsGivenUpAndMeasured`

#### Scenario: Logistics parcels: The running service reports the age
- **WHEN** the service runs
- **THEN** it reports the counter of refusals and the age
- **VERIFIED BY**: `contexts/logistics/logistics/internal/app/parcel_metrics_wiring_test.go` `TestRunReportsTheParcelEventMeasures`

#### Scenario: Logistics parcels: A waiting hand-over raises an alert
- **WHEN** the age stays above 900 seconds for 5 minutes
- **THEN** ParcelHandOverWaiting fires, and ends when the age is 0
- **VERIFIED BY**: `infra/observability/tests/test_parcel_alert.py` `test_a_waiting_hand_over_fires`

### Requirement: A limit of a move names its reason

A note over 200 characters SHALL be refused with `PARCEL_NOTE_LENGTH` and a batch of less than 1 or more than 50 moves with `PARCEL_MOVES_COUNT`, both of the domain `logistics` with the limits as metadata.

#### Scenario: Parcel limits: A limit names its reason

- **WHEN** staff send a note of 201 characters, no moves or 51 moves
- **THEN** each call fails `INVALID_ARGUMENT` with its reason
- **VERIFIED BY**: `contexts/logistics/logistics/internal/rpc/refusal_test.go` `TestAMoveOverALimitNamesItsReason`
