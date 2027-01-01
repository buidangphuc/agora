## MODIFIED Requirements

### Requirement: The area "Đơn hàng" shows each page to its permission

The menu SHALL have the area "Đơn hàng" with "Đơn hàng" (`order.view`) and after it the area "Hoàn và trả" with "Việc cần xử lý" at `/admin/undos` (`return.view` or `refund.view`), "Yêu cầu trả hàng" at `/admin/returns` (`return.view`), "Hoàn tiền" at `/admin/payouts/refunds` (`refund.view`) and "Cờ COD" at `/admin/cod-flags` (`cod_flag.view`). A member SHALL see only the pages of the permissions held and SHALL start on the first of them. The group form SHALL offer the seven permissions under the area, SHALL mark `return.decide` as sensitive and SHALL tick the view permission along with the one that needs it.

#### Scenario: Order area: Menu and start
- **WHEN** a member holds `return.view` only, and another `order.view` and `cod_flag.view`
- **THEN** the first sees two items of "Hoàn và trả" and starts on the work page, the second sees one item in each of the two areas and starts on the orders
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `an order member sees the pages of the permissions held`

#### Scenario: Order area: A refused address
- **WHEN** a member with `return.view` only opens the address of an order
- **THEN** the page shows "Không có quyền" and no call reaches the gateway
- **VERIFIED BY**: `apps/admin/src/middleware.areas.test.ts` `refuses an order page without order.view`

#### Scenario: Order area: The group form
- **WHEN** the owner ticks `return.decide`
- **THEN** `return.view` is ticked along and the sensitive mark asks for a confirmation
- **VERIFIED BY**: `apps/admin/src/features/staff/PermissionFields.test.tsx` `ticks return.view along and asks before return.decide`

### Requirement: Finance has its own pages and rights

The area "Tài chính" SHALL have "Yêu cầu rút tiền" at `/admin/payouts` for `payout.view`, "Tra cứu thanh toán" at `/admin/payments` for `payment.view`, "Ví người bán" at `/admin/wallets` for `wallet.view` and "Xu của người mua" at `/admin/xu` for `xu.view`, all in the menu. The voucher page SHALL no longer show or load the xu. The page of the refunds stands in the area "Hoàn và trả"; the tabs of the payout page SHALL still lead there and show only what the person may open. Decisions SHALL be drawn only with `payout.decide`, `refund.decide` and `payment.refund`, and each server action SHALL ask for its permission before a call. A link to a page SHALL be drawn only with the permission of that page. The group form SHALL offer the eight permissions, tick the view along and ask before a sensitive one.

#### Scenario: Finance pages: Menu and start
- **WHEN** five members hold one view permission each
- **THEN** each sees the item of the own permission and is refused on the other four pages; the member with `refund.view` sees it in "Hoàn và trả" beside the work page and starts on that one
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `each finance member sees one page`

#### Scenario: Finance pages: View only
- **WHEN** members with only `payout.view`, `refund.view` and `payment.view` open their pages and call the actions
- **THEN** no decision is drawn and each action is refused before a call
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutsView.test.tsx` `draws no decision without payout.decide`; `apps/admin/src/features/admin/RefundsView.test.tsx` `draws no decision without refund.decide`; `apps/admin/src/features/admin/payoutActions.test.ts` `asks for payout.decide`; `apps/admin/src/features/admin/refundActions.test.ts` `asks for refund.decide`; `apps/admin/src/features/finance/goodwillActions.test.ts` `asks for payment.refund`

#### Scenario: Finance pages: The voucher page has no xu
- **WHEN** the owner opens `/admin/vouchers`
- **THEN** no xu is shown and `GetXuLiability` is not called
- **VERIFIED BY**: `apps/admin/src/app/admin/vouchers/page.test.tsx` `loads no xu`

#### Scenario: Finance pages: The group form
- **WHEN** the owner ticks `payment.refund`
- **THEN** `payment.view` is ticked along and the form asks for a confirmation
- **VERIFIED BY**: `apps/admin/src/features/staff/PermissionFields.test.tsx` `ticks payment.view along and asks before payment.refund`
