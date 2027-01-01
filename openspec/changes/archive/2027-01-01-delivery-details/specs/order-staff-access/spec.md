## ADDED Requirements

### Requirement: The delivery details of an order have their own call

`OrderService` SHALL define `GetDeliveryDetails`, which answers the name, phone and street of the recipient, the ward and province, whether the buyer is erased, and the items of the parcel. The items SHALL carry no price.

#### Scenario: Delivery details: The call has fixed names and numbers

- **WHEN** the descriptor test reads `OrderService.GetDeliveryDetails` and its messages
- **THEN** the request holds the order id, the response holds `recipient_name`, `phone`, `street`, `ward_name`, `province`, `erased` and `items` with the numbers 1 to 7
- **VERIFIED BY**: `contracts/platform/order/v1/delivery_details_contract_test.go` `TestDeliveryDetailsHaveFixedNamesAndNumbers`

#### Scenario: Delivery details: An item carries no price

- **WHEN** the descriptor test reads `DeliveryItem`
- **THEN** it holds the title, the variant name and the quantity, and does not hold a price or any other field
- **VERIFIED BY**: `contracts/platform/order/v1/delivery_details_contract_test.go` `TestDeliveryItemsCarryNoPrice`

### Requirement: A refused address has a fixed reason

`order` SHALL refuse the delivery details of an order that was not handed over with `FailedPrecondition` and the reason `ORDER_NOT_HANDED_OVER`. No app shows it from the refusal table.

#### Scenario: Delivery details: An order that was not handed over has a fixed reason

- **WHEN** `order` refuses with `ErrNotHandedOver`
- **THEN** the status is `FailedPrecondition` with the reason `ORDER_NOT_HANDED_OVER` of the domain `order`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/delivery_refusal_test.go` `TestAnOrderThatWasNotHandedOverHasItsReason`

### Requirement: The edge gates the delivery details

The gateway SHALL forward `GetDeliveryDetails` only for a user with `shipment.view` and SHALL treat it as a read.

#### Scenario: Delivery details: Only shipment.view passes the edge

- **WHEN** holders of one permission each, a seller, a token with the old admin scopes and a visitor call `GetDeliveryDetails` through the gateway
- **THEN** only the holder of `shipment.view` reaches `order`, a visitor gets HTTP 401 and all others HTTP 403
- **VERIFIED BY**: `edge/gateway/internal/edge/order_staff_policy_test.go` `TestOrderProceduresNeedTheirPermission`

#### Scenario: Delivery details: The edge repeats the read when order is down

- **WHEN** `order` answers `UNAVAILABLE` to `GetDeliveryDetails`
- **THEN** the gateway calls it again, as for other reads
- **VERIFIED BY**: `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`

### Requirement: An address is read by shipment staff while the order is on its way

`order` SHALL answer the delivery details only to a user with `shipment.view`, only while the order is SHIPPED, and only after `order.delivery_view` is audited. It SHALL know an erased buyer from the stored address and not from the name.

#### Scenario: Delivery details: Shipment staff read the address of a shipped order

- **WHEN** staff with shipment.view ask for the delivery details of a SHIPPED order
- **THEN** they read the recipient, phone, street, ward, province and the items, after order.delivery_view was written with the order id only
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/delivery_details_test.go` `TestStaffWhoSeeShipmentsReadTheDeliveryDetails`

#### Scenario: Delivery details: Nobody else reads an address

- **WHEN** a visitor, the buyer, the seller, staff without shipment.view or a service asks
- **THEN** the call is refused with Unauthenticated for a visitor and PermissionDenied for the others, and nothing is audited
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/delivery_details_test.go` `TestNobodyElseReadsTheDeliveryDetails`

#### Scenario: Delivery details: An address is readable only while the order is shipped

- **WHEN** staff ask for an order that is pending, paid, completed or cancelled
- **THEN** the call is refused with ORDER_NOT_HANDED_OVER and no address
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/delivery_details_test.go` `TestDeliveryDetailsOnlyWhileTheOrderIsShipped`

#### Scenario: Delivery details: No address without an audit row

- **WHEN** the audit write fails
- **THEN** the call is Unavailable and answers no address
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/delivery_details_test.go` `TestNoAddressWhenTheAuditIsDown`

#### Scenario: Delivery details: An erased buyer is known by the stored address

- **WHEN** the buyer deleted the account, or another buyer typed the mask as name and street
- **THEN** only the erased one answers erased with empty texts and the items
- **VERIFIED BY**: `contexts/ordering/order/internal/store/delivery_details_test.go` `TestAnErasedBuyerIsKnownByTheStoredAddress`, `contexts/ordering/order/internal/rpc/delivery_details_test.go` `TestAnErasedBuyerHasNoDeliveryText`
