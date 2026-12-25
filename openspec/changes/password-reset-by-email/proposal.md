## Why

A user who forgets the password is locked out for good. `identity` can create a reset token, but nothing delivers it: the token is returned in the response behind a development switch, and the gateway does not route the call. The change `account-email` gave every account a confirmed address and a way to deliver a mail without a live link in Kafka, an outbox row or a log. This change uses both.

The call also becomes public, so it must not tell a stranger which accounts exist.

## What Changes

- `RequestPasswordReset` answers an empty message at once, before any lookup, for every username. The request waits on an in-process queue; a worker looks the account up and requests a mail for an account with a confirmed address, at most 3 per hour.
- **BREAKING**: `RequestPasswordResetResponse` loses `reset_token` and `expires_at`. The setting `PASSWORD_RESET_EXPOSE_TOKEN` is gone.
- `AccountMailPurpose` gains `RESET_PASSWORD`. `IssueAccountMail` mints the reset token of such a mail, for the address that is confirmed at that moment and with the expiry of the mail (15 minutes).
- `ResetPassword` checks the token before it hashes the new password, so a wrong token costs no hash. A new password over 72 bytes is refused with `INVALID_ARGUMENT`. A successful reset also ends the reset mails that are still on their way, and so does a password change, which also ends the unused reset tokens.
- `notification` gets the Vietnamese text of the reset mail with the link `/reset-password#token=...`.
- The gateway forwards `RequestPasswordReset` and `ResetPassword` as public calls behind the existing rate limit per address.
- The buyer app gets the pages `/forgot-password` and `/reset-password`; both login pages link to the first one.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `auth`: the request, the worker, the token of a reset mail, the order of the checks, the gateway routes.
- `identity-auth-contract`: the empty answer and the new purpose.
- `identity-service-runtime`, `deploy-runtime`: the removed setting.
- `identity-account-deletion`: the write that an erasure refuses is the reset mail.
- `notification-service-runtime`: the text of the reset mail.
- `ui-account`: the two screens.

## Impact

- `contracts`: two response fields removed, one enum value added; `contracts/buf.yaml` gets a narrow `FIELD_NO_DELETE` entry for `identity.proto`. No caller read the fields outside `identity`.
- `identity`: migration 0003 (`password_reset_tokens.mail_id`), one more lifecycle component, one setting less.
- `gateway`: two routes. `notification`: one text. No new topic, event type, scope or call direction.

## Non-goals

- A `forgot username` flow, a reset by email address, and a sign-in after the reset.
- A stronger password rule: the server still accepts 4 characters.
- The 72-byte limit in `Register` and `ChangePassword`, which still answer `INTERNAL`: a follow-up.
- A mail provider. Without the mock sender a reset mail is dead-lettered, like every account mail.

## Non-functional requirements

- The answer does not wait for the database: it is one attempt to put the username on a queue of 1,000.
- A full queue refuses everybody alike with `RESOURCE_EXHAUSTED`.
- The worker retries a database error 8 times over about 13 seconds and then drops the request. At shutdown it has 1.5 seconds for the rest of the queue.
- A crash loses the queued requests. The user asks again, and the screen says so.
- At-least-once delivery may send one mail twice; only the newest link of that mail then works.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| username typed by a stranger | memory of `identity` only | personal, may be an address or a password typed by mistake | find the account | until the worker has handled it |
| `account_mails` with purpose `RESET_PASSWORD` | `identity_db` | personal, no address | the mail and its cap | 24 h after expiry, or erasure |
| `password_reset_tokens.mail_id` | `identity_db` | internal: a random id | one token per mail | as the token: 24 h after expiry, or erasure |
| reset token | mail text only; its SHA-256 hash in `password_reset_tokens` | secret | prove control of the mailbox | 15 min |

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Account list | Information disclosure: the answer or its time tells whether a username exists | The answer is empty and comes before the lookup; the lookup result and its errors never reach the caller |
| Account list | Information disclosure through logs | The logs carry the number of dropped requests only |
| Account | Spoofing: a reset link goes to an address the owner did not confirm | Only the address that is confirmed when the mail is issued gets a link; a pending one never does |
| Reset token | Information disclosure through Kafka, an outbox, a dead-letter topic or a log | The event has only a mail id; the service stores the hash |
| Reset token | Tampering: replay, or a second delivery that revives a used link | One conditional claim; a used token is never replaced; a reset ends the other tokens and the unsent mails |
| Account | Elevation: a thief copied a reset link before the owner secured the mailbox and changed the password | A password change ends every reset token and unsent reset mail of the user |
| Old sessions | Elevation: a thief keeps a session after the reset | The transaction of the reset revokes every session, which also ends unused hand-off codes |
| Owner's mailbox | Abuse: a stranger who knows the username asks for mails | At most 3 per hour and account; no link is replaced by a later request, so the owner is not locked out |
| `identity` CPU | Denial of service: random tokens force a password hash each | The token is looked up first; the gateway limits calls per address |
| `identity` memory | Denial of service: floods of requests | A username has at most 256 bytes and the queue 1,000 entries |

Residual risk: whoever fills the queue stops resets for everybody until the worker has caught up. The rate limit per address makes that costly, and nothing else depends on the queue.

## Rollout and rollback

- Order: contract, `identity` (migration 0003), `notification`, `gateway`, `buyer`, `seller`.
- An older `notification` dead-letters a reset mail, because it has no text for the purpose.
- Rollback: older code ignores the new column. The down migration drops it.
