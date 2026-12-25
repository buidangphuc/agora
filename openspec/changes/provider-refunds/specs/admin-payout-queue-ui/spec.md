## ADDED Requirements

### Requirement: An administrator follows refunds on the tab "Hoàn tiền"

`/admin/payouts` SHALL have the tabs "Rút tiền" and "Hoàn tiền" (`/admin/payouts/refunds`). The tab SHALL list provider refunds with the amount, the reason, the order, the provider transaction, the status with the tries and the last error, and the date, filtered by "Cần xử lý" (default, FAILED), "Tiền không khớp đơn" and "Tất cả". A FAILED row SHALL offer "Gửi lại" and "Đã trả thủ công"; the second SHALL open a dialog that needs a note. An answer that the refund was decided elsewhere or already paid SHALL close the dialog and read the list again; an outage SHALL keep it open and claim nothing.

#### Scenario: Refund tab: failed and unmatched money is listed
- **WHEN** the list holds a FAILED refund of an order and a returned second payment
- **THEN** both show their reason and status, and only the FAILED one offers a decision
- **VERIFIED BY**: `apps/admin/src/features/admin/RefundsView.test.tsx` `lists failed and unmatched money and offers a decision only on a failed one`; `apps/admin/src/app/admin/payouts/refunds/page.test.tsx` `lists the failed refunds by default and forwards the filter`

#### Scenario: Refund tab: paying by hand needs a note
- **WHEN** an admin confirms "Đã trả thủ công" with an empty note, and then with "CK 123"
- **THEN** the first shows an error and sends nothing, the second records the payment
- **VERIFIED BY**: `apps/admin/src/features/admin/RefundsView.test.tsx` `needs a note to record a payment by hand`; `apps/admin/src/features/admin/refundActions.test.ts` `needs a valid note to record a payment by hand`

#### Scenario: Refund tab: an outage claims nothing
- **WHEN** the decision fails because the provider or the audit log does not answer
- **THEN** the dialog stays open with the error and the list is not read again
- **VERIFIED BY**: `apps/admin/src/features/admin/RefundsView.test.tsx` `keeps the dialog open with the error when nothing changed`; `apps/admin/src/features/admin/refundActions.test.ts` `claims nothing when the answer is`

#### Scenario: Refund tab: a caller without the admin scope sees nothing
- **WHEN** a signed-in user without the scope `admin`, or a guest, opens the tab
- **THEN** the page shows that an admin is needed, or goes to the login, and no refund is read
- **VERIFIED BY**: `apps/admin/src/app/admin/payouts/refunds/page.test.tsx` `lists nothing without the admin scope or a session`
