## MODIFIED Requirements

### Requirement: People read a Vietnamese label for a closed value

The words of the closed sets that the views of `packages/web/contract` show SHALL stand in one table per language in
`packages/web/contract/src/views/labels`, Vietnamese and English, each exhaustive over the enum, and SHALL be read through one
function whose language is Vietnamese when none is given. A value that a build does not know SHALL show the text of the
unspecified value of its set, or a generic text of the language, never the number or a code.

#### Scenario: Typed values: Every value has its own label
- **WHEN** the shared label functions receive every named value of their enum
- **THEN** each has its own Vietnamese text
- **VERIFIED BY**: `packages/web/contract/src/views/typed-sets.test.ts` `has its own Vietnamese text for every value of the contract`

#### Scenario: Typed values: An unknown value shows no code
- **WHEN** a label function receives a number that this build does not know
- **THEN** it answers the generic text and not the number
- **VERIFIED BY**: `packages/web/contract/src/views/typed-sets.test.ts` `shows a value that this build does not know as unknown`, `packages/web/contract/src/views/labels.test.ts` `shows a value that this build does not know as unknown`

#### Scenario: Typed values: Each language covers every enum
- **WHEN** the tables of both languages are compared with the enums of the contract
- **THEN** each has a text for every value and no other key, and no English text has a Vietnamese letter
- **VERIFIED BY**: `packages/web/contract/src/views/labels.test.ts` `has a text for every value of the contract and no other`, `packages/web/contract/src/views/labels.test.ts` `has no Vietnamese letter in English`

#### Scenario: Typed values: Vietnamese is the default language
- **WHEN** a label is read without a language
- **THEN** the Vietnamese text is shown
- **VERIFIED BY**: `packages/web/contract/src/views/labels.test.ts` `read Vietnamese when no language is given`

#### Scenario: Typed values: The KYC form asks for the document type
- **WHEN** a seller opens the upload form
- **THEN** it offers the three document types with none chosen, and nothing can be sent until one is chosen
- **VERIFIED BY**: `apps/seller/src/features/seller/verification/KycUploadForm.test.tsx` `offers the three document types and sends nothing until one is chosen`, `apps/seller/src/features/seller/verification/actions.test.ts` `refuses a document type outside the contract before any call`

#### Scenario: Typed values: The order timeline names every step
- **WHEN** an order shows its saga steps
- **THEN** every step kind has a Vietnamese title and an unknown kind or status stays neutral
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderTimeline.test.tsx` `names every step of the contract in Vietnamese and keeps an unknown one neutral`
