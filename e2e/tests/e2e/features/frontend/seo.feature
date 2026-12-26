@buyer @search
Feature: A missing page for a search engine (frontend-seo)
  Crawlers read raw HTML, so the scenario fetches the page over HTTP as a crawler would and
  asserts on the status and the tags in the response. The "absent" assertion is paired with a
  positive control on the same response.

  Scenario: SEO-5 A missing listing answers 404 without Open Graph tags
    When an anonymous crawler fetches "/listing/does-not-exist" on the storefront
    Then the response status is 404
    And the page has no og meta tag and no canonical link
