## Decisions

- **Advertised prices, not sold prices.** The catalogue has them and the seller can check them.
- **The listings of the caller do not count**, so an edited listing never confirms its own price.
- **Search by words only.** The local embedding model is a stand-in, so a match by meaning would mean nothing.
- **At least half of the words of the hint.** Search returns a listing that shares any one word. Without this rule "Máy ảnh Canon"
  would take its price from vacuum cleaners ("Máy hút bụi") when nothing better exists.
- **The seller comes from the listing**, not from the search hit: the hit can lack it, and the price needs that read anyway.
- **Existing timeouts.** The reads use the settings of the shopping assistant, so there is no new setting.

## Risks

A word match can still compare a phone case with a phone. The category filter and the percentiles reduce this.
