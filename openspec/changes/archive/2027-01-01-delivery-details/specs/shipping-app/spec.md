## ADDED Requirements

### Requirement: The parcel page shows where the parcel goes

The page of one parcel SHALL show the receiver and the items from `order`, loaded apart from the parcel, without a cache. The lists SHALL NOT ask for them.

#### Scenario: Shipping app: One parcel shows the receiver and the items

- **WHEN** staff open one parcel
- **THEN** the page asks for the order of the parcel and shows name, phone, address and the items
- **VERIFIED BY**: `apps/shipping/src/app/parcelPage.test.tsx` `asks for the delivery details of the order of the parcel`, `apps/shipping/src/features/parcels/delivery.test.tsx` `shows the receiver and what is in the parcel`

#### Scenario: Shipping app: The parcel works without the address

- **WHEN** the delivery details cannot be read or are slow to answer
- **THEN** the parcel and its moves are sent without waiting for the address, and after a failed read the page says Chưa tải được địa chỉ
- **VERIFIED BY**: `apps/shipping/src/app/parcelPage.test.tsx` `keeps the parcel when the call fails`, `apps/shipping/src/app/parcelPage.test.tsx` `shows the parcel before the address arrives`, `apps/shipping/src/features/parcels/delivery.test.tsx` `keeps the parcel and its moves when the address does not load`

#### Scenario: Shipping app: A receiver who deleted the account

- **WHEN** the answer says that the buyer is erased
- **THEN** the page says so in words and still lists the items
- **VERIFIED BY**: `apps/shipping/src/features/parcels/delivery.test.tsx` `says that the buyer deleted the account`
