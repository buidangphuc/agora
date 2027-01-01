## Context

`order` builds its SQL next to the constants in `internal/store`. The shared sets of states are in `internal/store/sql_codes.go`.

## Decisions

- A value in SQL text is a query parameter by default.
- The text is built from the constant with `fmt.Sprintf` in two cases only: a partial index or an `ON CONFLICT ... WHERE` needs the literal, or one statement compares the new status with several states (`moveOrderSQL`, `moveReturnSQL`).
- The guard does not report a built text, so the exception needs no allow entry. The first case is held by the plan tests.
