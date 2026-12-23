# frontend-framing-policy Specification

## Purpose
TBD - created by archiving change vietnam-time-and-frontend-guards. Update Purpose after archive.

## Requirements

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

#### Scenario: Framing: A buyer framing source other than none is not configured
- **WHEN** the headers of every route of the buyer app are read
- **THEN** no Content-Security-Policy names a framing source other than `'none'`, and none is without `frame-ancestors`
- **VERIFIED BY**: `team-frontend/next.config.test.ts` `configures no framing source other than none`

#### Scenario: Framing: A seller framing source other than none is not configured
- **WHEN** the headers of every route of the seller app are read
- **THEN** no Content-Security-Policy names a framing source other than `'none'`, and none is without `frame-ancestors`
- **VERIFIED BY**: `team-frontend-seller/next.config.test.ts` `configures no framing source other than none`
