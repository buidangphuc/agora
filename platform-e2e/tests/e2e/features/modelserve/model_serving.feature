@modelserve @needsModelserveOverlay
Feature: Model serving router (platform-modelserve)
  The platform-modelserve router on :8100 fronts the inference runtimes. Here it runs from
  platform-e2e/compose/modelserve.override.yaml with a deterministic TEI fake as every upstream
  (the fake also plays vLLM), so each scenario observes the router's contract on the wire and the
  upstream's own request log. Change: add-platform-modelserve, capability model-serving.

  Scenario: Router serves embeddings conforming to team-ai parser
    When a client posts "/embed" to the router with two unique texts under the key "texts"
    Then the router answers 200 with embeddings that pass the team-ai vector validation at dimension 384
