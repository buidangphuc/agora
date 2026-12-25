## Why

A delivery address has three free texts: `city`, `district` and `ward`. The shipping fee looks for letters in the city, so a buyer who
types "Ha Noi" or "Sài Gòn" pays 35,000 instead of 20,000 and gets 4 days instead of 2. Since 2025-07-01 Vietnam has no districts:
34 provinces and 3,321 wards (Decision 19/2025/QĐ-TTg). Many buyers still know only the old units.

Owner decisions, 2026-12-24: the province is an enum, the ward is chosen from a list, and a buyer can enter an address with the units
of today and with the old ones. The whole province 79 (Hồ Chí Minh with the former Bình Dương and Bà Rịa - Vũng Tàu) costs the
inner-city fee.

## What Changes

- `contracts/admin-units` holds the units of today with their official codes and the old units with their successors. One Go package and
  one TypeScript module read the files.
- New enum `Province` whose numbers are the official codes.
- **BREAKING**: `Address`, `CreateAddressRequest` and `UpdateAddressRequest` lose `ward`, `district` and `city` and get `province` and
  `ward_code`. `Address` also has the read-only names `province_name` and `ward_name`.
- **BREAKING**: `CalculateShippingFeeRequest` gets `province` instead of `city`.
- `identity` stores codes and refuses an unknown province and a ward of another province.
- `order` takes the fee and the delivery time from a set of two provinces, compares the confirmed address by codes, and keeps codes and
  names in the order.
- The address form has two searchable lists, province and ward, and a tab "Địa chỉ cũ" with the old province, district and ward.
- Address pages, checkout, order pages, packing slip, data export, seeds and end-to-end steps use the codes and show the names.

## Capabilities

### New Capabilities
- `address-administrative-units`

### Modified Capabilities
- `advertised-price-ui`
- `checkout-contract`
- `identity-auth-contract`
- `order-address-eta`
- `order-user-erasure`
- `ui-account`

## Impact

`contracts`, `identity` (migration), `order`, `edge/gateway` (tests only), `apps/buyer`, `apps/seller`, `packages/web`, `tools/seed`, `e2e`.
`buf breaking` needs a narrow exception for the removed fields. There is no production and no real data: stored addresses are not converted.

## Non-goals

- No list of streets and no map.
- The old units are not stored. They are only a way to find the unit of today.
- No fee by district or ward, and no change of the fee amounts.
- No screen for editing the units. An update is a new version of the data files.

## Non-functional requirements

- The unit lists are not in the first load of a page. The address form adds at most 5 KB to it; the lists load when the form opens, the
  old units when their tab opens.
- `identity` and `order` read the units once at start. The check of an address needs no call and no query.

## Data classification

The units are public. An address stays personal data (PII): the codes replace the texts, and nothing new is collected, logged or sent.
Erasure in `order` also removes the codes.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Shipping fee | Tampering: a buyer sends a text that looks like an inner city | the province is an enum; the fee compares codes only |
| Stored address | Tampering: a ward that does not exist or lies in another province | `identity` checks both codes against the data before it writes |
| Address of another buyer | Information disclosure | unchanged: every call reads and writes only the caller's own addresses |
| Names on the packing slip | Spoofing: a client sends its own names | names are read-only and come from the data; a name in a request does not exist in the contract |
