@buyer @search
Feature: Search-engine metadata, crawl files and indexing policy (frontend-seo)
  Crawlers read raw HTML, so every scenario fetches the page over HTTP as a crawler would and
  asserts on the tags in the response. Seller and admin apps are fetched on their own origins.
  Every "absent" assertion is paired with a positive control on the same response.

  Scenario: SEO-4 A listing page has title, description, canonical and Open Graph tags
    Given a published listing with an image
    When an anonymous crawler fetches "/listing/[listing]" on the storefront
    Then the response status is 200
    And the title is "[listing title] | Agora"
    And the meta tag og:type is "product"
    And the meta tag og:site_name is "Agora"
    And the canonical link is "[site]/listing/[listing]"
    And the meta tag og:url is "[site]/listing/[listing]"
    And the meta tag og:image is an absolute URL of the first image

  Scenario: SEO-5 A missing listing answers 404 without Open Graph tags
    When an anonymous crawler fetches "/listing/does-not-exist" on the storefront
    Then the response status is 404
    And the page has no og meta tag and no canonical link

  Scenario: SEO-23 The sitemap lists home, categories, listings and shops
    Given 4 published listings of 2 sellers created one after another
    When the crawler fetches "/sitemap.xml" once the four listings appear
    Then the response status is 200
    And the response content type is "application/xml"
    And the sitemap holds the home URL and every category URL
    And the sitemap lists the four listings newest first
    And the sitemap lists each of the two shops exactly once
    And every sitemap location is absolute on "[site]"

  Scenario: SEO-24 The sitemap omits unpublished listings
    Given a published listing and a banned listing and a held listing
    When the crawler fetches "/sitemap.xml" once the published listing appears
    Then the sitemap does not list the banned listing
    And the sitemap does not list the held listing
    And the sitemap lists no private prefix

  @slow @destructive
  Scenario: SEO-36 A cold sitemap with 5000 listings is measured
    Given 5000 published listings are seeded
    When the crawler fetches "/sitemap.xml" once 5000 listing URLs appear
    Then the response status is 200
    And the sitemap holds exactly 5000 listing URLs
    And the cold-render duration is recorded in the run output
