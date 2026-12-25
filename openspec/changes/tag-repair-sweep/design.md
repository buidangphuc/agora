## Context

The variants of an event are already stored during an outage, with their options, and the stored classified attributes are
carried over by the write script (`variant-options`). Only the repair is missing.

## Decisions

- **The sweep reads the variants from the index.** The `skus` field holds id, code, name, price and stock, and stock events
  keep it current, so the listing service gets no new caller.
- **Options stay, classified attributes are replaced.** A stored attribute of a group in the list of variant options is
  kept; every other attribute comes from the new answer, as on the event path.
- **Variants keep their `stock_version`.** The sweep writes the whole `skus` array back. Without that field a stock event
  older than the stored one would be accepted afterwards.
- **Two small sweepers.** `tagsweep` is built like `vectorsweep`. They share no data and fail for different reasons.
- **No end-to-end scenario.** It needs `ai` stopped, which no scenario may do to the shared stack. The outage is proved
  against a real OpenSearch through the event handler.
