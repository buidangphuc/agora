Feature: order refuses to boot without a database in a shared environment
  Black box: the real order image (agora-order:local) is started on its own with docker run --rm,
  without touching the running stack, with every other required production setting present so the
  database setting is what is refused.

  Scenario: order refuses to start without a database in production
    Given the order image
    When it is started with ENV production and no DATABASE_URL
    Then the process exits non-zero
    And its log names DATABASE_URL
