import { describe, expect, it } from "vitest";

import {
  Dispute,
  DisputeRuling,
} from "../generated/platform/engagement/v1/engagement_pb";
import {
  Listing,
  ListingStatus,
} from "../generated/platform/listing/v1/listing_pb";
import { mapDispute } from "./disputes";
import { mapListing } from "./listings";

describe("values that a build does not know", () => {
  it("keeps an unknown ruling apart from no ruling yet", () => {
    const none = mapDispute(new Dispute());
    const unknown = mapDispute(new Dispute({ ruling: 99 as DisputeRuling }));
    expect(none.ruling).toBe("");
    expect(unknown.ruling).toBe("UNKNOWN");
  });

  it("keeps a deleted listing apart from an unknown status", () => {
    const status = (s: ListingStatus) =>
      mapListing(new Listing({ status: s }), (key) => key).status;
    expect(status(ListingStatus.DELETED)).toBe("deleted");
    expect(status(99 as ListingStatus)).toBe("unspecified");
  });
});
