import { ParcelState } from "@fe-platform/contract/platform/logistics/v1/logistics_pb";
import { describe, expect, it } from "vitest";

import { listHref, listRequest, parseFilters, withoutSearch } from "./filters";

describe("parcel filters", () => {
  it("reads a state by its number and drops what is not one", () => {
    expect(parseFilters({ state: "5" }).state).toBe(ParcelState.DELIVERED);
    expect(parseFilters({ state: "99" }).state).toBe(0);
    expect(parseFilters({ state: "delivered" }).state).toBe(0);
  });

  it("asks for whole days of Viet Nam, the last one included", () => {
    const request = listRequest(
      parseFilters({ created_from: "2026-12-01", created_to: "2026-12-02" }),
    );
    expect(request.createdFrom?.toDate().toISOString()).toBe(
      "2026-11-30T17:00:00.000Z",
    );
    expect(request.createdTo?.toDate().toISOString()).toBe(
      "2026-12-02T17:00:00.000Z",
    );
  });

  it("asks for every state when no tab is chosen", () => {
    expect(listRequest(parseFilters({})).states).toEqual([]);
    expect(listRequest(parseFilters({ state: "6" })).states).toEqual([
      ParcelState.DELIVERY_FAILED,
    ]);
  });

  it("keeps the filters in the link of the next page", () => {
    const filters = parseFilters({ state: "6", late: "on", search: "CC1" });
    expect(listHref(filters, { pageToken: "abc" })).toBe(
      "/parcels?state=6&late=on&search=CC1&page_token=abc",
    );
  });

  it("leaves the search out of a return path", () => {
    expect(withoutSearch("/parcels?search=order-42&state=6")).toBe(
      "/parcels?state=6",
    );
    expect(withoutSearch("/parcels?search=order-42")).toBe("/parcels");
  });
});
