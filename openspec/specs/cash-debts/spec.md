# cash-debts Specification

## Purpose
`payment` keeps the cash that a ruling told a seller to pay as a debt that holds his wallet until the cash is done or closed.

## Requirements

### Requirement: A ruling on cash opens one debt of the seller

`payment` SHALL keep at most one cash debt per undo, with the order, the seller and the cash part of the undo, never its xu or voucher. It SHALL open the debt when `UndoDecided` has the stage SELLER_OWES_RULED, and when `UndoProgressed` or `UndoMoneyRepeated` has the money state SELLER_OWES_RULED, and when `UndoMoneyRepeated` has the money state SELLER_SAYS_PAID with `cash_ruled`. No other stage and no other money state SHALL open one, and neither SHALL an undo without a seller or without cash. The debt SHALL NOT depend on whether `payment` booked or refused the undo. An open debt SHALL take the amount of its undo when a refused undo comes again with corrected parts. When a refused undo is booked with corrected parts that hold no cash, its open debt SHALL end in the same transaction, without a ledger batch; a later correction with cash SHALL open it again. A correction that is refused again SHALL leave the debt, and a debt that the end of the cash closed SHALL stay closed. The undo and its debt SHALL be written in one transaction. A debt SHALL write no ledger batch.

#### Scenario: Cash debt: A ruling that decides the refund opens it
- **WHEN** a ruling decides a cash return of 75290 cash and 7106 xu, and its `UndoDecided` is read twice
- **THEN** the seller has one open debt of 75290, and his ledger has only the batch of the undo
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cash_debt_test.go` `TestARulingThatDecidesTheRefundOpensTheDebt`

#### Scenario: Cash debt: A ruling on owed cash opens it
- **WHEN** a cash return was decided by the seller, and a ruling then moves it from SELLER_OWES, or from SELLER_SAYS_PAID, to SELLER_OWES_RULED
- **THEN** there is no debt before the ruling and one of the cash of the undo after it
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cash_debt_test.go` `TestARulingOnOwedCashOpensTheDebt`

#### Scenario: Cash debt: A report of ruled cash opens it
- **WHEN** the question of an owed cash return says SELLER_SAYS_PAID with `cash_ruled` and is read twice, that of another one says SELLER_SAYS_PAID without it, and the first cash then ends and its question comes again
- **THEN** only the first has a debt, of the cash of the undo, and it stays closed after the end
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cash_debt_test.go` `TestAReportOfRuledCashOpensTheDebt`

#### Scenario: Cash debt: Nothing else opens it
- **WHEN** cash is owed without a ruling, is reported as paid, or is in dispute, when a ruling gives money through the provider, and when a ruling on cash gives only xu
- **THEN** no debt exists
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cash_debt_test.go` `TestOnlyCashOwedByRulingOpensADebt`

#### Scenario: Cash debt: A refused undo still holds the cash
- **WHEN** `payment` refuses the undo of a ruling on cash
- **THEN** the undo is refused with its code and the debt of its cash is open, and a refused undo without a seller opens none
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cash_debt_test.go` `TestARefusedUndoStillHoldsTheCash`

#### Scenario: Cash debt: A corrected undo corrects its debt
- **WHEN** an undo of a ruling was refused with 75291 cash and comes again under its id with 75290
- **THEN** it is booked and the open debt is 75290
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cash_debt_test.go` `TestACorrectedUndoCorrectsItsDebt`

#### Scenario: Cash debt: A correction to no cash ends the debt
- **WHEN** an undo of a ruling was refused with 75290 cash and comes again under its id, first refused again and then booked without cash
- **THEN** the debt stays open after the second refusal and is gone after the booking, debts of other undos stay, the whole wallet can be withdrawn, and a debt that was closed before stays closed
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cash_debt_test.go` `TestAnUndoCorrectedToNoCashDropsItsDebt`, `contexts/payment/payment/internal/settlement/cash_debt_test.go` `TestAClosedDebtOutlivesACorrectionToNoCash`, `contexts/payment/payment/internal/store/cash_debt_pg_test.go` `TestACorrectionToNoCashFreesTheWallet`

#### Scenario: Cash debt: The events of order open it
- **WHEN** the golden files of a ruling that decides a cash refund, a ruling on owed cash and a ruling on an online order are read
- **THEN** the first two open a debt of their cash and the third opens none
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/order_contract_test.go` `TestTheRulingsThatOrderSendsOpenADebt`

