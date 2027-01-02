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
    "do not ask to lower the quantity when %s has none left",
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
      "order/TOO_MANY_LINES",
      { max: "200" },
      "buyer",
      "Một yêu cầu trả hàng có tối đa 200 sản phẩm khác nhau. Hãy bỏ bớt và gửi phần còn lại trong yêu cầu khác.",
      "A return request takes at most 200 different products. Remove some and send the rest in another request.",
    ],
    [
      "order/TOO_MANY_LINES",
      {},
      "buyer",
      "Yêu cầu trả hàng có quá nhiều sản phẩm. Hãy bỏ bớt và gửi phần còn lại trong yêu cầu khác.",
      "The return request has too many products. Remove some and send the rest in another request.",
    ],
    [
      "order/RETURN_WINDOW_CLOSED",
      { ends_at: "2026-11-05T03:00:00Z", window_seconds: "1296000" },
      "buyer",
      "Đã hết thời hạn trả hàng (15 ngày kể từ khi đơn hoàn thành, đến 05/11/2026).",
      "The return time is over (15 days after the order was finished, until 05/11/2026).",
    ],
    [
      "order/RETURN_WINDOW_CLOSED",
      {},
      "buyer",
      "Đơn này không còn nhận yêu cầu trả hàng.",
      "This order no longer takes return requests.",
    ],
    [
      "order/TRACKING_CODE_IN_USE",
      {},
      "seller",
      "Chưa tạo được mã vận đơn cho đơn này. Hãy thử lại.",
      "No tracking code could be made for this order. Try again.",
    ],
    [
      "order/BUNDLE_OUT_OF_STOCK",
      { quantity_left: "3" },
      "buyer",
      "Combo chỉ còn 3 bộ, tính cả số đã có trong giỏ hàng của bạn.",
      "Only 3 bundles are left, including those already in your cart.",
    ],
    [
      "order/BUNDLE_OUT_OF_STOCK",
      { quantity_left: "0" },
      "buyer",
      "Combo đã hết hàng.",
      "The bundle is sold out.",
    ],
    [
      "order/BUNDLE_OUT_OF_STOCK",
      {},
      "buyer",
      "Combo không còn đủ hàng.",
      "The bundle does not have enough stock.",
    ],
    [
      "order/FLASH_BUYER_LIMIT",
      { allowed: "2" },
      "buyer",
      "Bạn chỉ còn mua được 2 sản phẩm với giá flash sale. Vui lòng giảm số lượng trong giỏ hàng.",
      "You can buy only 2 more at the flash sale price. Lower the quantity in the cart.",
    ],
    [
      "order/FLASH_BUYER_LIMIT",
      { allowed: "0" },
      "buyer",
      "Bạn đã mua đủ số sản phẩm giá flash sale cho mỗi người. Hãy tải lại trang để xem giá thường.",
      "You already bought the flash sale limit per person. Reload the page to see the regular price.",
    ],
    [
      "order/FLASH_BUYER_LIMIT",
      {},
      "buyer",
      "Số lượng vượt quá giới hạn flash sale cho mỗi người. Hãy giảm số lượng, hoặc tải lại trang để xem giá mới.",
      "The quantity is over the flash sale limit per person. Lower it, or reload the page to see the new price.",
    ],
    [
      "order/OUT_OF_STOCK",
      {},
      "buyer",
      "Chưa giữ được hàng cho đơn này, có thể do sản phẩm không còn đủ số lượng. Hãy thử lại hoặc giảm số lượng.",
      "The products could not be held for this order, perhaps because there is not enough stock. Try again or lower the quantity.",
    ],
    [
      "order/VARIANT_REQUIRED",
      {},
      "buyer",
      "Có sản phẩm cần chọn phân loại. Hãy chọn ở trang sản phẩm. Nếu sản phẩm đã có trong giỏ hàng, hãy bỏ ra rồi thêm lại.",
      "A product needs a variant. Choose it on the product page. If the product is already in the cart, remove it and add it again.",
    ],
    [
      "order/VARIANT_UNKNOWN",
      {},
      "buyer",
      "Phân loại đã chọn không còn bán. Hãy chọn phân loại khác ở trang sản phẩm. Nếu sản phẩm đã có trong giỏ hàng, hãy bỏ ra trước.",
      "The chosen variant is no longer sold. Choose another on the product page. If the product is already in the cart, remove it first.",
    ],
    [
      "order/ORDER_NOT_DELIVERED",
      {},
      "buyer",
      "Đơn hàng chưa được đơn vị vận chuyển ghi nhận là đã giao. Hãy thử lại sau khi đơn chuyển sang đã giao.",
      "The carrier has not recorded this order as delivered yet. Try again once it shows as delivered.",
    ],
    [
      "order/REFUND_ABOVE_REST",
      { goods_left: "100000", shipping_left: "20000" },
      "admin",
      "Chỉ còn hoàn được 100.000đ tiền hàng và 20.000đ phí ship, không tính phần đang giữ cho yêu cầu trả hàng (đơn tiền mặt: cả yêu cầu đã từ chối mà người mua còn khiếu nại được).",
      "Only 100,000đ of goods and 20,000đ of shipping can still be refunded, without the part held for return requests (cash orders: also rejected requests that the buyer can still dispute).",
    ],
    [
      "order/REFUND_ABOVE_REST",
      {},
      "admin",
      "Số tiền hoàn vượt quá phần còn lại. Hãy tải lại trang và nhập lại.",
      "The refund is above what is left. Reload the page and type it again.",
    ],
    [
      "order/VOUCHER_REJECTED",
      { voucher_refusal: "VOUCHER_REFUSAL_EXPIRED" },
      "buyer",
      "Mã giảm giá đã hết hạn. Hãy bỏ mã hoặc chọn mã khác.",
      "This voucher code has expired. Remove it or choose another.",
    ],
    [
      "order/VOUCHER_REJECTED",
      { voucher_refusal: "VOUCHER_REFUSAL_UNAVAILABLE" },
      "buyer",
      "Không kiểm tra được mã giảm giá. Vui lòng thử lại.",
      "The voucher code could not be checked. Please try again.",
    ],
    [
      "order/VOUCHER_REJECTED",
      { voucher_refusal: "VOUCHER_REFUSAL_RESERVATION_RELEASED" },
      "buyer",
      "Lượt giữ mã giảm giá đã hết hiệu lực. Vui lòng áp dụng lại.",
      "The hold on this voucher code has ended. Please apply it again.",
    ],
    [
      "order/VOUCHER_REJECTED",
      {},
      "buyer",
      "Chưa áp dụng được mã giảm giá cho đơn này. Hãy đặt hàng lại, hoặc bỏ mã.",
      "The voucher could not be applied to this order. Order again, or remove it.",
    ],
    [
      "order/CART_EMPTY",
      {},
      "buyer",
      "Không còn sản phẩm nào đã chọn để đặt. Hãy quay lại giỏ hàng để kiểm tra.",
      "None of the chosen products is left to order. Go back to the cart and check.",
    ],
    [
      "order/LISTING_NOT_FOUND",
      {},
      "buyer",
      "Có sản phẩm không còn được bán. Nếu sản phẩm đó ở trong giỏ hàng, hãy bỏ ra rồi thử lại.",
      "A product is no longer sold. If it is in your cart, remove it and try again.",
    ],
    [
      "order/BUNDLE_UNAVAILABLE",
      {},
      "buyer",
      "Combo này hiện không mua được. Bạn có thể mua riêng những sản phẩm còn bán.",
      "This bundle cannot be bought now. You can buy the products that are still sold one by one.",
    ],
    [
      "promotion.platform/AD_BUDGET_SPENT",
      { bid: "2000", budget: "10000", spent: "9000" },
      "seller",
      "Đã chi 9.000đ trên 10.000đ, phần còn lại không đủ cho một lượt nhấp 2.000đ. Hãy tạo chiến dịch mới.",
      "9,000đ of 10,000đ is spent; the rest does not pay one click of 2,000đ. Create a new campaign.",
    ],
    [
      "promotion.platform/AD_BUDGET_SPENT",
      {},
      "seller",
      "Ngân sách còn lại không đủ cho một lượt nhấp. Hãy tạo chiến dịch mới.",
      "The budget left does not pay one click. Create a new campaign.",
    ],
    [
      "promotion.platform/CAMPAIGN_NOT_SCHEDULED",
      {},
      "seller",
      "Flash sale đã bắt đầu nên không hủy được nữa.",
      "The flash sale has started, so it can no longer be cancelled.",
    ],
    [
      "promotion.platform/CAMPAIGN_NOT_SCHEDULED",
      {},
      "admin",
      "Flash sale đã bắt đầu hoặc đã hủy nên không sửa được. Hãy tải lại trang.",
      "The flash sale has started or was cancelled, so it cannot be edited. Reload the page.",
    ],
    [
      "promotion.platform/VOUCHER_OF_SHOP",
      {},
      "admin",
      "Đây là mã của shop nên không xóa được.",
      "This is a shop voucher, so it cannot be deleted.",
    ],
    [
      "promotion.platform/VOUCHER_BOUND",
      {},
      "admin",
      "Mã này được cấp riêng cho một người nên không xóa được.",
      "This voucher belongs to one person, so it cannot be deleted.",
    ],
    [
      "promotion.platform/VOUCHER_PER_USER_LIMIT_INVALID",
      { max: "1000" },
      "admin",
      "Số lượt mỗi người tối đa là 1.000. Nhập 0 nếu không giới hạn.",
      "The limit per person is at most 1,000. Type 0 for no limit.",
    ],
    [
      "promotion.platform/VOUCHER_PER_USER_LIMIT_INVALID",
      {},
      "admin",
      "Số lượt mỗi người không hợp lệ. Hãy nhập lại.",
      "The limit per person is not valid. Type it again.",
    ],
    [
      "promotion.platform/FLASH_SALE_BUYER_LIMIT_INVALID",
      {},
      "admin",
      "Giới hạn mỗi người mua phải là số nguyên dương. Để trống nếu không giới hạn.",
      "The limit per buyer must be a positive whole number. Leave it empty for no limit.",
    ],
    [
      "promotion.platform/FLASH_SALE_LISTING_NOT_FOUND",
      {},
      "seller",
      "Không tìm thấy sản phẩm cho flash sale. Hãy chọn sản phẩm khác.",
      "The product for the flash sale was not found. Choose another.",
    ],
    [
      "promotion.platform/FLASH_SALE_LISTING_NOT_FOUND",
      {},
      "admin",
      "Không tìm thấy tin đăng của flash sale này.",
      "The listing of this flash sale was not found.",
    ],
    [
      "promotion.platform/CAMPAIGN_KEY_TAKEN",
      {},
      "admin",
      "Lần gửi trước đã tạo một flash sale với nội dung khác. Hãy kiểm tra danh sách flash sale trước khi tạo lại.",
      "The earlier request already created a flash sale with other content. Check the list of flash sales before you create another.",
    ],
    [
      "promotion.platform/VOUCHER_NEW_USER_RULES_FIXED",
      {},
      "admin",
      "Mã chào mừng do hệ thống cấp nên không đổi được số lượt mỗi người và điều kiện khách mới.",
      "The system issues this welcome voucher, so its limit per person and its new-customer rule cannot change.",
    ],
    [
      "promotion.platform/LISTING_UNAVAILABLE",
      {},
      "seller",
      "Chưa kiểm tra được sản phẩm do hệ thống đang gián đoạn. Vui lòng thử lại sau.",
      "The product could not be checked. Try again later.",
    ],
    [
      "promotion.platform/LISTING_UNAVAILABLE",
      {},
      "admin",
      "Chưa kiểm tra được tin đăng vì dịch vụ tin đăng đang tạm ngưng. Vui lòng thử lại sau.",
      "The listing could not be checked. Try again later.",
    ],
    [
      "referral/ALREADY_REDEEMED",
      {},
      "buyer",
      "Tài khoản của bạn đã được gắn với một người giới thiệu nên không nhập thêm mã được.",
      "Your account is already linked to a referrer, so you cannot enter another code.",
    ],
    [
      "verification/DOCUMENT_CHANGED",
      {},
      "admin",
      "Giấy tờ đã bị thay đổi hoặc bị xóa sau khi gửi nên không duyệt được. Hãy từ chối để người bán nộp lại.",
      "A document was changed or removed after it was sent, so it cannot be approved. Reject it so that the seller can send it again.",
    ],
    [
      "verification/DOCUMENT_MISMATCH",
      {},
      "seller",
      "Tệp tải lên bị lỗi. Hãy chọn lại tệp rồi gửi.",
      "The file was not uploaded correctly. Choose it again and send.",
    ],
    [
      "verification/DOCUMENT_NOT_UPLOADED",
      {},
      "seller",
      "Giấy tờ chưa tải lên xong. Hãy tải lại tệp rồi gửi.",
      "A document has not finished uploading. Upload it again.",
    ],
    [
      "verification/UPLOAD_GRANT_INVALID",
      {},
      "seller",
      "Tệp này không dùng được hoặc đã được gửi rồi. Hãy tải lại trang để xem hồ sơ.",
      "This file cannot be used or was already sent. Reload the page to see your submission.",
    ],
    [
      "verification/UPLOAD_GRANT_LIMIT",
      { limit: "10" },
      "seller",
      "Bạn đã bắt đầu tải tệp 10 lần mà chưa gửi được hồ sơ. Hãy thử lại sau khoảng 15 phút.",
      "You started 10 uploads without sending them for review. Try again in about 15 minutes.",
    ],
    [
      "verification/UPLOAD_GRANT_LIMIT",
      {},
      "seller",
      "Bạn đã bắt đầu tải tệp nhiều lần mà chưa gửi được hồ sơ. Hãy thử lại sau khoảng 15 phút.",
      "You started many uploads without sending them for review. Try again in about 15 minutes.",
    ],
    [
      "verification/UPLOAD_SIZE_INVALID",
      { limit: "5242880" },
      "seller",
      "Tệp không được rỗng và tối đa 5 MB. Hãy chọn tệp khác.",
      "The file must not be empty and must be at most 5 MB. Choose another.",
    ],
    [
      "verification/UPLOAD_SIZE_INVALID",
      {},
      "seller",
      "Tệp bị rỗng hoặc quá lớn. Hãy chọn tệp khác.",
      "The file is empty or too large. Choose another.",
    ],
    [
      "verification/UPLOAD_TYPE_INVALID",
      {},
      "seller",
      "Chỉ nhận ảnh JPG, PNG hoặc tệp PDF. Hãy chọn tệp khác.",
      "Only JPG, PNG and PDF files are accepted. Choose another file.",
    ],
    [
      "identity/EMPLOYMENT_NOT_ENDED",
      {},
      "admin",
      "Nhân viên này đang làm việc nên không cần khôi phục. Hãy tải lại trang.",
      "This person already works here, so there is nothing to restore. Reload the page.",
    ],
    [
      "identity/WALLET_DEBT",
      {},
      "buyer",
      "Chưa thể xóa tài khoản: ví đang âm.",
      "The account cannot be deleted yet: the wallet is below zero.",
    ],
    [
      "identity/WORK_ACCOUNT_NOT_DELETABLE",
      {},
      "buyer",
      "Tài khoản nhân viên hoặc chủ sàn không xóa được.",
      "A staff or owner account cannot be deleted.",
    ],
    [
      "identity/WORK_ACCOUNT_TARGET",
      {},
      "admin",
      "Đây là tài khoản nhân viên hoặc chủ sàn. Chỉ chủ sàn thay đổi được, ở trang Nhân viên.",
      "This is a staff or owner account. Only an owner can change it, on the staff page.",
    ],
    [
      "identity/PRIVACY_POLICY_OUTDATED",
      {},
      "buyer",
      "Chính sách bảo mật đã được cập nhật. Vui lòng tải lại trang và đồng ý lại.",
      "The privacy policy changed. Reload the page and accept again.",
    ],
    [
      "identity/MAIL_LIMIT",
      {
        limit: "10",
        retry_at: "2026-11-05T03:00:00Z",
        window_seconds: "1296000",
      },
      "buyer",
      "Chưa gửi thêm email được. Hãy thử lại sau 10:00:00 5/11/2026.",
      "Another email cannot be sent yet. Try again after 10:00:00 5/11/2026.",
    ],
    [
      "identity/MAIL_LIMIT",
      {},
      "buyer",
      "Chưa gửi thêm email được. Hãy đợi một lúc rồi thử lại.",
      "Another email cannot be sent yet. Wait a while and try again.",
    ],
    [
      "identity/ACCOUNT_NOT_ACTIVE",
      {},
      "seller",
      "Tài khoản đang bị hạn chế hoặc bị khóa nên chưa mở được kênh người bán.",
      "The account is restricted or locked, so the seller app cannot be opened yet.",
    ],
    [
      "identity/ACCOUNT_LOCKED",
      {},
      "admin",
      "Tài khoản đã bị khóa. Hãy liên hệ chủ sàn.",
      "The account is locked. Contact an owner of the platform.",
    ],
    [
      "identity/ACCOUNT_LOCKED",
      {},
      "shipping",
      "Tài khoản đã bị khóa. Hãy liên hệ chủ sàn.",
      "The account is locked. Contact an owner of the platform.",
    ],
    [
      "identity/ACCOUNT_LOCKED",
      {},
      "buyer",
      "Tài khoản đã bị khóa nên không đăng nhập được.",
      "The account is locked, so you cannot sign in.",
    ],
    [
      "identity/PASSWORD_LENGTH_INVALID",
      { max: "72", min: "4" },
      "admin",
      "Mật khẩu phải từ 4 đến 72 ký tự, mỗi chữ có dấu tính là 2 hoặc 3 ký tự. Hãy nhập lại.",
      "The password must have 4 to 72 characters; a letter with accents counts as 2 or 3. Type it again.",
    ],
    [
      "identity/PASSWORD_LENGTH_INVALID",
      {},
      "admin",
      "Mật khẩu quá ngắn hoặc quá dài. Hãy nhập lại.",
      "The password is too short or too long. Type it again.",
    ],
    [
      "identity/OWN_PASSWORD_RESET",
      {},
      "admin",
      "Bạn không thể cấp mật khẩu mới cho chính mình.",
      "You cannot issue a new password for yourself.",
    ],
    [
      "identity/LOGIN_BACKOFF",
      { retry_at: "2026-11-05T03:00:00Z" },
      "buyer",
      "Số điện thoại hoặc email này vừa bị đăng nhập sai nhiều lần. Hãy thử lại sau 10:00:00 5/11/2026.",
      "There were too many wrong tries for this phone number or email. Try again after 10:00:00 5/11/2026.",
    ],
    [
      "identity/LOGIN_BACKOFF",
      {},
      "buyer",
      "Số điện thoại hoặc email này vừa bị đăng nhập sai nhiều lần. Hãy đợi khoảng nửa phút rồi thử lại.",
      "There were too many wrong tries for this phone number or email. Wait about half a minute and try again.",
    ],
    [
      "identity/DISPLAY_NAME_INVALID",
      { limit: "10" },
      "buyer",
      "Tên hiển thị dài tối đa 10 ký tự và không có ký tự ẩn. Hãy tự gõ lại tên.",
      "The display name has at most 10 characters and no hidden characters. Type it again by hand.",
    ],
    [
      "identity/DISPLAY_NAME_INVALID",
      {},
      "buyer",
      "Tên hiển thị không hợp lệ. Hãy nhập lại.",
      "The display name is not valid. Type it again.",
    ],
    [
      "identity/LAST_OWNER",
      {},
      "admin",
      "Không còn chủ sàn nào khác đang hoạt động. Hãy đặt người khác làm chủ sàn trước.",
      "There is no other active owner. Make somebody else an owner first.",
    ],
    [
      "identity/NOT_ACTIVE_OWNER",
      {},
      "admin",
      "Chỉ chủ sàn đang hoạt động được làm việc này. Hãy nhờ một chủ sàn.",
      "Only an active owner can do this. Ask an owner.",
    ],
    [
      "identity/STAFF_IS_OWNER",
      {},
      "admin",
      "Người này đang là chủ sàn. Hãy cho thôi làm chủ sàn trước.",
      "This person is an owner. Remove the ownership first.",
    ],
    [
      "identity/OWNER_NOT_ELIGIBLE",
      {},
      "admin",
      "Chỉ nhân viên đang làm việc, không mua bán bằng tài khoản này, mới làm chủ sàn được. Hãy chọn người khác.",
      "Only active staff whose account does not buy or sell can become an owner. Choose somebody else.",
    ],
    [
      "listing/PLAN_LISTING_LIMIT",
      { limit: "10" },
      "seller",
      "Gói hiện tại chỉ cho 10 sản phẩm, tính cả bản nháp và tin đang ẩn. Hãy xóa bớt hoặc nâng cấp gói.",
      "Your plan allows 10 listings, drafts and hidden ones included. Delete some or upgrade.",
    ],
    [
      "listing/PLAN_LISTING_LIMIT",
      {},
      "seller",
      "Gói hiện tại đã đủ số sản phẩm, tính cả bản nháp và tin đang ẩn. Hãy xóa bớt hoặc nâng cấp gói.",
      "Your plan has no room for more listings, drafts and hidden ones included. Delete some or upgrade.",
    ],
    [
      "listing/PLAN_FEATURED_LIMIT",
      { limit: "10" },
      "seller",
      "Gói hiện tại chỉ ghim được 10 sản phẩm nổi bật. Hãy bỏ bớt hoặc nâng cấp gói.",
      "Your plan allows 10 featured products. Remove some or upgrade.",
    ],
    [
      "listing/PLAN_FEATURED_LIMIT",
      { limit: "0" },
      "seller",
      "Gói hiện tại không có mục sản phẩm nổi bật. Hãy bỏ hết sản phẩm nổi bật hoặc nâng cấp gói.",
      "Your plan has no featured products. Remove all of them or upgrade.",
    ],
    [
      "listing/PLAN_FEATURED_LIMIT",
      {},
      "seller",
      "Số sản phẩm nổi bật vượt mức của gói hiện tại. Hãy bỏ bớt hoặc nâng cấp gói.",
      "You chose more featured products than your plan allows. Remove some or upgrade.",
    ],
    [
      "listing/VARIANT_RESERVED",
      {},
      "seller",
      "Có khách đang đặt mua phân loại này nên chưa xóa được. Hãy thử lại sau ít phút.",
      "A buyer is ordering this variant now, so it cannot be removed yet. Try again in a few minutes.",
    ],
    [
      "listing/LISTING_CHANGED",
      {},
      "admin",
      "Tin đăng vừa được thay đổi. Hãy tải lại trang và xem lại tin trước khi quyết định.",
      "The listing was just changed. Reload the page and check it again before you decide.",
    ],
    [
      "listing/LISTING_CHANGED",
      {},
      "seller",
      "Tin đăng vừa được thay đổi ở nơi khác. Hãy tải lại trang rồi thử lại.",
      "The listing was changed elsewhere. Reload the page and try again.",
    ],
    [
      "listing/STOCK_BELOW_ZERO",
      {},
      "seller",
      "Tồn kho đã giảm sau khi bạn mở trang, nên mức điều chỉnh này làm tồn kho âm. Hãy tải lại trang và nhập lại.",
      "The stock fell after you opened the page, so this adjustment would take it below zero. Reload the page and type it again.",
    ],
    [
      "listing/VARIANT_TEXT_INVALID",
      { max: "30" },
      "seller",
      "Màu sắc hoặc kích cỡ tự nhập phải có từ 1 đến 30 ký tự, không có dấu tab hay xuống dòng. Hãy nhập lại.",
      "A color or size that you type must have 1 to 30 characters, without tabs or line breaks. Type it again.",
    ],
    [
      "listing/VARIANT_TEXT_INVALID",
      {},
      "seller",
      "Màu sắc hoặc kích cỡ tự nhập không hợp lệ. Hãy nhập lại.",
      "The color or size that you typed is not valid. Type it again.",
    ],
    [
      "listing/BRAND_OTHER_TOO_LONG",
      { max: "50" },
      "seller",
      "Tên thương hiệu dài tối đa 50 ký tự, không có dấu tab hay xuống dòng. Hãy nhập lại.",
      "The brand name has at most 50 characters, without tabs or line breaks. Type it again.",
    ],
    [
      "listing/BRAND_OTHER_TOO_LONG",
      {},
      "seller",
      "Tên thương hiệu quá dài hoặc có dấu tab, xuống dòng. Hãy nhập lại.",
      "The brand name is too long or has tabs or line breaks. Type it again.",
    ],
    [
      "shop/SUSPEND_NOTE_CHARACTERS",
      {},
      "admin",
      "Ghi chú không được xuống dòng hoặc có dấu tab. Hãy viết liền một dòng.",
      "The note must not have line breaks or tabs. Write it on one line.",
    ],
    [
      "shop/SHOP_NAME_REFUSED",
      {},
      "seller",
      "Tên shop không được có số điện thoại, email, đường link hoặc từ bị cấm. Hãy đặt tên khác.",
      "The shop name must not have a phone number, an email, a link or a forbidden word. Choose another.",
    ],
    [
      "shop/SHOP_TAGLINE_REFUSED",
      {},
      "seller",
      "Khẩu hiệu không được có số điện thoại, email, đường link hoặc từ bị cấm. Hãy sửa lại.",
      "The tagline must not have a phone number, an email, a link or a forbidden word. Change it.",
    ],
    [
      "shop/SLUG_INVALID",
      { max: "40", min: "3" },
      "seller",
      "Đường dẫn shop gồm 3 đến 40 ký tự: chữ thường không dấu, số và dấu gạch ngang đơn ở giữa.",
      "The shop address has 3 to 40 characters: lower case letters without accents, digits and single hyphens between them.",
    ],
    [
      "shop/SLUG_INVALID",
      {},
      "seller",
      "Đường dẫn shop không hợp lệ. Chỉ dùng chữ thường không dấu, số và dấu gạch ngang đơn ở giữa.",
      "The shop address is not valid. Use lower case letters without accents, digits and single hyphens between them.",
    ],
    [
      "payment/PAYOUT_ACCOUNT_ERASED",
      {},
      "admin",
      "Tài khoản nhận tiền đã bị xóa, chỉ có thể từ chối.",
      "The receiving account is erased; you can only reject.",
    ],
    [
      "payment/PAYOUT_ACCOUNT_ERASED",
      {},
      "seller",
      "Tài khoản của bạn đã bị xóa nên không thể rút tiền.",
      "Your account is erased, so money cannot be withdrawn.",
    ],
    [
      "payment/PAYOUT_ACCOUNT_NAME_INVALID",
      { max_length: "128" },
      "seller",
      "Tên chủ tài khoản tối đa 128 ký tự và không dùng chữ cái đặc biệt. Hãy nhập tên không dấu.",
      "The holder name has at most 128 characters and no special letters. Type it without accents.",
    ],
    [
      "payment/PAYOUT_ACCOUNT_NAME_INVALID",
      {},
      "seller",
      "Tên chủ tài khoản quá dài hoặc có chữ cái đặc biệt. Hãy nhập tên không dấu.",
      "The holder name is too long or has a special letter. Type it without accents.",
    ],
    [
      "payment/ADJUSTMENT_SELLER_ERASED",
      {},
      "admin",
      "Người bán đã xóa tài khoản nên không thể cộng tiền vào ví, trừ khi ghi nhận trả nợ hoặc xóa nợ không quá khoản nợ hiện tại.",
      "The seller erased the account, so no money can be added to the wallet, except a repaid debt or a write-off up to the current debt.",
    ],
    [
      "payment/ADJUSTMENT_ALREADY_MADE",
      {},
      "admin",
      "Bút toán hoặc sai lệch này đã được điều chỉnh, hoặc đơn hay yêu cầu rút tiền này đã được điều chỉnh sau lần đối soát gần nhất. Hãy xem Điều chỉnh ví của người bán này.",
      "This entry or mismatch was already adjusted, or its order or payout was adjusted after the last reconciliation. Look at the adjustments of this seller.",
    ],
    [
      "payment/ADJUSTMENT_TARGET_UNKNOWN",
      {},
      "admin",
      "Không tìm thấy người bán hoặc bút toán này, hoặc sai lệch đã hết, không thuộc người bán này hay chưa được hai lần đối soát xác nhận. Hãy tải lại trang.",
      "The seller or entry was not found, or the mismatch is gone, is not of this seller or is not confirmed by two runs. Reload the page.",
    ],
    [
      "payment/ADJUSTMENT_OTHER_ITEM_OPEN",
      {},
      "admin",
      "Đơn này còn sai lệch khác chưa sửa. Hãy sửa sai lệch đó trước, rồi đợi lần đối soát hằng đêm tiếp theo.",
      "This order has another open mismatch. Fix it first, then wait for the next nightly reconciliation.",
    ],
    [
      "payment/ADJUSTMENT_BOOKING_MISSING",
      {},
      "admin",
      "Khoản này chưa được ghi vào ví. Không điều chỉnh ví; hãy báo kỹ thuật gửi lại sự kiện.",
      "This is not booked in the wallet yet. Do not adjust; ask engineering to send the event again.",
    ],
    [
      "payment/ADJUSTMENT_KEY_TAKEN",
      {},
      "admin",
      "Biểu mẫu này đã được ghi trước đó với nội dung khác. Hãy xem Điều chỉnh ví của người bán này trước khi ghi lại.",
      "This form was already booked with other content. Look at the adjustments of this seller before you book again.",
    ],
    [
      "payment/ADJUSTMENT_ABOVE_DEBT",
      { debt: "50000" },
      "admin",
      "Không thể xóa nhiều hơn khoản nợ hiện tại (50.000đ). Hãy nhập lại.",
      "You cannot write off more than the debt (50,000đ). Type it again.",
    ],
    [
      "payment/ADJUSTMENT_ABOVE_DEBT",
      { debt: "0" },
      "admin",
      "Người bán không còn nợ, không có gì để xóa.",
      "The seller has no debt now, so there is nothing to write off.",
    ],
    [
      "payment/ADJUSTMENT_ABOVE_DEBT",
      {},
      "admin",
      "Không thể xóa nhiều hơn khoản nợ hiện tại.",
      "You cannot write off more than the debt.",
    ],
    [
      "payment/PAYOUT_MONEY_IS_BACK",
      {},
      "admin",
      "Khoản này đã được ghi là không thành công. Tiền đã trở lại ví người bán, hoặc nằm ở Agora nếu lúc đó người bán đã xóa tài khoản. Nếu bạn đã chuyển tiền và tiền đã trở lại ví, hãy điều chỉnh ví để trừ lại số tiền này.",
      "This payout is recorded as failed. The money is back in the seller wallet, or with Agora if the seller had erased the account by then. If you already sent it and the money is back in the wallet, adjust the wallet to take this amount out again.",
    ],
    [
      "payment/INSUFFICIENT_BALANCE",
      { balance: "100000" },
      "seller",
      "Số dư ví hiện là 100.000đ, không đủ để rút số tiền này.",
      "The balance is 100,000đ, not enough for this amount.",
    ],
    [
      "payment/INSUFFICIENT_BALANCE",
      {},
      "seller",
      "Số dư không đủ để rút số tiền này.",
      "The balance is not enough for this amount.",
    ],
    [
      "chat/CHAT_PAYLOAD_REFUSED",
      {},
      "buyer",
      "Tin nhắn không gửi kèm được nội dung này. Hãy chỉ gửi chữ.",
      "A message cannot carry this attachment. Send text only.",
    ],
    [
      "eval/AUDIENCE_REQUIRED",
      {},
      "admin",
      "Hãy chọn đối tượng: dữ liệu tổng hợp, dữ liệu thực hoặc cả hai.",
      "Choose the source of the data: synthetic, real or both.",
    ],
    [
      "engagement/PICTURE_NOT_UPLOADED",
      {},
      "buyer",
      "Có ảnh chưa tải lên xong hoặc đã tải lên quá lâu. Hãy tải ảnh lên lại rồi gửi.",
      "A picture did not finish uploading or was uploaded too long ago. Upload it again and send.",
    ],
    [
      "engagement/PICTURE_SIZE",
      { max_bytes: "5242880" },
      "buyer",
      "Ảnh không được trống và không quá 5 MB. Hãy chọn ảnh khác.",
      "The picture must not be empty and must be at most 5 MB. Choose another one.",
    ],
    [
      "engagement/PICTURE_SIZE",
      {},
      "buyer",
      "Ảnh trống hoặc quá lớn. Hãy chọn ảnh khác.",
      "The picture is empty or too large. Choose another one.",
    ],
    [
      "engagement/PICTURE_UPLOAD_LIMIT",
      { limit: "30" },
      "buyer",
      "Bạn đang có 30 ảnh đã chọn nhưng chưa gửi kèm đánh giá hay khiếu nại. Hãy thử lại sau vài giờ.",
      "You have 30 pictures that you chose but did not send with a review or a dispute. Try again in a few hours.",
    ],
    [
      "engagement/PICTURE_UPLOAD_LIMIT",
      {},
      "buyer",
      "Bạn đang có quá nhiều ảnh đã chọn nhưng chưa gửi. Hãy thử lại sau vài giờ.",
      "You have too many pictures that you chose but did not send. Try again in a few hours.",
    ],
    [
      "engagement/REVIEW_NOT_ELIGIBLE",
      {},
      "buyer",
      "Bạn chỉ đánh giá được sản phẩm trong đơn đã hoàn thành của mình.",
      "You can only review a product from your own completed order.",
    ],
    [
      "engagement/REVIEW_TEXT_REFUSED",
      {},
      "buyer",
      "Nội dung có số điện thoại, email, đường dẫn hoặc từ ngữ không được phép. Hãy sửa rồi gửi lại.",
      "The text has a phone number, an email address, a link or a word that is not allowed. Change it and send again.",
    ],
    [
      "engagement/QA_TEXT_REFUSED",
      {},
      "buyer",
      "Nội dung có số điện thoại, email, đường dẫn hoặc từ ngữ không được phép. Hãy sửa rồi gửi lại.",
      "The text has a phone number, an email address, a link or a word that is not allowed. Change it and send again.",
    ],
    [
      "engagement/DISPUTE_NOT_ALLOWED",
      {},
      "buyer",
      "Hiện không khiếu nại được khoản này. Hãy tải lại trang để xem trạng thái mới.",
      "This cannot be disputed at the moment. Reload the page to see the current state.",
    ],
    [
      "engagement/DISPUTE_TRANSITION_NOT_ALLOWED",
      {},
      "admin",
      "Khiếu nại này chưa được điều tra. Hãy bắt đầu điều tra trước khi ra phán quyết.",
      "This dispute is not under investigation yet. Start the investigation before you rule.",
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
