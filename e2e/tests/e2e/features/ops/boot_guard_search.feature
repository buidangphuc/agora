Feature: search refuses to boot without a reachable database outside local
  Black box: the real search image built by the stack is started with docker run.

  Scenario: search refuses to boot without a reachable database in production
    Given the search image
    When it is started with ENV production and no DATABASE_URL
    Then the process exits non-zero
    And its log names the database setting
    And the same image with ENV production and an unreachable database exits non-zero
    And the same image with ENV local and an unreachable database exits non-zero