#### Scenario: Cash debt: The undo and its debt are written together
- **WHEN** the answer of an undo that a ruling decided cannot be stored
- **THEN** neither the undo nor its debt exists, and the next try writes both
- **VERIFIED BY**: `contexts/payment/payment/internal/store/cash_debt_pg_test.go` `TestAnUndoAndItsDebtAreOneTransaction`

#### Scenario: Cash debt: A row that cannot be is refused
- **WHEN** a debt with amount 0, without a seller, for an unknown undo, or a second one for the same undo is inserted
- **THEN** the database refuses each
- **VERIFIED BY**: `contexts/payment/payment/internal/store/cash_debt_pg_test.go` `TestACashDebtRefusesRowsThatCannotBe`

### Requirement: The end of the cash closes the debt for good

CASH_DONE and CASH_CLOSED SHALL close the debt, whichever message brings them, also when they are read again. A closed debt SHALL stay as a row and SHALL never open again, and a debt SHALL NOT open for an undo whose cash has ended. A question of `order` SHALL be read by its money state and never by the stage of the decision that it repeats. So messages that are lost, repeated or out of order SHALL leave the debt as the last question says.

#### Scenario: Cash debt: The buyer confirms or staff close the cash
- **WHEN** the cash of an open debt becomes CASH_DONE, and that of another one CASH_CLOSED
- **THEN** both debts are closed and hold nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cash_debt_test.go` `TestTheEndOfTheCashClosesTheDebt`

#### Scenario: Cash debt: A late ruling does not open it again
- **WHEN** after CASH_DONE the `UndoDecided` of the ruling, its `UndoProgressed` and a question with the stage SELLER_OWES_RULED in its body and the money state CASH_DONE are read again
- **THEN** no debt is open
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cash_debt_test.go` `TestALateRulingDoesNotOpenAClosedDebt`

#### Scenario: Cash debt: A question heals a lost message
- **WHEN** the `UndoProgressed` of a ruling is lost and a question with SELLER_OWES_RULED follows, and for another undo that of CASH_CLOSED is lost and a question with CASH_CLOSED follows
- **THEN** the first debt is open and the second is closed
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cash_debt_test.go` `TestAQuestionHealsALostStateOfTheCash`

#### Scenario: Cash debt: No order of messages leaves a wrong debt
- **WHEN** the messages of any life of a cash, also of a ruled cash that the seller then reports, are read in any order, some twice and some never, and the last question, which may be an old SELLER_OWES_RULED, comes at the end
- **THEN** a debt of the cash is open exactly when that question says SELLER_OWES_RULED, or SELLER_SAYS_PAID with `cash_ruled`, and no end was read once `payment` knew the undo
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cash_debt_test.go` `TestNoOrderOfMessagesLeavesAWrongDebt`

### Requirement: An open cash debt holds the wallet of the seller

The open cash debts of a seller SHALL count as held money, from whatever order the money in his wallet comes, until they are closed. They SHALL be read under the seller lock in the transaction that writes a payout and in the one that checks whether the money of the seller still covers a pending payout, and a debt SHALL be opened and closed under the same lock. A pending payout that the money does not cover SHALL be refused at that check with `SELLER_BALANCE_SHORT`, and the payout queue SHALL say so before. A debt SHALL NOT change the balance, SHALL add no line to the wallet list and SHALL NOT stop a plan fee. It SHALL hold at most what is in the wallet, now and later. An erasure of the seller SHALL leave it.

#### Scenario: Cash debt: Money of another order is held
- **WHEN** a seller has 300000 of a released order, 69517 of a cash order that is not released, and a debt of 75290
- **THEN** the balance is 369517, 224710 can be withdrawn, and one more is refused as held; after the end of the cash 300000 can be withdrawn
- **VERIFIED BY**: `contexts/payment/payment/internal/store/cash_debt_pg_test.go` `TestACashDebtHoldsMoneyOfAnyOrder`

