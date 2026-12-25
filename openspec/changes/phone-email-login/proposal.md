## Why

A buyer logs in with a username. "Phuc" and "phuc" are two accounts, a look-alike name can be registered, and the same text is the public name on notifications. Password guessing against one account is only limited per caller address. An expired suspension ends only when the user logs in, so the listings of a seller who does not log in stay hidden. Reviews and chat show "User " and six characters of a user id.

This change covers K19 (login by phone number or email address) and T3 (login back-off, automatic lift of suspensions, display name). Both change the same login, so they share one design and one change.

## What Changes

- **BREAKING**: the username is gone, from the database, the contract, the tokens and the screens. `Register` takes a phone number, `Login` and `RequestPasswordReset` take one identifier: a phone number or a confirmed email address.
- A phone number has one stored spelling (E.164, `+84`) and one account. A confirmed email address has one account, compared without case.
- Five failed logins of one identifier start a back-off of 1 to 30 seconds. A known caller address and a password reset are the ways out.
- The session sweeper lifts expired suspensions, so nobody has to log in for it.
- A user has an optional display name. It is what other people see on reviews, in chat and in notifications; without one they see a neutral label.
- Admins and labelers log in the same way. The seed admin has an address (`SEED_ADMIN_EMAIL`), and an admin creates a labeler with a phone number or an address.
- The admin user list finds a user by id, phone number, address or display name, and shows a masked login.
- `Register` and `ChangePassword` refuse a password over 72 bytes with `INVALID_ARGUMENT` instead of `INTERNAL`.

## Capabilities

### New Capabilities
- `user-display-name`: the optional name, who may set it and where it is shown.

### Modified Capabilities
- `auth`, `login-enforcement`, `user-enforcement`: the identifier, the back-off, the sweep, the user list.
- `sso-handoff`, `frontend-sso-handoff`: the confirmation page shows an account label.
- `identity-labeler`, `identity-labeler-role`, `admin-eval-labeling-ui`, `edge-route-policy`: labelers are created with a phone number or an address.
- `admin-bootstrap`, `identity-service-runtime`: the address of the seed admin, the error of a taken number.
- `identity-account-deletion`, `identity-user-registered`, `q7-referral-welcome-contract`, `trust-contract`: fields.
- `ui-account`, `login-enforcement-ui`, `admin-user-enforcement-ui`, `frontend-referral-invite`: the screens.

## Impact

- `contracts/platform/identity/v1`: seven messages change; the field numbers and the names of `username` are reserved. One new RPC, `UpdateMyProfile`.
- `identity`: migrations 0004 and 0005. Accounts made before this change have no login: reset the volume of the database and seed again.
- `gateway`: one route. `engagement` and `chat`: a new call to `identity` (`identity.read`), so new settings, network policy entries and lines in the context map.
- The three apps, `tools/seed` and the e2e helpers.

## Non-goals

- A message that confirms the phone number (no SMS provider exists), a change of the phone number, and login with a one-time code.
- Phone numbers outside Vietnam.
- A stronger password rule.
- New names on reviews and messages that are already stored: the name is copied when the text is written, as today.

## Non-functional requirements

- The back-off costs one read before the password comparison and one write after it. A database error fails the login, as the lookup does.
- The name lookup of a review or a message waits at most 300 ms and never fails the write.
- A lift can be up to one sweep interval (1 hour) late.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| `users.phone` | `identity_db`; `GetMyAccount` and the export of the owner | personal | login | until erasure |
| `users.email` as a login | `identity_db` | personal | login, password reset | until erasure |
| masked login | the admin user list, the hand-off page of the owner | personal, three digits or one letter and the domain | tell accounts apart | not stored |
| `users.display_name` | `identity_db`; copied to reviews and messages | personal, public by the choice of the user | name shown to others | until erasure; the copies are rewritten by the erasure of `engagement` and `chat` |
| `login_throttle` | `identity_db`: an HMAC of the identifier, a count and two times | pseudonymous | slow down guessing | 24 h after the last failure |
| identifier typed at login | memory of `identity` only | personal, may be a password typed by mistake | find the account | the call |

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Account | Spoofing: guessing the password from many addresses | Back-off per identifier on top of the rate limit per address |
| Account | Denial of service: a stranger keeps an owner blocked | At most 30 s per block and no lock; an address with an earlier login skips it; a password reset ends it |
| Account list | Information disclosure through `Login` | One error, one dummy comparison and one sequence of answers for known and unknown identifiers; the counter is keyed by the identifier, not by the account |
| Account list | Information disclosure through sign-up | Accepted: `PHONE_TAKEN` tells that a number is registered. The rate limit per address applies |
| Account | Spoofing: logging in with an address that somebody else typed | An address logs in only after its mailed link was opened |
| Address | Tampering: two accounts confirm one address | A unique index on the address in lower case |
| `login_throttle` | Information disclosure: the table tells which numbers were tried | The key is an HMAC under a key derived from a secret |
| Phone number | Information disclosure to other users | No response to another user carries it; admins see three digits |
| Phone number | Spoofing: registering the number of somebody else | Residual risk: without an SMS provider the number is not confirmed. The owner then cannot register it and has to contact support |

Residual risk: whoever retries without a pause keeps an owner on a new address waiting, because each failure starts another block.

## Rollout and rollback

- Order: contract, `identity` (migrations 0004 and 0005), `gateway`, the apps, then `engagement` and `chat`. All in one deployment: an older app sends a field that no longer exists.
- Nothing is in production. Reset the local volumes, or keep them and lose the old accounts.
- Rollback: the down migration brings `username` back filled with the user id.
