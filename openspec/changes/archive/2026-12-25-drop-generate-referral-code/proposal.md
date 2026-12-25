## Why

`GetMyReferral` creates the referral code on the first read, so a signed-in buyer who opens `/account/referral` always has a
code. The page still carries a "Tạo mã giới thiệu" button, a Server Action and a gateway call for a buyer without a code. The
only way to see the button is a failed read of `GetMyReferral`, and then the button hides a failure behind an action that
creates nothing new.

## What Changes

- The button, its Server Action `ensureReferralCodeAction` and the gateway function `createReferralCode` of the buyer app go.
- When the read gives no code, the page keeps the text "Bạn chưa có mã giới thiệu." and the disabled "Chia sẻ link mời" button.

## Capabilities

### Modified Capabilities
- `ui-account`, `frontend-referral-invite`

## Impact

`apps/buyer` only. No contract, data, event or configuration change.

## Non-goals

- The RPC `CreateReferralCode` stays: the e2e flows and the tests of `referral` use it.
- No new error state for a failed read of the referral code.

## Non-functional requirements

- One client component and one Server Action less on the page; no new request and no new dependency.
- A failed read of the code still renders the page, as before.

## Data classification

No new data is collected, stored, logged or sent.

## Threat model

- One Server Action less that a browser can call.
- The page still redirects a guest to the login page, and `referral` still takes the owner of the code from the session.
