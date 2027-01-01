## Why

Staff end a payout with one click, "Hoàn tất". No page asks for the bank reference, none can record a transfer that failed, and a payout that is approved and not yet paid has no place. Finance cannot correct a wallet, sees no list of sellers in debt, and finds no figures for a cash order.
This is the admin app of step M8 "Seller's money" of `plans/money-flows/plan.md`. The contract, the words and the rules of the services are in `seller-money-contract`.

initiative: money-flows

## What Changes

- `/admin/payouts` gets the tabs "Chờ duyệt", "Cần chuyển tiền", "Đã chuyển tiền", "Không thành công", "Đã từ chối" and "Tiền trả về không có chủ". Each state offers only its own steps: approve or reject, record the transfer with its bank reference or its failure, record that the bank returned the money.
- Before a transfer the page warns when the seller is banned or his wallet is below zero. A transfer that meets a payout whose money is already back keeps its dialog and its reference.
- A rejection and a failure take a reason from a list. The typed reason goes.
- Staff find the payouts of one bank reference through a form that posts.
- The page `/admin/debts` "Nợ của người bán" for `wallet.view`: oldest first, with cause, peak and age. With `wallet.adjust` staff record a repayment or write a debt off.
- The page `/admin/adjustments` "Điều chỉnh ví" for `wallet.adjust`. The form opens from a wallet or from one of its lines, keeps its key until the correction succeeded, and repeats an unanswered try without booking twice. Staff can name further items of the nightly comparison that the correction repairs; the page lists what is settled.
- `/admin/wallets` shows a debt with its cause.
- `/admin/payments` shows the statement of the order instead of the settlement, for `payment.view`, also for a cash order and when no payment is found. It is of one seller and names the others who have entries of the order.
- The texts of the twelve new refusals, and one for the own payout.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `admin-payout-queue-ui`: the five states, the reasons, the search and the money without an owner.
- `admin-finance-lookup-ui`: the statement, the debt in the wallet, the pages of debts and corrections.
- `checkout-xu-ui`: the payouts with their income from xu can be approved, not completed.
- `admin-area-navigation`: two more pages and one more permission in "Tài chính".

## Impact

Only `apps/admin/**`. No service, no proto, no shared word.

| File | Also changed by |
|---|---|
| `src/domain/areas.ts`, `areas.test.ts`, `src/components/shell/AdminShell.test.tsx` | M7 (work page for `dispute.view`); two lines of M8 in the block "Tài chính" |
| `src/features/admin/refusals.contract.test.ts` | M7 (title and rows of `order`); M8 adds the sender for `ADJUSTMENT_*` |
| `README.md`, `FEATURES.yaml` | M6 and M7, each in rows of their own |
| `src/features/orders/OrderDetailView.tsx`, `src/features/undos/**`, `src/features/dispute/**` | M6 and M7 only. M8 imports from `features/undos` and edits nothing there |

## Non-goals

- A page with the open items of the nightly comparison, and a second person for a correction (D6).
- A way to pay out or book the money without an owner (owner question Q2 of the contract).
- A search by seller or payout id, counts on the tabs, a filter of debts.
- The cash hold of M7 in the admin wallet.
- The e2e scenarios, and the text of `PAYOUT_NOT_PENDING`, which goes with the removals (`seller-money-e2e-and-removals`).

## Non-functional requirements

- A page of payouts, debts or corrections makes one call; the wallet and the payment page make at most two reads for their figures, side by side.
- Each call ends after 5 s. A failed read never shows a zero, an empty list or "no debt".
- Every new view and every dialog passes the axe check in its normal, failed and open state, and has no horizontal scroll of the page at 375 px.
- No page adds or subtracts amounts of the server or compares two of them. It may turn the sign of one amount to write it, and ask whether one is below or above 0.

## Data classification

personal data: seller id, account name and account number of a payout, as today. Name and number of an erased seller no longer arrive. The full number stands on the screen in two dialogs only. New on the screen: the bank reference for `payout.view`, and the note and the bank reference of a correction for `wallet.adjust`. None of them enters an address, a log or a toast.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Seller's wallet | Tampering: a repeat after a lost answer books a correction twice | One key from opening to success; after a lost answer the fields are locked, so the repeat is the same call |
| Seller's wallet | Elevation of privilege: a member with `wallet.view` posts the form by hand | The server action asks for `wallet.adjust` before a call; the edge and `payment` ask again |
| Agora's money | Tampering: two members each transfer the same payout | The second reference is refused, and the dialog stays open and says to check for a double transfer |
| Agora's money | Tampering: staff transfer an approved payout whose money was refunded to the buyer since | The row shows the balance and "Ví đang âm", and the dialog names the way to stop |
| Agora's money | Tampering: a transfer is made for a payout that a colleague recorded as not sent, and the seller is paid twice | The dialog stays open with the reference and says to take the amount out of the wallet |
| Seller's wallet | Repudiation: a correction closes a fault that nobody repaired | Only named items are settled; the confirmation and the result list them |
| Bank details | Information disclosure: a pasted sentence or account reaches the audit, which is never erased | References, batches and subjects take only the characters of the contract, in the form and in the action |
| Agora's money | Spoofing: a step of an old page acts on a payout that moved on | `payment` refuses it, the page says so and reads the list again |
| Bank details | Information disclosure: a reference or an account in the address, the history of the browser or a log of a proxy | The search is a form that posts, also before the scripts have loaded; filters hold a status and a cursor; `referrer` is `no-referrer` |

## Rollout and rollback

Built beside the other lanes of the step against `seller-money-contract`. Released together with `payment` and `gateway`: an older page cannot finish a payout on the new service. Merged after `seller-money-contract` and before `payout-states` and `wallet-corrections`, because their new rows in `refusal-reasons.json` need the texts of this change. A fault is fixed forward.
