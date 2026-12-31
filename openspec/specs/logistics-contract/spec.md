# logistics-contract Specification

## Purpose
The contract of the logistics service: its six calls, the states and reasons of a parcel, the staff permissions, and the ParcelMoved event.

## Requirements

### Requirement: The contract of parcels

The contract SHALL define the calls, enums and event of a parcel, and the fields of an order that a parcel is made from, only by adding.

#### Scenario: Logistics contract: The service has the six calls
- **WHEN** a reader looks up `platform.logistics.v1.LogisticsService`
- **THEN** it has `ListParcels`, `GetParcel`, `GetParcelStats`, `MoveParcel`, `MoveParcels` and `GetTracking`
- **VERIFIED BY**: `contracts/logistics_contract_test.go` `TestLogisticsServiceHasTheSixCalls`

#### Scenario: Logistics contract: The fixed sets of a parcel are enums
- **WHEN** a reader looks up the state, direction, reason and refusal of a parcel and `CancelReason`
- **THEN** each is an enum with the values of the plan
- **VERIFIED BY**: `contracts/logistics_contract_test.go` `TestLogisticsFixedSets`

#### Scenario: Logistics contract: A parcel carries no personal text
- **WHEN** a reader looks up the messages of a parcel, its event and its tracking
- **THEN** a name, phone or street is not in them, and tracking does not have the note or the actor
- **VERIFIED BY**: `contracts/logistics_contract_test.go` `TestParcelAndItsEventsCarryNoPersonalText`

#### Scenario: Logistics contract: The order carries what a parcel needs
- **WHEN** a reader looks up `OrderShipped` and `Order`
- **THEN** the shipped event has shop, provinces, payment method, amounts, currency and promised time, and the order has `delivered_at`
- **VERIFIED BY**: `contracts/logistics_contract_test.go` `TestOrderCarriesWhatTheParcelNeeds`

### Requirement: The rights and the audit names of logistics

The staff and audit catalogues SHALL name the permissions of parcels and the move of a parcel.

#### Scenario: Logistics contract: The shipping permissions are in the catalogue
- **WHEN** the staff catalogue of Go is compared with the shared list
- **THEN** `shipment.view` and `shipment.edit` of area `shipping` are in both, and `shipment.edit` needs `shipment.view`
- **VERIFIED BY**: `packages/go/pkg/staffperm/catalogue_test.go` `TestCatalogueEqualsTheContractFile`

#### Scenario: Logistics contract: A parcel move is in the audit catalogue
- **WHEN** the audit catalogue of Go is compared with the shared list
- **THEN** both hold the action `parcel.move` and the target type `parcel`
- **VERIFIED BY**: `packages/go/pkg/auditx/catalogue_test.go` `TestTheCatalogueIsTheSharedList`

#### Scenario: Logistics contract: An unknown audit name is not accepted
- **WHEN** a name that the audit catalogue does not hold is looked up
- **THEN** it is not known as an action or a target type
- **VERIFIED BY**: `packages/go/pkg/auditx/catalogue_test.go` `TestAnUnknownNameIsNotInTheCatalogue`

### Requirement: Delivery reasons belong to the system

`CancelOrder` SHALL refuse the four delivery reasons from a buyer.

#### Scenario: Logistics contract: A buyer cannot send a delivery reason
- **WHEN** the buyer of an order calls `CancelOrder` with a parcel returned, lost, damaged or pickup failed reason
- **THEN** the call is `PERMISSION_DENIED` and the order is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cancel_reason_test.go` `TestCancelOrderSystemReasonCodeDenied`
