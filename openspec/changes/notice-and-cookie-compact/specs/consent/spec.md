## MODIFIED Requirements

### Requirement: Banner on first visit without layout shift
The frontend SHALL show the consent banner on a visit with no valid `agora_consent` cookie, SHALL render it in a fixed-position layer that does not move page content, and SHALL NOT block first render.

#### Scenario: First visit shows banner and contacts no Google host
- **WHEN** a buyer with no cookie loads the home page with `NEXT_PUBLIC_GTM_ID=GTM-TEST`
- **THEN** the banner is visible, offers three groups (analytics, marketing, personalization) under "Tùy chỉnh", the DOM has 0 `googletagmanager.com` scripts and the browser issues 0 requests to `googletagmanager.com` and `google-analytics.com`
- **VERIFIED BY**: `apps/buyer/src/features/consent/ConsentBanner.test.tsx` `injects no googletagmanager/google-analytics script and no request`, `apps/buyer/src/features/tracking/AnalyticsProvider.test.tsx` `no cookie: mounting adds no script`

#### Scenario: Banner does not shift layout
- **WHEN** the banner mounts on a cold load
- **THEN** the page's Cumulative Layout Shift attributed to the banner is below 0.1

#### Scenario: Returning buyer sees no banner
- **WHEN** a buyer loads a page with a valid `agora_consent` cookie
- **THEN** the banner is not rendered and a footer "Cookie settings" link re-opens it
- **VERIFIED BY**: `apps/buyer/src/features/consent/ConsentBanner.test.tsx` "renders no dialog with a valid cookie"
- **VERIFIED BY**: `apps/buyer/src/features/consent/ConsentBanner.test.tsx` "footer 'Cookie settings' link re-opens the banner"

#### Scenario: Banner is keyboard operable
- **WHEN** the banner opens
- **THEN** every control is reachable by Tab, the container has `role="dialog"` with an accessible name, and Escape does not record a choice
- **VERIFIED BY**: `apps/buyer/src/features/consent/ConsentBanner.test.tsx` "has role=dialog with an accessible name"
- **VERIFIED BY**: `apps/buyer/src/features/consent/ConsentBanner.test.tsx` "every control is reachable by Tab (none has tabindex=-1)"
- **VERIFIED BY**: `apps/buyer/src/features/consent/ConsentBanner.test.tsx` "Escape does not record a choice nor write a cookie"

#### Scenario: The first view is compact
- **WHEN** the banner opens for a visitor with no cookie
- **THEN** it shows one sentence that names "Phân tích", "Tiếp thị" and "Cá nhân hóa", a link to `/chinh-sach-bao-mat`, "Từ chối tất cả", "Chấp nhận tất cả" and "Tùy chỉnh", no group, and it stores nothing
- **VERIFIED BY**: `apps/buyer/src/features/consent/ConsentBanner.test.tsx` `shows refuse, accept and customise, and no group before customise is chosen`

#### Scenario: Opening the groups stores nothing
- **WHEN** a visitor presses "Tùy chỉnh", also twice in a row
- **THEN** nothing is stored, "Tùy chỉnh" says whether the groups are open, the focus moves to the first group, and "Lưu lựa chọn" stands with the groups
- **VERIFIED BY**: `apps/buyer/src/features/consent/ConsentBanner.test.tsx` `stores nothing when customise is double clicked`, `moves the focus to the first group and marks customise as expanded`

#### Scenario: Refuse and accept weigh the same
- **WHEN** the banner is shown
- **THEN** refuse and accept have the same look, and each button is at least 44 px high
- **VERIFIED BY**: `apps/buyer/src/features/consent/ConsentBanner.test.tsx` `gives refuse and accept the same weight and a touch height`

#### Scenario: The banner stands above a bottom bar
- **WHEN** a page has a bottom bar that publishes `--bottom-bar-height`
- **THEN** the banner lies that far above the bottom, on the notice layer, and is never taller than the screen above the bar
- **VERIFIED BY**: `apps/buyer/src/features/consent/ConsentBanner.test.tsx` `stands above a bottom bar, on the notice layer`, `is never taller than the screen above the bottom bar`

## ADDED Requirements

### Requirement: The project notice is one line
The consumer shell SHALL show the project notice as one line with a link of at least 44 px to `/thong-bao-du-an`, and that page SHALL hold the full statement.

#### Scenario: One line with a link
- **WHEN** a page of the consumer shell renders
- **THEN** the notice reads "Đồ án học tập, phi thương mại." with the link "Xem chi tiết", and the shell does not hold the full statement
- **VERIFIED BY**: `apps/buyer/src/features/notice/ProjectNotice.test.tsx` `says what the site is and links to the full text`, `the consumer shell shows the notice and no longer holds the long text`

#### Scenario: The full text is one tap away
- **WHEN** a visitor follows the link
- **THEN** the page shows the whole statement
- **VERIFIED BY**: `apps/buyer/src/features/notice/ProjectNotice.test.tsx` `the notice page holds the whole statement`
