## MODIFIED Requirements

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
