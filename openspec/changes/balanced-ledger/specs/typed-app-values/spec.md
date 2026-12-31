## ADDED Requirements

### Requirement: Payment compares codes and not words

`payment` SHALL use the enums of the contract for its statuses, reasons and kinds, SHALL keep each set of them once in Go, and SHALL give them to SQL as parameters. Whether a seller is banned SHALL be decided by the enum of the event and never by a word cut from its name.

#### Scenario: Typed values: The SQL of payment types no code

- **WHEN** the guard reads the SQL in the Go sources of `payment`
- **THEN** no status, type, kind or reason is compared with or set to a number or word typed there
- **VERIFIED BY**: `contexts/payment/payment/internal/store/sql_words_test.go` `TestNoSQLOfThePaymentServiceTypesACode`

#### Scenario: Typed values: Every account status decides by its enum

- **WHEN** `UserStatusChanged` arrives with each value of `UserStatus` and with a number that the build does not know, and the seller asks for a payout after each
- **THEN** only BANNED refuses the payout, and the unknown number changes nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/events/account_status_test.go` `TestOnlyTheBannedStatusHoldsAPayout`

## MODIFIED Requirements

### Requirement: A closed value travels as an enum

A value with a fixed set SHALL travel as an enum of the contract, and the text field that carried it before SHALL be deprecated and
never read or set. This covers the voucher refusal, the plan limits, the saga step, the wallet entry, the moderation reason, the
screen flag, the report reason, the KYC document type and reject reason, and the share target. A service SHALL refuse
`UNSPECIFIED` and a number outside the enum with `INVALID_ARGUMENT` where the value is required. Where a table stores the value, it
SHALL store the lower-case name of `packages/go/pkg/enumtext` (older columns of `payment` keep upper case) and a CHECK SHALL refuse any other text.

#### Scenario: Typed values: Every closed set is an enum
- **WHEN** the contract test reads the messages that carried a closed set as text
- **THEN** each has a typed field beside a deprecated text field
- **VERIFIED BY**: `contracts/typed_sets_contract_test.go` `TestAFixedSetIsAnEnumAndItsTextFieldIsDeprecated`

#### Scenario: Typed values: KYC tables refuse unknown texts
- **WHEN** a row is written with an unknown document type or reject reason
- **THEN** the table refuses it
- **VERIFIED BY**: `contexts/identity/verification/internal/store/documents_test.go` `TestTheTableKeepsOnlyKnownDocumentTypesAndRejectReasons`

#### Scenario: Typed values: The seller names the document type
- **WHEN** a seller submits a passport, then a submission without a type or with an unknown one
- **THEN** the first is stored and listed as a passport, and the others fail `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestSubmitKycKeepsTheChosenDocumentTypeAndRefusesUnknownOnes`

#### Scenario: Typed values: Every stored ledger text has a contract value

- **WHEN** the test walks every kind and account of the ledger and a seller lists a line of each
- **THEN** each line carries a type and a status of the contract, and a kind or account without one fails the test instead of being sent as unknown
- **VERIFIED BY**: `contexts/payment/payment/internal/store/ledger_lines_test.go` `TestTheLinesAddUpToTheBalance`, `contexts/payment/payment/internal/rpc/wallet_ledger_test.go` `TestEveryLineOfTheLedgerHasItsContractValue`
