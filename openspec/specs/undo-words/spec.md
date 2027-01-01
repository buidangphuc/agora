# undo-words Specification

## Purpose
Fixes the words, amounts and times that the apps use for a stage and a notice, one table for each reader.

## Requirements

### Requirement: Every stage has words for each reader

`packages/web/contract` SHALL hold for every value of `UndoStage` one short word that all readers share and one sentence for each of buyer, seller and staff, in Vietnamese and English, as in the design of change `undo-feedback-contract`. A stage without a text SHALL NOT compile. A stage that the build does not know SHALL read "Chưa đọc được trạng thái này.". No app SHALL hold words of its own for a stage.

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

- **WHEN** the codes 1 to 3, 7, 9, 27 and 100 to 118 are written with all parameters that the contract names, again without each required one, and again without each optional one
- **THEN** the first give a title and a body that hold the values, the second the text of an unknown notice, the third a whole sentence without the phrase, and none shows a placeholder
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `writes every code with its parameters in %s`, `packages/web/contract/src/views/notifications.test.ts` `shows no placeholder when a value is missing in %s`, `packages/web/contract/src/views/notifications.test.ts` `leaves out an optional phrase in %s`

### Requirement: A time is written in Vietnam time

Every date and time in the words of a stage, a fact or a notice SHALL be written in Vietnam time, in any time zone of the server and the browser. A service SHALL send the time and never the text.

#### Scenario: Undo words: A deadline is written in Vietnam time

- **WHEN** a notice and a stage with the deadline 2026-11-02T17:00:00Z are written on a machine in UTC and on one in America/Los_Angeles, and a notice without a deadline
- **THEN** both read 00:00 on 03/11/2026 in each, never 02/11/2026, and the last is a whole sentence without a date
- **VERIFIED BY**: `packages/web/contract/src/views/undos.test.ts` `writes a deadline in Vietnam time`, `packages/web/contract/src/views/notifications.test.ts` `writes a deadline in Vietnam time`
