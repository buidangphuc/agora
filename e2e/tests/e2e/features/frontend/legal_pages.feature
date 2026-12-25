@buyer @legal_pages
Feature: Legal pages (change frontend-legal-pages)
  The running image serves the seven public Vietnamese legal pages, whose content files are read at
  run time, to an anonymous visitor.

  Scenario: All seven slugs resolve
    When an anonymous visitor requests each of the seven legal slugs
    Then each response is 200
