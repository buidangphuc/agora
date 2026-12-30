## MODIFIED Requirements

### Requirement: A labeler reaches only the labelling screen

An account with scope `eval.label` and no other permission SHALL see `/label` and nothing else. Any `/admin/**` page,
server action, `/api/admin/**` route or other app route SHALL refuse it, except the exempt routes `/login`, `/change-password`,
logout and static assets (`/_next/**`, favicon), which stay reachable. Refusal is the "Không có quyền" forbidden view or
a 403 JSON error, and SHALL call no gateway RPC. After login such an account SHALL be sent to `/label`, and the shell
for it SHALL contain no navigation link other than the labelling screen and logout. A request with no session SHALL be
redirected to login, and an account without `eval.label` SHALL see the forbidden view on `/label`.

#### Scenario: Labeling UI: A labeler opening an admin page is refused
- **WHEN** a signed-in labeler opens `/admin/listings`, `/admin/users` or `/admin/eval/batches`
- **THEN** the forbidden view is rendered and zero gateway RPCs are called
- **VERIFIED BY**: `apps/admin/src/app/admin/layout.test.tsx` `refuses a labeler on every admin route`

#### Scenario: Labeling UI: A labeler calling an admin API route is denied
- **WHEN** a labeler session requests `GET /api/admin/metrics`
- **THEN** the response status is 403 and no gateway call is made
- **VERIFIED BY**: `apps/admin/src/app/api/admin/scopeGuard.test.ts` `denies a labeler on admin api routes`

#### Scenario: Labeling UI: Exempt routes stay reachable for a labeler
- **WHEN** a signed-in labeler opens `/login`, `/change-password` and `/_next/static/x.js`, and invokes logout
- **THEN** none of them renders the forbidden view or a 403, and no admin gateway RPC is called
- **VERIFIED BY**: `apps/admin/src/app/labelerGuard.test.ts` `leaves exempt routes reachable for a labeler`

#### Scenario: Labeling UI: Login sends a labeler to the labelling screen
- **WHEN** a labeler signs in with a permanent password and no `next` parameter
- **THEN** the browser lands on `/label`
- **VERIFIED BY**: `apps/admin/src/app/label/page.test.tsx` `renders the task for a labeler`

#### Scenario: Labeling UI: A labeler's shell shows only the labelling screen
- **WHEN** a labeler views `/label`
- **THEN** the navigation contains no link to any `/admin` path
- **VERIFIED BY**: `apps/admin/src/components/shell/nav.test.ts` `labeler nav has no admin links`

#### Scenario: Labeling UI: An anonymous visitor is redirected to login
- **WHEN** a request with no session cookie opens `/label`
- **THEN** the page redirects to `/login` with a return URL for `/label` and `NextTask` is called zero times
- **VERIFIED BY**: `apps/admin/src/app/label/page.test.tsx` `redirects an anonymous visitor to login`

#### Scenario: Labeling UI: A buyer account is refused on the labelling screen
- **WHEN** a signed-in account without `eval.label` opens `/label`
- **THEN** the forbidden view is rendered and `NextTask` is called zero times
- **VERIFIED BY**: `apps/admin/src/app/label/page.test.tsx` `refuses an account without eval.label`

#### Scenario: Labeling UI: An admin can label too
- **WHEN** an account with every permission of the catalogue opens `/label`
- **THEN** the same blind task view is rendered and the admin navigation also offers a link to the labelling screen
- **VERIFIED BY**: `apps/admin/src/app/label/page.test.tsx` `renders for an admin`
