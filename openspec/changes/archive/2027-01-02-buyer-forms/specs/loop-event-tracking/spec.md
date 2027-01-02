## MODIFIED Requirements

### Requirement: Favorite, share and follow events fire only after server success

`FavoriteButton` SHALL call `trackEcommerce("add_to_wishlist", { items: [{ itemId: id }] })` only after `addFavoriteAction` resolves, and nothing on removal or failure. `ShareButton` SHALL call `trackEcommerce("share", ...)` with `properties { method: "copy_link", content_type: "listing" }` and the listing as item after each successful link creation and after each later copy click. `FollowSellerButton` SHALL call `trackEcommerce("follow_seller", { properties: { seller_id } })` only when `followSellerAction` returns `ok`, and nothing on unfollow or failure. A guest SHALL NOT produce these events, because the server actions reject unauthenticated callers.

#### Scenario: Loop events: favorite tracked after add succeeds
- **WHEN** a signed-in buyer clicks the heart on listing `L1` and `addFavoriteAction` resolves
- **THEN** `trackEcommerce` is called exactly once with `("add_to_wishlist", { items: [{ itemId: "L1" }] })`
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoriteButton.test.tsx` `tracks add_to_wishlist after success`

#### Scenario: Loop events: favorite failure or removal tracks nothing
- **WHEN** `addFavoriteAction` rejects, so the heart rolls back, or the buyer un-favorites an already favorite listing
- **THEN** `trackEcommerce` is called 0 times and the heart returns to its previous state on failure
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoriteButton.test.tsx` `tracks nothing on failure or removal`

#### Scenario: Loop events: share tracked on create and on every re-copy
Note: creating the link counts as the first copy.
- **WHEN** a buyer clicks "Chia sẻ" and `createShareLinkAction` returns a short code, then clicks "Sao chép liên kết" twice
- **THEN** `trackEcommerce` is called 3 times, each with `("share", { items: [{ itemId: id }], properties: { method: "copy_link", content_type: "listing" } })`
- **VERIFIED BY**: `apps/buyer/src/features/listing/ShareButton.test.tsx` `tracks create and each copy`

#### Scenario: Loop events: failed share link creation tracks nothing
- **WHEN** `createShareLinkAction` returns `ok: false` or `ok: true` without a `shortCode`
- **THEN** `trackEcommerce` is not called and the message in place is shown
- **VERIFIED BY**: `apps/buyer/src/features/listing/ShareButton.test.tsx` `tracks nothing when creation fails`

#### Scenario: Loop events: follow tracked only on follow success
- **WHEN** a buyer follows shop `S1` and `followSellerAction` returns `ok: true`
- **THEN** `trackEcommerce` is called exactly once with `("follow_seller", { properties: { seller_id: "S1" } })`
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FollowSellerButton.test.tsx` `tracks follow_seller on success`

#### Scenario: Loop events: unfollow or failed follow tracks nothing
- **WHEN** the buyer unfollows, or `followSellerAction` returns `ok: false` and the button rolls back
- **THEN** `trackEcommerce` is called 0 times
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FollowSellerButton.test.tsx` `tracks nothing on unfollow or failure`

#### Scenario: Loop events: favoriting emits one favorite event and the add_to_wishlist dataLayer entry
- **WHEN** a signed-in buyer with analytics consent clicks the heart on a seeded listing
- **THEN** within 10 s exactly one TrackingEvent `EVENT_TYPE_FAVORITE` with that listing id is on `analytics.events`, and `window.dataLayer` holds exactly one `add_to_wishlist` entry whose `ecommerce.items[0].item_id` is that listing
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoriteButton.test.tsx` `tracks add_to_wishlist after success`; `packages/web/analytics/src/data-layer.privacy.test.ts` `loop events respect consent`; `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackExistingTypesUnchanged`; `packages/web/analytics/src/wishlist.test.ts` `favoriting with consent pushes one add_to_wishlist entry and sends one favorite beacon`

#### Scenario: Loop events: un-favoriting emits nothing
- **WHEN** a buyer who has just favorited a listing clicks the heart again to remove it
- **THEN** the total count of `EVENT_TYPE_FAVORITE` events for that listing and session on `analytics.events` stays 1 after 10 s
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoriteButton.test.tsx` `tracks nothing on failure or removal: un-favoriting`

#### Scenario: Loop events: sharing emits one share event per copy
- **WHEN** a signed-in buyer clicks "Chia sẻ" on a listing page and then clicks "Sao chép liên kết" once
- **THEN** exactly 2 `EVENT_TYPE_SHARE` events with that listing id and `properties.method = "copy_link"` are on `analytics.events`, and none contains the short code
- **VERIFIED BY**: `apps/buyer/src/features/listing/ShareButton.test.tsx` `tracks create and each copy`

#### Scenario: Loop events: following a shop emits follow_seller and unfollowing emits nothing
- **WHEN** a signed-in buyer opens a shop page, clicks "+ Theo dõi", then clicks "✓ Đang theo dõi"
- **THEN** exactly one `EVENT_TYPE_FOLLOW_SELLER` event with `properties.seller_id` equal to the shop is on `analytics.events` after 10 s
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FollowSellerButton.test.tsx` `tracks follow_seller on success`

#### Scenario: Loop events: a guest cannot produce loop events
- **WHEN** a guest opens a listing page and clicks the heart, or opens a shop page and clicks "+ Theo dõi", and the gateway answers `Unauthenticated`
- **THEN** zero `EVENT_TYPE_FAVORITE` and zero `EVENT_TYPE_FOLLOW_SELLER` events are on `analytics.events` for that session
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoriteButton.test.tsx` `tracks nothing on failure or removal: add rejects and the heart rolls back`

