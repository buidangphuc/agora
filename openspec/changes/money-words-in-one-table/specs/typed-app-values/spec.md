## MODIFIED Requirements

### Requirement: One code reads with the same words in every app

The state of a voucher SHALL be derived by one function of the shared contract package from `active`, `starts_at`, `ends_at`,
`used` and `quota`, in the order stopped, ended (from `ends_at` on), exhausted, upcoming and running, and SHALL read "Đã ngừng",
"Đã kết thúc", "Hết lượt", "Chưa bắt đầu" or "Đang chạy" in the admin and seller apps. An order status SHALL read "Chờ xử lý",
"Đã thanh toán", "Đang giao hàng", "Đã hoàn thành" or "Đã hủy" in badges, tabs, filters and steppers of all three apps, from one
table. A status that the table does not know SHALL NOT show its code and SHALL read "Không xác định". A listing, KYC, campaign,
plan, ad campaign, shop, account, report, dispute, referral, xu, alert, share target, consent and review sentiment value
SHALL read from the one label table in every app, and so SHALL every order, return, saga step, payment method, payment,
refund source, provider refund, unmatched money reason, payout, wallet entry, wallet transaction and cash flag value. A text of
the table SHALL NOT name a real wallet or card brand. For example, a flash sale reads "Sắp chạy" or "Đang chạy", a shop "Đang bán",
"Đã đóng" or "Tạm dừng", and a KYC case reads for staff as it reads for the seller.

#### Scenario: Words: A voucher with no use left
- **WHEN** a seller opens the vouchers of the shop and one voucher has `used` equal to `quota` inside its window
- **THEN** its row reads "Hết lượt", as in the admin app
- **VERIFIED BY**: `apps/seller/src/lib/gateway/promotion.test.ts` `a voucher with no use left reads as in admin`, `packages/web/contract/src/views/vouchers.test.ts` `reads a voucher %s`

