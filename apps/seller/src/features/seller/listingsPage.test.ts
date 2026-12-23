import { describe, expect, it } from "vitest";

import * as listingsPage from "./listingsPage";

describe("listingsPage module surface", () => {
  it("Picker opens with the first options: cursor-walking helpers are gone", () => {
    expect("getListingsPage" in listingsPage).toBe(false);
    expect("getAllListings" in listingsPage).toBe(false);
  });
});
