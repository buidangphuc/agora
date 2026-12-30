## Context

`users.username` is the login and the public name. `users` has no phone number: the backlog says that it exists and is required, but only `user_addresses` has one, for the parcel. `users.email` is set only when it is confirmed, `pending_email` before that. The sign-up form already asks for an address.

## Decisions

### Identifier

- **One field, told apart by the at sign.** `Login`, `RequestPasswordReset` and `CreateLabeler` take `identifier`. Two fields would move the choice to every client.
- **Phone: E.164, Vietnamese mobile numbers.** Spaces, dots, hyphens and parentheses are dropped, `0`, `84` and `0084` become `+84`, then `^\+84[35789]\d{8}$` decides. A foreign number would need a library and a country picker, and nobody asked for one.
- **Phone is required at sign-up and unique.** It is not confirmed: no SMS provider exists. A login by an unconfirmed number is accepted, because the alternative is that a new user cannot log in before opening a mail.
- **Email: unique without case, only when confirmed.** The stored text keeps its case for the delivery. A unique index on `lower(email)` decides a race of two confirmations. A second account may ask for an address that is taken: refusing at that moment would tell a stranger that it exists. The refusal comes when the link is opened, which proves control of the mailbox.
- **The username is dropped, not kept in a hidden column.** Nothing is in production, and a column that no screen shows would still be a second identity to erase and export.

### Accounts without a phone number

The seed admin has an address, stored as confirmed. A labeler gets a phone number or an address from the admin, who vouches for it, so the address is stored as confirmed too. Both may lack a phone number, so the column is nullable and `Register` enforces it.

### Names

- `display_name` is optional and not unique. Everything that showed the username to other people shows it or a neutral label.
- The owner sees `account_label` on the hand-off page: the display name or the masked login. It never reaches other users.
- The admin list shows the display name and a masked login. An admin who searches by a number already has it; showing all of them would hand out a phone book.
- The `name` claim is the display name and may be empty. A changed name reaches the token at the next refresh.

### Back-off

- Keyed by the submitted identifier, after the same normalisation as the lookup, hashed with HMAC. A key on the user row would show which accounts exist. An account with a number and an address has two counters, so ten tries instead of five before the first block.
- `INSERT ... ON CONFLICT DO UPDATE` counts and computes `blocked_until` in one statement.
- A known caller address skips the block. `x-client-ip` can only skip a delay, never give access.
- The table is part of the user repository, so there is no way to start the service without it.

### Sweep

The lift reuses `LiftExpiredSuspension`, whose conditional update already decides the race with a login or a ban. The sweeper lists due users in batches by `(status_until, id)`, so one that fails does not come back in the same run.

### One change instead of two

The plan names two changes for T3 and one for K19. They modify the same requirements of `auth`, and `validate` cannot archive two open changes over one requirement without a manual merge. The commits stay separate.

## Risks

- Sign-up tells whether a phone number is registered. A number says more than a username did. Closing this needs a confirmation by SMS.
- Every e2e scenario registers an account. `unique_username()` keeps its name and returns a unique phone number, so scenarios written on other branches still work after a merge.
