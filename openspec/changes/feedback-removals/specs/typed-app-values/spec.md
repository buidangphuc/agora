## MODIFIED Requirements

### Requirement: The buyer app writes the words of a notice

The buyer app and the seller app SHALL write the title and the body of a notice from the label tables in the chosen language, with numbers formatted for that language, and SHALL fill the placeholders in one pass. A code that is unset or that the app does not know, or a missing value of a placeholder, SHALL give the text of the unset code, and no placeholder SHALL stay unfilled. A chat notice without a sender name SHALL be titled as a new message, and one of an erased sender SHALL also say that the content was deleted.

#### Scenario: Typed values: The buyer app writes the words of a coded notice
- **WHEN** a notice with a code and its parameters is listed
- **THEN** the app shows a title and a body that hold the values
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `writes every code with its parameters in %s`; `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `writes the words of a coded notice`; `apps/buyer/src/lib/gateway/notification.contract.test.ts` `notices map to plain codes and parameters`

#### Scenario: Typed values: A notice the app cannot write shows no placeholder
- **WHEN** a notice has a code that the app does not know, or lacks a value
- **THEN** the app shows the text of the unset code in its place
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `shows no placeholder when a value is missing in %s`, `writes the text of an unknown code for a code it does not know`, `writes the text of an unknown code for a missing value`
