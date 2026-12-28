## ADDED Requirements

### Requirement: Documents and accounts have their own pages and rights

The menu SHALL have the area "Xác minh người bán" with "Hồ sơ xác minh" at `/admin/kyc` for `kyc.view`, and "Người dùng" at `/admin/users` for `user.view`. `/admin/cases?tab=kyc` SHALL redirect to `/admin/kyc` with its status and cursor, and `/admin/cases` SHALL no longer have the tab. On `/admin/kyc` the link to a file SHALL be drawn only with `kyc.open_document` and the decision only with `kyc.decide`; on `/admin/users` the actions only with `user.set_status`. Each server action SHALL ask for its permission before a call. A link from another page to a user SHALL be drawn only with `user.view`. The group form SHALL offer the five permissions, tick the view along and ask before a sensitive one.

#### Scenario: Document and account pages: Menu and start
- **WHEN** a member holds `kyc.view` only, and another `user.view` only
- **THEN** each sees one item and starts on it, and is refused on the page of the other
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `a verification member and a user member see their own page`

#### Scenario: Document and account pages: The old tab
- **WHEN** a member with `kyc.view` only opens `/admin/cases?tab=kyc&status=REJECTED`
- **THEN** the member lands on `/admin/kyc?status=REJECTED`
- **VERIFIED BY**: `apps/admin/src/middleware.areas.test.ts` `leads the old document tab to its page`

#### Scenario: Document and account pages: View only
- **WHEN** members with only `kyc.view` and only `user.view` open their pages and call the actions
- **THEN** no file link, decision or status action is drawn, and each action is refused before a call
- **VERIFIED BY**: `apps/admin/src/features/admin/KycQueueView.test.tsx` `draws files and decisions only with their permission`; `apps/admin/src/features/admin/Users.test.tsx` `draws the actions only with user.set_status`; `apps/admin/src/features/admin/kycActions.test.ts` `asks for the permission of each action`; `apps/admin/src/features/admin/userActions.test.ts` `asks for user.set_status`

#### Scenario: Document and account pages: The group form
- **WHEN** the owner ticks `kyc.open_document`
- **THEN** `kyc.view` is ticked along and the form asks for a confirmation
- **VERIFIED BY**: `apps/admin/src/features/staff/PermissionFields.test.tsx` `ticks kyc.view along and asks before kyc.open_document`
