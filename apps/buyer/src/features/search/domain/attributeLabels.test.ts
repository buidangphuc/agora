import { expect, it } from "vitest";

import { attributeGroupLabel, attributeLabel } from "./attributeLabels";

it("reads colour and size labels from the option list", () => {
  expect(attributeGroupLabel("color")).toBe("Màu sắc");
  expect(attributeLabel("color", { key: "xanh-la" })).toBe("Xanh lá");
  expect(attributeLabel("color", { key: "trang-ngoc-trai" })).toBe(
    "Trắng ngọc trai",
  );
  expect(attributeLabel("size", { key: "3xl" })).toBe("3XL");
});

it("reads the other groups from the search answer, then from the slug", () => {
  expect(
    attributeLabel("connectivity", { key: "wifi-6", label: "Wi-Fi 6" }),
  ).toBe("Wi-Fi 6");
  expect(attributeLabel("connectivity", { key: "wifi-6" })).toBe("Wifi 6");
});
