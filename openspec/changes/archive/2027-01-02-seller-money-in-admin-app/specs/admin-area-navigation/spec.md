## MODIFIED Requirements

### Requirement: Finance has its own pages and rights

The area "Tài chính" SHALL have "Yêu cầu rút tiền" at `/admin/payouts` for `payout.view`, "Tra cứu thanh toán" at `/admin/payments` for `payment.view`, "Ví người bán" at `/admin/wallets` and "Nợ của người bán" at `/admin/debts` for `wallet.view`, "Điều chỉnh ví" at `/admin/adjustments` for `wallet.adjust` and "Xu của người mua" at `/admin/xu` for `xu.view`, all in the menu. The voucher page SHALL no longer show or load the xu. The page of the refunds stands in the area "Hoàn và trả"; the tabs of the payout page SHALL still lead there and show only what the person may open. Decisions SHALL be drawn only with `payout.decide`, `refund.decide`, `payment.refund` and `wallet.adjust`, and each server action SHALL ask for its permission before a call. A link to a page SHALL be drawn only with the permission of that page. The group form SHALL offer the nine permissions, tick the view along and ask before a sensitive one.

#### Scenario: Finance pages: Menu and start
- **WHEN** five members hold one view permission each
- **THEN** each sees the items of the own permission and is refused on the pages of the others; the member with `wallet.view` sees the wallet and the debts, starts on the wallet and is refused on `/admin/adjustments`; the member with `refund.view` sees it in "Hoàn và trả" beside the work page and starts on that one
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `each finance member sees the pages of one permission`

#### Scenario: Finance pages: View only
- **WHEN** members with only `payout.view`, `refund.view`, `payment.view` and `wallet.view` open their pages and call the actions
- **THEN** no decision is drawn and each action is refused before a call
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutsView.test.tsx` `draws no decision without payout.decide`; `apps/admin/src/features/admin/RefundsView.test.tsx` `draws no decision without refund.decide`; `apps/admin/src/features/admin/payoutActions.test.ts` `asks for payout.decide`; `apps/admin/src/features/admin/refundActions.test.ts` `asks for refund.decide`; `apps/admin/src/features/finance/goodwillActions.test.ts` `asks for payment.refund`; `apps/admin/src/app/admin/wallets/page.test.tsx` `draws no correction without wallet.adjust`; `apps/admin/src/features/finance/adjustmentActions.test.ts` `asks for wallet.adjust`

#### Scenario: Finance pages: The voucher page has no xu
- **WHEN** the owner opens `/admin/vouchers`
- **THEN** no xu is shown and `GetXuLiability` is not called
- **VERIFIED BY**: `apps/admin/src/app/admin/vouchers/page.test.tsx` `loads no xu`

#### Scenario: Finance pages: The group form
- **WHEN** the owner ticks `payment.refund`, and then `wallet.adjust`
- **THEN** `payment.view` and then `wallet.view` is ticked along, and the form asks for a confirmation each time
- **VERIFIED BY**: `apps/admin/src/features/staff/PermissionFields.test.tsx` `ticks payment.view along and asks before payment.refund`, `apps/admin/src/features/staff/PermissionFields.test.tsx` `ticks wallet.view along and asks before wallet.adjust`

#### Scenario: Finance pages: The corrections
- **WHEN** a member with `wallet.view` and `wallet.adjust` opens the menu and `/admin/adjustments`
- **THEN** the menu has the wallet, the debts and the corrections in this order, the member starts on the wallet, and the page opens
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `a member with wallet.adjust sees the corrections`
