import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { addToCartAction } from "@/features/cart/actions";
import { shoppingAssistant } from "@/lib/gateway/ai";
import { makeClients } from "@/lib/gateway/client";
import { getListing } from "@/lib/gateway/listings";
import { getToken } from "@/lib/gateway/session";

import {
  askAssistantAction,
  buyNowFromAssistantAction,
  recordAssistantFeedbackAction,
} from "./actions";

vi.mock("@/lib/gateway/ai", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/gateway/ai")>()),
  shoppingAssistant: vi.fn(),
}));
vi.mock("@/lib/gateway/client", () => ({ makeClients: vi.fn() }));
vi.mock("@/lib/gateway/listings", () => ({ getListing: vi.fn() }));
vi.mock("@/features/cart/actions", () => ({ addToCartAction: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getToken: vi.fn(),
  SESSION_COOKIE: "session",
}));

const GENERIC = "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.";

beforeEach(() => vi.clearAllMocks());

describe("askAssistantAction", () => {
  it("rejects an empty query without hitting the gateway", async () => {
    const res = await askAssistantAction("   ");
    expect(res).toEqual({ ok: false, message: "Nhập câu hỏi trước." });
    expect(shoppingAssistant).not.toHaveBeenCalled();
  });

  it("returns the reply on success and trims the query", async () => {
    const reply = {
      replyText: "hi",
      productCards: [],
      suggestedFollowups: [],
    };
    vi.mocked(shoppingAssistant).mockResolvedValue(reply);
    const res = await askAssistantAction("  find phones  ", ["ctx"]);
    expect(shoppingAssistant).toHaveBeenCalledWith("find phones", ["ctx"]);
    expect(res).toEqual({ ok: true, message: "", reply });
  });

  it("hides a ConnectError message on failure", async () => {
    vi.mocked(shoppingAssistant).mockRejectedValue(
      new ConnectError("rate limited", Code.ResourceExhausted),
    );
    const res = await askAssistantAction("q");
    expect(res.ok).toBe(false);
    expect(res.message).toBe(GENERIC);
  });

  it("uses a generic message for non-ConnectError failures", async () => {
    vi.mocked(shoppingAssistant).mockRejectedValue(new Error("boom"));
    const res = await askAssistantAction("q");
    expect(res).toEqual({ ok: false, message: GENERIC });
  });

  it("passes the reply provenance through unchanged", async () => {
    const reply = {
      replyText: "hi",
      productCards: [],
      suggestedFollowups: [],
      requestId: "r1",
      modelVersion: "mock:v1",
    };
    vi.mocked(shoppingAssistant).mockResolvedValue(reply);
    const res = await askAssistantAction("q");
    expect(res).toEqual({ ok: true, message: "", reply });
  });
});

describe("recordAssistantFeedbackAction", () => {
  function stubFeedback(rpc: ReturnType<typeof vi.fn>) {
    vi.mocked(makeClients).mockReturnValue({
      feedback: { recordAssistantFeedback: rpc },
    } as never);
    return rpc;
  }

  it("feedback action rejects without a session", async () => {
    vi.mocked(getToken).mockReturnValue(undefined as never);
    const rpc = stubFeedback(vi.fn().mockResolvedValue({ stored: true }));
    const res = await recordAssistantFeedbackAction("req-1", true);
    expect(res.ok).toBe(false);
    expect(rpc).not.toHaveBeenCalled();
  });

  it("stored false counts as success", async () => {
    vi.mocked(getToken).mockReturnValue("tok" as never);
    const rpc = stubFeedback(vi.fn().mockResolvedValue({ stored: false }));
    const res = await recordAssistantFeedbackAction("req-1", true);
    expect(res.ok).toBe(true);
    expect(rpc).toHaveBeenCalledTimes(1);
    expect(rpc.mock.calls[0][0]).toMatchObject({
      requestId: "req-1",
      helpful: true,
    });
  });

  it("stored true counts as success", async () => {
    vi.mocked(getToken).mockReturnValue("tok" as never);
    stubFeedback(vi.fn().mockResolvedValue({ stored: true }));
    const res = await recordAssistantFeedbackAction("req-2", false);
    expect(res.ok).toBe(true);
  });

  it("a gateway error is swallowed into ok false", async () => {
    vi.mocked(getToken).mockReturnValue("tok" as never);
    stubFeedback(
      vi.fn().mockRejectedValue(new ConnectError("boom", Code.Unavailable)),
    );
    const res = await recordAssistantFeedbackAction("req-1", true);
    expect(res.ok).toBe(false);
  });
});

describe("buyNowFromAssistantAction", () => {
  const listing = {
    id: "lst_1",
    title: "Tai nghe A",
    price: 1000,
    categoryId: "audio",
    stock: 5,
    variants: [],
  };
  const found = (over: Record<string, unknown> = {}) =>
    vi.mocked(getListing).mockResolvedValue({ ...listing, ...over } as never);

  it("adds one unit and answers the line of the cart", async () => {
    found();
    vi.mocked(addToCartAction).mockResolvedValue({
      ok: true,
      data: { itemId: "line_7" },
    });
    expect(await buyNowFromAssistantAction("lst_1")).toEqual({
      ok: true,
      itemId: "line_7",
      title: "Tai nghe A",
      price: 1000,
      categoryId: "audio",
    });
    expect(addToCartAction).toHaveBeenCalledWith("lst_1", undefined, 1);
  });

  it.each([
    ["needs a variant", { variants: [{ id: "v1" }] }],
    ["has no stock", { stock: 0 }],
  ])("adds nothing when the listing %s", async (_, over) => {
    found(over);
    expect(await buyNowFromAssistantAction("lst_1")).toEqual({
      ok: false,
      openListing: true,
    });
    expect(addToCartAction).not.toHaveBeenCalled();
  });

  it("refuses a listing that is no longer sold", async () => {
    vi.mocked(getListing).mockResolvedValue(null);
    expect(await buyNowFromAssistantAction("lst_1")).toEqual({
      ok: false,
      error: "Sản phẩm không còn được bán.",
    });
    expect(addToCartAction).not.toHaveBeenCalled();
  });

  it("tells that the caller is a guest", async () => {
    found();
    vi.mocked(addToCartAction).mockResolvedValue({
      ok: false,
      error: "Chưa đăng nhập",
      unauthenticated: true,
    });
    expect(await buyNowFromAssistantAction("lst_1")).toEqual({
      ok: false,
      guest: true,
    });
  });

  it("passes the refusal of the service on", async () => {
    found();
    vi.mocked(addToCartAction).mockResolvedValue({
      ok: false,
      error: "Bạn không thể mua sản phẩm của chính mình.",
    });
    expect(await buyNowFromAssistantAction("lst_1")).toEqual({
      ok: false,
      error: "Bạn không thể mua sản phẩm của chính mình.",
    });
  });

  it("hides the text of a failed read", async () => {
    vi.mocked(getListing).mockRejectedValue(
      new ConnectError("internal detail", Code.Unavailable),
    );
    const res = await buyNowFromAssistantAction("lst_1");
    expect(res.ok).toBe(false);
    expect(JSON.stringify(res)).not.toContain("internal detail");
    expect(addToCartAction).not.toHaveBeenCalled();
  });
});
