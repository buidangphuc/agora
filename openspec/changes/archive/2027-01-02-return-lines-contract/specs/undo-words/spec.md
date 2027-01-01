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

`packages/web/contract` SHALL hold one title for a claim with goods and one for a claim without, the choices of kind and reason in the words of the buyer, a fact for every state of the stock, for the shipping fee in a refund, for a claim without goods and for a claim that gives nothing back, and the sentences of a stage and of a notice for an amount of 0, in Vietnamese and English. No text about a claim without goods SHALL say that goods are returned. Before such a claim is sent and on its card, each reader SHALL be told that the shipping fee is not part of it and that no further return of goods can be requested, and staff also that only a goodwill refund gives the fee. A return of goods that is blocked SHALL have a sentence that says why. Units SHALL read as recorded for sale only in the state RETURNED, and no text SHALL say that the stock rose. The form SHALL take its pairs of kind and reason from `packages/web/contract`, which SHALL equal those of the server, and its answer about a typed amount and the limit of the quote. The sentence about a missing shipping fee of a return SHALL be true for every reason and SHALL NOT be shown when no fee is left. A kind, a reason, an action or a code without a text SHALL NOT compile.

#### Scenario: Return words: A claim without goods is not called a return of goods

- **WHEN** a claim of kind REFUND_ONLY, one of kind GOODS and a goodwill refund in cash are written as the title of a card and as the notices 9, 120, 103, 104 and 105
- **THEN** the first reads "Hoàn tiền, không trả hàng" and gives 120 and never 9, the second "Trả hàng" and gives 9 with its units, the third "Hoàn tiền thiện chí", and the texts of 103 to 105 do not name goods
- **VERIFIED BY**: `packages/web/contract/src/views/undos.test.ts` `names a claim by what comes back`, `packages/web/contract/src/views/notifications.test.ts` `a claim without goods is not called a return`

#### Scenario: Return words: The stock is back only when it is

- **WHEN** a return is written for each reader in each state of the stock, with 2 returned units of which 1 can be sold
- **THEN** the seller is asked, told that 1 is on its way, and told that 1 is recorded for sale, in this order; staff read the same states, the buyer never any of them, and a state that the build does not know gives no text
- **VERIFIED BY**: `packages/web/contract/src/views/undos.test.ts` `says that units are recorded only when they are`

#### Scenario: Return words: A return of 0 says why

- **WHEN** a return of goods that vouchers paid is written as estimated, decided and rejected, a return worth 82396 for which other refunds left nothing as estimated and decided, a refund whose parts are unknown, and the notices 9, 104, 107 and 121 with the amount 0, for buyer, seller and staff
- **THEN** the first two say that vouchers paid the goods, the fourth and fifth that other refunds took the value, the rejected and the unknown one neither, and no sentence, fact or notice of them names "0đ" as money that comes back, apart from the line that compares 82396 with what was accepted
- **VERIFIED BY**: `packages/web/contract/src/views/undos.test.ts` `a return of nothing says why`, `packages/web/contract/src/views/notifications.test.ts` `writes every code with its parameters in %s`

#### Scenario: Return words: The shipping fee is explained when there is one

- **WHEN** the sentences of a quote are written for every pair of kind and reason, with a shipping fee in the answer, with one that is left and not in it, and with none left because delivery was free or the fee is back already
- **THEN** the first names the fee; the second says for GOODS that all goods have to come back and for which reasons, and nothing for REFUND_ONLY, whose kind says it; the third says nothing about shipping
- **VERIFIED BY**: `packages/web/contract/src/views/returnForm.test.ts` `explains the shipping fee only when one is left`

#### Scenario: Return words: A claim without goods says what it excludes

- **WHEN** the notes of both kinds are written with and without a blocked return, and the card of a claim without goods is written as pending, approved, decided, rejected and closed for buyer, seller and staff, beside a return of goods and a goodwill refund in cash
- **THEN** the kind without goods reads that the shipping fee is not part of it and that no return can be requested after it unless it is rejected, the blocked return names the earlier claim; the first three cards say to each reader that the fee is not part of it and that no further return can be requested, without a condition, staff also read that a goodwill refund gives the fee, and the rejected, the closed and the other two cards say nothing of it
- **VERIFIED BY**: `packages/web/contract/src/views/returnForm.test.ts` `says what a claim without goods excludes`, `packages/web/contract/src/views/undos.test.ts` `says what a claim without goods excludes`

#### Scenario: Return words: The amount is checked in one place

- **WHEN** nothing, "0", "1.5", the limit, the limit plus 1 and any amount with a limit of 0 and with an unknown limit are typed
- **THEN** the first three ask for a whole amount, the limit is right, one more names the limit, a limit of 0 takes the field away and says that nothing is left, and with an unknown limit no amount passes
- **VERIFIED BY**: `packages/web/contract/src/views/returnForm.test.ts` `checks the amount against the limit`

#### Scenario: Return words: The card names the shipping fee

- **WHEN** the card of an estimated, a decided and a rejected return of goods of 429000 with 32000 shipping, and of one without shipping, is drawn for buyer, seller and staff
- **THEN** the first two say "Trong đó có 32.000đ phí vận chuyển." for each reader, and the others do not
- **VERIFIED BY**: `packages/web/ui/src/adapters/UndoCard.test.tsx` `names the shipping fee`

#### Scenario: Return words: The fee is named against the total when the money is smaller

- **WHEN** the card of a return with money 20000, xu 62396 and shipping 32000 is written for buyer and seller with the cash owed and with the money on the way, and for the seller with money 32000
- **THEN** the first cards say "Trong tổng tiền hoàn 82.396đ có 32.000đ phí vận chuyển." and the last says "Trong đó có 32.000đ phí vận chuyển."
- **VERIFIED BY**: `packages/web/contract/src/views/undos.test.ts` `names the fee against the total when the money is smaller`

#### Scenario: Return words: An empty number is not 0

- **WHEN** a row without a value is drawn, 0 is typed into it, and in two more rows the first step goes up and down
- **THEN** the field is empty and has no current value for a screen reader, and the changes 0, 1 and 0 are reported
- **VERIFIED BY**: `packages/web/ui/src/adapters/LineQuantityList.test.tsx` `tells an empty row from 0`, `packages/web/ui/src/adapters/QuantityPicker.test.tsx` `reports the first number`

#### Scenario: Return words: The form offers what the server takes

- **WHEN** the test compares the pairs of `views/returnForm.ts` with `contracts/testdata/return-asks.json`
- **THEN** both are equal, every pair has words for the buyer, and a pair that is missing on one side fails the test
- **VERIFIED BY**: `packages/web/contract/src/views/returnForm.test.ts` `offers what the server takes`

#### Scenario: Return words: Each row of a list has its own names

- **WHEN** a list with two variants of one product and one line of which no unit is left is drawn, and the quantity of the second is raised by keyboard
- **THEN** no two buttons have the same name, the limit of each row is read with its field, the last row has no field, and the change names the second line only
- **VERIFIED BY**: `packages/web/ui/src/adapters/LineQuantityList.test.tsx` `names each row and its limit`
