import { createRouterTransport } from "@connectrpc/connect";
import { describe, expect, it } from "vitest";

import { createClients } from "./clients";
import { SessionService } from "./generated/platform/identity/v1/identity_connect";
import { CartService } from "./generated/platform/order/v1/order_connect";
import { SearchService } from "./generated/platform/search/v1/search_connect";

describe("createClients", () => {
  it("sends each service's calls through the given transport", async () => {
    const seen: string[] = [];
    const transport = createRouterTransport(
      ({ service }) => {
        service(SearchService, { suggest: () => ({}) });
        service(CartService, { getCart: () => ({}) });
        service(SessionService, { listSessions: () => ({}) });
      },
      {
        transport: {
          interceptors: [
            (next) => (req) => {
              seen.push(`${req.service.typeName}/${req.method.name}`);
              return next(req);
            },
          ],
        },
      },
    );
    const clients = createClients(
      { search: SearchService, cart: CartService, session: SessionService },
      transport,
    );
    await clients.search.suggest({});
    await clients.cart.getCart({});
    await clients.session.listSessions({});
    expect(seen).toEqual([
      "platform.search.v1.SearchService/Suggest",
      "platform.order.v1.CartService/GetCart",
      "platform.identity.v1.SessionService/ListSessions",
    ]);
  });
});
