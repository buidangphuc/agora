# refusal-contract Specification

## Purpose
Defines how every service says why it refuses: reason, metadata that a client may read, shared limits of typed fields, and the words that the apps show.

## Requirements

### Requirement: Every state or limit refusal of a Go service has a reason

The contract test SHALL cover every Go service and SHALL fail for a state or limit refusal without a reason, unless the case stands in a list with the cause why no user can reach it. It covers only refusals written in `contexts/`: the shared mapper of `packages/go/pkg/grpcx` can still answer an unmapped unique violation, or pass on the code of an upstream refusal, without a reason. `status.Error` and `status.Errorf` SHALL never be exempt, `status.New` only with an ErrorInfo in its own block, and a code that is not a literal SHALL count as a state or limit code.

#### Scenario: Refusal contract: A refusal without a reason is found

- **WHEN** a service returns a state or limit status without ErrorInfo that is not listed
- **THEN** the contract test fails
- **VERIFIED BY**: `contracts/refusal_without_reason_contract_test.go` `TestEveryStateOrLimitRefusalHasAReason`

#### Scenario: Refusal contract: Every shape of a bare refusal is found

- **WHEN** a bare refusal stands beside an explained one, takes its code from a variable, stands in a table rule or is the fallback of a helper
- **THEN** the scan reports each, and not the explained ones
- **VERIFIED BY**: `contracts/refusal_without_reason_contract_test.go` `TestTheScanFindsEveryShapeOfABareRefusal`

### Requirement: The shared table names the metadata a client may see

Each row of `contracts/testdata/refusal-reasons.json` SHALL list in `metadata` the keys that its service sends. The gateway SHALL forward exactly these keys for `FAILED_PRECONDITION`, `INVALID_ARGUMENT`, `RESOURCE_EXHAUSTED` and `ALREADY_EXISTS`, and SHALL drop every other key. A fact that names another person or quotes a staff note SHALL NOT be a key of any row. The contract test SHALL fail for metadata that it cannot give to a reason.

#### Scenario: Refusal contract: Each row names the metadata of its service

- **WHEN** a service sends a metadata key that the row does not name, or the row names a key that the service does not send
- **THEN** the contract test fails
- **VERIFIED BY**: `contracts/refusal_metadata_contract_test.go` `TestEveryRefusalRowNamesTheMetadataTheServiceSends`

#### Scenario: Refusal contract: The gateway list is the table

- **WHEN** the gateway lets through a key that no row names, or drops one that a row names
- **THEN** the gateway test fails
- **VERIFIED BY**: `edge/gateway/internal/edge/public_metadata_test.go` `TestThePublicMetadataIsWhatTheTableNames`

#### Scenario: Refusal contract: The named metadata reaches the client

- **WHEN** an upstream refuses with the metadata of a row and one more key
- **THEN** the client receives the keys of the row and not the other one
- **VERIFIED BY**: `edge/gateway/internal/edge/public_metadata_test.go` `TestTheMetadataOfEveryRowReachesTheClient`

### Requirement: The limits of the forms stand in one table

`contracts/testdata/field-limits.json` SHALL hold each limit that a form needs, as `context.field` with `min`, `max` and `unit`. A limit that depends on data of the caller, such as the featured listings of a plan, is not in the table: the client reads it from the entitlement or from the refusal metadata. Each service of the table SHALL compare its entries with its constants in both directions, and `packages/web/contract` SHALL export the same table as constants.

#### Scenario: Form limits: A service with another limit fails

