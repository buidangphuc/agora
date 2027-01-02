## ADDED Requirements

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
