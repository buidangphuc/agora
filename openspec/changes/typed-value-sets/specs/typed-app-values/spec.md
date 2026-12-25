## ADDED Requirements

### Requirement: A closed value travels as an enum

A value with a fixed set SHALL travel as an enum of the contract, and the text field that carried it before SHALL be deprecated and
never read or set. This covers the voucher refusal, the plan limits, the saga step, the wallet entry, the moderation reason, the
screen flag, the report reason, the KYC document type and reject reason, and the share target. A service SHALL refuse
`UNSPECIFIED` and a number outside the enum with `INVALID_ARGUMENT` where the value is required. Where a table stores the value, it
SHALL store the lower-case name of `packages/go/pkg/enumtext` (the wallet ledger keeps upper case) and a CHECK SHALL refuse any other text.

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
- **WHEN** a seller lists entries of every stored type and status
- **THEN** each entry carries its enum value, and a text outside the sets fails the call instead of being sent as unknown
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/wallet_ledger_test.go` `TestEveryStoredLedgerTextHasItsContractValue`, `contexts/payment/payment/internal/rpc/wallet_ledger_test.go` `TestAnUnknownLedgerTextIsAnErrorNotAnEntry`, `contexts/payment/payment/internal/store/schema_pg_test.go` `TestTheLedgerKeepsOnlyKnownStatuses`

### Requirement: One list of reasons against a listing

Moderation decisions, buyer reports and the AI screen SHALL use the one enum `ModerationReason`. Every reason of a report SHALL
also be a reason of a decision. A screen flag SHALL name its source (keyword, AI, unreadable AI answer) and SHALL carry the keyword or the reason.

#### Scenario: Typed values: A flag names its source and its reason
- **WHEN** an admin reads the queue with a keyword hit, an AI reason and an unreadable AI answer
- **THEN** each flag carries its source with the keyword or the reason
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/screen_flags_test.go` `TestTheQueueNamesTheSourceAndReasonOfEveryFlag`, `contexts/catalog/listing/internal/listing/listing_test.go` `TestCreateWithEventKeepsThatTheAIAnswerWasUnreadable`

#### Scenario: Typed values: The prompt offers the reasons of the contract
- **WHEN** the screen builds its prompt
- **THEN** it names every reason that a report can have and never the reason of the server
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/screen/test_llm_screen.py` `test_the_prompt_names_every_reason_the_screen_may_give`, `contexts/ai/ai/tests/unit/transport/test_ai_servicer.py` `test_screen_listing_sends_the_reasons_and_the_unreadable_mark`

#### Scenario: Typed values: A moderator can give the reason of a report
- **WHEN** the shared lists of report reasons and decision reasons are compared
- **THEN** every report reason is a decision reason, scam included, and only the reason of the server is missing from the decisions
- **VERIFIED BY**: `packages/web/contract/src/views/typed-sets.test.ts` `lets a moderator give every reason a report can have`, `packages/web/contract/src/views/typed-sets.test.ts` `keeps only the reason of the server out of the moderation choices`

### Requirement: Voucher and referral codes have one spelling

`promotion` SHALL trim a voucher code and turn it into upper case when it creates a voucher and at every lookup by code; `referral`
SHALL do the same with a referral code. The tables SHALL refuse a code that is not trimmed upper case.

#### Scenario: Typed values: A voucher is found in any spelling
- **WHEN** a voucher `Sale10` is created and a buyer enters ` sale10 `
- **THEN** it is stored as `SALE10` and found, and a second `SALE10` is refused as a duplicate
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_code_test.go` `TestAVoucherIsStoredInUpperCaseAndFoundInAnySpelling`, `contexts/growth/promotion/internal/voucher/voucher_code_test.go` `TestTheSameCodeInAnotherSpellingIsADuplicate`, `contexts/growth/promotion/internal/store/typed_sets_pg_test.go` `TestTheVoucherTableKeepsOnlyTrimmedUpperCaseCodes`

#### Scenario: Typed values: A blank voucher code is a missing code
- **WHEN** a buyer sends a code of spaces
- **THEN** the refusal is `CODE_REQUIRED`
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_code_test.go` `TestABlankCodeIsRefusedAsMissing`

#### Scenario: Typed values: A referral code is found in any spelling
- **WHEN** a user redeems or registers with a code in lower case
- **THEN** the referral is attributed to its owner
- **VERIFIED BY**: `contexts/growth/referral/internal/referral/referral_test.go` `TestAReferralCodeIsUpperCaseAndFoundInAnySpelling`, `contexts/growth/referral/internal/consumer/identity_test.go` `TestUserRegisteredAttributesACodeInLowerCase`, `contexts/growth/referral/internal/store/typed_sets_pg_test.go` `TestTheTablesKeepOnlyUpperCaseCodesAndKnownTargets`

### Requirement: Plan limits are typed and say unlimited

`GetEntitlements` SHALL answer `plan_limits` with an allowance for listings and for featured listings (`unlimited`, or a `count`), the
analytics level and priority support. No number SHALL stand for unlimited. The seller plan page SHALL show "Không giới hạn" for an
unlimited allowance and no line when the allowance could not be read.

#### Scenario: Typed values: The plan table keeps typed limits
- **WHEN** a plan row is written with a text number, a missing allowance, a negative count or an unknown analytics level
- **THEN** the table refuses it, and the migration turns the seeded texts into typed limits
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/typed_sets_pg_test.go` `TestThePlanTableKeepsOnlyTypedLimits`, `contexts/growth/promotion/internal/store/typed_sets_pg_test.go` `TestMigrationTypesTheStoredCodesAndLimits`

#### Scenario: Typed values: An unread allowance is not shown
- **WHEN** the entitlements of the seller could not be read
- **THEN** the plan page shows no line "Số tin tối đa"
- **VERIFIED BY**: `apps/seller/src/app/seller/plans/page.test.tsx` `shows no allowance when it could not be read`

### Requirement: People read a Vietnamese label for a closed value

The label maps of the closed sets that more than one app shows SHALL live in `packages/web/contract/src/views` and SHALL be exhaustive over
the enum. A number that a build does not know SHALL show a generic Vietnamese text, never the number or a code.

#### Scenario: Typed values: Every value has its own label
- **WHEN** the shared label functions receive every named value of their enum
- **THEN** each has its own Vietnamese text
- **VERIFIED BY**: `packages/web/contract/src/views/typed-sets.test.ts` `has its own Vietnamese text for every value of the contract`

#### Scenario: Typed values: An unknown value shows no code
- **WHEN** a label function receives a number that this build does not know
- **THEN** it answers the generic text and not the number
- **VERIFIED BY**: `packages/web/contract/src/views/typed-sets.test.ts` `shows a value that this build does not know as unknown`

#### Scenario: Typed values: The KYC form asks for the document type
- **WHEN** a seller opens the upload form
- **THEN** it offers the three document types with none chosen, and nothing can be sent until one is chosen
- **VERIFIED BY**: `apps/seller/src/features/seller/verification/KycUploadForm.test.tsx` `offers the three document types and sends nothing until one is chosen`, `apps/seller/src/features/seller/verification/actions.test.ts` `refuses a document type outside the contract before any call`

#### Scenario: Typed values: The order timeline names every step
- **WHEN** an order shows its saga steps
- **THEN** every step kind has a Vietnamese title and an unknown kind or status stays neutral
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderTimeline.test.tsx` `names every step of the contract in Vietnamese and keeps an unknown one neutral`