- **WHEN** a service has another limit than the shared file, or a field the file lacks
- **THEN** the test of that service fails
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/field_limits_test.go` `TestTheFieldLimitsOfTheFileAreTheLimitsOfTheService`

#### Scenario: Form limits: The web reads the same limits

- **WHEN** the constant of the web differs from the shared file
- **THEN** the web test fails
- **VERIFIED BY**: `packages/web/contract/src/field-limits.test.ts`

### Requirement: Public texts have one check

`engagement` and `shop` SHALL check public texts with `packages/go/pkg/textcheck`.

#### Scenario: Public texts: A shop text is checked as a review is

- **WHEN** a seller saves a name or a tagline with a list of sizes, a phone number or a link
- **THEN** the list of sizes is accepted and the contact detail is refused
- **VERIFIED BY**: `contexts/shop/shop/internal/shop/text_test.go` `TestTheShopTextsUseTheSharedCheck`, `packages/go/pkg/textcheck/textcheck_test.go` `TestRefusedTexts`

### Requirement: Every refusal that an app reads has words

`packages/web/contract` SHALL hold Vietnamese and English words for each reason of `contracts/testdata/refusal-reasons.json` whose audience names an app.

#### Scenario: Refusal words: has words for each reader

- **WHEN** a row of `refusal-reasons.json` names an app
- **THEN** `refusalText` gives words for that app in both languages, with and without the metadata
- **VERIFIED BY**: `packages/web/contract/src/views/refusals.test.ts` `%s has words for each of its readers`

#### Scenario: Refusal words: the tables follow the contract

- **WHEN** a word table names a reason, a reader or a metadata key that the shared table lacks
- **THEN** the test fails
- **VERIFIED BY**: `packages/web/contract/src/views/refusals.test.ts` `the %s table names only rows, readers and metadata of the contract`

#### Scenario: Refusal words: listing and search rows are read

- **WHEN** a screen can receive a refusal of `listing` or `search`
- **THEN** the row names that app
- **VERIFIED BY**: `packages/web/contract/src/views/refusals.test.ts` `includes the refusals of listing and search that a screen shows`

### Requirement: The words carry the facts of the refusal

One function SHALL turn an error into words from its `ErrorInfo` domain, reason and metadata, with a variant per reader where the advice differs, and SHALL give the generic text for everything else.

#### Scenario: Refusal words: numbers and dates

- **WHEN** a refusal carries a limit, an amount or a date
- **THEN** the words name it
- **VERIFIED BY**: `packages/web/contract/src/views/refusals.test.ts` `carry the number and the date of the metadata`

#### Scenario: Refusal words: an unreadable value

- **WHEN** a metadata value cannot be read
- **THEN** the words without that value are shown
- **VERIFIED BY**: `packages/web/contract/src/views/refusals.test.ts` `drop a value that cannot be read`

#### Scenario: Refusal words: voucher refusal

- **WHEN** order refuses a voucher with its cause
- **THEN** the words name the cause
- **VERIFIED BY**: `packages/web/contract/src/views/refusals.test.ts` `name why a voucher is refused`

#### Scenario: Refusal words: fixed or limited award

- **WHEN** engagement refuses an award
- **THEN** the words say whether the amount is fixed or a maximum
- **VERIFIED BY**: `packages/web/contract/src/views/refusals.test.ts` `say whether an award is fixed or a limit`

#### Scenario: Refusal words: reader variants

- **WHEN** the advice differs between buyer, seller and staff
- **THEN** each reads its own words
- **VERIFIED BY**: `packages/web/contract/src/views/refusals.test.ts` `differ by reader where the advice differs`

#### Scenario: Refusal words: staff words stay with staff

- **WHEN** a reason that only staff read reaches another app
- **THEN** it gives no words for that reader
- **VERIFIED BY**: `packages/web/contract/src/views/refusals.test.ts` `%s gives no words to a reader other than staff`

#### Scenario: Refusal words: nothing is left

- **WHEN** a refusal says that zero units, bundles or flash sale items are left
- **THEN** the words say what is left to do and do not ask to lower the quantity
- **VERIFIED BY**: `packages/web/contract/src/views/refusals.test.ts` `do not ask to lower the quantity when %s has none left`

#### Scenario: Refusal words: unknown stays generic

- **WHEN** an error has no reason with words
- **THEN** `errorText` gives the generic text and never the server text
- **VERIFIED BY**: `packages/web/contract/src/views/refusals.test.ts` `are the generic text for %s`

### Requirement: The words state the rule of the service

The words of a refusal SHALL agree with the code that raises it: when it is raised, what each metadata value means, what the reader can do next, and who the reader is.

#### Scenario: Refusal words: the real rule

- **WHEN** a screen shows a refusal
- **THEN** its words name the cause that the service checks and no step that the reader cannot take
- **VERIFIED BY**: `packages/web/contract/src/views/refusals.test.ts` `state the real rule of %s with %j`

### Requirement: The typed codes and listing attributes have words

Each reason code of a form and of the order saga and shipping zone, and the brand, origin and weight of a listing, SHALL have Vietnamese and English words in `packages/web/contract`.

#### Scenario: Refusal words: codes

- **WHEN** a code of the contract is shown
- **THEN** it has its own words
- **VERIFIED BY**: `packages/web/contract/src/views/labels.test.ts` `has a text for every value of the contract and no other`

#### Scenario: Refusal words: country of origin

- **WHEN** a listing names its origin
- **THEN** the country is written in the language of the reader
- **VERIFIED BY**: `packages/web/contract/src/views/attributes.test.ts` `name the country of origin`

#### Scenario: Refusal words: weight

- **WHEN** a listing names its weight
- **THEN** it is written in grams or kilograms
- **VERIFIED BY**: `packages/web/contract/src/views/attributes.test.ts` `write a weight in grams or kilograms`

#### Scenario: Refusal words: a code that is not known

- **WHEN** a code that this build does not know is shown
- **THEN** it is not shown as another code but as unknown
- **VERIFIED BY**: `packages/web/contract/src/views/labels.test.ts` `shows a value that this build does not know as unknown`

### Requirement: The apps show these words

Each app SHALL turn a refusal into words through the contract package and SHALL hold no map of its own from a reason to a sentence.

#### Scenario: Refusal words: the buyer app shows them

- **WHEN** a refusal with a buyer audience reaches a screen of the buyer app
- **THEN** the screen shows the words of the reason and no server text
- **VERIFIED BY**: `apps/buyer/src/features/order/refusals.contract.test.ts` `$reason has its own text`

#### Scenario: Refusal words: the seller app shows them

- **WHEN** a refusal with a seller audience reaches a screen of the seller app
- **THEN** the screen shows the words of the reason and no server text
- **VERIFIED BY**: `apps/seller/src/features/order/refusals.contract.test.ts` `$domain $reason has its own text`

#### Scenario: Refusal words: the admin app shows them

- **WHEN** a refusal with an admin audience reaches a screen of the admin app
- **THEN** the screen shows the words of the reason and no server text
- **VERIFIED BY**: `apps/admin/src/features/admin/refusals.contract.test.ts` `$reason has its own text`

#### Scenario: Refusal words: the shipping app shows them

- **WHEN** a refusal with a shipping audience reaches a screen of the shipping app
- **THEN** the screen shows the words of the reason and no server text
- **VERIFIED BY**: `apps/shipping/src/features/refusals.contract.test.ts` `$reason has its own text`

#### Scenario: Refusal words: a saga step reads its code

- **WHEN** staff open the saga of an order
- **THEN** the detail of each step is the words of its code
- **VERIFIED BY**: `apps/admin/src/lib/gateway/orders.saga.test.ts` `words the detail code of a step`

#### Scenario: Refusal words: an app meets a reason without words

- **WHEN** a refusal reaches a screen without words for its domain and reason
- **THEN** the screen does not show it as another refusal
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `a reason of another service is not read as an order reason`

### Requirement: Permission, session and connection sentences have one place

The apps SHALL take the sentences about missing permission, an ended session, a locked account, an incomplete sign-in and a failed connection to the sign-in server from `@fe-platform/contract/views/access`, and MUST NOT write their own copy.

#### Scenario: Refusal words: access sentences are written once
- **WHEN** an app says that permission is missing, that the session ended or that the sign-in server was not reached
- **THEN** it shows the shared sentence and no source file of an app holds a copy
- **VERIFIED BY**: `packages/web/contract/src/views/access.test.ts` `are written in no app`
