import { Timestamp } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import {
  Listing,
  ListingStatus,
  ModerationReason,
  ScreenFlagSource,
  VariantOptionGroup,
} from "../generated/platform/listing/v1/listing_pb";
import { mapListing } from "./listings";

const imageUrlOf = (key: string) => `https://media.test/${key}`;

const listing = (over: ConstructorParameters<typeof Listing>[0] = {}) =>
  new Listing({
    id: "l1",
    title: "Phone",
    price: 5000000n,
    currency: "VND",
    status: ListingStatus.PUBLISHED,
    sellerId: "s1",
    imageKeys: ["k1", "k2"],
    stock: 3,
    ...over,
  });

describe("listing view", () => {
  it("maps the options of a variant and leaves out an unknown group", () => {
    const l = mapListing(
      listing({
        variants: [
          {
            id: "v1",
            name: "Đỏ / 256GB",
            options: [
              {
                group: VariantOptionGroup.COLOR,
                choice: { case: "value", value: "do" },
              },
              {
                group: VariantOptionGroup.SIZE,
                choice: { case: "customText", value: "256GB" },
              },
              {
                group: VariantOptionGroup.UNSPECIFIED,
                choice: { case: "value", value: "x" },
              },
            ],
          },
        ],
      }),
      imageUrlOf,
    );
    expect(l.variants[0].options).toEqual([
      { group: "color", value: "do", customText: "" },
      { group: "size", value: "", customText: "256GB" },
    ]);
  });

  it("resolves the first image through the caller's resolver", () => {
    expect(mapListing(listing(), imageUrlOf).imageUrl).toBe(
      "https://media.test/k1",
    );
    expect(
      mapListing(listing({ imageKeys: [] }), imageUrlOf).imageUrl,
    ).toBeUndefined();
  });

  it.each([
    [ListingStatus.PENDING_REVIEW, "pending_review"],
    [ListingStatus.BANNED, "banned"],
    [ListingStatus.HELD, "held"],
  ])(
    "Moderation UI: Screen flags never reach a seller surface - status %s maps to %s",
    (status, label) => {
      expect(mapListing(listing({ status }), imageUrlOf).status).toBe(label);
    },
  );

  it("Moderation UI: Screen flags never reach a seller surface - seller mapping drops screen flags", () => {
    const l = mapListing(
      listing({
        status: ListingStatus.BANNED,
        moderation: {
          reason: ModerationReason.PROHIBITED_ITEM,
          note: "Vi pham chinh sach",
          flags: [{ source: ScreenFlagSource.KEYWORD, keyword: "thuoc la" }],
          decidedAt: new Timestamp({ seconds: 1700000000n }),
        },
      }),
      imageUrlOf,
    );
    expect(l.moderation).toEqual({
      reason: ModerationReason.PROHIBITED_ITEM,
      note: "Vi pham chinh sach",
      decidedAt: "2023-11-14T22:13:20.000Z",
    });
    expect(JSON.stringify(l)).not.toContain("thuoc la");
  });

  it("Moderation UI: Screen flags never reach a seller surface - listing without moderation has none", () => {
    expect(mapListing(listing(), imageUrlOf).moderation).toBeUndefined();
  });
});
