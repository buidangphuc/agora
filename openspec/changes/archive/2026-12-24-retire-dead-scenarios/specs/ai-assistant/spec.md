## REMOVED Requirements

### Requirement: Shopping Assistant is grounded in indexed listings
**Reason**: The assistant no longer reads the RAG store and has no demo catalog. `ai-assistant-grounding` specifies cards from `search`, hydrated by `listing`, and an answer without cards when retrieval fails.
**Migration**: None. The code went with the change that added `ai-assistant-grounding`.
