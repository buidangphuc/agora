## Why

The A/B dashboard shows a p95 latency and a token cost of 0 for every arm. ai never writes the two figures, eval cannot read
them in the form Langfuse returns, and the daily table turns a missing value into 0.

Langfuse also receives text as it is. The callers mask what they send to the model, but not every trace goes through them, and
the reply of the model and the error text of a provider are not masked at all.

The recommendations spec promises a p99 of 15 ms that nobody measures.

## What Changes

- ai writes `latency_ms` for every assistant reply, and `token_cost` when both token prices are set and the provider reported
  the usage. Two new optional settings hold the prices.
- eval reads a figure that arrives as text. A missing figure stays NULL in `eval_ab_daily`, and the panels show "No data".
- One mask covers every trace that ai sends to Langfuse. A mask error drops the content.
- Shutdown waits for the deferred trace exports, then flushes, after the gRPC server has stopped.
- The dataset experiment reads BOOLEAN scores, so it no longer waits for its timeout.
- modelserve observes the latency of rerank and generation requests, errors included.
- The recommendations spec and ADR-0012 no longer name a latency that nobody measures. The timeout and the fallback stay.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `ai-assistant-guard`: the figures of the assistant trace.
- `llm-inference-resilience`: traces are masked; the flush at shutdown.
- `eval-snapshot`, `eval-covert`, `eval-dashboards`: figures as text, NULL for a missing one, no point in the panel.
- `llm-judge-evaluation`: BOOLEAN scores.
- `model-serving`: latency of every proxied endpoint.
- `recommendations`: no latency percentile.

## Impact

- `ai`, `eval` (migration 0002), `langfuse-setup`, `modelserve`, the `ab-arms` dashboard, ADR-0012.
- One JSON sample of the trace metadata is shared by a test of ai and a test of eval.

## Non-goals

The cost of judge calls. A price per model: the two prices belong to `CHAT_MODEL`, so a reply of another
model target or of a fallback model has no cost. A trace id shared with the gateway. A new timeout default
for recommendations.

## Non-functional requirements

- Two clock reads per reply. The mask runs once per traced value, in the process that already serialises it.
- A tracing or mask failure never fails a reply.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| `latency_ms`, `token_cost` per trace | Langfuse, `eval_trace_snapshots` | internal | A/B guardrails | with the trace |
| p95 latency, mean cost per arm and day | `eval_ab_daily` | internal | A/B guardrails | kept, no user key |
| question, answer, error text in a trace | Langfuse | personal, now masked | quality review | unchanged |

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Contact data and ids of a buyer | Information disclosure: a prompt, reply, tag, session id or provider error reaches Langfuse unmasked | one mask on the client, on the propagated attributes and on the error text; a test sends each of them |
| Same | The mask fails and the raw text is sent | the content is dropped, and only the error type is logged |
| The figures and the request id | The mask changes a number or an id, and eval cannot join | decimals, UUIDs and long hex ids are left alone |
| A key, token or address that holds an id | Information disclosure: the exemption of the id keeps the secret readable | keys, tokens and addresses are masked in the whole text before the ids are set apart |

Residual risk: the mask is a set of patterns. It does not find names or addresses in free text.

## Rollout and rollback

Migration 0002 makes the two columns nullable and turns the stored zeros into NULL; the down migration writes 0 again. The
prices are unset by default, so the cost panel shows "No data" until they are set.
