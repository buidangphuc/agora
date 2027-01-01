## MODIFIED Requirements

### Requirement: The seller gives back what the platform and the buyer paid

For a credited payment each refund SHALL book `REFUND_DEDUCTION` for its money and `XU_CLAWBACK` for its xu, both with the refund key as reference and none for a part of 0. The commission reversal SHALL follow the goods undone and the platform voucher clawback the sum that `UndoDecided` names (`undo-booking`). The entries SHALL be the same when the refunds come before the credit. An `XU_CLAWBACK` SHALL lower the held funds like a deduction, and `GetOrderStatement` SHALL give it a total of its own and include it in `net`.

#### Scenario: XUR-4 A full refund leaves the seller nothing
- **WHEN** orders paid with money, with both and with xu alone, each with a platform voucher, are refunded in two parts, before and after the credit
- **THEN** each seller has a net of 0, with the money as deductions, the xu as xu clawbacks and the voucher share as a voucher clawback
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/xu_refund_test.go` `TestAFullRefundLeavesTheSellerNothing`

#### Scenario: XUR-5 A refunded sale is no longer held
- **WHEN** a sale of 60000 dong and 40000 xu inside the hold window is refunded in full
- **THEN** nothing of it is held
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/xu_refund_test.go` `TestARefundedXuSaleIsNotHeld`

#### Scenario: XUR-6 The settlement view adds up
- **WHEN** the seller reads the statement of a sale of 60000 dong and 40000 xu after a refund of 50000
- **THEN** the total of `REFUND_DEDUCTION` is -30000, that of `XU_CLAWBACK` is -20000 and `net` is the balance that the sale gave
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/order_statement_figures_test.go` `TestAStatementNamesTheXuTakenBack`
