import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { OrderUndo } from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  UndoAction,
  UndoKind,
  UndoStage,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { mapUndo } from "@fe-platform/contract/views/undos";

import { listStaffReturns } from "@/lib/gateway/orders";
import { getPrincipal } from "@/lib/gateway/session";

import ReturnsPage from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn() }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: () => "t",
}));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(),
}));
vi.mock("@/lib/gateway/orders", () => ({ listStaffReturns: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

afterEach(cleanup);

const open = async (...scopes: string[]) => {
  cleanup();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "m",
    name: "m",
    scopes: ["return.view", ...scopes],
  });
  render(await ReturnsPage({ searchParams: Promise.resolve({}) }));
};

describe("the page of the return queue", () => {
  it("offers to close a dispute hold only with dispute.decide", async () => {
    vi.mocked(listStaffReturns).mockResolvedValue({
      status: "ok",
      rows: [
        {
          id: "r-1",
          orderId: "o-1",
          undo: {
            ...mapUndo(new OrderUndo()),
            key: "r-1",
            returnId: "r-1",
            orderId: "o-1",
            kind: UndoKind.RETURN,
            stage: UndoStage.IN_DISPUTE,
            actions: [UndoAction.CLOSE_DISPUTE_HOLD],
          },
        },
      ],
      nextCursor: "",
    });
    const button = () => screen.queryByTestId("undo-action-close-hold");
    await open("dispute.decide");
    expect(button()).not.toBeNull();
    await open("return.decide", "refund.decide");
    expect(button()).toBeNull();
  });
});
