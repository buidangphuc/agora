import { proto3 } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { shipOrder } from "@/lib/gateway/orders";
import { getPrincipal } from "@/lib/gateway/session";
import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";

import { bulkShipOrdersAction, shipOrderAction } from "./actions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/orders", () => ({ shipOrder: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));

const GENERIC = "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.";

const ErrorInfo = proto3.makeMessageType("google.rpc.ErrorInfo", [
  { no: 1, name: "reason", kind: "scalar", T: 9 },
  { no: 2, name: "domain", kind: "scalar", T: 9 },
]);

const refusal = (reason: string, code: Code, domain = "order") =>
  new ConnectError("reworded server text", code, undefined, [
    new ErrorInfo({ reason, domain }),
  ]);

beforeEach(() => {
  vi.clearAllMocks();
});

describe("shipOrderAction", () => {
  it("shipping names no status", async () => {
    vi.mocked(shipOrder).mockResolvedValue({
      status: OrderStatus.SHIPPED,
      trackingNumber: "CC1",
    } as never);
    const res = await shipOrderAction("o1");
    expect(vi.mocked(shipOrder).mock.calls).toEqual([["o1"]]);
    expect(res).toEqual({ ok: true, data: { trackingNumber: "CC1" } });
    expect(revalidatePath).toHaveBeenCalledWith("/seller/orders");
    expect(revalidatePath).toHaveBeenCalledWith("/seller/orders/o1");
  });

  it("returns { ok: false, error } on failure and revalidates nothing", async () => {
    vi.mocked(shipOrder).mockRejectedValue(
      new ConnectError("bad state", Code.FailedPrecondition),
    );
    const res = await shipOrderAction("o1");
    expect(res).toEqual({ ok: false, error: GENERIC });
    expect(revalidatePath).not.toHaveBeenCalled();
  });
});

describe("shipOrderAction refusals by reason", () => {
  it.each([
    [
      "ORDER_STATUS_NOT_ALLOWED",
      Code.FailedPrecondition,
      "Trạng thái hiện tại của đơn hàng không cho phép thao tác này. Hãy tải lại trang.",
    ],
    ["SOMETHING_NEW", Code.FailedPrecondition, GENERIC],
  ])("%s", async (reason, code, error) => {
    vi.mocked(shipOrder).mockRejectedValue(refusal(reason, code));
    expect(await shipOrderAction("o1")).toEqual({
      ok: false,
      error,
    });
  });
});

describe("shipOrderAction without an answer", () => {
  it.each([
    new ConnectError("down", Code.Unavailable),
    new ConnectError("boom", Code.Internal),
    new Error("socket"),
  ])("says that no result came: %s", async (err) => {
    vi.mocked(shipOrder).mockRejectedValue(err);
    expect(await shipOrderAction("o1")).toEqual({
      ok: false,
      error: "Chưa nhận được kết quả. Vui lòng thử lại.",
    });
  });
});

