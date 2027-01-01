## MODIFIED Requirements

### Requirement: Each order RPC asks for its own staff permission

A principal of type user SHALL reach an order that is not its own only with the permission of the call: `GetOrder` and `GetSagaState` with `order.view`; `UpdateOrderStatus` with `order.edit`; `ForceFailSaga` with `order.force_cancel`; `GetReturnRequest` with `return.view`; `ListOrderUndos` with `return.view`, `refund.view` or `dispute.view`; `QuoteUndo` and `ListUndoWork` with the permission of the case and of the queue (`undo-stages`); `DecideReturn` and `CloseCashClaim` with `return.decide`; `CloseDisputeHold` with `dispute.decide`; `CreateGoodwillRefund` with `payment.refund`; `ListSellerCodFlags` with `cod_flag.view`; `ResolveSellerCodFlag` with `cod_flag.decide`. The scopes `admin` and `order.admin` SHALL open none of them. A permission in the token of a service SHALL count for nothing. The buyer and the seller SHALL need no permission for their own order. A service with `order.read` SHALL reach `GetOrder` and no other call of this list; `GetReturnRequest` SHALL refuse it.

#### Scenario: Order rights: One permission opens its calls only
- **WHEN** every RPC above is called on a foreign order by a visitor, a stranger, a caller with `admin` and `order.admin`, a service with the names of all these permissions, and by one member for each permission
- **THEN** exactly the calls of the held permission succeed, the visitor gets `UNAUTHENTICATED` and all others `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/staff_access_test.go` `TestEachPermissionOpensItsOwnCalls`

#### Scenario: Order rights: Buyer and seller
- **WHEN** the buyer and the seller of an order without any permission make the calls they may make today
- **THEN** the answers are unchanged and nothing is audited
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/staff_access_test.go` `TestTheOwnersOfAnOrderNeedNoPermission`

#### Scenario: Order rights: The owner of the marketplace
- **WHEN** a token with the whole catalogue makes each call
- **THEN** each succeeds
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/staff_access_test.go` `TestTheOwnerOfTheMarketplaceMayDoAll`

#### Scenario: Order rights: The cash steps of the parties are not open to staff
- **WHEN** a member with every order permission calls `ReportCashPaid` and `ConfirmCashReceived` on a foreign return
- **THEN** both calls fail with `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cash_claim_test.go` `TestNobodyMovesTheCashOfSomebodyElse`

#### Scenario: Order rights: The dispute team reads the order it rules on

- **WHEN** a member with `dispute.view` alone lists the undos of a foreign order and then calls `GetReturnRequest`, `GetOrder` and `CloseDisputeHold`, and a member with `dispute.decide` alone closes a hold that can be closed and lists the undos
- **THEN** the list and the close succeed, and every other call fails with `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/staff_access_test.go` `TestEachPermissionOpensItsOwnCalls`

#### Scenario: Order rights: A service reads the order and not the return
- **WHEN** a service with `order.read` calls `GetOrder`, and then `GetReturnRequest` for a return of this order
- **THEN** the first succeeds and the second gets `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_return_read_test.go` `TestGetReturnRequestServicePrincipalDenied`
