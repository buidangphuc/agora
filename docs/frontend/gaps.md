# Backend gaps seen by the web packages

A screen never invents data the backend does not return. Each row is something a screen needs that the contract or a service does not give yet; the template shows an honest state instead. Add a row here before working around anything.

| ID | Screen | Need | What is missing | Template behaviour | Owner |
|---|---|---|---|---|---|
| G4 | `/shop/confirmation` | One id for a checkout | `CreateOrder` returns one order per seller; each `Order` carries a shared `checkout_id`, but no RPC reads orders by it | Redirect carries the order ids (opaque, no personal data) and the page shows each order | `order` |