describe("bulkShipOrdersAction", () => {
  const principal = (scopes: string[]) =>
    vi.mocked(getPrincipal).mockReturnValue({
      sub: "u1",
      scopes,
    } as never);
  const items = (n: number) => Array.from({ length: n }, (_, i) => `o${i + 1}`);
  const results = (res: unknown) =>
    (res as { ok: true; data: { results: Array<Record<string, unknown>> } })
      .data.results;

  beforeEach(() => principal(["listing.write"]));

  it("ships each order without a code", async () => {
    vi.mocked(shipOrder).mockResolvedValue({} as never);
    const res = await bulkShipOrdersAction(["o1", " o2 ", "o3"]);
    expect(vi.mocked(shipOrder).mock.calls).toEqual([["o1"], ["o2"], ["o3"]]);
    expect(res.ok).toBe(true);
    expect(results(res).map((r) => [r.orderId, r.ok])).toEqual([
      ["o1", true],
      ["o2", true],
      ["o3", true],
    ]);
    const paths = vi.mocked(revalidatePath).mock.calls.map((c) => c[0]);
    expect(paths.sort()).toEqual(["/seller", "/seller/orders"]);
  });

  it("a row whose shop is not known says what to do", async () => {
    vi.mocked(shipOrder).mockRejectedValue(
      refusal("SHIP_FROM_UNKNOWN", Code.FailedPrecondition),
    );
    const res = await bulkShipOrdersAction(items(1));
    expect(results(res)[0]).toMatchObject({
      ok: false,
      error:
        "Chưa xác định được nơi gửi của đơn hàng này. Vui lòng liên hệ Agora.",
    });
  });

  it("a changed status and an outage keep their row texts", async () => {
    vi.mocked(shipOrder).mockImplementation(async (id) => {
      if (id === "o1")
        throw refusal("ORDER_STATUS_NOT_ALLOWED", Code.FailedPrecondition);
      throw new ConnectError("dial tcp", Code.Unavailable);
    });
    const res = await bulkShipOrdersAction(items(2));
    expect(results(res).map((r) => r.error)).toEqual([
      "Trạng thái đơn không cho phép gửi (có thể đã hủy hoặc đã gửi)",
      "Dịch vụ đơn hàng đang bận",
    ]);
  });

  it("one failure does not stop the others", async () => {
    vi.mocked(shipOrder).mockImplementation(async (id) => {
      if (id === "o2")
        throw new ConnectError("cancelled", Code.FailedPrecondition);
      return {} as never;
    });
    const res = await bulkShipOrdersAction(items(3));
    expect(shipOrder).toHaveBeenCalledTimes(3);
    const r = results(res);
    expect(r[0]).toMatchObject({ orderId: "o1", ok: true });
    expect(r[1]).toMatchObject({
      orderId: "o2",
      ok: false,
      error: "Trạng thái đơn không cho phép gửi (có thể đã hủy hoặc đã gửi)",
    });
    expect(r[2]).toMatchObject({ orderId: "o3", ok: true });
  });

  it("foreign order is denied per row", async () => {
    vi.mocked(shipOrder).mockImplementation(async (id) => {
      if (id === "o2")
        throw new ConnectError("seller x owns it", Code.PermissionDenied);
      return {} as never;
    });
    const res = await bulkShipOrdersAction(items(3));
    const r = results(res);
    expect(r[1]).toMatchObject({
      ok: false,
      error: "Không có quyền với đơn này",
    });
    expect(JSON.stringify(res)).not.toContain("seller x owns it");
    expect(r[0]).toMatchObject({ ok: true });
    expect(r[2]).toMatchObject({ ok: true });
  });

  it("unavailable maps to a busy reason", async () => {
    vi.mocked(shipOrder).mockRejectedValue(
      new ConnectError("dial tcp", Code.Unavailable),
    );
    const res = await bulkShipOrdersAction(items(2));
    expect(results(res).map((r) => r.error)).toEqual([
      "Dịch vụ đơn hàng đang bận",
      "Dịch vụ đơn hàng đang bận",
    ]);
    expect(JSON.stringify(res)).not.toContain("dial tcp");
  });

  it("51 ids rejected without calls", async () => {
    const res = await bulkShipOrdersAction(items(51));
    expect(res).toEqual({ ok: false, error: "Chọn tối đa 50 đơn" });
    expect(shipOrder).not.toHaveBeenCalled();
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it("empty batch rejected", async () => {
    const res = await bulkShipOrdersAction([]);
    expect(res.ok).toBe(false);
    expect(shipOrder).not.toHaveBeenCalled();
  });

  it("empty order id rejected", async () => {
    const res = await bulkShipOrdersAction(["  "]);
    expect(res.ok).toBe(false);
    expect(shipOrder).not.toHaveBeenCalled();
  });

  it("duplicate ids collapse", async () => {
    vi.mocked(shipOrder).mockResolvedValue({} as never);
    const res = await bulkShipOrdersAction(["o1", "o1"]);
    expect(shipOrder).toHaveBeenCalledTimes(1);
    expect(results(res)).toHaveLength(1);
  });

  it("scope required before any call", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    const anon = await bulkShipOrdersAction(items(2));
    principal(["order.read"]);
    const noScope = await bulkShipOrdersAction(items(2));
    expect(anon.ok).toBe(false);
    expect(noScope.ok).toBe(false);
    expect(shipOrder).not.toHaveBeenCalled();
    expect(revalidatePath).not.toHaveBeenCalled();
  });
});
