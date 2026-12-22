## ADDED Requirements

### Requirement: No page of the buyer and seller apps can be framed

The Content-Security-Policy of every page of the buyer and seller apps SHALL contain `frame-ancestors 'none'`, as the admin app already does.

#### Scenario: Framing: Buyer pages forbid framing
- **WHEN** a buyer page is served
- **THEN** its Content-Security-Policy contains `frame-ancestors 'none'`
- **VERIFIED BY**: `team-frontend/next.config.test.ts` `forbids framing on every page`

#### Scenario: Framing: Seller pages forbid framing
- **WHEN** a seller page is served
- **THEN** its Content-Security-Policy contains `frame-ancestors 'none'`
- **VERIFIED BY**: `team-frontend-seller/next.config.test.ts` `forbids framing on every page`
