## Why

An account has no email address, and no service can send a mail. A user who forgets the password is locked out for good, because nothing can reach the user outside the browser. A password reset by mail needs two things first: one address per account that is known to belong to its owner, and a way to deliver a mail that never leaves a live link in Kafka, an outbox row, a dead-letter topic or a log.

## What Changes

- An account can hold one verified email address. `Register` takes an optional `email`; the buyer sign-up form requires it. `SetMyEmail` sets or changes it and needs the current password. A new address stays pending, and the old one stays in force, until the mailed link is confirmed.
- `ConfirmEmail` (public) claims the link once, within 24 hours. `ResendEmailVerification` sends a new link. Both kinds of request share a cap of one mail per 60 seconds and 3 per hour.
- A password change or reset cancels an unconfirmed address.
- `identity` publishes `AccountMailRequested{mail_id, purpose}`. `notification` consumes it in its own group and calls `AccountMailService.IssueAccountMail` back, which mints the token and reads the address at that moment.
- `notification` gains a `Sender` port. The only adapter is the mock `mail` (`MOCK_DATA=mail`), which writes to the table `mock_mails` for 24 hours. Without it a mail is dead-lettered.
- Erasure and export cover the address. The retention sweeper purges `account_mails` and `password_reset_tokens` 24 hours after they expire.
- The buyer app gets the email field, an email block on `/account/security`, the page `/verify-email`, and drops the URL fragment from every analytics `page_location`.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `auth`: the address, its confirmation, the mail cap, the call-back, the gateway routes.
- `identity-auth-contract`, `q7-referral-welcome-contract`, `identity-user-registered`: the contract and `GetMyAccount`.
- `identity-service-runtime`: the purge of expired mails and reset tokens.
- `identity-account-deletion`, `notification-user-erasure`, `identity-data-export`: the address and the mock mails.
- `notification-service-runtime`: the mail consumer and the mock sender.
- `ui-account`, `referrer-hygiene`: the buyer screens and the analytics rule.

## Impact

- `contracts`: additive only. `identity`: migration 0002, a new scope `identity.mail`. `notification`: migration 0002, a consumer group, a dead-letter topic, two settings. `gateway`: three routes. `buyer`: one form field, one block, one page. `infra`: the topic list, the topic job, compose and GitOps values.
- The call direction `notification` to `identity` already exists (`units.yaml`). `CONTEXT_MAP.md` gains the event.

## Non-goals

- Password reset by mail and its screens (change `password-reset-by-email`).
- A real mail provider. The first real deployment chooses it.
- Sign-in or lookup by email, a uniqueness rule for addresses, screens for admins and labelers, a backfill of existing accounts.
- A notice to the old address when it is replaced.

## Non-functional requirements

- `Register` and `SetMyEmail` do not wait for a mail: the request is one outbox row in the same transaction.
- At-least-once delivery may send one mail twice; only the newest link then works, and the text says so.
- A failing mail path does not delay erasure: each has its own consumer group and dead-letter topic.
- `IssueAccountMail` is bounded to 2 s; the consumer retries for 25 s before it dead-letters.
- A sweep deletes in batches of `SESSION_SWEEP_BATCH_SIZE`.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| `users.email`, `users.pending_email`, `users.email_verified_at` | `identity_db` | personal | reach the owner of the account | until erasure or replacement |
| `account_mails` (id, user id, purpose, token hash, times) | `identity_db` | personal, no address | one-time links and the mail cap | 24 h after expiry, or erasure |
| link token | mail text only; its SHA-256 hash in `account_mails` | secret | prove control of the mailbox | 24 h |
| `mock_mails` | `notification_db`, local and test only | personal, holds a live token | stand-in for a mailbox | 24 h, or erasure |
| `AccountMailRequested` | Kafka, outbox | internal: a random id and a purpose, key = user id | trigger the mail | as the topic |

The legal basis and the privacy text for the address are on the list for the DPO and legal.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Account | Elevation: a stolen session sets the thief's address and later resets the password | `SetMyEmail` needs the current password and checks it again under the user row lock |
| Account | Elevation: somebody who knew the old password sets an address and confirms it after the owner changed the password | A password change or reset clears the pending address and disables its links |
| Account | Spoofing: a typo gives the account to a stranger | Only a confirmed address is stored as the address of the account |
| Link token | Information disclosure through Kafka, an outbox, a dead-letter topic or a log | The event has only a mail id; the token exists in the call-back answer and in the mail; the service stores its hash |
| Link token | Information disclosure through server logs, `Referer` or analytics | The token travels in the URL fragment; analytics drops the fragment |
| Link token | Tampering: replay, or a mail scanner that opens links | One conditional claim; the page confirms only on a button press |
| Call-back | Elevation: another caller asks for a token | Service principal `service-notification` with scope `identity.mail`; no gateway route. Anybody on the internal network who can present that principal gets a live token: the gap that ADR-0010 accepts |
| Stranger's mailbox | Abuse: mail bombs or abusive text | Cap per user; the text contains no user-supplied text |
| Mail headers | Tampering: line breaks in the address | Addresses with control characters or white space are refused |
| Account list | Information disclosure: who uses an address | No uniqueness error and no lookup by address |

Residual risk: an event handled in the same moment as an erasure can leave one `mock_mails` row for at most 24 hours, in a local or test database only.

## Rollout and rollback

- Order: contract, `identity` (migration 0002), topic, `notification` (migration 0002), `gateway`, `buyer`.
- Until a real sender exists, a cluster without the mock dead-letters every mail, and addresses stay pending.
- Rollback: older code ignores the new columns and tables and the new event type. The down migrations drop them.
