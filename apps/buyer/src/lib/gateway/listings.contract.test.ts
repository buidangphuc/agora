import { createRouterTransport } from "@connectrpc/connect";
import { expect, it, vi } from "vitest";

import { ListingService } from "@fe-platform/contract/platform/listing/v1/listing_connect";
import { GetStorefrontResponse } from "@fe-platform/contract/platform/listing/v1/listing_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { getStorefront } from "./listings.js";

it("getStorefront maps featured ids in order", async () => {
  wire.transport = createRouterTransport(({ service }) => {
    service(ListingService, {
      getStorefront: (req) =>
        new GetStorefrontResponse({
          storefront: {
            sellerId: req.sellerId,
            slug: "hoa-mai",
            bannerUrl: "https://img.test/banner.png",
            tagline: "Hàng mới mỗi ngày",
            featuredListingIds: ["B", "A", "C"],
            theme: "sunset",
            displayName: "Cửa hàng Hoa Mai",
          },
        }),
    });
  });

  await expect(getStorefront("s1")).resolves.toEqual({
    sellerId: "s1",
    slug: "hoa-mai",
    bannerUrl: "https://img.test/banner.png",
    tagline: "Hàng mới mỗi ngày",
    featuredListingIds: ["B", "A", "C"],
    theme: "sunset",
    displayName: "Cửa hàng Hoa Mai",
  });
});
