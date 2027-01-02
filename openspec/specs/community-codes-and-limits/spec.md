# community-codes-and-limits Specification

## Purpose
Defines the reason codes and text limits of reviews, questions, reports and disputes, and what a seller may read of a dispute.

## Requirements

### Requirement: Hiding and showing a review take a code

`HideReview` SHALL take a `reason_code` of SPAM, OFFENSIVE, PERSONAL_DATA, OFF_TOPIC, FAKE or OTHER, and `UnhideReview` one of HIDDEN_BY_MISTAKE, APPEAL_ACCEPTED or OTHER. An unspecified code SHALL be `INVALID_ARGUMENT`. The note is optional, at most 500 characters, and required with OTHER. The hide code SHALL be stored and listed, and both codes SHALL be in the audit metadata as `reason_code`.

#### Scenario: Community codes: A code is needed and OTHER needs a note
- **WHEN** a moderator hides and shows a review with no code, with OTHER and no note, and with a code alone
- **THEN** the first two are refused (MODERATION_NOTE_REQUIRED for OTHER), and the last is stored, listed and audited with its code
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/limits_codes_test.go` `TestHidingAReviewNeedsACodeAndOtherNeedsANote`

### Requirement: A dispute takes a code

`CreateDispute` SHALL take a `reason_code` of NOT_RECEIVED, NOT_AS_DESCRIBED, DAMAGED, WRONG_ITEM, MISSING_ITEMS, COUNTERFEIT, REFUND_REFUSED or OTHER. An unspecified code SHALL be `INVALID_ARGUMENT`. The words are optional, at most 1000 characters, and required with OTHER.

#### Scenario: Community codes: A code is needed and OTHER needs words
- **WHEN** a buyer opens a dispute with no code, with OTHER and no words, and with DAMAGED alone
- **THEN** the first two are refused (DISPUTE_NOTE_REQUIRED for OTHER) and the last is stored with its code
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/limits_codes_test.go` `TestADisputeNeedsACodeAndOtherNeedsWords`

### Requirement: Typed text has one limit in the service and the table

Characters SHALL be counted, not bytes: question and answer 1000, review comment 2000, collection name 80 after trim, dispute words and resolution 1000, notes 500. Each refusal SHALL carry an ErrorInfo reason with the metadata `limit`, and the gateway SHALL pass it to the client. The tables SHALL refuse the same lengths and the codes the service does not know.

#### Scenario: Community codes: Each limit holds in the service
- **WHEN** each text is sent at its limit and one character beyond it
- **THEN** the first is taken and the second is refused with its reason and limit
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/limits_codes_test.go` `TestTypedTextHasOneLimitPerPlace`, `contexts/community/engagement/internal/rpc/limits_codes_test.go` `TestAResolutionHasALimit`

#### Scenario: Community codes: The tables refuse the same
- **WHEN** rows beyond a limit or with an unknown code are written to Postgres
- **THEN** each write fails with a check violation, and every Go code is taken
- **VERIFIED BY**: `contexts/community/engagement/internal/store/limits_codes_pg_test.go` `TestTheTablesRefuseWhatTheServiceRefuses`

#### Scenario: Community codes: Stored rows are cleaned by the migration
- **WHEN** the migration runs over rows with long texts, links and hidden reviews without a code
- **THEN** the texts are cut, the links removed and the codes set to OTHER
- **VERIFIED BY**: `contexts/community/engagement/internal/store/limits_codes_pg_test.go` `TestTheLimitsMigrationCleansStoredRows`

### Requirement: Questions and answers are screened

A question or an answer with a phone number, a link, an email address or a banned word SHALL be `INVALID_ARGUMENT` with reason QA_TEXT_REFUSED.

#### Scenario: Community codes: A contact in a question is refused
- **WHEN** a question holds a phone number and an answer a link
- **THEN** both are refused with QA_TEXT_REFUSED
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/limits_codes_test.go` `TestTypedTextHasOneLimitPerPlace`

### Requirement: Pictures are keys of uploads

Review `media_urls` and dispute `evidence_urls` SHALL be at most 5 keys of the form `<uuid>.jpg|png|webp|gif`, in the service and the table. Addresses SHALL be refused.

#### Scenario: Community codes: Six pictures or an address are refused
- **WHEN** a review and a dispute are sent with 6 keys and with an http address
- **THEN** they are refused, and 5 keys are taken
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/limits_codes_test.go` `TestTypedTextHasOneLimitPerPlace`, `contexts/community/engagement/internal/rpc/limits_codes_test.go` `TestADisputeNeedsACodeAndOtherNeedsWords`

### Requirement: A report of OTHER needs a note

`CreateReport` with the reason OTHER and no note SHALL be `INVALID_ARGUMENT` with reason REPORT_NOTE_REQUIRED.

#### Scenario: Community codes: OTHER without a note is refused
- **WHEN** a user reports a listing as OTHER with an empty note
- **THEN** it is refused, and with a note it is taken
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/limits_codes_test.go` `TestAReportOfOtherNeedsANote`

### Requirement: A refusal for a state carries a reason

Every `FAILED_PRECONDITION`, `ALREADY_EXISTS` and `RESOURCE_EXHAUSTED` refusal of `engagement` SHALL carry an ErrorInfo reason of the domain `engagement` that stands in `contracts/testdata/refusal-reasons.json`.

#### Scenario: Community codes: State refusals name their cause
- **WHEN** an order is not eligible, a reply exists, and a dispute is closed or skips a step
- **THEN** each answer names its own reason
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/limits_codes_test.go` `TestStateRefusalsCarryAReason`
