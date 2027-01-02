## ADDED Requirements

### Requirement: The status form of a row opens on demand

Each row of the users page that may change a status SHALL show the button "Đổi trạng thái" and SHALL keep its status form folded until that button is used. The button SHALL tell assistive technology whether the form is open.

#### Scenario: Users UI: The status form of a row starts folded
- **WHEN** an admin opens the users page, then uses "Đổi trạng thái" on one row twice
- **THEN** no form is visible at first, the first use shows the form of that row only, and the second use folds it
- **VERIFIED BY**: `apps/admin/src/features/admin/Users.test.tsx` `folds the status form of each row until it is opened (Users UI: The status form of a row starts folded)`
