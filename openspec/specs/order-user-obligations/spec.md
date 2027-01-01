# order-user-obligations Specification

## Purpose
Reports the open orders and returns of a user, so that an account with obligations is not deleted.

## Requirements

### Requirement: GetUserObligations counts a user's open orders and returns

`OrderService.GetUserObligations` SHALL return, for the requested `user_id`, `open_buyer_orders` (orders with that
buyer in status PENDING, PAID or SHIPPED), `open_seller_orders` (the same statuses with that seller) and
`open_returns` (returns of status PENDING or APPROVED where the user is buyer or seller). An APPROVED return of an order that
was never paid online SHALL count for the seller only, because its buyer has nothing left to do. A REFUND_DECIDED return SHALL count for the seller while its cash is in
SELLER_OWES, SELLER_SAYS_PAID or SELLER_OWES_RULED, and never for the buyer. Every other REFUND_DECIDED return, a REJECTED one and a return of a CANCELLED order SHALL count for neither. `open_refunds` SHALL count the undos of orders of the user, as buyer or seller, that are not BOOKED, and those that are ON_THE_WAY or STUCK for the buyer only, whatever caused them. A return with an open hold
SHALL count once in `open_returns`, for the buyer and for the seller, whatever its status and that of its order. An open seller flag SHALL NOT count. It SHALL accept only a
SERVICE principal with scope `order.internal.read` and SHALL NOT be routed at the gateway.

#### Scenario: OBL-1 Open orders and returns are counted
- **GIVEN** user U is buyer of 2 PENDING orders and 1 SHIPPED order, seller of 1 PAID order, and buyer of 1 PENDING return
- **WHEN** a SERVICE principal with scope `order.internal.read` calls `GetUserObligations` for U
- **THEN** the response is `open_buyer_orders` 3, `open_seller_orders` 1, `open_returns` 1
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/user_obligations_test.go` `TestGetUserObligationsCounts`; `contexts/identity/identity/internal/upstream/obligations_test.go` `TestObligationsClientMapsCountersAndUserID`; `contexts/ordering/order/internal/store/user_erasure_test.go` `TestUserObligationsCounts`

#### Scenario: OBL-2 Closed orders and returns are not counted
- **GIVEN** U has only COMPLETED and CANCELLED orders and returns in REJECTED and REFUND_DECIDED status, and is the buyer of one whose cash is owed
- **WHEN** the service calls `GetUserObligations` for U
- **THEN** the response is `open_buyer_orders` 0, `open_seller_orders` 0, `open_returns` 0
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/user_obligations_test.go` `TestGetUserObligationsClosedAreNotCounted`

