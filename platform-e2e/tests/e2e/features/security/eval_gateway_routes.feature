@eval_gateway
Feature: The gateway routes and gates the eval and CreateLabeler procedures
  team-gateway forwards LabelingService, EvalAdminService, FeedbackService and
  AccountAdminService.CreateLabeler after a scope check (eval.label, eval.admin, ai:use, admin),
  never forwards a client-supplied principal, leaves RecordEvalRun unrouted and reports upstream
  outages without internal detail. Change: eval-gateway-routes (edge-route-policy,
  gateway-service-runtime). Needs the rebuilt team-gateway and team-eval images. The labeler
  is a token carrying only eval.label, signed with the local dev identity key.

  Scenario: A labeler gets a task through the gateway
    Given a logged-in labeler whose token carries only eval.label
    When "labeler" calls NextTask through the gateway
    Then the gateway answers HTTP 200
    And the answer is a task envelope

  Scenario: The seeded admin creates a batch
    Given the seeded admin for the eval gateway checks
    When "admin" calls CreateBatch through the gateway
    Then the call is answered with a batch id
    And the batch report of that batch can be read by the seeded admin

  Scenario: A buyer records thumbs through the gateway
    Given a logged-in buyer "buyer"
    When "buyer" calls RecordAssistantFeedback through the gateway
    Then the gateway answers HTTP 200

  @destructive
  Scenario: Other routes keep working while team-eval is down
    Given team-eval is stopped
    When an anonymous client calls SearchListings through the gateway
    Then the gateway answers HTTP 200
