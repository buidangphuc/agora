## ADDED Requirements

### Requirement: The payout queue shows a banned seller and asks for the release

A row whose seller is banned SHALL show the badge "Người bán bị khoá". "Hoàn tất" SHALL open a dialog that says that the account is banned and whose button is "Giải ngân cho người bị khoá"; only this button SHALL send `release_banned`. When the server answers `SELLER_BANNED` for another row, the page SHALL say that the seller was banned in the meantime and reload the list.

#### Scenario: Payout queue: The money of a banned seller
- **WHEN** a seller with a payout request is banned, and the owner completes it on the page
- **THEN** the row has the badge, the dialog asks for the release, and afterwards the payout is completed and the audit log has the release
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/payout_queue.feature` `Payout queue: The money of a banned seller`

#### Scenario: Payout queue: The release is sent only from its dialog
- **WHEN** a row without and a row with the ban are completed
- **THEN** only the second call holds `release_banned`
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `sends the release only for a banned seller`
