## MODIFIED Requirements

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
