# undo-words Specification

## Purpose
Fixes the words, amounts and times that the apps use for a stage and a notice, one table for each reader.

## Requirements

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

### Requirement: The word follows the fact

The words of a stage and of a notice SHALL say that money arrived ("đã về", "đã hoàn xong") only for MONEY_PAID and the codes 112, 117, 161 and 162, and that a seller paid only as his own claim ("người bán báo"). A refund that is decided SHALL read as accepted or as coming, and one that is booked as on its way. Money that staff paid by hand SHALL read as a bank transfer of Agora and never name the payment method of the order. No text SHALL say that the money of an order was taken when it was not, or that nothing was taken when an online payment may still come or earlier refunds gave it back.

#### Scenario: Undo words: Nobody reads too early that money arrived

- **WHEN** the test searches every sentence, fact and notice in both languages for the words of arrival
- **THEN** only the texts of MONEY_PAID and of the codes 112, 117, 161 and 162 have them, and never one of a decided, booked, stuck or refused refund
- **VERIFIED BY**: `packages/web/contract/src/views/undos.test.ts` `says that money arrived only when it did`

#### Scenario: Undo words: An unpaid cancel promises no money

- **WHEN** a cancel in CANCELLED_NOT_COLLECTED with 5000 xu is written for its buyer as a stage and as a notice, for a cash order (100) and for one with an online payment method (118)
- **THEN** the first two say "Bạn chưa bị thu tiền.", the others that Agora received no payment and gives back what was sent and not that nothing was charged, and all name 5000 xu and no amount of money
- **VERIFIED BY**: `packages/web/contract/src/views/undos.test.ts` `an unpaid cancel names only the xu`, `packages/web/contract/src/views/notifications.test.ts` `an unpaid cancel names only the xu`

#### Scenario: Undo words: A cancel after a full refund does not deny the payment

- **WHEN** a cancel in CANCELLED_ALREADY_REFUNDED is written for each reader and as notice 116
- **THEN** each says that everything was accepted for a refund before, and none says that nothing was charged, that money arrived, or an amount
- **VERIFIED BY**: `packages/web/contract/src/views/undos.test.ts` `a cancel after a full refund does not deny the payment`, `packages/web/contract/src/views/notifications.test.ts` `a cancel after a full refund does not deny the payment`

#### Scenario: Undo words: Money paid by hand names no wallet

- **WHEN** 75290 of an order with the method MOCK_MOMO arrived through the provider, and in another case staff paid them by hand
- **THEN** the first reads "đã về ví điện tử của bạn", the second "đã được Agora chuyển khoản cho bạn" and not a word about the wallet of the buyer, as a stage and as the notices 112 and 117
- **VERIFIED BY**: `packages/web/contract/src/views/undos.test.ts` `money paid by hand names no payment method`, `packages/web/contract/src/views/notifications.test.ts` `money paid by hand names no payment method`

#### Scenario: Undo words: The seller reads what left the wallet

- **WHEN** a booked refund with a net of -17483 is written for its seller in every stage of a cash refund, as a refund of xu alone and online, one with a net of 0, the cancel of a lost cash order that Agora bears with a net of 300000, and a cancel borne by Agora in CANCELLED_NOT_COLLECTED and CANCELLED_ALREADY_REFUNDED on the provider channel
- **THEN** each of the first has the line "Ví đã trừ 17.483đ.", the second has none, the last reads "Ví được cộng 300.000đ." and not that Agora bears a refund, neither of the two cancels says to the seller or to staff that Agora bears a refund, and the buyer never reads any of them
- **VERIFIED BY**: `packages/web/contract/src/views/undos.test.ts` `the seller reads what left the wallet`

#### Scenario: Undo words: Staff read a booking that the stage hides

- **WHEN** an undo is refused, and in another case waits for its booking, in SELLER_OWES_CASH, CANCELLED_NOT_COLLECTED and CANCELLED_ALREADY_REFUNDED
- **THEN** staff read the reason of the refusal or that the booking is awaited below the sentence, and neither party does
- **VERIFIED BY**: `packages/web/contract/src/views/undos.test.ts` `staff read a booking that the stage hides`

### Requirement: One formatter writes money and xu

`packages/web/contract/src/views/money.ts` SHALL write an amount of money as `75.290đ`, xu as `7.106 xu` and both as `75.290đ và 7.106 xu`, leaving out a part that is 0. Every text about a refund, a return, a cancel, a wallet or a notice SHALL use it. Prices of products and the amounts of an order, a payment, a settlement, a wallet balance or ledger and a payout MAY keep `formatPrice`, and so MAY every row of a settlement, also what was deducted for a refund (`Hoàn tiền cho người mua`, `Trừ do hoàn tiền`). An amount that is refunded and written anywhere else SHALL NOT. The formatter SHALL take amounts above 2^53 without a loss.

#### Scenario: Undo words: One refund is written in one way

- **WHEN** 75290 and 7106, 75290 and 0, 0 and 7106, 0 and 0, and 9007199254740993 are written
- **THEN** they read `75.290đ và 7.106 xu`, `75.290đ`, `7.106 xu`, `0đ` and `9.007.199.254.740.993đ`, and a part that is 0 is not written beside another
- **VERIFIED BY**: `packages/web/contract/src/views/money.test.ts` `writes money and xu in one way`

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

### Requirement: A time is written in Vietnam time

Every date and time in the words of a stage, a fact or a notice SHALL be written in Vietnam time, in any time zone of the server and the browser. A service SHALL send the time and never the text.

#### Scenario: Undo words: A deadline is written in Vietnam time

- **WHEN** a notice and a stage with the deadline 2026-11-02T17:00:00Z are written on a machine in UTC and on one in America/Los_Angeles, and a notice without a deadline
- **THEN** both read 00:00 on 03/11/2026 in each, never 02/11/2026, and the last is a whole sentence without a date
- **VERIFIED BY**: `packages/web/contract/src/views/undos.test.ts` `writes a deadline in Vietnam time`, `packages/web/contract/src/views/notifications.test.ts` `writes a deadline in Vietnam time`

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
