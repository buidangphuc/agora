# address-administrative-units Specification

## Purpose
Addresses use the provinces and wards of Vietnam since 2025-07-01 by their official codes: the shared data, the way from an old address to a present one, and the fields of the address form.

## Requirements

### Requirement: Administrative units come from one data set

`contracts/admin-units` SHALL hold every province and ward of today with its official code, name and type, and every old province, district
and ward with the codes of its successors. The Go units and the web apps SHALL read these files and no other list.

#### Scenario: The data is complete and linked
- **WHEN** the data files are checked
- **THEN** there are 34 provinces and 3,321 wards with unique codes, each ward in one province, and 63 old provinces and 10,040 old wards that each lead to 1 to 5 known wards of one province of today
- **VERIFIED BY**: `tools/asdlc/tests/test_admin_units.py` `test_every_current_unit_has_its_own_code`, `tools/asdlc/tests/test_admin_units.py` `test_every_old_ward_leads_to_current_wards`, `tools/asdlc/tests/test_admin_units.py` `test_an_old_province_leads_to_one_current_province`

#### Scenario: Go and web read the same units
- **WHEN** the Go package and the web module look up ward 00004 and an unknown ward
- **THEN** both name "Phường Ba Đình" in province 1, and both know no ward for the unknown code
- **VERIFIED BY**: `contracts/admin-units/units_test.go` `TestWardLookup`, `packages/web/contract/src/admin-units.test.ts` `finds a ward with its province`

#### Scenario: Broken unit data is refused
- **WHEN** the Go package reads data with a repeated code, a unit without a name or a province that is not in the enum
- **THEN** it fails with an error that names the code
- **VERIFIED BY**: `contracts/admin-units/units_test.go` `TestParseRefusesBrokenUnits`

### Requirement: An address is stored with a known province and ward

`CreateAddress` and `UpdateAddress` SHALL accept an address only with a province of the data and a ward code of this province, and SHALL
otherwise fail with `INVALID_ARGUMENT` and store nothing. Every returned address SHALL carry the names of its units from the data.

#### Scenario: A known ward is stored and named
- **WHEN** a buyer creates an address with province 1 and ward 00004
- **THEN** the stored address has both codes, and the answer has the names "Hà Nội" and "Phường Ba Đình"
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/address_units_test.go` `TestAddressIsNamedFromItsCodes`, `contexts/identity/identity/internal/store/address_pg_test.go` `TestAddressUnits_Postgres`

#### Scenario: Unknown units are refused
- **WHEN** a buyer creates or updates an address without a province, with a province number that does not exist, without a ward, with an unknown ward, or with a ward of another province
- **THEN** the call fails with `INVALID_ARGUMENT` and nothing is stored
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/address_units_test.go` `TestAddressUnitsRefused`

#### Scenario: A ward belongs to exactly one province
- **WHEN** each of the 3,321 wards is checked with each of the 34 provinces
- **THEN** it is accepted with its own province and with no other
- **VERIFIED BY**: `contracts/admin-units/units_test.go` `TestEveryWardHasExactlyOneProvince`