#### Scenario: Words: An order status in the tabs and steps
- **WHEN** a buyer or a seller reads the order tabs or the seller reads the steps of an order
- **THEN** a completed order reads "Đã hoàn thành" and a shipped one "Đang giao hàng"
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/fulfilment.test.ts` `names each step with the order status words`, `apps/buyer/src/features/order/OrderStatusTabs.test.tsx` `links each tab to its status without a page and shows counts`

#### Scenario: Words: An order status that is not known
- **WHEN** the gateway maps an order whose status is unspecified or not in the table
- **THEN** its status reads "Không xác định" and not the code
- **VERIFIED BY**: `packages/web/contract/src/views/orders.test.ts` `names an order status it does not know`

#### Scenario: Words: A set reads from the one table
- **WHEN** staff or a seller reads a flash sale status or a KYC status
- **THEN** both read the words of the table
- **VERIFIED BY**: `apps/seller/src/lib/gateway/promotion.test.ts` `maps campaign status and sold over cap`, `apps/admin/src/features/admin/KycQueueView.test.tsx` `shows decided rows with status, reason code and no action buttons`, `packages/web/contract/src/views/labels.test.ts` `has a text for every value of the contract and no other`

#### Scenario: Words: Money and order values read from the one table
- **WHEN** a person reads an order, a return, a payment, a refund, a payout, a wallet entry or a cash flag in an app
- **THEN** its words come from the one table in the language of the app, and a payment option has the words of the order page
- **VERIFIED BY**: `packages/web/contract/src/views/labels.test.ts` `has a text for every value of the contract and no other`, `apps/buyer/src/features/order/domain/paymentOptions.test.ts` `titles a method with the words of the order page`, `packages/web/contract/src/views/orders.test.ts` `reads the state of an order in English`, `packages/web/template/domain/views.test.ts` `labels every known status and no code for an unknown one`

#### Scenario: Words: No text names a real wallet or card brand
- **WHEN** every text of both languages of the table is read
- **THEN** none names a real wallet or card brand
- **VERIFIED BY**: `packages/web/contract/src/views/labels.test.ts` `names no real wallet or card brand`

### Requirement: The apps do not guess

A user, payout, dispute, report, shop, KYC or referral reward status, a dispute ruling, a discount type, an xu entry kind, a consent purpose, an alert type, an order, return, payment or provider refund status, an unmatched money reason or the state of a saga step that an app does not know SHALL be shown as "Không xác định" and SHALL offer no action that depends on that value. A saga step of a kind that an app does not know SHALL read "Bước không xác định". A screen
that reacts to the result of an action SHALL compare a code of the result and not its message.

#### Scenario: Typed values: An unknown status is not a normal one
- **WHEN** a user, payout, dispute or report has a status that this build does not know
- **THEN** it is shown as "Không xác định", and the row of the user and of the report offers no action
- **VERIFIED BY**: `apps/admin/src/lib/gateway/users.test.ts` `never shows the unknown status %s as an active account`, `apps/admin/src/features/admin/UsersErased.test.tsx` `says that a status is unknown and offers no status form for it`, `apps/admin/src/features/admin/ReportsView.test.tsx` `shows a status that this build does not know, without actions`, `packages/web/contract/src/views/enum-coverage.test.ts` `%s: a status that this build does not know is not shown as a normal one`, `apps/seller/src/lib/gateway/payment.test.ts` `maps the status and the reason and drops the account details`

#### Scenario: Typed values: A screen compares the code of a result
- **WHEN** the listing of a report is gone, or a labelling task is closed, and the message has other words
- **THEN** the report row says that the listing was removed, and the labelling page reloads
- **VERIFIED BY**: `apps/admin/src/features/admin/ReportsView.test.tsx` `labels a removed listing (Moderation UI: Removed listing is labelled)`, `apps/admin/src/features/eval/LabelTask.test.tsx` `replaces a task that is gone with the next one (Labeling UI: A task that is no longer available is replaced)`

#### Scenario: Typed values: An unknown value of a shop, a KYC case, a reward or a ruling stays unknown
- **WHEN** a mapper receives a value that this build does not know for a shop status, a KYC status, a referral reward, an xu entry, a dispute ruling or a listing status
- **THEN** the view says unknown, and a deleted listing stays apart from it
- **VERIFIED BY**: `packages/web/contract/src/views/shops.test.ts` `shows a status that this build does not know as unknown`, `packages/web/contract/src/views/unknown-values.test.ts` `keeps an unknown ruling apart from no ruling yet`, `packages/web/contract/src/views/unknown-values.test.ts` `keeps a deleted listing apart from an unknown status`, `apps/admin/src/lib/gateway/unknownValues.test.ts` `does not read an unknown KYC status as pending`, `apps/admin/src/lib/gateway/unknownValues.test.ts` `does not read an unknown xu source as another source`, `apps/buyer/src/lib/gateway/unknownValues.test.ts` `does not read an unknown referral reward as pending`, `apps/buyer/src/lib/gateway/unknownValues.test.ts` `does not read an unknown xu entry as another change`

#### Scenario: Typed values: A screen offers nothing for an unknown value
- **WHEN** a screen shows a shop, KYC case, discount type, consent purpose or alert type that this build does not know
- **THEN** it reads "Không xác định" and offers no action that depends on it
- **VERIFIED BY**: `apps/admin/src/features/shops/ShopsView.unknown.test.tsx` `shows an unknown shop status as unknown and offers no action`, `apps/seller/src/features/seller/unknownValues.test.tsx` `shows an unknown KYC status as unknown with no upload form`, `apps/seller/src/features/seller/unknownValues.test.tsx` `offers neither close nor reopen for an unknown shop status`, `apps/seller/src/features/seller/unknownValues.test.tsx` `shows an unknown discount type as unknown and not as money`, `apps/buyer/src/features/privacy/unknownValues.test.tsx` `shows an unknown consent purpose as unknown and not as its code`, `apps/buyer/src/features/privacy/unknownValues.test.tsx` `shows an unknown alert type as unknown`

#### Scenario: Typed values: An unknown refund or order step reads as unknown
- **WHEN** a screen shows a refund, a payment, a return or an order step with a value that this build does not know
- **THEN** it reads "Không xác định", and an unknown step reads "Bước không xác định"
- **VERIFIED BY**: `apps/admin/src/features/admin/RefundsView.test.tsx` `shows an unknown reason and status of a refund as unknown`, `apps/admin/src/app/admin/orders/[orderId]/page.test.tsx` `shows an unknown step of an order as unknown`, `packages/web/contract/src/views/payment.test.ts` `reads an unknown method and status as unknown`, `packages/web/contract/src/views/orders.test.ts` `names every return status`
