import { describe, expect, it } from "vitest";

import { awardError, isWholeAward, parseAward } from "./award";

describe("award", () => {
  it("takes a whole number from 1 to the limit", () => {
    expect(parseAward("1", 200000)).toBe(1);
    expect(parseAward(" 200000 ", 200000)).toBe(200000);
    for (const text of ["", "0", "200001", "1,5", "1.5", "-1", "1e5", "abc"]) {
      expect(parseAward(text, 200000)).toBeNull();
    }
  });

  it("calls an award whole only when it is the limit and can still move", () => {
    expect(
      isWholeAward(200000, { awardLimit: 200000, awardFixed: false }),
    ).toBe(true);
    expect(
      isWholeAward(199999, { awardLimit: 200000, awardFixed: false }),
    ).toBe(false);
    expect(isWholeAward(75290, { awardLimit: 75290, awardFixed: true })).toBe(
      false,
    );
  });

  it("names the limit", () => {
    expect(awardError(200000)).toBe("Số tiền phải từ 1đ đến 200.000đ.");
    expect(awardError(75290, true)).toBe(
      "Khoản tiền mặt này chỉ xử được trọn 75.290đ.",
    );
  });
});
