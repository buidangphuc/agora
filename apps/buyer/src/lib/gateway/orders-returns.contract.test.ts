import { Timestamp, proto3 } from "@bufbuild/protobuf";
import {
  Code,
  ConnectError,
  type Interceptor,
  type ServiceImpl,
  createRouterTransport,
} from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { orderErrorReason } from "@fe-platform/contract/order-errors";
import { OrderService } from "@fe-platform/contract/platform/order/v1/order_connect";
import {
  type CreateReturnRequestRequest,
  CreateReturnRequestResponse,
  ReturnKind,
  ReturnReason,
  ReturnStatus,
  UndoMoneyState,
} from "@fe-platform/contract/platform/order/v1/order_pb";

type CreateReturn = ServiceImpl<typeof OrderService>["createReturnRequest"];

const wire = vi.hoisted(() => ({ transport: (_: unknown): unknown => ({}) }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: (options: unknown) => wire.transport(options),
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { createReturnRequest } from "./orders-returns.js";

const ErrorInfo = proto3.makeMessageType("google.rpc.ErrorInfo", [
  { no: 1, name: "reason", kind: "scalar", T: 9 },
  { no: 2, name: "domain", kind: "scalar", T: 9 },
]);

const received: { request: unknown; authorization: string | null }[] = [];

function serve(answer: CreateReturn) {
  wire.transport = (options) =>
    createRouterTransport(
      ({ service }) => {
        service(OrderService, {
          createReturnRequest: (req: CreateReturnRequestRequest, context) => {
            received.push({
              request: {
                orderId: req.orderId,
                reason: req.reason,
                refundAmount: req.refundAmount,
                reasonCode: req.reasonCode,
              },
              authorization: context.requestHeader.get("authorization"),
            });
            return answer(req, context);
          },
        });
      },
      { transport: options as { interceptors?: Interceptor[] } },
    );
}

const rejection = (call: Promise<unknown>) =>
  call.then(
    () => undefined,
    (err: unknown) => err,
  );

beforeEach(() => {
  received.length = 0;
});

describe("createReturnRequest over the generated contract", () => {
  it("sends every field with the session token and maps the created return", async () => {
    serve(
      (req) =>
        new CreateReturnRequestResponse({
          returnRequest: {
            id: "r1",
            orderId: req.orderId,
            buyerId: "u1",
            sellerId: "s1",
            reason: req.reason,
            refundAmount: req.refundAmount,
            status: ReturnStatus.PENDING,
            canEscalate: true,
            autoRefundAt: Timestamp.fromDate(
              new Date("2026-10-14T05:00:00.000Z"),
            ),
          },
        }),
    );

    await expect(
      createReturnRequest("o1", "Hàng lỗi", 150000, ReturnReason.DEFECTIVE),
    ).resolves.toEqual({
      id: "r1",
      orderId: "o1",
      reason: "Hàng lỗi",
      kind: ReturnKind.GOODS,
      refundAmount: 150000,
      status: ReturnStatus.PENDING,
      statusText: "Chờ duyệt",
      canEscalate: true,
      autoRefundAt: "2026-10-14T05:00:00.000Z",
      cashPart: 0,
      xuPart: 0,
      voucherPart: 0,
      valuedAt: "",
      moneyState: UndoMoneyState.UNSPECIFIED,
    });
    expect(received).toEqual([
      {
        request: {
          orderId: "o1",
          reason: "Hàng lỗi",
          refundAmount: 150000n,
          reasonCode: ReturnReason.DEFECTIVE,
        },
        authorization: "bearer test-token",
      },
    ]);
  });

  it("fails when the answer holds no return", async () => {
    serve(() => new CreateReturnRequestResponse());
    await expect(
      createReturnRequest("o1", "Hàng lỗi", 1000, ReturnReason.DEFECTIVE),
    ).rejects.toThrow("create return request failed");
  });

  it.each([
    ["RETURN_WINDOW_CLOSED", Code.FailedPrecondition],
    ["ORDER_NOT_RETURNABLE", Code.FailedPrecondition],
    ["NOTHING_TO_RETURN", Code.FailedPrecondition],
    ["REFUND_AMOUNT_INVALID", Code.InvalidArgument],
  ])("hands the %s refusal to the caller", async (reason, code) => {
    serve(() => {
      throw new ConnectError("server text", code, undefined, [
        new ErrorInfo({ reason, domain: "order" }),
      ]);
    });
    const err = await rejection(
      createReturnRequest("o1", "Hàng lỗi", 1000, ReturnReason.DEFECTIVE),
    );
    expect(ConnectError.from(err).code).toBe(code);
    expect(orderErrorReason(err)).toBe(reason);
  });

  it("hands a refusal without a reason to the caller with its code", async () => {
    serve(() => {
      throw new ConnectError("order not found", Code.PermissionDenied);
    });
    const err = await rejection(
      createReturnRequest("o2", "Hàng lỗi", 1000, ReturnReason.DEFECTIVE),
    );
    expect(ConnectError.from(err).code).toBe(Code.PermissionDenied);
    expect(orderErrorReason(err)).toBe("");
  });
});
