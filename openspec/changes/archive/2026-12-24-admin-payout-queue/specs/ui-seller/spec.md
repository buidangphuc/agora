## MODIFIED Requirements

### Requirement: Wallet, plans, ads and bundles use Server Actions with the shared mutation contract

`/seller/wallet`, `/seller/plans`, `/seller/ads` and `/seller/bundles` SHALL be server pages composed of
`Statistic`, `Card`, `Table`, `Pagination` and `FormItem`-based forms. Payout, subscribe, cancel-subscription,
create-ad-campaign and create-bundle SHALL be Server Actions returning `{ ok: boolean; error?: string; data?: T }`
that call `revalidatePath` for their route; their client buttons SHALL show a pending state, be disabled while
pending and when the action is not applicable (zero balance, current plan, fewer than 2 bundle items), and show a
success or error toast. Payout SHALL require a confirm `Modal` that asks for the bank, the account number and the account name and calls
`RequestPayout`; subscribe and cancel-subscription SHALL require a
confirm `Modal` that states the charge or the period end. Plans SHALL mark the current plan with a `Tag`.

#### Scenario: Payout confirms, pends and toasts

- **WHEN** a seller with a positive balance activates "Rút tiền", enters the bank details and confirms
- **THEN** the confirm button is pending then disabled, a success toast appears and the balance and ledger
  refresh
- **VERIFIED BY**: e2e `frontend/ui_seller_orders_money.feature::Payout confirms, pends and toasts`

#### Scenario: Payout is disabled without balance

- **WHEN** the balance is 0
- **THEN** the payout `Button` is disabled with `aria-disabled="true"` and explains why
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `is disabled with an explanation when the balance is 0`, `apps/seller/src/app/seller/accounts.test.tsx` `disables payout at zero balance`

#### Scenario: Current plan cannot be re-subscribed

- **WHEN** the seller views `/seller/plans`
- **THEN** the current plan shows a "Gói hiện tại" `Tag` and a disabled button, other plans show an enabled
  "Nâng cấp" button above the current tier and an enabled "Hạ gói" button below it
- **VERIFIED BY**: `apps/seller/src/features/seller/SubscribeButton.test.tsx` `current plan cannot be re-subscribed: disabled Gói hiện tại button`, `apps/seller/src/app/seller/plans/page.test.tsx` `treats a missing subscription as FREE`

#### Scenario: Action errors use the error field

- **WHEN** `createBundleAction` returns `{ ok: false, error: "Chọn ít nhất 2 sản phẩm cho combo." }`
- **THEN** the field-level `FormItem` or an `Alert` shows that message and an error toast appears
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerForms.test.tsx` `shows the server error in an Alert and a toast`, `apps/seller/src/features/seller/SellerForms.test.tsx` `shows the field error and an error toast, and sends nothing when fewer than 2 are picked`

#### Scenario: Bundle creation succeeds

- **WHEN** the seller creates a valid bundle
- **THEN** a success toast appears, the form resets and the bundle appears in the list after revalidation

## ADDED Requirements

### Requirement: One payout submission never becomes two payouts

The payout dialog SHALL send one idempotency key per submission and SHALL reuse it when the same submission is sent again. A definite refusal SHALL leave the fields editable as long as every attempt of the submission had an answer. Once an attempt has no definite answer (`UNAVAILABLE`, a timeout, a rate limit, an internal error or a lost connection), the dialog SHALL lock the amount, the bank details and the key until the submission succeeds, also after it is closed and opened again, and SHALL offer only to send the same submission again, because a replay returns the first payout with its first bank details. A definite refusal of such a retry SHALL show its reason and SHALL NOT unlock the dialog, because it says nothing about the first attempt. Loading the page again starts a new submission, with the payout history on the same page. The next submission after a success SHALL use a new key.

#### Scenario: Seller payout: The dialog sends the bank details to RequestPayout
- **WHEN** a seller enters 500000, the bank "VCB", an account number and an account name, and confirms
- **THEN** the action sends the amount, the three bank fields and one key of 1 to 64 characters of `[A-Za-z0-9._:-]` to `RequestPayout`
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `asks for confirmation first, then pends and toasts`, `apps/seller/src/lib/gateway/payment.test.ts` `sends the bank details and the idempotency key`

#### Scenario: Seller payout: Missing or malformed bank details are rejected in the form
- **WHEN** the bank or the account name is empty, or the account number is not 6 to 19 digits
- **THEN** the confirm button is disabled, and the action called with such input returns an error without a gateway call
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `cannot be confirmed without valid bank details`, `apps/seller/src/features/seller/actions.test.ts` `rejects invalid bank details without calling the gateway`

#### Scenario: Seller payout: An attempt without an answer locks the fields
- **WHEN** the call fails with `UNAVAILABLE`, and the seller closes the dialog, opens it again and confirms
- **THEN** the amount and the bank fields are disabled with their first values, and the second call carries the same key and values
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `locks the fields while an attempt has no answer and resends the same submission`

#### Scenario: Seller payout: A refused retry of an unanswered attempt stays locked
- **WHEN** an attempt has no answer, its retry is definitely refused, and the seller closes the dialog, opens it again and confirms
- **THEN** the dialog shows the reason of the refusal, the fields stay disabled with their first values, and every call carries the same key and values
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `keeps the submission locked when the retry of an unanswered attempt is refused`

#### Scenario: Seller payout: A refused attempt can be corrected
- **WHEN** the first call of a submission is refused with `FAILED_PRECONDITION`
- **THEN** the dialog shows the reason and the fields stay editable
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `keeps the fields editable after a refusal`

### Requirement: The wallet shows the payout history

`/seller/wallet` SHALL list the seller's payouts from `ListPayoutHistory`, newest first, with the amount, the bank, the request date and the status in Vietnamese ("Đang chờ", "Đã chuyển tiền", "Bị từ chối"). A rejected payout SHALL show the reason of the admin. A failure to load the history SHALL show an `Alert` and SHALL NOT hide the balance or the ledger.

#### Scenario: Seller payout: The history shows the status and the reject reason
- **WHEN** a seller with a completed payout and a payout rejected with "Sai số tài khoản" opens the wallet
- **THEN** the history shows both rows, the second with "Bị từ chối" and the reason
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/payoutHistory.test.tsx` `lists the payouts with their status and reject reason`

#### Scenario: Seller payout: A failed history leaves the wallet usable
- **WHEN** `ListPayoutHistory` fails
- **THEN** the page shows an error for the history and still shows the balance and the ledger
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/payoutHistory.test.tsx` `a failed payout history leaves the balance and the ledger visible`