#### Scenario: Cash debt: An empty wallet holds what comes later
- **WHEN** a seller without money has a debt of 75290 and then gets 50000 and later 100000 of released orders
- **THEN** nothing can be withdrawn after the first, and 74710 after the second
- **VERIFIED BY**: `contexts/payment/payment/internal/store/cash_debt_pg_test.go` `TestACashDebtHoldsWhatComesLater`

#### Scenario: Cash debt: A payout from before the ruling
- **WHEN** a seller with 369517, of which 69517 is held, has a pending payout, and a debt of 75290 opens before `payment` checks that his money covers the payout
- **THEN** a payout of 200000 passes the check; one of 300000 is refused with `SELLER_BALANCE_SHORT`, stays pending and reads as not covered in the payout queue, and after its rejection 224710 can be withdrawn
- **VERIFIED BY**: `contexts/payment/payment/internal/store/cash_debt_pg_test.go` `TestAPendingPayoutMustCoverTheCashDebt`

#### Scenario: Cash debt: A payout that was approved before the ruling
- **WHEN** two sellers each have 369517, of which 69517 is held, and a payout of 300000, one of them approved, a debt of 75290 then opens for both, and the approved payout is completed and returned by the bank
- **THEN** the pending payout cannot be approved; the approved one has a balance of 69517, all held, and `money_short`, and is completed; and after its way back 224710 can be withdrawn and 75290 waits for the ruling
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_queue_test.go` `TestARulingAfterTheApprovalMarksThePayout`

#### Scenario: Cash debt: A payout and a ruling at once
- **WHEN** a seller with 100000 free asks for all of it while a debt of 75290 opens, in each of the two orders
- **THEN** each time the payout was written first and the debt finds an empty wallet, or the payout is refused as held, and never both
- **VERIFIED BY**: `contexts/payment/payment/internal/store/cash_debt_pg_test.go` `TestAPayoutAndARulingAtOnce`

#### Scenario: Cash debt: Any series keeps the split
- **WHEN** sales, refunds, releases, payouts, fees, debts and ends of debts come in any order, in both stores
- **THEN** the balance is the sum of the entries, the held money is that of the orders and the open debts, no payout exceeds the rest, and the wallet list has no line for a debt
- **VERIFIED BY**: `contexts/payment/payment/internal/store/wallet_property_test.go` `TestNoDebitExceedsTheWithdrawableMoney_Property`

#### Scenario: Cash debt: Only the open debts are read
- **WHEN** the funds of a seller are read with a generic plan among 50000 closed debts
- **THEN** the plan reads `cash_debts_open_idx` and not the whole table
- **VERIFIED BY**: `contexts/payment/payment/internal/store/cash_debt_pg_test.go` `TestTheFundsReadOnlyTheOpenDebts`

#### Scenario: Cash debt: An erased seller
- **WHEN** a seller with an open debt is erased, and a ruling opens a debt for a seller who was erased before
- **THEN** both debts are open, and the end of the cash closes each
- **VERIFIED BY**: `contexts/payment/payment/internal/store/cash_debt_pg_test.go` `TestAnErasedSellerKeepsHisCashDebt`

### Requirement: The wallet answer names what a ruling holds

`GetWalletBalance` SHALL return in `held_for_rulings` the sum of the open cash debts of the seller, at most `held`, so never more than the balance and never below 0. It SHALL be contained in `held` and not added to it, and 0 without an open debt.

#### Scenario: Cash debt: The wallet names its part
- **WHEN** a seller has 300000 of a released order, 69517 of an open one and a debt of 75290, and the debt is then closed
- **THEN** the call returns `withdrawable` 224710, `held` 144807 and `held_for_rulings` 75290, and after the end 300000, 69517 and 0
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/cash_debt_wallet_test.go` `TestTheWalletNamesWhatARulingHolds`

#### Scenario: Cash debt: The wallet names no more than it has
- **WHEN** a seller with 369517, of which 69517 is held, has a debt of 75290 and pays a plan fee of 299000, and another seller has a debt and an empty wallet
- **THEN** the fee is charged, the first reads `held` and `held_for_rulings` 70517, and the second reads 0 for both
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/cash_debt_wallet_test.go` `TestARulingNamesNoMoreThanTheWalletHas`
