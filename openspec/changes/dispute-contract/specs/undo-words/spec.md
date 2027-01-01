## ADDED Requirements

### Requirement: A dispute reads the same for everybody whom it concerns

The words of IN_DISPUTE SHALL name the amount that is disputed: what the claim asked for, or the cash when the refund is decided. When the claim asked for nothing and nothing is decided, the sentences and the notice 130 SHALL name no amount. A claim in IN_DISPUTE SHALL NOT have a line that says that no money or no more money comes back. They SHALL NOT say who is right. While the stage hides the state of the cash, a line SHALL say that the seller reported it. Only the seller of an order that was paid online and is not released SHALL read that the money of the order is held. A hold whose dispute was not announced SHALL be named to staff only, and the words SHALL NOT say that no dispute exists.

#### Scenario: Dispute words: The disputed amount is named

- **WHEN** a rejected claim of 80000 and a decided cash refund of 75290 with 7106 xu, both in IN_DISPUTE, are written for each reader
- **THEN** the first names 80.000đ and the second 75.290đ, none names a deadline, and the xu of the second still have their line for the buyer
- **VERIFIED BY**: `packages/web/contract/src/views/disputes.test.ts` `names the disputed amount`

#### Scenario: Dispute words: No line says that a disputed claim gives nothing

- **WHEN** the lines of a claim in IN_DISPUTE that asked 80000, and of one that asked 0, are written for each reader
- **THEN** there are none
- **VERIFIED BY**: `packages/web/contract/src/views/disputes.test.ts` `adds no line about missing money to a disputed claim`

#### Scenario: Dispute words: A claim that asked for nothing names no amount

- **WHEN** a claim in IN_DISPUTE that asked 0 is written for each reader, and the notice 130 without an amount, in both languages
- **THEN** each says that there is a dispute and names no amount
- **VERIFIED BY**: `packages/web/contract/src/views/disputes.test.ts` `names no amount for a claim that asked for nothing`, `contexts/messaging/notification/internal/events/dispute_notices_test.go` `TestADisputeOfAClaimThatAskedForNothingNamesNoAmount`

#### Scenario: Dispute words: A report during a dispute is not hidden

- **WHEN** a cash refund in IN_DISPUTE is written with and without a report of the seller
- **THEN** only the first has the line "Người bán báo đã trả 75.290đ." for each reader, and no text says that the money arrived
- **VERIFIED BY**: `packages/web/contract/src/views/disputes.test.ts` `shows a report during a dispute`

#### Scenario: Dispute words: Held money is named only where it exists

- **WHEN** claims in IN_DISPUTE of an order paid online, of a released one and of a cash order are written for each reader, and a rejected claim with an unconfirmed hold
- **THEN** only the seller of the first reads that its money is held, and only staff read "Đã giữ tiền nhưng chưa nhận được thông báo về khiếu nại."
- **VERIFIED BY**: `packages/web/contract/src/views/disputes.test.ts` `names held money only to the seller of an online order`

### Requirement: A ruling reads as a ruling

An award above 0 SHALL always give exactly one line that names it and the ruling: with the asked amount when the award is below it, else without. It SHALL NOT read as a missing rest of the order. SELLER_OWES_RULED and code 134 SHALL tell the seller that his wallet is held up to the amount until the buyer confirms, and SHALL NOT promise that so much is in it. The codes 135 and 136 SHALL say what became of cash that the seller owed or reported: still owed, reported and until when the buyer can answer, or no longer owed.

#### Scenario: Dispute words: A part that was awarded names the ruling

- **WHEN** refunds of 50000 are written of which 80000 were asked for: one with an award of 50000, one with an award of 60000 and one without an award
- **THEN** the first says "Yêu cầu 80.000đ, Agora chấp nhận 50.000đ theo phán quyết." and no more, the second says this with 60.000đ and that the rest of the order was not enough, and the third says only the latter
- **VERIFIED BY**: `packages/web/contract/src/views/disputes.test.ts` `names the ruling for a part that was awarded`

#### Scenario: Dispute words: An award that is not below what was asked is named

