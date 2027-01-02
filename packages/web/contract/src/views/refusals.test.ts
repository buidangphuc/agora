import { readFileSync } from "node:fs";
import { join } from "node:path";

import { Code, ConnectError } from "@connectrpc/connect";
import { describe, expect, it } from "vitest";

import { GENERIC_ERROR_MESSAGE } from "../action-result";
import { ErrorInfo } from "../errors";
import type { RefusalText, RefusalWords } from "./labels/refusals";
import { refusalsEn } from "./labels/refusals.en";
import { refusalsVi } from "./labels/refusals.vi";
import {
  type Reader,
  errorText,
  reasonText,
  refusalText,
  refusalTexts,
} from "./refusals";

interface Row {
  domain: string;
  reason: string;
  audience: string[];
  metadata: string[];
}

const table: Row[] = JSON.parse(
  readFileSync(
    join(__dirname, "../../../../../contracts/testdata/refusal-reasons.json"),
    "utf8",
  ),
);
const read = table.filter((row) => !row.audience.includes("none"));
const keyOf = (row: Row) => `${row.domain}/${row.reason}`;
const cases = read.map((row) => [keyOf(row), row] as const);

const SAMPLES: Record<string, string> = {
  retry_at: "2026-11-05T03:00:00Z",
  ends_at: "2026-11-05T03:00:00Z",
  payment_due_at: "2026-11-05T03:00:00Z",
  window_seconds: "1296000",
  max_account_age_seconds: "604800",
  voucher_refusal: "VOUCHER_REFUSAL_EXPIRED",
  award_fixed: "false",
};

const refused = (
  domain: string,
  reason: string,
  metadata: Record<string, string> = {},
) =>
  new ConnectError("raw server text", Code.FailedPrecondition, undefined, [
    new ErrorInfo({ domain, reason, metadata }),
  ]);

const full = (row: Row) =>
  Object.fromEntries(
    row.metadata.map((key) => [key, SAMPLES[key] ?? "7340032"]),
  );

function templates(words: RefusalWords): [string, string[]][] {
  const list = (text: RefusalText) =>
    (Array.isArray(text) ? text : [text]).map((item) =>
      typeof item === "string" ? item : `{${item.when[0]}}${item.text}`,
    );
  if (typeof words === "string" || Array.isArray(words))
    return [["all", list(words)]];
  return Object.entries(words).map(([reader, text]) => [reader, list(text)]);
}

describe("every refusal that an app reads", () => {
  it.each(cases)("%s has words for each of its readers", (_key, row) => {
    for (const reader of row.audience as Reader[]) {
      for (const language of ["vi", "en"] as const) {
        for (const metadata of [full(row), {}]) {
          const text = refusalText(
            refused(row.domain, row.reason, metadata),
            reader,
            language,
          );
          expect(text, `${reader} ${language}`).toBeTruthy();
          expect(text).not.toMatch(/[{}]|undefined|NaN/);
          expect(text).not.toBe(GENERIC_ERROR_MESSAGE);
        }
      }
    }
  });

  it.each(cases.filter(([, row]) => row.audience.join() === "admin"))(
    "%s gives no words to a reader other than staff",
    (_key, row) => {
      for (const reader of ["buyer", "seller", "shipping"] as const) {
        for (const language of ["vi", "en"] as const) {
          const err = refused(row.domain, row.reason, full(row));
          expect(refusalText(err, reader, language)).toBeUndefined();
        }
      }
    },
  );

  it.each(Object.entries({ vi: refusalsVi, en: refusalsEn }))(
    "the %s table names only rows, readers and metadata of the contract",
    (_language, words) => {
      const rows = new Map(read.map((row) => [keyOf(row), row]));
      for (const [key, entry] of Object.entries(words)) {
        const row = rows.get(key);
        expect(row, key).toBeDefined();
        for (const [reader, texts] of templates(entry)) {
          if (reader !== "all") expect(row?.audience, key).toContain(reader);
          for (const text of texts)
            for (const [, name] of text.matchAll(/\{(\w+)(?::\w+)?\}/g))
              expect(row?.metadata, key).toContain(name);
        }
      }
    },
  );

  it("includes the refusals of listing and search that a screen shows", () => {
    const readers = (key: string) =>
      table.find((row) => keyOf(row) === key)?.audience;
    expect(readers("listing/SKU_TAKEN")).toEqual(["seller"]);
    expect(readers("listing/LISTING_CHANGED")).toEqual(["admin", "seller"]);
    expect(readers("listing/MODERATION_NOT_ALLOWED")).toEqual(["admin"]);
    expect(readers("search/SAVED_SEARCH_TOO_LONG")).toEqual(["buyer"]);
    expect(readers("identity/ACCOUNT_LOCKED")).toContain("shipping");
  });
});

