## ADDED Requirements

### Requirement: The referral page lists the shared links and deletes them

`/account/referral` SHALL have a section "Link đã chia sẻ" with the caller's share links: the kind of target in Vietnamese with a link to it, the short address, the clicks and the date, and a link to the next page. A link that is no invite SHALL offer "Xóa link", which asks in a dialog before the call. An invite SHALL offer no delete. A failed read SHALL show an error text in this section only.

#### Scenario: S27 The links are listed with their clicks
- **WHEN** the caller has a listing link with 4 clicks and an invite link
- **THEN** the system SHALL show both with target, short address and clicks, and "Xóa link" only on the first
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `S27 lists the shared links and offers no delete for an invite`

#### Scenario: S28 A delete is confirmed first
- **WHEN** the caller opens "Xóa link", closes the dialog, opens it again and confirms
- **THEN** the system SHALL call the delete once, with that short code, and show "Đã xóa link."
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `S28 deletes a link only after the dialog is confirmed`

#### Scenario: S29 A refused delete reads in Vietnamese
- **WHEN** the delete is refused as unknown, as an invite, or fails
- **THEN** the system SHALL show a Vietnamese text for each and never a backend text
- **VERIFIED BY**: `apps/buyer/src/features/account/referral/actions.test.ts` `S29 turns a refused delete into a Vietnamese text`

#### Scenario: S30 The links cannot be read
- **WHEN** `ListMyShareLinks` fails, or the caller has no link
- **THEN** the system SHALL show an error text or "Bạn chưa chia sẻ link nào." in the section, and the rest of the page
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `S30 shows the rest of the page when the links cannot be read`
