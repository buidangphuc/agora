## MODIFIED Requirements

### Requirement: An administrator follows refunds on the tab "Hoàn tiền"

The pages `/admin/payouts` ("Rút tiền", `payout.view`) and `/admin/payouts/refunds` ("Hoàn tiền", `refund.view`) SHALL be menu items of their own and SHALL show as tabs only what the person may open. The tab SHALL list provider refunds with the amount, the reason, the order, the provider transaction, the status with the tries and the reason of the last failure in words (never the code of the provider), the bank reference of a refund paid by hand, and the date, filtered by "Cần xử lý" (default, FAILED), "Tiền không khớp đơn" and "Tất cả", or by one order that the address names as `order`, in every status. With `refund.decide`, a FAILED row SHALL offer "Gửi lại" and "Đã trả thủ công"; the second SHALL open a dialog that needs a note and a bank reference of 1 to 64 characters. An answer that the refund was decided elsewhere or already paid SHALL close the dialog and read the list again; an outage SHALL keep it open and claim nothing.

#### Scenario: Refund tab: failed and unmatched money is listed
- **WHEN** the list holds a FAILED refund of an order and a returned second payment
- **THEN** both show their reason and status, and only the FAILED one offers a decision
- **VERIFIED BY**: `apps/admin/src/features/admin/RefundsView.test.tsx` `lists failed and unmatched money and offers a decision only on a failed one`; `apps/admin/src/app/admin/payouts/refunds/page.test.tsx` `lists the failed refunds by default and forwards the filter`

#### Scenario: Refund tab: paying by hand needs a note
- **WHEN** a member with `refund.decide` confirms "Đã trả thủ công" with a bank reference and an empty note, and then with the same reference and "CK 123"
- **THEN** the first shows an error and sends nothing, the second records the payment
- **VERIFIED BY**: `apps/admin/src/features/admin/RefundsView.test.tsx` `needs a note to record a payment by hand`; `apps/admin/src/features/admin/refundActions.test.ts` `needs a valid note to record a payment by hand`

#### Scenario: Refund tab: an outage claims nothing
- **WHEN** the decision fails because the provider or the audit log does not answer
- **THEN** the dialog stays open with the error and the list is not read again
- **VERIFIED BY**: `apps/admin/src/features/admin/RefundsView.test.tsx` `keeps the dialog open with the error when nothing changed`; `apps/admin/src/features/admin/refundActions.test.ts` `claims nothing when the answer is`

#### Scenario: Refund tab: a caller without the admin scope sees nothing
- **WHEN** a signed-in user without `refund.view`, or a guest, opens the tab
- **THEN** the page shows "Không có quyền", or goes to the login, and no refund is read
- **VERIFIED BY**: `apps/admin/src/app/admin/payouts/refunds/page.test.tsx` `lists nothing without refund.view or a session`

#### Scenario: Refund tab: a failed try reads in words
- **WHEN** rows have failed because of no answer, no provider and a refusal
- **THEN** each shows its number of tries and its Vietnamese reason, and no code
- **VERIFIED BY**: `apps/admin/src/features/admin/RefundsView.test.tsx` `writes the reason of a failed try in words`

#### Scenario: Refund tab: one order
- **WHEN** a member opens the tab with an order in the address, and then removes that filter
- **THEN** only the transfers of this order are listed in every status, then the default filter applies again; an order without a transfer says that there is none
- **VERIFIED BY**: `apps/admin/src/app/admin/payouts/refunds/page.test.tsx` `lists the transfers of one order`
