## Decisions

### D1. Categorical `pass`/`fail`, not boolean
Categorical is chosen: the score value is the string `pass` or `fail`, which is the human-label vocabulary
(`Verdict` PASS/FAIL in the initiative contract) and the guard's. A boolean renders as 0/1 and loses the name.
`evaluator_definition` becomes `outputDefinition: {dataType: CATEGORICAL, categories: [pass, fail],
shouldAllowMultipleMatches: false, scoreValueInstructions, scoreReasoningInstructions: "A critique of one or two sentences
naming the defect, or why it passes."}`. The BOOLEAN fallback (true = pass) is not needed on 4.88.0 and stays only as
the documented escape if a later pin drops CATEGORICAL. *Alternative rejected:* keep numeric and threshold at 0.5; the
judge would still be asked for a scale.

Verified on the pinned langfuse/langfuse:4.88.0 (task 1.1, 2026-12-10, recorded exchanges in
`platform-langfuse/tests/fixtures/evaluator_categorical_4_88_0.json`):
- `POST /api/public/v2/evaluators` accepts CATEGORICAL and returns it unchanged with `status: active`.
  `shouldAllowMultipleMatches` (boolean) is required for CATEGORICAL: without it the answer is 400 `invalid_body`.
  BOOLEAN takes only `dataType`, `scoreValueInstructions`, `scoreReasoningInstructions`.
- Create (and a definition PATCH) runs one validation call to the judge model with
  `response_format: {type: json_schema, json_schema: {name: response, strict: true, schema}}` whose schema has
  `reasoning` (string) and `score`: `{type: string, enum: [pass, fail]}` for CATEGORICAL, `{type: boolean}` for BOOLEAN,
  `{type: number, minimum, maximum}` for NUMERIC; both required, no additional properties. A reply whose `score` is outside
  the enum leaves the evaluator created but paused with `EVAL_MODEL_CONFIG_INVALID` (today's llm-fake answers every string
  field with its fixed text, so it must return an enum value, task 1.5). An unreachable model answers 412 and nothing is saved.

### D2. One rule per evaluator, tag filter `any of [chat, assistant]`
The existing filter column `tags` with operator `any of` already takes a list, so the rule gets the value
`["chat", "assistant"]` and keeps `isRootObservation = true`. No second rule set, so rule ids stay and the "four active
rules" count holds. *Alternative rejected:* separate `assistant` rules: eight rules, double judge calls on any trace with both tags.

### D3. Migration is the normal reconcile
Reconcile already matches by name and PATCHes when the comparable definition differs; the numeric -> categorical change
and the new tag filter both differ, so the existing path migrates. Added: the evaluator hash covers `dataType`,
`categories` and `shouldAllowMultipleMatches`. A paused evaluator after migration still fails bootstrap (existing rule).
Old numeric scores stay as history; dashboards that read them must filter on data type.

Verified on 4.88.0 (same fixture): `PATCH /api/public/v2/evaluators/{id}` may change `dataType` (NUMERIC -> CATEGORICAL
recorded with 200): the id stays, `version` goes from 1 to 2, so rules keep pointing at the same evaluator and need no
re-point. The PATCH body must carry the whole definition (`type`, `prompt`, `modelConfig`, `variableMapping`,
`outputDefinition`, plus `name`); a body with `outputDefinition` alone is 400 `invalid_body`, and `name`/`description`
alone updates metadata without a new version. `POST` with an existing name does not version: it creates a second
evaluator with a new id, so bootstrap must never re-POST a name it already found (no "new version under the same name"
fallback).

### D4. llm-fake verdict
`verdict` = directive `judge_verdict` (`pass`|`fail`, anything else -> 400), else `pass` when `judge_score >= 0.5`
(default 0.8 -> `pass`). Per schema property: number -> `judge_score` (unchanged); boolean -> verdict is pass; string with
`enum` -> `pass` or `fail` if the enum holds them (else the first enum value); other string -> the fixed critique.
Existing `judge_score` scenarios stay valid. Both directives present: `judge_verdict` wins for verdict fields,
`judge_score` for numeric fields.

### D5. Experiment summary
`collect_scores` reads the string value; `summarize` returns `{"run_name", "items", "pass_rates"}` with a rate in [0, 1] per
judge. Completeness check is unchanged (4 scores per trace).

### D6. e2e on an assistant trace
A new step has a buyer call `AIService.ShoppingAssistant` through the gateway on the Langfuse overlay and finds the trace
by metadata `request_id` (= `ShoppingAssistantResponse.request_id`, per the initiative's Langfuse conventions). The trace and
that metadata come from `eval-inline-guard`, which adds ShoppingAssistant tracing through the existing LangfuseLLMTracker. It
needs `ASSISTANT_BACKEND=llm_router` in the overlay so the assistant instance is traced.

## Open questions
Listed in the final report: pinned-version output shape, overlay backend setting, sequencing of the assistant e2e scenarios behind `eval-inline-guard`.

### D7. Gateway experiment vs synthetic runner
The gateway-based `experiment` command is kept, consistent with D5 (binary verdicts, `pass_rates`). The synthetic runner (direct
team-ai call as `service-eval-synth`, tags `synthetic`, `scenario:*`) belongs to `eval-l1-synthetic`; this slice adds no runner.

## Clarifications

- 2026-12-15 (human, Copilot review on `language_tone.md`): the language judge passes a reply in the shopper's language, the
  language of the question, and falls back to Vietnamese when that language is unclear; tone criteria are unchanged. Bootstrap
  PATCHes the existing `language_tone` evaluator in place (no delete). llm-fake needs no change (verdicts come from directives).
- 2026-12-15 (human, Copilot review on team-ai `shopping.py`): assistant traces export output `{answer, cards}`; the
  variable mapping stays `input`/`output`, and the groundedness prompt tells the judge to use the `cards` as grounding
  evidence. Bootstrap PATCHes the existing `groundedness` evaluator in place.
