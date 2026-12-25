## REMOVED Requirements

### Requirement: Referral page uses Statistic, Descriptions and Timeline

**Reason**: Its scenario "Generating a code" goes: `referral` creates the code on the first read, so no buyer needs the button.
**Migration**: The requirement "Referral page shows the code, the totals, a redeem form and the rewards" keeps the rest.

## ADDED Requirements

### Requirement: Referral page shows the code, the totals, a redeem form and the rewards

`/account/referral` SHALL show the referral code (brand-coloured, with a copy `Button`), `Statistic`s for
invited count and total rewards (`PriceTag`/price role), a redeem `FormItem` form, and the rewards ledger as a
`Timeline` with an `Empty` state. The page SHALL offer no control that creates a code, because `referral` creates it on the
first read. Redeem SHALL be a Server Action with pending state and toasts and SHALL revalidate `/account/referral`.

#### Scenario: No code to show

- **WHEN** the read of the referral code returns no code
- **THEN** the page shows "Bạn chưa có mã giới thiệu." and no button "Tạo mã giới thiệu"
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `without a code shows the text and no button that creates one`

#### Scenario: Redeeming an invalid code

- **WHEN** a buyer redeems a code the server rejects
- **THEN** an error toast is shown and the redeem `FormItem` displays the server message as help with
  `aria-invalid="true"`
- **VERIFIED BY**: `apps/buyer/src/features/account/referral/RedeemReferralForm.test.tsx` `S23 shows the refusal in the error toast and under the field`

#### Scenario: No rewards yet

- **WHEN** the rewards list is empty
- **THEN** the `Timeline` area renders `Empty` "Chưa có phần thưởng nào."
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `S19 shows Empty when there are no rewards`
