## MODIFIED Requirements

### Requirement: CreateOrder resolves the shipping address fail closed

`OrderService.CreateOrder` SHALL resolve the shipping address from the calling buyer's own addresses (`AddressService.ListAddresses` with the forwarded principal) before reserving anything: the address whose id equals `address_id`, or the buyer's default address when `address_id` is empty. It SHALL fail with `FAILED_PRECONDITION` "address not found" when no such address exists, the buyer has none, or the resolved address has an empty `city` (after trimming spaces), and with `UNAVAILABLE` when the address service errors. In every failure case it SHALL NOT reserve stock, hold a voucher, create a saga or change the cart. The order SHALL store the resolved address as its delivery snapshot.

#### Scenario: Address and ETA: The picked address is the order's address
- **WHEN** a buyer with addresses A (default) and B calls `CreateOrder` with `address_id` = B's id
- **THEN** the placed order's shipping address id and street are B's
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderUsesPickedAddress`

#### Scenario: Address and ETA: An empty address id uses the default address
- **WHEN** a buyer with addresses A and B (B is the default) calls `CreateOrder` with an empty `address_id`
- **THEN** the placed order's shipping address id is B's
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderEmptyAddressIDUsesDefault`

#### Scenario: Address and ETA: An unknown address id is refused and nothing is reserved
- **WHEN** a buyer calls `CreateOrder` with an `address_id` that is not in the buyer's address list
- **THEN** the call fails `FAILED_PRECONDITION` with message "address not found", zero stock reservations exist and the cart still holds all its lines
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderUnknownAddressRefused`

#### Scenario: Address and ETA: A buyer without any address is refused
- **WHEN** a buyer with no saved address calls `CreateOrder` with an empty `address_id`
- **THEN** the call fails `FAILED_PRECONDITION` with message "address not found" and zero stock reservations exist
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderNoAddressRefused`

#### Scenario: Address and ETA: Without a default address an empty address id is refused
- **WHEN** a buyer whose addresses are all non-default calls `CreateOrder` with an empty `address_id`
- **THEN** the call fails `FAILED_PRECONDITION` with message "address not found" and zero stock reservations exist
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderNoDefaultAddressRefused`

#### Scenario: Address and ETA: An address with an empty city is refused
- **WHEN** a buyer whose only address is the default and has city "" (or only spaces) calls `CreateOrder` with an empty `address_id`
- **THEN** the call fails `FAILED_PRECONDITION` with message "address not found", zero stock reservations exist, no order is placed and no shipping fee is charged
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderEmptyCityAddressRefused`

#### Scenario: Address and ETA: Another buyer's address id is refused
- **WHEN** buyer 1 calls `CreateOrder` with the `address_id` of an address owned by buyer 2
- **THEN** the call fails `FAILED_PRECONDITION` with the same message "address not found" as an unknown id and no order exists
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/address_test.go` `TestListAddressesReturnsOnlyTheCallersOwn`; `contexts/ordering/order/internal/rpc/address_test.go` `TestCreateOrderUnknownAddressRefused`

#### Scenario: Address and ETA: An identity outage never places an order
- **WHEN** a buyer calls `CreateOrder` while `ListAddresses` returns an error
- **THEN** the call fails `UNAVAILABLE`, zero stock reservations exist and the cart still holds all its lines
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderIdentityUnavailableRefused`

#### Scenario: Address and ETA: A missing address client refuses the order
- **WHEN** the order handler is built without an address client
- **THEN** the constructor returns an error that names the address client and no handler, so `order` never serves `CreateOrder` without one
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/errors_test.go` `TestNewOrderHandlerRefusesNilDependencies`

#### Scenario: Address and ETA: A non-user principal is refused before any identity call
- **WHEN** a service principal calls `CreateOrder`
- **THEN** the call fails `PERMISSION_DENIED` and `ListAddresses` is called 0 times
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderNonUserNoAddressLookup`
