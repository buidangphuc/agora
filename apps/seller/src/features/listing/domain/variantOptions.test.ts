import { expect, it } from "vitest";

import {
  OPTION_MESSAGES,
  optionsOfCategory,
  variantOptionErrors,
} from "./variantOptions";

const large = { group: "size" as const, value: "l", customText: "" };
const unknown = { group: "color" as const, value: "mau-la", customText: "" };
const custom = (customText: string) => ({
  group: "size" as const,
  value: "",
  customText,
});

it("refuses missing options, values of another category and a wrong text", () => {
  for (const none of [undefined, []]) {
    expect(variantOptionErrors(none, "cat-fashion")).toEqual({
      color: OPTION_MESSAGES.missing,
    });
  }
  expect(variantOptionErrors([large], "cat-fashion")).toEqual({});
  expect(variantOptionErrors([unknown, large], "cat-electronics")).toEqual({
    color: OPTION_MESSAGES.category,
    size: OPTION_MESSAGES.category,
  });
  expect(variantOptionErrors([custom("  ")], "")).toEqual({
    size: OPTION_MESSAGES.customText,
  });
  expect(variantOptionErrors([custom("đ".repeat(50))], "")).toEqual({});
  expect(variantOptionErrors([custom("đ".repeat(51))], "")).toEqual({
    size: OPTION_MESSAGES.customTextLength,
  });
});

it("keeps a custom text and drops a value the category does not have", () => {
  const text = custom("256GB");
  expect(optionsOfCategory([large, text], "cat-electronics")).toEqual([text]);
  expect(optionsOfCategory([large], "cat-sports")).toEqual([large]);
});
