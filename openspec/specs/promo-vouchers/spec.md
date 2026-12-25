# promo-vouchers Specification

## Purpose
Defines the buyer-facing vouchers hub at /vouchers, where a buyer browses the vouchers available to them.

## Requirements

### Requirement: Browse available vouchers

The system SHALL present a Vouchers Hub at `/vouchers` that lists the vouchers
currently available to a visitor, each with a way to save it.

#### Scenario: Visitor browses available vouchers

- **WHEN** a visitor opens the vouchers page
- **THEN** the Vouchers Hub is displayed with at least one available voucher
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/vouchers/page.test.tsx` `renders the real vouchers filtered by ?type=`; `apps/buyer/src/features/voucher/VouchersView.test.tsx` `shows real figures: code, discount, min spend, expiry, usage, and Dùng ngay`, `has no 'Lưu mã' / 'Đã lưu' control and never touches localStorage`; `contexts/growth/promotion/internal/rpc/voucher_my_test.go` `TestListVouchersHidesOwnedAndOwnerIDs`; `apps/buyer/src/lib/gateway/promotion.contract.test.ts` `listVouchers maps every card field`; `contexts/growth/promotion/internal/rpc/card_contract_test.go` `TestListVouchersReturnsPlatformVoucherFields`