#### Scenario: OBL-3 A user with no data reads zeros
- **WHEN** the service calls `GetUserObligations` for a user id that appears in no order or return
- **THEN** the response is OK with all three counts 0
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/user_obligations_test.go` `TestGetUserObligationsUnknownUserReadsZeros`

#### Scenario: OBL-4 A return counts for both parties
- **GIVEN** an APPROVED return of an online-paid order whose buyer is U and whose seller is V
- **WHEN** the service calls `GetUserObligations` for U and then for V
- **THEN** each response has `open_returns` 1
- **VERIFIED BY**: contexts/ordering/order/internal/store TestUserObligationsCounts

#### Scenario: OBL-5 Another user's orders are not counted
- **GIVEN** U has 1 PAID buyer order and W has 4 PENDING buyer orders
- **WHEN** the service calls `GetUserObligations` for U
- **THEN** `open_buyer_orders` is 1
- **VERIFIED BY**: contexts/ordering/order/internal/store TestUserObligationsCounts

#### Scenario: OBL-6 An empty user id is rejected
- **WHEN** the service calls `GetUserObligations` with `user_id` ""
- **THEN** the call fails with `INVALID_ARGUMENT` and no query runs
- **VERIFIED BY**: contexts/ordering/order/internal/rpc TestGetUserObligationsRejectsEmptyUserID

#### Scenario: OBL-7 A user principal is refused
- **WHEN** a signed-in USER principal calls `GetUserObligations` for its own id
- **THEN** the call fails with `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/user_obligations_test.go` `TestGetUserObligationsRefusesUserPrincipal`

#### Scenario: OBL-8 A service principal without the scope is refused
- **WHEN** a SERVICE principal holding only `order.read` calls `GetUserObligations`
- **THEN** the call fails with `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/user_obligations_test.go` `TestGetUserObligationsRefusesServiceWithoutScope`

#### Scenario: OBL-9 An anonymous caller is refused
- **WHEN** a call without a principal reaches `GetUserObligations`
- **THEN** the call fails with `UNAUTHENTICATED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/user_obligations_test.go` `TestGetUserObligationsRefusesAnonymous`

#### Scenario: OBL-10 The gateway does not route the RPC
- **WHEN** a browser client calls `OrderService/GetUserObligations` through the gateway, with or without a token
- **THEN** the gateway answers HTTP 501 and `order` receives no request
- **VERIFIED BY**: `edge/gateway/internal/edge/obligations_501_test.go` `TestObligationRPCsAreNotRoutedAtTheGateway`

#### Scenario: OBL-11 A store failure never reads as zero obligations
- **GIVEN** the order database is unreachable
- **WHEN** the service calls `GetUserObligations` for U
- **THEN** the call fails with a non-OK gRPC status and the response carries no counts
- **VERIFIED BY**: contexts/ordering/order/internal/rpc TestGetUserObligationsStoreFailure

#### Scenario: Return endings: A silent seller does not block the buyer of a cash-on-delivery return

- **GIVEN** an APPROVED return of a COMPLETED cash-on-delivery order whose buyer is U and whose seller is V
- **WHEN** the service calls `GetUserObligations` for U and then for V
- **THEN** `open_returns` is not counted for U (0) and is 1 for V
- **VERIFIED BY**: `contexts/ordering/order/internal/store/user_erasure_test.go` `TestUserObligationsOfReturnEndings`

#### Scenario: Return endings: A closed cash-on-delivery return is no obligation of either party

- **WHEN** the refund is decided, the cash ends in CASH_DONE or CASH_CLOSED, and the service asks for U and then for V
- **THEN** `open_returns` is 0 for both
- **VERIFIED BY**: `contexts/ordering/order/internal/store/user_erasure_test.go` `TestUserObligationsOfReturnEndings`

#### Scenario: COD claims: A fresh settlement keeps the seller
- **WHEN** the cash of a decided return is in SELLER_OWES, SELLER_SAYS_PAID and SELLER_OWES_RULED, each for 30 days
- **THEN** `open_returns` of the seller is 1 each time, and the buyer reads 0
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_claims_test.go` `TestOpenCashIsAnObligationOfTheSeller`

#### Scenario: OBL-12 Open refunds are counted

- **WHEN** an order of buyer U and seller V has an undo that waits, one that is refused, one that is on its way, one that is stuck and one that is paid
- **THEN** `open_refunds` is 4 for U and 2 for V, and `open_returns` is 0 for both
- **VERIFIED BY**: `contexts/ordering/order/internal/store/user_erasure_test.go` `TestUserObligationsCountOpenRefunds`

#### Scenario: OBL-13 A disputed return keeps both accounts

- **WHEN** a rejected return, and one whose reported cash is disputed, have an open hold, confirmed or not, and the service asks for the buyer and for the seller
- **THEN** `open_returns` is 2 for each, and after both disputes were lost it is 0 for each
- **VERIFIED BY**: `contexts/ordering/order/internal/store/user_erasure_test.go` `TestADisputedReturnIsAnObligationOfBoth`

#### Scenario: OBL-14 An erased buyer does not keep the cash open for ever

- **GIVEN** a buyer to whom a seller owes cash by ruling
- **WHEN** the service asks for the buyer, the buyer is erased, and staff then close the cash
- **THEN** the buyer reads 0, the undo stays in the queue OWES_RULED until the close, and after it the cash is CASH_CLOSED, one `UndoProgressed` has `buyer_erased` true, and `open_returns` of the seller is 0
- **VERIFIED BY**: `contexts/ordering/order/internal/store/user_erasure_test.go` `TestStaffEndTheRuledCashOfAnErasedBuyer`