- **WHEN** the card of a refund of 400000 with an award of 400000 is drawn, of which 397000 were asked for, because the asked value of a part has no fee
- **THEN** it says "Agora chấp nhận 400.000đ theo phán quyết." once, and neither "Yêu cầu" nor that the rest of the order was not enough
- **VERIFIED BY**: `packages/web/ui/src/adapters/UndoCard.test.tsx` `names an award that is not below what was asked`

#### Scenario: Dispute words: The seller reads how far the wallet is held

- **WHEN** SELLER_OWES_RULED and the notice 134 of 75290 are written for the seller
- **THEN** both ask for 75.290đ for the buyer and say "bị giữ tới 75.290đ", and neither says that the amount is in the wallet
- **VERIFIED BY**: `packages/web/contract/src/views/disputes.test.ts` `says how far the wallet is held`

#### Scenario: Dispute words: A lost dispute does not hide what became of the cash

- **WHEN** the notices 135 and 136 are written with an amount of 75290 and each of the states SELLER_OWES, SELLER_SAYS_PAID with a deadline, CASH_CLOSED and an unknown one, and without an amount
- **THEN** the first three add that the seller still has to pay 75.290đ, that he reported it and until when the buyer can dispute that, and that he no longer has to pay it; the others are whole sentences without an amount
- **VERIFIED BY**: `packages/web/contract/src/views/disputes.test.ts` `a lost dispute names what became of the cash`

## MODIFIED Requirements

### Requirement: Every stage has words for each reader

`packages/web/contract` SHALL hold for every value of `UndoStage` one short word that all readers share and one sentence for each of buyer, seller and staff, in Vietnamese and English, as in the designs of the changes `undo-feedback-contract` and `dispute-contract`. A stage without a text SHALL NOT compile. A stage that the build does not know SHALL read "Chưa đọc được trạng thái này.". No app SHALL hold words of its own for a stage.

#### Scenario: Undo words: Every stage reads in its own words

- **WHEN** the test walks every value of `UndoStage`, the three readers and both languages with a full set of values
- **THEN** each gives a sentence of its own without a placeholder left, and both languages use the same placeholders
- **VERIFIED BY**: `packages/web/contract/src/views/undos.test.ts` `writes every stage for every reader in %s`, `packages/web/contract/src/views/labels.test.ts` `tells the values apart`

#### Scenario: Undo words: A missing value does not spoil the sentence

- **WHEN** a stage is written without its deadline, an approved claim whose parts could not be calculated, and a stage number that the build does not know
- **THEN** the first two read as whole sentences without the phrase, the second adds "Chưa tính được số tiền hoàn." and names no amount, and the third reads "Chưa đọc được trạng thái này."
- **VERIFIED BY**: `packages/web/contract/src/views/undos.test.ts` `leaves out a phrase without a value`, `packages/web/contract/src/views/undos.test.ts` `reads an unknown stage as unknown`

### Requirement: Both inboxes read a notice through one mapper

`mapNotification` of `packages/web/contract` SHALL turn a notice into its code, its parameters, its audience and its link, and SHALL be the only code that does. An enum parameter that the build does not know SHALL be passed on as unknown. Every code that is written SHALL have a title and a body in both languages; a code without a text SHALL NOT compile.

#### Scenario: Undo words: Every parameter reaches the text

- **WHEN** a notice with every parameter of the contract is mapped, and the test compares the result with the fields of `NotificationParams`
- **THEN** no parameter is dropped, and one with an enum value of 99 reads as unknown and not as a normal one
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `maps every parameter of the contract`

#### Scenario: Undo words: Every code of the money flows has a text

- **WHEN** the codes 1 to 3, 7, 9, 27, 100 to 118, 120, 121 and 130 to 137 are written with all parameters that the contract names, again without each required one, and again without each optional one
- **THEN** the first give a title and a body that hold the values, the second the text of an unknown notice, the third a whole sentence without the phrase, and none shows a placeholder
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `writes every code with its parameters in %s`, `packages/web/contract/src/views/notifications.test.ts` `shows no placeholder when a value is missing in %s`, `packages/web/contract/src/views/notifications.test.ts` `leaves out an optional phrase in %s`
