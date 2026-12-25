import { expect, it } from "vitest";

import { attributeGroupLabel, attributeValueLabel } from "./attributeLabels";

it("reads colour and size labels from the option list", () => {
  expect(attributeGroupLabel("color")).toBe("Màu sắc");
  expect(attributeValueLabel("color", "xanh-la")).toBe("Xanh lá");
  expect(attributeValueLabel("color", "trang-ngoc-trai")).toBe(
    "Trắng ngọc trai",
  );
  expect(attributeValueLabel("size", "3xl")).toBe("3XL");
});

it("reads the other groups from the slug", () => {
  expect(attributeValueLabel("connectivity", "wifi-6")).toBe("Wifi 6");
});
