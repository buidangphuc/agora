import { createRouterTransport } from "@connectrpc/connect";
import { expect, it, vi } from "vitest";

import { ListingService } from "@fe-platform/contract/platform/listing/v1/listing_connect";
import { ListFeaturedListingsResponse } from "@fe-platform/contract/platform/listing/v1/listing_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { listFeaturedListings } from "./listings.js";

it("listFeaturedListings keeps the order of the ids", async () => {
  wire.transport = createRouterTransport(({ service }) => {
    service(ListingService, {
      listFeaturedListings: (req) =>
        new ListFeaturedListingsResponse({
          listingIds: req.shopId === "sh1" ? ["B", "A", "C"] : [],
        }),
    });
  });

  await expect(listFeaturedListings("sh1")).resolves.toEqual(["B", "A", "C"]);
});
