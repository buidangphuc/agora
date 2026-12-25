## ADDED Requirements

### Requirement: The address contract names units by code

`platform.identity.v1` SHALL have the enum `Province` with one value per province of `contracts/admin-units/units.json`, whose number is the
official code, and 0 for unspecified. `Address`, `CreateAddressRequest` and `UpdateAddressRequest` SHALL carry `province` and `ward_code`;
the fields `ward`, `district` and `city` SHALL be removed and their numbers and names reserved. `Address` SHALL also carry `province_name`
and `ward_name`, documented as read-only and derived from the codes.

#### Scenario: The enum is the list of provinces
- **WHEN** the enum is compared with the provinces of the data
- **THEN** both have the same 34 codes, and the name of each value is the name of its province without accents
- **VERIFIED BY**: `contracts/admin-units/units_test.go` `TestProvinceEnumIsTheListOfProvinces`

#### Scenario: Address messages carry codes and no free text
- **WHEN** the descriptor test reads the three address messages
- **THEN** each has `province` and `ward_code`, none has `ward`, `district` or `city`, the removed names and numbers are reserved, and the requests have no name of a unit
- **VERIFIED BY**: `contracts/platform/identity/v1/address_contract_test.go` `TestAddressMessagesCarryCodes`