### Requirement: Referral, check-in and alert events fire only after server success

`RedeemReferralForm` SHALL call `trackEcommerce("referral_redeem")` with no properties only when `redeemReferralAction` returns `ok`; the code SHALL NOT appear in any tracking argument. `LoyaltyWidget` SHALL call `trackEcommerce("daily_check_in", ...)` only when `checkInAction` returns `ok` with a result, with `properties.streak = String(streak)` when `streak` is a positive integer and no `streak` otherwise. `AlertToggle` SHALL call `trackEcommerce("alert_subscribe", { items: [{ itemId: listingId }], properties: { alert_type } })` with `alert_type` `price_drop` or `back_in_stock` only when `subscribeAlertAction` returns `ok`, and nothing on unsubscribe or failure. A guest SHALL NOT produce these events.

#### Scenario: Loop events: referral redeem tracked without the code
- **WHEN** a buyer submits code `ABC123` and `redeemReferralAction` returns `ok`
- **THEN** `trackEcommerce` is called exactly once with the single argument `"referral_redeem"` and no argument contains `ABC123`
- **VERIFIED BY**: `apps/buyer/src/features/account/referral/RedeemReferralForm.test.tsx` `tracks referral_redeem without the code`

#### Scenario: Loop events: rejected referral code tracks nothing
- **WHEN** `redeemReferralAction` returns `ok: false`, or the code is empty and the button is disabled
- **THEN** `trackEcommerce` is called 0 times and the error is shown
- **VERIFIED BY**: `apps/buyer/src/features/account/referral/RedeemReferralForm.test.tsx` `tracks nothing on a rejected code`

#### Scenario: Loop events: check-in tracked with the streak
- **WHEN** `checkInAction` returns `ok` with `streak` 3
- **THEN** `trackEcommerce` is called exactly once with `("daily_check_in", { properties: { streak: "3" } })`
- **VERIFIED BY**: `apps/buyer/src/features/engagement/LoyaltyWidget.test.tsx` `tracks daily_check_in with streak`

#### Scenario: Loop events: check-in without a streak omits the property
- **WHEN** `checkInAction` returns `ok` with `streak` 0
- **THEN** `trackEcommerce` is called exactly once with `("daily_check_in", {})`, so no `streak` key is present
- **VERIFIED BY**: `apps/buyer/src/features/engagement/LoyaltyWidget.test.tsx` `omits streak when absent`

#### Scenario: Loop events: failed or repeated check-in tracks nothing
- **WHEN** `checkInAction` returns `ok: false` (for example already checked in today)
- **THEN** `trackEcommerce` is not called and the message in place is shown
- **VERIFIED BY**: `apps/buyer/src/features/engagement/LoyaltyWidget.test.tsx` `tracks nothing on failure`

#### Scenario: Loop events: alert subscribe tracked with its type
- **WHEN** a signed-in buyer turns on "Giảm giá" for listing `L1` and `subscribeAlertAction` returns `ok`
- **THEN** `trackEcommerce` is called exactly once with `("alert_subscribe", { items: [{ itemId: "L1" }], properties: { alert_type: "price_drop" } })`
- **VERIFIED BY**: `apps/buyer/src/components/alerts/AlertToggle.test.tsx` `tracks alert_subscribe with the type`

#### Scenario: Loop events: unsubscribe, failure and guest tracking is empty
- **WHEN** the buyer turns an alert off, or `subscribeAlertAction` returns `ok: false`, or a guest clicks the toggle
- **THEN** `trackEcommerce` is called 0 times
- **VERIFIED BY**: `apps/buyer/src/components/alerts/AlertToggle.test.tsx` `tracks nothing off failure or guest`

#### Scenario: Loop events: redeeming a referral code emits referral_redeem without the code
- **WHEN** a buyer submits another user's valid referral code on `/account/referral`
- **THEN** exactly one `EVENT_TYPE_REFERRAL_REDEEM` event is on `analytics.events` after 10 s and the serialized event does not contain the code string
- **VERIFIED BY**: `apps/buyer/src/features/account/referral/RedeemReferralForm.test.tsx` `tracks referral_redeem without the code`

#### Scenario: Loop events: an invalid referral code emits nothing
- **WHEN** a buyer submits a code that does not exist
- **THEN** the error is shown and zero `EVENT_TYPE_REFERRAL_REDEEM` events are on `analytics.events` after 10 s
- **VERIFIED BY**: `apps/buyer/src/features/account/referral/RedeemReferralForm.test.tsx` `tracks nothing on a rejected code: ok false`, `apps/buyer/src/features/account/referral/actions.test.ts` `redeemReferralAction`

#### Scenario: Loop events: daily check-in emits daily_check_in with the streak
- **WHEN** a buyer who has not checked in today clicks "Điểm danh"
- **THEN** exactly one `EVENT_TYPE_DAILY_CHECK_IN` event is on `analytics.events` after 10 s, with `properties.streak` equal to the streak shown on the widget
- **VERIFIED BY**: `apps/buyer/src/features/engagement/LoyaltyWidget.test.tsx` `tracks daily_check_in with streak`

#### Scenario: Loop events: subscribing to an alert emits alert_subscribe and unsubscribing emits nothing
- **WHEN** a signed-in buyer turns on "Giảm giá" on a listing page, then turns it off
- **THEN** exactly one `EVENT_TYPE_ALERT_SUBSCRIBE` event with `properties.alert_type = "price_drop"` and that listing id is on `analytics.events` after 10 s
- **VERIFIED BY**: `apps/buyer/src/components/alerts/AlertToggle.test.tsx` `tracks alert_subscribe with the type`
