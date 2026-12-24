## ADDED Requirements

### Requirement: The buyer app has no review moderation control

The buyer app SHALL NOT render a control that hides a review and SHALL NOT call `EngagementService.HideReview`, for any viewer, including a session that carries the scope `admin`. Reviews are moderated in the admin app.

#### Scenario: Review moderation: The product page has no hide control for an admin session
- **WHEN** a session with the scope `admin` opens the product page of a listing with 3 reviews
- **THEN** the 3 reviews are listed without a hide control: no button "Ẩn" and no element with `data-testid="hide-review"`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `lists the reviews without a hide control for an admin session`

## REMOVED Requirements

### Requirement: Admins can hide a review with a reason; others cannot see the control

**Reason**: moderation moved to the admin app (`admin-moderation-ui`, "Admins hide a review on /admin/reviews").
**Migration**: an admin opens `/admin/reviews` in the admin app; the RPC, its checks and its audit entry are unchanged.
