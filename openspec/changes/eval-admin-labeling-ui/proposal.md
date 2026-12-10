## Why

The LLM eval platform (initiative `llm-eval-platform`) collects human labels on shopping-assistant traces. Contractors
with a `labeler` account need a blind labelling screen, admins need to build batches and create labeler accounts, and
moderators need assistant replies in the moderation screen as an ordinary item (covert label mode). team-frontend-admin
is the only app that can host these screens (ADR-0006); it renders what the gateway returns and holds no blinding logic.

initiative: llm-eval-platform

## What changes

- New labelling screen `/label` for accounts with scope `eval.label` (labeler and admin): one task at a time from
  `LabelingService.NextTask`, showing question, answer, listing cards and grounding context only; pass/fail, critique
  (required on fail) and optional edited answer sent with `LabelingService.SubmitLabel`.
- A `labeler` account (scope `eval.label` only, no `admin`) reaches only `/label` and the exempt routes (`/login`,
  `/change-password`, logout, static assets); every other page, server action and `/api/admin/*` route refuses it. The
  `admin` role carries both `admin` and `eval.admin` (and `eval.label`); admins who use `/label` may see real traces by
  design (they are moderators).
- Admin-only screens: `/admin/eval/batches` (`EvalAdminService.CreateBatch`) and `/admin/eval/labelers`
  (`AccountAdminService.CreateLabeler`, username only, returns a one-time password). Statistics stay in Grafana; no stats page is added.
- Covert mode: the existing moderation screen (`/admin/listings`) shows assistant replies from
  `EvalAdminService.ListReviewItems` as an ordinary item type next to listings, with "Duyệt" (`VERDICT_PASS`) and "Từ chối"
  (`VERDICT_FAIL` with a required "Lý do", at most 2000 code points) through `EvalAdminService.ResolveReviewItem`. Review
  items are requested 20 per page and only the current page's items are merged. No wording about eval, labels, judge, guard or AI quality.
- Login: a `labeler` signs in on the existing login page. When `AuthResult.must_change_password` is true the app shows a
  change-password step before any other page (existing `ChangePassword` RPC; identity enforces its password policy), then lands on `/label`. No terms-acceptance screen (contract signed outside the system).
- Route design: `/label` lives outside `/admin/**` so it has its own guard.
- No change to team-domain, the gateway or the proto; the screens consume the contracts of `eval-contract`,
  `eval-gateway-routes` and `eval-labeler-role`.

## Non-functional requirements

- `/label` first task rendered within 1 s p95 server time on top of `NextTask` (NextTask p95 <= 200 ms per initiative). Non-gating: reported from the e2e run log (`admin_eval_labeling_ui.feature` timing line), no scenario fails on it.
- Submit then next task: at most one `SubmitLabel` and one `NextTask` call per label; double click submits once.
- Text limits are counted in Unicode code points (not UTF-16 units or bytes): critique 2000, edited answer 8000, review reason 2000 (client and server action, matching the proto).
- Task text is rendered as plain text, never HTML.
- Availability follows the admin app; a gateway failure shows a retry state and never a stale task.

## Data classification

| Field | Class | Purpose | Basis | Retention |
|---|---|---|---|---|
| Task question, answer, cards, context | Synthetic text for labelers; redacted buyer text only in moderation review items | Labelling | Legitimate interest, redaction done by team-eval; labelers are always served synthetic-only tasks | Not stored by this app: held in server memory for one render, never in cookies, logs or analytics |
| Critique, edited answer | Free text, may echo trace text | Quality label | Same | Stored by team-eval; retention owned by team-eval; not stored here |
| Labeler username, one-time password | Account identity / credential | Create contractor accounts | Contract (signed outside the system; no consent rows) | Stored by team-identity (password hashed); the one-time password is shown to the admin exactly once and never stored in the browser (no cookie, localStorage, sessionStorage, URL), logged or cached by this app |
| Review item text (assistant reply) | Redacted buyer text | Moderation | Legitimate interest | Not stored here |

No new cookie. Raw user ids and contact data are never logged by this app (workspace rule); task ids may be logged.

## Threat model

- Assets: blindness of labels (judge verdict, source, arm, model, control status), real-trace text, labeler credentials.
- Abuse cases:
  - Labeler probes other pages or APIs for the labelling bias or real data: all non-`/label` routes refuse it.
  - Labeler learns whether a task is a control or synthetic from the UI: the UI renders only question, answer, cards and context (four of the five `BlindTask` fields; `task_id` is kept in the
    form state, never displayed) and shows identical chrome for every task.
  - Task id tampering to read another task: the server answers not found, the UI shows the generic empty/not-found state.
  - Moderator sees eval wording and learns the item is a label: item type is labelled like any other ("Trả lời trợ lý").
  - Created labeler one-time password leaks: shown once, not in URLs, logs, browser storage or revalidated cache; the first login forces a new password.
- Real traces: admins using `/label` may be served real traces by design (moderators); the UI adds no source logic.
- Authz rule: `/label` needs scope `eval.label`; `/admin/**` and `/admin/eval/**` need scope `admin` (the role that carries `eval.admin`); the gateway and
  team-eval stay authoritative, the UI check is a convenience.
