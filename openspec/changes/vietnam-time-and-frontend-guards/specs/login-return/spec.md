## ADDED Requirements

### Requirement: The buyer login page accepts next

The buyer `/login` page SHALL read `next` as well as `returnUrl`, prefer `next` when both are present, and pass the value to the form only when `safeReturnUrl` returns it unchanged.

#### Scenario: Buyer login: next is passed to the form
- **WHEN** a visitor opens `/login?next=/account/orders`
- **THEN** the form submits `/account/orders` as `returnUrl`
- **VERIFIED BY**: `team-frontend/src/app/(shop)/login/page.test.tsx` `passes a safe next to the form`

#### Scenario: Buyer login: next wins over returnUrl
- **WHEN** a visitor opens `/login?next=/cart&returnUrl=/chat`
- **THEN** the form submits `/cart`
- **VERIFIED BY**: `team-frontend/src/app/(shop)/login/page.test.tsx` `prefers next over returnUrl`

#### Scenario: Buyer login: an unsafe next is dropped
- **WHEN** a visitor opens `/login` with `next` set to an absolute URL, `//evil` or a slash, a tab and `/evil`
- **THEN** the form submits no `returnUrl`
- **VERIFIED BY**: `team-frontend/src/app/(shop)/login/page.test.tsx` `does not pass an unsafe next to the form`

#### Scenario: Buyer login: An invalid next does not fall back to returnUrl
- **WHEN** a visitor opens `/login?next=https://evil.example&returnUrl=/chat`
- **THEN** the form submits no `returnUrl`
- **VERIFIED BY**: `team-frontend/src/app/(shop)/login/page.test.tsx` `does not fall back to returnUrl when next is unsafe`

### Requirement: The seller login page sends new users to the buyer registration

The seller app has no registration page. The "Đăng ký ngay" link on its login form SHALL open `/register` of the buyer app (`NEXT_PUBLIC_BUYER_APP_URL`), and the form text SHALL address a seller.

#### Scenario: Seller login: The register link opens the buyer app
- **WHEN** a visitor without an account opens the seller `/login` page
- **THEN** "Đăng ký ngay" links to `/register` on the buyer app
- **VERIFIED BY**: `team-frontend-seller/src/features/auth/LoginForm.test.tsx` `sends a visitor without an account to the buyer app's register page`
