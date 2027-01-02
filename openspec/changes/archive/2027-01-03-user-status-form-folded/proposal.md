# The status form of a user row starts folded

## Why

Finding `admin-1` of `plans/ui-system/findings.json`: the form that changes the status of an account is drawn open on every row. One row takes about a third of the screen, and a list of 20 users cannot be scanned.

## What Changes

- Each row shows one button, "Đổi trạng thái". It opens and folds the form of its own row.
- The form folds again after a change was accepted. A refused change keeps the form open with its input.

## Impact

- Specs: `admin-user-enforcement-ui`.
- Code: `apps/admin/src/features/admin/UserStatusForm.tsx`, the page object `e2e/src/pages/admin_users_page.py`.
- Data classification: none. No field, call or log changes.
