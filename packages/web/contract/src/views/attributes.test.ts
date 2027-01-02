import { describe, expect, it } from "vitest";

import { formatWeight, originCountryName } from "./attributes";
import { labelOf } from "./labels";

describe("listing attributes", () => {
  it("are named", () => {
    expect(
      ["BRAND", "ORIGIN", "WEIGHT"].map((code) =>
        labelOf("listingAttribute", code),
      ),
    ).toEqual(["Thương hiệu", "Xuất xứ", "Cân nặng"]);
  });

  it("name the country of origin", () => {
    expect(originCountryName("VN")).toBe("Việt Nam");
    expect(originCountryName("JP", "en")).toBe("Japan");
    expect(originCountryName("")).toBe("");
    expect(originCountryName("xx1")).toBe("");
  });

  it("write a weight in grams or kilograms", () => {
    expect(formatWeight(250)).toBe("250 g");
    expect(formatWeight(1500)).toBe("1,5 kg");
    expect(formatWeight(0)).toBe("");
  });
});