describe("words of a refusal", () => {
  const say = (
    key: string,
    metadata: Record<string, string> = {},
    reader: Reader = "buyer",
  ) => {
    const [domain, reason] = key.split("/");
    return errorText(refused(domain, reason, metadata), reader);
  };

  it("carry the number and the date of the metadata", () => {
    expect(
      say("order/RETURN_WINDOW_CLOSED", {
        window_seconds: "1296000",
        ends_at: "2026-11-04T20:00:00Z",
      }),
    ).toContain("15 ngày");
    expect(
      say("order/RETURN_WINDOW_CLOSED", {
        window_seconds: "604800",
        ends_at: "2026-11-04T20:00:00Z",
      }),
    ).toContain("05/11/2026");
    expect(
      say("payment/INSUFFICIENT_BALANCE", { balance: "150000" }, "seller"),
    ).toContain("150.000đ");
    expect(say("engagement/PICTURE_SIZE", { max_bytes: "5242880" })).toContain(
      "5 MB",
    );
    expect(say("chat/CHAT_MESSAGE_LENGTH", { max: "4000" })).toContain(
      "4.000 ký tự",
    );
  });

  it("drop a value that cannot be read", () => {
    expect(say("chat/CHAT_MESSAGE_LENGTH", { max: "many" })).not.toMatch(
      /many|NaN/,
    );
  });

  it("name why a voucher is refused", () => {
    expect(
      say("order/VOUCHER_REJECTED", {
        voucher_refusal: "VOUCHER_REFUSAL_EXPIRED",
      }),
    ).toContain("Mã giảm giá đã hết hạn.");
  });

  it("say whether an award is fixed or a limit", () => {
    const award = (fixed: string) =>
      say(
        "engagement/AWARD_INVALID",
        { award_fixed: fixed, award_limit: "150000" },
        "admin",
      );
    expect(award("true")).toContain("đúng 150.000đ");
    expect(award("false")).toContain("không quá 150.000đ");
  });

  it("never gives an amount that cannot be withdrawn as one that can", () => {
    const text = say(
      "payment/SELLER_BALANCE_SHORT",
      { balance: "500000" },
      "admin",
    );
    expect(text).toContain("Số dư ví là 500.000đ");
    expect(text).not.toContain("có thể rút");
  });

  it.each([
    ["order/RETURN_UNITS_TAKEN", "quantity_left", "Hãy bỏ sản phẩm này."],
    ["order/BUNDLE_OUT_OF_STOCK", "quantity_left", "Combo đã hết hàng."],
    ["order/FLASH_BUYER_LIMIT", "allowed", "Bạn đã mua đủ"],
  ])(
    "ask to remove, not to lower, when %s has none left",
    (key, name, want) => {
      const [domain, reason] = key.split("/");
      const err = refused(domain, reason, { [name]: "0" });
      expect(refusalText(err, "buyer")).toContain(want);
      for (const language of ["vi", "en"] as const) {
        expect(refusalText(err, "buyer", language)).not.toMatch(
          /\b0\b|giảm|Lower/,
        );
      }
    },
  );

  it("give the cause of a refused goodwill refund", () => {
    expect(say("order/ORDER_NOT_REFUNDABLE", {}, "admin")).toContain(
      "chưa trả tiền",
    );
    const cancel = say("order/CANCEL_ORDER_INSTEAD", {}, "admin");
    expect(cancel).toContain("không để lại gì để giao");
    expect(cancel).toContain("số tiền nhỏ hơn");
  });

  it("say that the reports of the cap are the open ones", () => {
    expect(say("engagement/REPORT_CAP_REACHED", { limit: "20" })).toContain(
      "20 báo cáo chờ xử lý",
    );
    for (const [key, words] of Object.entries(refusalsVi))
      if (key.startsWith("engagement/REPORT_"))
        expect(JSON.stringify(words), key).not.toMatch(/tố cáo/i);
  });

  it.each([
    [
      "identity/GROUP_LIMIT",
      { limit: "20" },
      "admin",
      "Mỗi nhân viên thuộc tối đa 20 nhóm. Hãy bỏ chọn bớt nhóm.",
      "Each staff member can be in at most 20 groups. Clear some of them.",
    ],
    [
      "identity/GROUP_LIMIT",
      {},
      "admin",
      "Nhân viên này được chọn quá nhiều nhóm. Hãy bỏ chọn bớt nhóm.",
      "Too many groups are chosen for this staff member. Clear some of them.",
    ],
    [
      "promotion.platform/VOUCHER_QUOTA_BELOW_CURRENT",
      { quota: "500", used: "20" },
      "admin",
      "Số lượt chỉ được tăng. Hiện là 500, đã dùng 20. Hãy nhập cao hơn 500.",
      "The quota can only go up. It is 500 now, with 20 used. Type more than 500.",
    ],
    [
      "promotion.platform/VOUCHER_QUOTA_BELOW_CURRENT",
      {},
      "admin",
      "Số lượt chỉ được tăng, không được giảm. Hãy tải lại trang và nhập cao hơn.",
      "The quota can only go up, not down. Reload the page and type more.",
    ],
    [
      "identity/OWNER_SHOPS",
      {},
      "admin",
      "Tài khoản này có mua hoặc bán hàng nên không chuyển thành nhân viên được.",
      "This account buys or sells, so it cannot become a staff account.",
    ],
    [
      "promotion.platform/CAMPAIGN_NOT_SCHEDULED",
      {},
      "seller",
      "Flash sale đã bắt đầu hoặc đã hủy nên không sửa hay hủy được. Hãy tải lại trang.",
      "The flash sale has started or was cancelled, so it cannot be changed or cancelled. Reload the page.",
    ],
  ] as const)(
    "state the real rule of %s with %j",
    (key, metadata, reader, vi, en) => {
      const [domain, reason] = key.split("/");
      const err = refused(domain, reason, metadata);
      expect(refusalText(err, reader, "vi")).toBe(vi);
      expect(refusalText(err, reader, "en")).toBe(en);
    },
  );

  it.each(["UNAVAILABLE", "RESERVATION_RELEASED"])(
    "add no second advice to the voucher refusal %s",
    (refusal) => {
      expect(
        say("order/VOUCHER_REJECTED", {
          voucher_refusal: `VOUCHER_REFUSAL_${refusal}`,
        }),
      ).not.toContain("Hãy bỏ mã");
    },
  );

  it("name both edit and delete for a locked listing", () => {
    expect(say("listing/LISTING_LOCKED", {}, "seller")).toContain(
      "sửa hoặc xóa",
    );
  });

  it("differ by reader where the advice differs", () => {
    const texts = (["buyer", "seller", "admin"] as const).map((reader) =>
      say("order/SHIP_FROM_UNKNOWN", {}, reader),
    );
    expect(new Set(texts).size).toBe(3);
  });

  it.each([
    ["an unknown reason", refused("order", "SOMETHING_NEW")],
    ["a reason of another domain", refused("chat", "PRICE_CHANGED")],
    ["a name of an object", refused("order", "constructor")],
    ["no reason", new ConnectError("raw server text", Code.Internal)],
    ["a thrown error", new Error("raw")],
  ])("are the generic text for %s", (_name, err) => {
    expect(refusalText(err, "buyer")).toBeUndefined();
    expect(errorText(err, "buyer")).toBe(GENERIC_ERROR_MESSAGE);
  });
});

describe("refusalTexts", () => {
  it("gives one text for each reason it has words for", () => {
    const err = new ConnectError("raw", Code.FailedPrecondition, undefined, [
      new ErrorInfo({ domain: "identity", reason: "OPEN_ORDERS" }),
      new ErrorInfo({ domain: "identity", reason: "SOMETHING_NEW" }),
      new ErrorInfo({ domain: "identity", reason: "WALLET_BALANCE" }),
    ]);
    expect(refusalTexts(err, "buyer")).toEqual([
      refusalsVi["identity/OPEN_ORDERS"],
      refusalsVi["identity/WALLET_BALANCE"],
    ]);
    expect(refusalTexts(new Error("raw"), "buyer")).toEqual([]);
  });
});

describe("reasonText", () => {
  it("reads a row by its key, and the generic text for a key without words", () => {
    expect(reasonText("identity/OPEN_ORDERS", "buyer")).toBe(
      refusalsVi["identity/OPEN_ORDERS"],
    );
    expect(reasonText("identity/NOPE", "buyer")).toBe(GENERIC_ERROR_MESSAGE);
  });
});
