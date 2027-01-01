## MODIFIED Requirements

### Requirement: Both inboxes read a notice through one mapper

`mapNotification` of `packages/web/contract` SHALL turn a notice into its code, its parameters, its audience and its link, and SHALL be the only code that does. An enum parameter that the build does not know SHALL be passed on as unknown. Every code that is written SHALL have a title and a body in both languages; a code without a text SHALL NOT compile.

#### Scenario: Undo words: Every parameter reaches the text

- **WHEN** a notice with every parameter of the contract is mapped, and the test compares the result with the fields of `NotificationParams`
- **THEN** no parameter is dropped, and one with an enum value of 99 reads as unknown and not as a normal one
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `maps every parameter of the contract`

#### Scenario: Undo words: Every code of the money flows has a text

- **WHEN** the codes 1 to 3, 7, 9, 27, 100 to 118, 120 and 121 are written with all parameters that the contract names, again without each required one, and again without each optional one
- **THEN** the first give a title and a body that hold the values, the second the text of an unknown notice, the third a whole sentence without the phrase, and none shows a placeholder
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `writes every code with its parameters in %s`, `packages/web/contract/src/views/notifications.test.ts` `shows no placeholder when a value is missing in %s`, `packages/web/contract/src/views/notifications.test.ts` `leaves out an optional phrase in %s`

## ADDED Requirements

### Requirement: A claim is named by what comes back

`packages/web/contract` SHALL hold one title for a claim with goods and one for a claim without, the choices of kind and reason in the words of the buyer, and a fact for every state of the stock and for a return that gives nothing back, in Vietnamese and English. No text about a claim without goods SHALL say that goods are returned. Units SHALL read as back in the stock only in the state RETURNED. The form SHALL take its pairs of kind and reason from `packages/web/contract`, which SHALL equal those of the server. A kind, a reason, an action or a code without a text SHALL NOT compile.

#### Scenario: Return words: A claim without goods is not called a return of goods

- **WHEN** a claim of kind REFUND_ONLY, one of kind GOODS and a goodwill refund in cash are written as the title of a card and as the notices 9, 120, 103, 104 and 105
- **THEN** the first reads "Hoàn tiền, không trả hàng" and gives 120 and never 9, the second "Trả hàng" and gives 9 with its units, the third "Hoàn tiền thiện chí", and the texts of 103 to 105 do not name goods
- **VERIFIED BY**: `packages/web/contract/src/views/undos.test.ts` `names a claim by what comes back`, `packages/web/contract/src/views/notifications.test.ts` `a claim without goods is not called a return`

#### Scenario: Return words: The stock is back only when it is

- **WHEN** a return is written for each reader in each state of the stock, with 2 returned units of which 1 can be sold
- **THEN** the seller is asked, told that 1 is on its way, and told that 1 is back, in this order; staff read the same states, the buyer never any of them, and a state that the build does not know gives no text
- **VERIFIED BY**: `packages/web/contract/src/views/undos.test.ts` `says that units are back only when they are`

#### Scenario: Return words: A return of 0 says why

- **WHEN** a return of goods that vouchers paid is written as estimated, decided and rejected, and as notice 121, and a refund whose parts are unknown
- **THEN** the first two and the notice say that vouchers paid the goods, and the rejected and the unknown one do not
- **VERIFIED BY**: `packages/web/contract/src/views/undos.test.ts` `a return of nothing says why`, `packages/web/contract/src/views/notifications.test.ts` `writes every code with its parameters in %s`

#### Scenario: Return words: The form offers what the server takes

- **WHEN** the test compares the pairs of `views/returnForm.ts` with `contracts/testdata/return-asks.json`
- **THEN** both are equal, every pair has words for the buyer, and a pair that is missing on one side fails the test
- **VERIFIED BY**: `packages/web/contract/src/views/returnForm.test.ts` `offers what the server takes`

#### Scenario: Return words: Each row of a list has its own names

- **WHEN** a list with two variants of one product and one line of which no unit is left is drawn, and the quantity of the second is raised by keyboard
- **THEN** no two buttons have the same name, the limit of each row is read with its field, the last row has no field, and the change names the second line only
- **VERIFIED BY**: `packages/web/ui/src/adapters/LineQuantityList.test.tsx` `names each row and its limit`
