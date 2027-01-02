# payment-causes-and-codes Specification

## Purpose
Defines the refusal reasons, limits and codes of payouts, wallet corrections and refunds by hand.

## Requirements

### Requirement: A payout account has one form

The service SHALL accept an account number of 6 to 19 digits and SHALL store the holder name upper-case, without accents and without doubled spaces, at most 128 characters. It SHALL refuse a wrong value with its own reason, and the table SHALL refuse another spelling.

#### Scenario: Causes and codes: one spelling of a payout account
- **WHEN** a seller sends 5 digits, or a name with a letter that keeps its mark
- **THEN** `PAYOUT_ACCOUNT_NUMBER_INVALID` or `PAYOUT_ACCOUNT_NAME_INVALID` answers, and a name with accents is stored plain
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/causes_test.go` `TestAWrongAccountIsRefusedWithItsCause`; `contexts/payment/payment/internal/payment/account_test.go` `TestAnAccountHolderNameHasOneSpelling`; `contexts/payment/payment/internal/payment/account_test.go` `TestAnAccountNumberIsSixToNineteenDigits`

#### Scenario: Causes and codes: the tables refuse another spelling
- **WHEN** a row is written with another spelling
- **THEN** the database refuses it
- **VERIFIED BY**: `contexts/payment/payment/internal/store/causes_pg_test.go` `TestTheTablesRefuseAnotherSpellingOfTheAccountAndTheReference`

### Requirement: A payout with an empty account is not paid

A payout whose account is empty SHALL not be approved or offered again, and SHALL be refused with `PAYOUT_ACCOUNT_ERASED`.

#### Scenario: Causes and codes: an empty account is not paid
- **WHEN** staff approve it or its seller names its account
- **THEN** both are refused, the queue says it cannot be approved, and it can be rejected
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/causes_test.go` `TestAPayoutWithAnEmptiedAccountCanOnlyBeRejected`

### Requirement: The last account is offered to its owner

`GetSellerWallet` SHALL give the seller the account of the newest payout that was neither failed nor rejected, with the number masked, and `RequestPayout` SHALL pay to the account of a payout of the same seller that it names.

#### Scenario: Causes and codes: the last account is offered masked
- **WHEN** a seller reads the wallet after a payout and names that payout in the next one
- **THEN** the number shows its last 4 digits, the payout goes to the full account, staff get none and another seller gets NotFound
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/causes_test.go` `TestTheLastAccountIsOfferedMaskedAndCanBeUsedAgain`

#### Scenario: Causes and codes: a rejected payout offers no account
- **WHEN** the only payout is rejected
- **THEN** no account is offered
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/causes_test.go` `TestARefusedOrFailedPayoutDoesNotOfferItsAccount`

### Requirement: A refund paid by hand names its cause and its transfer

Recording a refund as paid by hand SHALL need a reason of `RefundByHandReason`, a note when it is OTHER, and a bank reference of A-Z and 0-9, upper-cased with spaces and punctuation removed, that no other refund has.

#### Scenario: Causes and codes: a refund by hand names its cause
- **WHEN** staff record without a reason, with OTHER and no note, or with a used reference
- **THEN** each is refused, the last with `BANK_REFERENCE_TAKEN`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/causes_test.go` `TestARefundPaidByHandNamesItsCause`; `contexts/payment/payment/internal/payment/account_test.go` `TestABankReferenceHasOneSpelling`

### Requirement: A limit refusal says its numbers

A refusal for a balance, a hold, a debt or a deadline SHALL carry it as `ErrorInfo` metadata, and the limits a form needs SHALL be in `contracts/testdata/field-limits.json`.

#### Scenario: Causes and codes: a refusal says its numbers
- **WHEN** a seller asks for more than the wallet holds
- **THEN** the refusal carries the balance
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/causes_test.go` `TestAShortWalletSaysHowMuchThereIs`

#### Scenario: Causes and codes: each limit refusal carries its fact
- **WHEN** money is held, a fee or a payout is above the balance, a correction meets a changed balance or a debt, or a deadline has passed
- **THEN** it is refused without moving money, with the withdrawable amount, the balance, the debt or the time
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/causes_test.go` `TestHeldMoneySaysWhatCanBeWithdrawn`; `contexts/payment/payment/internal/rpc/seller_fee_test.go` `TestAFeeAboveTheBalanceSaysTheBalance`; `contexts/payment/payment/internal/store/cash_debt_pg_test.go` `TestAPendingPayoutMustCoverTheCashDebt`; `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestTheBalanceThatStaffSawIsTheLastCheck`; `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestARepaymentAndAWriteOff`; `contexts/payment/payment/internal/rpc/refusal_reasons_test.go` `TestEachRefusedPaymentSaysWhy`

#### Scenario: Causes and codes: the limits of the forms are published
- **WHEN** the limits file is read
- **THEN** it holds the limits of the service
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/field_limits_test.go` `TestTheFieldLimitsOfTheFileAreTheLimitsOfTheService`

### Requirement: Code columns take only known codes

Each code column of `payment` SHALL have a CHECK with the codes of the service, and the migration SHALL clean older rows first.

#### Scenario: Causes and codes: the code lists of the tables
- **WHEN** the CHECKs are read
- **THEN** each allows the codes of the service and rejects any other
- **VERIFIED BY**: `contexts/payment/payment/internal/store/causes_pg_test.go` `TestTheCodeListsOfTheTablesAreTheListsOfTheCode`

#### Scenario: Causes and codes: rows from before the checks are cleaned
- **WHEN** the migration runs over rows of before
- **THEN** they are cleaned and the constraints hold
- **VERIFIED BY**: `contexts/payment/payment/internal/store/causes_pg_test.go` `TestTheMigrationCleansTheRowsFromBeforeTheChecks`
