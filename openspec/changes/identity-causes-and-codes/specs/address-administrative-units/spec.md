## ADDED Requirements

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
