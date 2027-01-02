import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

import {
  VARIANT_OPTIONS,
  isListedOption,
  optionChoices,
  optionGroupLabel,
  optionLabel,
  variantName,
} from "./variant-options";

describe("variant options", () => {
  it("is the file of the contract", () => {
    const raw = readFileSync(
      join(__dirname, "../../../../contracts/variant-options/options.json"),
      "utf8",
    );
    expect(VARIANT_OPTIONS).toEqual(JSON.parse(raw));
    expect(VARIANT_OPTIONS.groups.map((g) => g.id)).toEqual(["color", "size"]);
  });

  it("offers the values of a category, a size with the name of its scale", () => {
    const sizes = optionChoices("size", "cat-fashion");
    expect(sizes).toContainEqual({ value: "l", label: "Cỡ áo quần: L" });
    expect(sizes).toContainEqual({ value: "39", label: "Cỡ giày: 39" });
    expect(optionChoices("size", "cat-electronics")).toContainEqual({
      value: "256gb",
      label: "Dung lượng lưu trữ: 256GB",
    });
    expect(optionChoices("size", "")).toEqual([]);
    expect(optionChoices("color", "cat-electronics")).toContainEqual({
      value: "titan-tu-nhien",
      label: "Titan tự nhiên",
    });
    expect(optionChoices("color", "")).toEqual([]);
  });

  it("knows labels and refuses values that are not listed", () => {
    expect(optionGroupLabel("color")).toBe("Màu sắc");
    expect(optionLabel("color", "xanh-la")).toBe("Xanh lá");
    expect(optionLabel("color", "l")).toBeUndefined();
    expect(optionLabel("capacity", "256gb")).toBeUndefined();
    expect(isListedOption("size", "3xl")).toBe(true);
    expect(isListedOption("size", "size-l")).toBe(false);
  });

  it("names a variant as listing does", () => {
    expect(
      variantName([
        { group: "size", value: "l", customText: "" },
        { group: "color", value: "do", customText: "" },
      ]),
    ).toBe("Đỏ / L");
    expect(
      variantName([
        { group: "color", value: "den", customText: "" },
        { group: "size", value: "", customText: " 256GB " },
      ]),
    ).toBe("Đen / 256GB");
    expect(variantName([])).toBe("");
  });
});
