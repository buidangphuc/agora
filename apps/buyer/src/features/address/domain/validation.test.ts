import { describe, expect, it } from "vitest";

import { validatePhone } from "@fe-platform/session/credentials";
import { validateAddress as validate } from "./validation";

function form(over: Record<string, string>): FormData {
  const data = new FormData();
  const all = {
    recipientName: "Nguyễn An",
    phone: "0912 345 678",
    street: "1 Đường A",
    province: "1",
    wardCode: "00004",
    ...over,
  };
  for (const [key, value] of Object.entries(all)) data.set(key, value);
  return data;
}

const validateAddress = (data: FormData) => validate(data, validatePhone);

describe("validateAddress", () => {
  it("takes mobile numbers only", () => {
    expect(validateAddress(form({}))).toEqual({});
    expect(validateAddress(form({ phone: "+84 912 345 678" }))).toEqual({});
    for (const phone of ["02438221234", "abc", "091234567"]) {
      expect(validateAddress(form({ phone })).phone).toBeDefined();
    }
  });

  it("limits the name to 80 and the street to 200 characters", () => {
    expect(
      validateAddress(
        form({ recipientName: "a".repeat(80), street: "b".repeat(200) }),
      ),
    ).toEqual({});
    const errors = validateAddress(
      form({ recipientName: "a".repeat(81), street: "b".repeat(201) }),
    );
    expect(errors.recipientName).toContain("80");
    expect(errors.street).toContain("200");
  });
});
