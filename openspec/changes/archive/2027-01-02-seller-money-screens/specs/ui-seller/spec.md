## ADDED Requirements

### Requirement: The payout form offers the account of the last payout

While `GetSellerWallet` answers `last_account`, the payout dialog SHALL offer it, masked as received, chosen by default, beside "Tài khoản khác". With the saved account chosen, `RequestPayout` SHALL carry only `account_of_payout_id` for the account. A refused payout SHALL stand in the dialog with no error toast. When the read fails, the form SHALL ask for the account.

#### Scenario: Saved account: The last account is offered

- **WHEN** a seller with an earlier payout opens "Rút tiền" and confirms
- **THEN** the masked account is chosen and only the amount and the earlier payout are sent
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `offers the account of the last payout in the form`, `apps/seller/src/features/seller/PayoutButton.test.tsx` `offers the account of the last payout and sends only its payout`

#### Scenario: Saved account: Another account can be typed

- **WHEN** the seller chooses "Tài khoản khác"
- **THEN** the three fields are asked and sent
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `takes another account when the seller asks for it`

#### Scenario: Saved account: The request names the earlier payout

- **WHEN** the action sends a payout to a saved account and it is refused as not found
- **THEN** the request holds `account_of_payout_id` without bank fields and the answer is definite
- **VERIFIED BY**: `apps/seller/src/features/seller/payout.contract.test.ts` `requestPayout to the account of an earlier payout`
