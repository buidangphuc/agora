import { Timestamp } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import { ModerationReason } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import { expect, it, vi } from "vitest";

import { ListingService } from "@fe-platform/contract/platform/listing/v1/listing_connect";
import {
  type GetImageUploadUrlRequest,
  GetImageUploadUrlResponse,
  GetListingResponse,
  type ListMyListingsRequest,
  ListMyListingsResponse,
  ListingStatus,
} from "@fe-platform/contract/platform/listing/v1/listing_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { getImageUploadUrl, getListing, listMyListings } from "./listings.js";

it("listMyListings reads a generated ListMyListingsResponse", async () => {
  const requests: ListMyListingsRequest[] = [];
  wire.transport = createRouterTransport(({ service }) => {
    service(ListingService, {
      listMyListings: (req) => {
        requests.push(req);
        return new ListMyListingsResponse({
          listings: [
            { id: "l1", stock: 2, status: ListingStatus.PUBLISHED },
            { id: "l2", stock: 40, status: ListingStatus.DRAFT },
            { id: "l3", stock: 0, status: ListingStatus.PENDING_REVIEW },
          ],
          page: { nextCursor: "20", total: 23n },
        });
      },
    });
  });

  const page = await listMyListings({
    statuses: [ListingStatus.PUBLISHED],
    query: "áo",
  });
  expect(requests.map((r) => r.toJson())).toEqual([
    {
      page: { pageSize: 20 },
      statuses: ["LISTING_STATUS_PUBLISHED"],
      query: "áo",
    },
  ]);
  expect(page.total).toBe(23);
  expect(page.nextCursor).toBe("20");
  expect(
    page.items.map(({ id, stock, status }) => ({ id, stock, status })),
  ).toEqual([
    { id: "l1", stock: 2, status: "published" },
    { id: "l2", stock: 40, status: "draft" },
    { id: "l3", stock: 0, status: "pending_review" },
  ]);
});

it("getListing reads a generated Listing with moderation", async () => {
  wire.transport = createRouterTransport(({ service }) => {
    service(ListingService, {
      getListing: (req) =>
        new GetListingResponse({
          listing: {
            id: req.id,
            title: "Túi hiệu",
            status: ListingStatus.REJECTED,
            moderation: {
              reason: ModerationReason.COUNTERFEIT,
              note: "Thiếu giấy tờ",
              flags: [{ keyword: "SECRET-FLAG" }],
              decidedAt: Timestamp.fromDate(
                new Date("2026-10-14T05:00:00.000Z"),
              ),
            },
          },
        }),
    });
  });

  const listing = await getListing("l1");
  expect(listing).toMatchObject({ id: "l1", status: "rejected" });
  expect(listing?.moderation).toEqual({
    reason: ModerationReason.COUNTERFEIT,
    note: "Thiếu giấy tờ",
    decidedAt: "2026-10-14T05:00:00.000Z",
  });
  expect(JSON.stringify(listing)).not.toContain("SECRET-FLAG");
});

it("getImageUploadUrl announces the type and the size of the image", async () => {
  const requests: GetImageUploadUrlRequest[] = [];
  wire.transport = createRouterTransport(({ service }) => {
    service(ListingService, {
      getImageUploadUrl: (req) => {
        requests.push(req);
        return new GetImageUploadUrlResponse({
          uploadUrl: "http://put",
          imageKey: "k1.png",
          publicUrl: "http://pub/k1.png",
        });
      },
    });
  });

  const grant = await getImageUploadUrl("image/png", 2048, "a.png");
  expect(requests.map((r) => r.toJson())).toEqual([
    { contentType: "image/png", sizeBytes: "2048", filename: "a.png" },
  ]);
  expect(grant).toEqual({
    uploadUrl: "http://put",
    imageKey: "k1.png",
    publicUrl: "http://pub/k1.png",
  });
});
