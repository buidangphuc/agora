## MODIFIED Requirements

### Requirement: People read a Vietnamese label for a closed value

The words of the closed sets that the views of `packages/web/contract` show SHALL stand in one table per language in
`packages/web/contract/src/views/labels`, Vietnamese and English, each exhaustive over the enum, and SHALL be read through one
function whose language is Vietnamese when none is given. A value that a build does not know SHALL show the text of the
unspecified value of its set, or a generic text of the language, never the number or a code.

#### Scenario: Typed values: Every value has its own label
- **WHEN** the shared label functions receive every named value of their enum
- **THEN** each has its own Vietnamese text
- **VERIFIED BY**: `packages/web/contract/src/views/typed-sets.test.ts` `has its own Vietnamese text for every value of the contract`

#### Scenario: Typed values: An unknown value shows no code
- **WHEN** a label function receives a number that this build does not know
- **THEN** it answers the generic text and not the number
- **VERIFIED BY**: `packages/web/contract/src/views/typed-sets.test.ts` `shows a value that this build does not know as unknown`, `packages/web/contract/src/views/labels.test.ts` `shows a value that this build does not know as unknown`

#### Scenario: Typed values: Each language covers every enum
- **WHEN** the tables of both languages are compared with the enums of the contract
- **THEN** each has a text for every value and no other key, and no English text has a Vietnamese letter
- **VERIFIED BY**: `packages/web/contract/src/views/labels.test.ts` `has a text for every value of the contract and no other`, `packages/web/contract/src/views/labels.test.ts` `has no Vietnamese letter in English`

#### Scenario: Typed values: Vietnamese is the default language
- **WHEN** a label is read without a language
- **THEN** the Vietnamese text is shown
- **VERIFIED BY**: `packages/web/contract/src/views/labels.test.ts` `read Vietnamese when no language is given`

#### Scenario: Typed values: The KYC form asks for the document type
- **WHEN** a seller opens the upload form
- **THEN** it offers the three document types with none chosen, and nothing can be sent until one is chosen
- **VERIFIED BY**: `apps/seller/src/features/seller/verification/KycUploadForm.test.tsx` `offers the three document types and sends nothing until one is chosen`, `apps/seller/src/features/seller/verification/actions.test.ts` `refuses a document type outside the contract before any call`

#### Scenario: Typed values: The order timeline names every step
- **WHEN** an order shows its saga steps
- **THEN** every step kind has a Vietnamese title and an unknown kind or status stays neutral
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderTimeline.test.tsx` `names every step of the contract in Vietnamese and keeps an unknown one neutral`

### Requirement: The apps do not guess

A user, payout, dispute, report, shop, KYC or referral reward status, a dispute ruling, a discount type, an xu entry kind, a consent purpose or an alert type that an app does not know SHALL be shown as "Không xác định" and SHALL offer no action that depends on that value. A screen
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

### Requirement: One code reads with the same words in every app

The state of a voucher SHALL be derived by one function of the shared contract package from `active`, `starts_at`, `ends_at`,
`used` and `quota`, in the order stopped, ended (from `ends_at` on), exhausted, upcoming and running, and SHALL read "Đã ngừng",
"Đã kết thúc", "Hết lượt", "Chưa bắt đầu" or "Đang chạy" in the admin and seller apps. An order status SHALL read "Chờ xử lý",
"Đã thanh toán", "Đang giao hàng", "Đã hoàn thành" or "Đã hủy" in badges, tabs, filters and steppers of all three apps, from one
table. A status that the table does not know SHALL NOT show its code and SHALL read "Không xác định". A listing, KYC, campaign,
plan, ad campaign, shop, account, report, dispute, referral, xu, alert, share target, consent and review sentiment value
SHALL read from the one label table in every app: a flash sale reads "Sắp chạy" or "Đang chạy", a shop "Đang bán",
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
