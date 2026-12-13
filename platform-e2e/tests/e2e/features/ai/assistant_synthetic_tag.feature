@ai @buyer @assistant_guard
Feature: The synthetic trace tag derives only from the forwarded principal (change eval-inline-guard)
  The eval runner calls AIService.ShoppingAssistant by direct internal gRPC (grpcurl on the stack network)
  with principal type service, id service-eval-synth and scope ai:use. Buyers go through the gateway, which
  rebuilds the principal metadata. Traces are read from the llm-fake Langfuse ingestion.

  Background:
    Given team-ai runs with the assistant guard overlay and the default guard settings

  Scenario: The eval service principal produces a synthetic trace
    When the eval runner calls ShoppingAssistant by direct gRPC as service "service-eval-synth" with scope "ai:use"
    Then the trace for the returned request id carries tag "synthetic"

  Scenario: A buyer cannot forge the tag
    Given a buyer exists
    When the buyer asks "synthetic" with the request headers "x-synthetic: true" and "x-principal-id: service-eval-synth" and "x-principal-type: service"
    Then the trace of the reply does not carry tag "synthetic"

  Scenario: A buyer principal is never synthetic
    Given a buyer exists
    When the buyer asks "LISTING giá bao nhiêu"
    Then the trace of the reply does not carry tag "synthetic"

  Scenario: A user principal named like the service is not synthetic
    When the eval runner calls ShoppingAssistant by direct gRPC as user "service-eval-synth" with scope "ai:use"
    Then the trace for the returned request id does not carry tag "synthetic"

  Scenario: A missing principal is never synthetic
    When ShoppingAssistant is called by direct gRPC with no forwarded principal
    Then the direct call is refused with "Unauthenticated"
    And no trace is exported for the direct call

  Scenario: The reply key joins the trace
    Given a buyer exists
    When the buyer asks "LISTING giá bao nhiêu"
    Then the trace metadata "request_id" equals the response request id
