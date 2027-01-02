## ADDED Requirements

### Requirement: A money decision asks first in one dialog

A decision of staff that moves money or closes an order, a return, a dispute, a cash claim, a hold or a refund SHALL run only from the shared confirm dialog, which SHALL stay open with the error when the call is refused.

#### Scenario: Admin decisions: A refund is sent again only after a confirmation
- **WHEN** a member of staff clicks "Gửi lại" on a failed provider refund
- **THEN** nothing is sent until "Xác nhận gửi lại"
- **VERIFIED BY**: `apps/admin/src/features/decisions.test.tsx` `asks before it sends the refund again`

#### Scenario: Admin decisions: A return is rejected only with a reason
- **WHEN** no reason is chosen in the dialog of a rejection
- **THEN** the confirmation is disabled, and with a reason it rejects
- **VERIFIED BY**: `apps/admin/src/features/decisions.test.tsx` `rejects only with a chosen reason`

### Requirement: A refund decision shows what comes back

The dialog of an approval, an immediate refund and a goodwill refund SHALL show the shared refund quote with the goods, the shipping part and the platform voucher taken back.

#### Scenario: Admin decisions: The refund is shown before it is decided
- **WHEN** a member of staff approves or refunds a return
- **THEN** the dialog names the shipping part and the platform voucher, and a refusal keeps it open
- **VERIFIED BY**: `apps/admin/src/features/decisions.test.tsx` `shows what is refunded before %s`

#### Scenario: Admin decisions: A goodwill refund shows its quote
- **WHEN** a member of staff confirms a goodwill refund
- **THEN** the quote is shown and the reason code is sent
- **VERIFIED BY**: `apps/admin/src/features/decisions.test.tsx` `shows the quote and sends a reason code`

#### Scenario: Admin decisions: A refund is not confirmed without its figure
- **WHEN** the quote of an immediate refund cannot be read
- **THEN** the confirmation is disabled and no amount is shown until a retry succeeds
- **VERIFIED BY**: `apps/admin/src/features/orders/ReturnQueueView.test.tsx` `confirms a refund with the amounts of the quote`

### Requirement: A closed case and a hand refund carry a reason code

Closing a cash claim or a dispute hold, a goodwill refund and a refund paid by hand SHALL send a code of their list, and SHALL require the note only for "Khác". The app SHALL refuse an unknown code before the call.

#### Scenario: Admin decisions: A cash claim is closed with a code
- **WHEN** a member of staff closes a cash claim
- **THEN** the confirmation waits for a code, and for a note with "Khác"
- **VERIFIED BY**: `apps/admin/src/features/decisions.test.tsx` `sends a reason code and wants a note only for other`

#### Scenario: Admin decisions: A hold is closed with a code
- **WHEN** a member of staff closes a dispute hold
- **THEN** the code and the note are sent
- **VERIFIED BY**: `apps/admin/src/features/decisions.test.tsx` `sends a reason code with the note`

#### Scenario: Admin decisions: A refund paid by hand has a code
- **WHEN** a member of staff records a refund paid by hand
- **THEN** the confirmation waits for the bank reference and a code, and both are sent
- **VERIFIED BY**: `apps/admin/src/features/decisions.test.tsx` `records a payment by hand with a reason code`

#### Scenario: Admin decisions: An unknown code is not sent
- **WHEN** a server action gets no code or a code outside the list
- **THEN** no call is made
- **VERIFIED BY**: `apps/admin/src/features/finance/goodwillActions.test.ts` `checks the values before a call`; `apps/admin/src/features/orders/actions.test.ts` `sends no close without a note or with a long one`; `apps/admin/src/features/undos/actions.test.ts` `sends no empty id and no bad note`