#### Scenario: The units of another buyer's address cannot be changed
- **WHEN** a buyer updates the address of another buyer with valid units
- **THEN** the call fails with `NOT_FOUND` and the address keeps its units
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/address_ownership_pg_test.go` `TestUpdateAddressOfAnotherUserIsNotFoundAndChangesNothing`

### Requirement: Buyers choose the units from lists

The address form SHALL offer the province and then the ward of this province, each in a list with a search that ignores accents and case.
It SHALL NOT accept a typed name that is not chosen. A change of the province SHALL clear the ward.

#### Scenario: A buyer chooses province and ward
- **WHEN** a buyer types "ha noi", chooses "Hà Nội", types "ba dinh" and chooses "Phường Ba Đình"
- **THEN** the form holds province 1 and ward 00004
- **VERIFIED BY**: `packages/web/ui/src/adapters/AddressUnitFields.test.tsx` `finds province and ward without accents`

#### Scenario: Another province clears the ward
- **WHEN** a buyer who chose Hà Nội and Phường Ba Đình chooses "Đà Nẵng"
- **THEN** the ward is empty and the list offers only wards of Đà Nẵng
- **VERIFIED BY**: `packages/web/ui/src/adapters/AddressUnitFields.test.tsx` `clears the ward when the province changes`

#### Scenario: A typed name that is not chosen is not taken
- **WHEN** a buyer types "Sài Gòn" and leaves the field
- **THEN** the field is empty again and the form has no province
- **VERIFIED BY**: `packages/web/ui/src/adapters/AddressUnitFields.test.tsx` `does not take a typed name that is not chosen`

#### Scenario: The lists work with the keyboard
- **WHEN** a buyer opens a list, moves with the arrow keys, presses Enter, opens it again and presses Escape
- **THEN** the marked entry is chosen, Escape closes only the list, and the dialog stays open
- **VERIFIED BY**: `packages/web/ui/src/adapters/AddressUnitFields.test.tsx` `works with the keyboard and Escape closes only the list`

#### Scenario: Lists that cannot be loaded can be tried again
- **WHEN** the unit data fails to load
- **THEN** the form shows an error with "Thử lại", and the lists appear after a press when the data loads
- **VERIFIED BY**: `packages/web/ui/src/adapters/AddressUnitFields.test.tsx` `offers a retry when the units cannot be loaded`

#### Scenario: The form refuses an address without a ward
- **WHEN** a buyer submits the form with a province and no ward
- **THEN** the ward field shows an error and gets the focus, and no request is sent
- **VERIFIED BY**: `apps/buyer/src/features/address/address.test.tsx` `asks for the ward and sends nothing without it`

### Requirement: Buyers can start from an old address

The form SHALL have a tab "Địa chỉ cũ" with the old province, district and ward. An old ward with one successor SHALL fill in the province and
ward of today. An old ward with several SHALL show all of them as a choice without a preselection. The old units SHALL NOT be sent.

#### Scenario: One successor is filled in
- **WHEN** a buyer chooses "Thành phố Hà Nội", "Quận Ba Đình" and "Phường Phúc Xá"
- **THEN** the form shows "Phường Hồng Hà, Hà Nội" and holds province 1 and ward 00097
- **VERIFIED BY**: `packages/web/ui/src/adapters/AddressUnitFields.test.tsx` `fills in the only successor of an old ward`

#### Scenario: Several successors are offered
- **WHEN** a buyer chooses the old ward "Phường Điện Biên" of Quận Ba Đình
- **THEN** its four wards of today are offered, none is chosen, and the form has no ward until the buyer picks one
- **VERIFIED BY**: `packages/web/ui/src/adapters/AddressUnitFields.test.tsx` `asks when an old ward has several successors`

#### Scenario: Another old unit clears the result
- **WHEN** a buyer changes the old district after a ward of today was filled in
- **THEN** the form is without a province and a ward, and cannot be sent, until an old ward is chosen again
- **VERIFIED BY**: `packages/web/ui/src/adapters/AddressUnitFields.test.tsx` `clears the result when an old unit changes`

### Requirement: Screens show the names of the units

The address book, the checkout, the order pages and the packing slip SHALL show street, ward name and province name. The seeds SHALL send
codes of the data.

#### Scenario: An address reads street, ward, province
- **WHEN** an address "1 Phan Đình Phùng" in ward 00004 is shown
- **THEN** it reads "1 Phan Đình Phùng, Phường Ba Đình, Hà Nội"
- **VERIFIED BY**: `apps/buyer/src/features/address/address.test.tsx` `renders cards with a default Tag only on the default address`, `packages/web/contract/src/views/orders.test.ts` `joins the address with the names of its units`

#### Scenario: A seeded address outside the data is reported
- **WHEN** the addresses of the seeds and of the end-to-end data are checked against `units.json`, and a copy has a ward of another province
- **THEN** every address of the seeds passes, and the changed copy fails with its ward code
- **VERIFIED BY**: `tools/seed/tests/test_seed_addresses.py` `test_seeded_addresses_use_known_units`, `tools/seed/tests/test_seed_addresses.py` `test_a_ward_of_another_province_is_reported`

### Requirement: A delivery address has a mobile phone and bounded texts

`CreateAddress` and `UpdateAddress` SHALL accept the phone rule of the login, Vietnamese mobile numbers only, and store the number as `+84` E.164. The recipient name SHALL be trimmed, at most 80 characters, and the street at most 200 characters, both without control characters. The table SHALL hold the same rules, and its migration SHALL clean old rows first, deleting an address whose phone is not a mobile number and making the newest remaining address the default of a user left without one.

#### Scenario: The delivery phone is stored as +84
- **WHEN** a buyer saves an address with the phone written as `091 234-5678`, and then with a landline
- **THEN** the first is stored as `+84912345678`, and the second fails `INVALID_ARGUMENT` with the reason `PHONE_INVALID`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/refusal_causes_test.go` `TestDeliveryPhoneFollowsTheLoginRule`

#### Scenario: Address texts have a limit
- **WHEN** a recipient name of 81 characters, a street of 201 characters a text with a control character or an empty field is saved
- **THEN** the call fails with `RECIPIENT_NAME_INVALID`, `STREET_INVALID` or, for an empty phone, `PHONE_INVALID`, and the metadata of a text holds the limit
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/refusal_causes_test.go` `TestAddressTextsHaveALimit`, `contexts/identity/identity/internal/rpc/refusal_causes_test.go` `TestAnEmptyRecipientFieldNamesItsCause`

#### Scenario: Old address rows are cleaned before the checks
- **WHEN** the migration runs over rows with separators, control characters, long texts, a landline and a blank name
- **THEN** the mobile rows are rewritten to `+84` and fit the limits, and the other rows are deleted, and a user who lost the default address gets the newest remaining one
- **VERIFIED BY**: `contexts/identity/identity/internal/store/checks_pg_test.go` `TestTheChecksMigrationCleansOldRows`
