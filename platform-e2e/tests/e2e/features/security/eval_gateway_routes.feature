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

  Scenario: An anonymous caller is refused a task
    When "anonymous" calls NextTask through the gateway
    Then the gateway answers HTTP 401
    And the Connect code is "unauthenticated"

  Scenario: A buyer without eval.label is refused
    Given a logged-in buyer "buyer"
    When "buyer" calls NextTask and SubmitLabel through the gateway
    Then the gateway answers HTTP 403 to every call
    And every Connect code is "permission_denied"

  Scenario: A client-supplied principal header is ignored on a labelling call
    Given a logged-in buyer "buyer"
    When "buyer" calls NextTask with the headers "x-principal-scopes=eval.label;x-principal-id=labeler-1"
    Then the gateway answers HTTP 403
    And the Connect code is "permission_denied"

  Scenario: A client cannot claim a service principal on an allowed call
    Given a logged-in labeler whose token carries only eval.label
    When "labeler" calls NextTask with the headers "x-principal-id=service-eval-synth;x-principal-type=service;x-principal-scopes=ai:use,eval.run"
    Then the gateway answers HTTP 200
    And the answer is a task envelope

  Scenario: A label submission is not retried
    Given a logged-in labeler whose token carries only eval.label
    And team-eval is stopped
    When "labeler" calls SubmitLabel through the gateway
    Then the gateway answers HTTP 503
    And the Connect code is "unavailable"
    And the message is "service unavailable"

  Scenario: The seeded admin creates a batch
    Given the seeded admin for the eval gateway checks
    When "admin" calls CreateBatch through the gateway
    Then the call is answered with a batch id
    And the batch report of that batch can be read by the seeded admin

  Scenario: A labeler cannot call an admin procedure
    Given a logged-in labeler whose token carries only eval.label
    When "labeler" calls CreateBatch, ListLabelerStats and GetJudgeAgreement through the gateway
    Then the gateway answers HTTP 403 to every call
    And every Connect code is "permission_denied"

  Scenario: An anonymous caller is refused an admin procedure
    When "anonymous" calls ListReviewItems through the gateway
    Then the gateway answers HTTP 401
    And the Connect code is "unauthenticated"

  Scenario: The admin cannot record an eval run through the gateway
    Given the seeded admin for the eval gateway checks
    When "admin", then "anonymous", calls RecordEvalRun through the gateway
    Then the gateway answers HTTP 501 to every call
    And every Connect code is "unimplemented"

  Scenario: An anonymous client claiming service-team-ai cannot record an eval run
    When "anonymous" calls RecordEvalRun with the headers "x-principal-id=service-team-ai;x-principal-scopes=eval.run"
    Then the gateway answers HTTP 501
    And the Connect code is "unimplemented"

  Scenario: A client claiming service-team-ai cannot record an eval run with a token
    Given a logged-in buyer "buyer"
    When "buyer" calls RecordEvalRun with the headers "x-principal-id=service-team-ai;x-principal-scopes=eval.run"
    Then the gateway answers HTTP 501
    And the Connect code is "unimplemented"

  Scenario: A client claiming service-eval-synth cannot record feedback as that principal
    When "anonymous" calls RecordAssistantFeedback with the headers "x-principal-id=service-eval-synth;x-principal-scopes=ai:use"
    Then the gateway answers HTTP 401
    And the Connect code is "unauthenticated"

  Scenario: A buyer records thumbs through the gateway
    Given a logged-in buyer "buyer"
    When "buyer" calls RecordAssistantFeedback through the gateway
    Then the gateway answers HTTP 200

  Scenario: An anonymous caller is refused thumbs
    When "anonymous" calls RecordAssistantFeedback through the gateway
    Then the gateway answers HTTP 401
    And the Connect code is "unauthenticated"

  Scenario: A token without ai:use is refused thumbs
    Given a logged-in labeler whose token carries only eval.label
    When "labeler" calls RecordAssistantFeedback through the gateway
    Then the gateway answers HTTP 403
    And the Connect code is "permission_denied"

  Scenario: A labeler token cannot record buyer feedback
    Given a logged-in labeler whose token carries only eval.label
    When "labeler" calls RecordAssistantFeedback through the gateway
    Then the gateway answers HTTP 403

  @destructive
  Scenario: team-eval is down
    Given the seeded admin for the eval gateway checks
    And team-eval is stopped
    When "admin" calls ListReviewItems through the gateway
    Then the answer is HTTP 503 "service unavailable" or HTTP 504 "upstream timed out"
    And the body contains no host, port or dial text

  @destructive
  Scenario: Other routes keep working while team-eval is down
    Given team-eval is stopped
    When an anonymous client calls SearchListings through the gateway
    Then the gateway answers HTTP 200

  Scenario: An admin creates a labeler through the gateway
    Given the seeded admin for the eval gateway checks
    When the seeded admin calls CreateLabeler with a fresh username
    Then the gateway answers HTTP 200
    And the body carries the user id and a one-time password

  Scenario: The gateway never logs the one-time password
    Given the seeded admin for the eval gateway checks
    And a gateway log marker is taken
    When the seeded admin calls CreateLabeler with a fresh username
    Then the body carries the user id and a one-time password
    And the gateway log contains neither the one-time password nor the new username

  Scenario: Buyer, seller and labeler tokens are refused CreateLabeler
    Given a logged-in buyer "buyer"
    And a logged-in seller "seller"
    And a logged-in labeler whose token carries only eval.label
    When "buyer" calls CreateLabeler with a fresh username
    And "seller" calls CreateLabeler with a fresh username
    And "labeler" calls CreateLabeler with a fresh username
    Then the gateway answers HTTP 403 to every call
    And every Connect code is "permission_denied"

  Scenario: An anonymous caller is refused CreateLabeler
    When "anonymous" calls CreateLabeler with a fresh username
    Then the gateway answers HTTP 401
    And the Connect code is "unauthenticated"

  Scenario: A client-supplied principal header is ignored on CreateLabeler
    Given a logged-in buyer "buyer"
    When "buyer" calls CreateLabeler with the headers "x-principal-scopes=admin;x-principal-id=admin-1"
    Then the gateway answers HTTP 403
    And the Connect code is "permission_denied"

  @destructive
  Scenario: Identity is down
    Given the seeded admin for the eval gateway checks
    And team-identity is stopped
    When the seeded admin calls CreateLabeler with a fresh username
    Then the gateway answers HTTP 503
    And the message is "service unavailable"
    And the body contains no host, port or dial text

  Scenario: The eval address is set in the compose file
    When "anonymous" calls NextTask through the gateway
    Then the gateway answers HTTP 401
    And the gateway container sets UPSTREAM_EVAL_ADDR to "team-eval:50067"
