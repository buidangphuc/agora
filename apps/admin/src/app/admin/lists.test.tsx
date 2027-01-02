import { existsSync } from "node:fs";
import { resolve } from "node:path";

import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  PaymentMethod,
  PaymentStatus,
  ProviderRefundError,
  ProviderRefundStatus,
  UnmatchedMoneyReason,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import {
  type StatusMeaning,
  StatusTag,
} from "@fe-platform/ui/adapters/StatusTag";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { DisputeCasesPanel } from "@/features/admin/DisputeCasesPanel";
import { RefundsView } from "@/features/admin/RefundsView";
import { UsersView } from "@/features/admin/UsersView";
import { PaymentView } from "@/features/finance/PaymentView";
import { StatementView } from "@/features/finance/StatementView";
import { OrderListView } from "@/features/orders/OrderListView";
import { ReturnQueueView } from "@/features/orders/ReturnQueueView";
import { parseReturnFilters } from "@/features/orders/domain/orderFilters";

const refresh = vi.fn();
vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh, push: vi.fn(), replace: vi.fn() }),
}));
vi.mock("@/features/dispute/actions", () => ({
  resolveDisputeAction: vi.fn(),
}));

const trail = { back: ["c1"], page: "3" };

function toneClass(meaning: StatusMeaning) {
  const view = render(<StatusTag meaning={meaning}>tone</StatusTag>);
  const name = screen.getByText("tone").className;
  view.unmount();
  return name;
}

const orders = (over: Partial<Parameters<typeof OrderListView>[0]> = {}) => (
  <OrderListView rows={[]} nextCursor="" cursor="" params={{}} {...over} />
);

const returns = (
  over: Partial<Parameters<typeof ReturnQueueView>[0]> = {},
  sp: Record<string, string> = {},
) => (
  <ReturnQueueView
    rows={[]}
    nextCursor=""
    filters={parseReturnFilters(sp)}
    canDecide={false}
    canRetry={false}
    canCloseHold={false}
    linkOrder={false}
    {...over}
  />
);

const refunds = (over: Partial<Parameters<typeof RefundsView>[0]> = {}) => (
  <RefundsView
    rows={[]}
    nextCursor=""
    filter="failed"
    canDecide={false}
    canPayouts={false}
    {...over}
  />
);

const users = (over: Partial<Parameters<typeof UsersView>[0]> = {}) => (
  <UsersView
    users={[]}
    nextCursor=""
    filters={{ query: "", status: undefined, cursor: "" }}
    selfId="me"
    canSetStatus={false}
    canLinkStaff={false}
    flash={null}
    onSetStatus={async () => ({ ok: true })}
    {...over}
  />
);

const dispute = {
  id: "d1",
  orderId: "o-1",
  returnId: "r-1",
  claimantId: "u-1",
  defendantId: "u-2",
  reason: "hàng vỡ",
  resolution: "",
  status: "OPEN",
  ruling: "",
  evidenceUrls: [],
  awardLimit: 1000,
  awardFixed: false,
  createdAt: "2026-01-01T00:00:00Z",
} as unknown as Parameters<typeof DisputeCasesPanel>[0]["disputes"][number];

const disputes = (
  over: Partial<Parameters<typeof DisputeCasesPanel>[0]> = {},
) => (
  <DisputeCasesPanel
    disputes={[]}
    nextCursor=""
    status="open"
    canDecide={false}
    now={Date.parse("2026-01-02T00:00:00Z")}
    {...over}
  />
);

beforeEach(() => refresh.mockReset());

const href = (name: string) =>
  screen.getByRole("link", { name }).getAttribute("href");

describe("a list can go back", () => {
  it.each([
    [
      "orders",
      orders({ cursor: "c2", nextCursor: "c3", trail }),
      "/admin/orders?",
    ],
    [
      "returns",
      returns({ nextCursor: "c3", trail }, { cursor: "c2" }),
      "/admin/returns?status=pending&",
    ],
    [
      "refunds",
      refunds({ cursor: "c2", nextCursor: "c3", trail }),
      "/admin/payouts/refunds?filter=failed&",
    ],
    [
      "disputes",
      disputes({ cursor: "c2", nextCursor: "c3", trail }),
      "/admin/disputes?status=open&",
    ],
    [
      "accounts",
      users({
        filters: { query: "", status: undefined, cursor: "c2" },
        nextCursor: "c3",
        trail,
      }),
      "/admin/users?",
    ],
  ])("offers first, previous and next on %s", (_name, element, base) => {
    render(element);
    expect(href("Trang trước")).toBe(`${base}cursor=c1&page=2`);
    expect(href("Trang sau")).toBe(`${base}cursor=c3&back=c1&back=c2&page=4`);
    expect(href("Trang đầu")).toBe(base.slice(0, -1));
    expect(screen.getByText("Trang 3")).toHaveAttribute("aria-current", "page");
  });
});

describe("a list with one page", () => {
  it("offers no pager without another page", () => {
    render(orders());
    expect(screen.queryByRole("navigation", { name: "Phân trang" })).toBeNull();
  });
});

describe("the chosen filter is visible", () => {
  it.each([
    ["returns", returns(), "Trạng thái trả hàng", "Chờ duyệt"],
    ["refunds", refunds(), "Lọc khoản hoàn tiền", "Cần xử lý"],
    ["disputes", disputes(), "Trạng thái khiếu nại", "Đang chờ xử lý"],
  ])("marks it on %s", (_name, element, nav) => {
    render(element);
    const links = [
      ...screen.getByRole("navigation", { name: nav }).querySelectorAll("a"),
    ];
    const chosen = links.filter(
      (a) => a.getAttribute("aria-current") === "true",
    );
    expect(chosen).toHaveLength(1);
    const other = links.find((a) => a !== chosen[0]) as HTMLElement;
    expect(chosen[0]?.className).not.toBe(other.className);
  });
});

describe("a list narrowed to one order", () => {
  it("marks no status filter", () => {
    render(refunds({ order: "o-1" }));
    const nav = screen.getByRole("navigation", { name: "Lọc khoản hoàn tiền" });
    expect(nav.querySelector("[aria-current]")).toBeNull();
  });
});

describe("a failed read offers a retry", () => {
  const failed = "unavailable" as const;
  it.each([
    ["orders", orders({ error: failed })],
    ["returns", returns({ error: failed })],
    ["refunds", refunds({ error: "Không tải được." })],
    ["accounts", users({ error: failed })],
    [
      "statement",
      <StatementView
        key="s"
        result={{ status: "unavailable" }}
        linkSellers={false}
      />,
    ],
  ])("reads again on %s", async (_name, element) => {
    render(element);
    expect(screen.getByRole("alert")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Thử lại" }));
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it("offers no retry for a filter the person typed wrong", () => {
    render(orders({ error: "date" }));
    expect(screen.queryByRole("button", { name: "Thử lại" })).toBeNull();
  });
});

describe("a status is a tag with one tone per meaning", () => {
  const expectTag = (text: string, meaning: StatusMeaning) =>
    expect(
      screen
        .getAllByText(text)
        .some((el) => el.className === toneClass(meaning)),
    ).toBe(true);

  it("tags the status of an order", () => {
    render(
      orders({
        rows: [
          {
            id: "o-1",
            status: OrderStatus.COMPLETED,
            totalAmount: 1000,
            paymentMethod: PaymentMethod.UNSPECIFIED,
            itemCount: 1,
            buyerId: "b",
            sellerId: "s",
            createdAt: "2026-01-01T00:00:00Z",
            paidAt: "",
          },
        ],
      }),
    );
    const row = screen.getByRole("row", { name: /o-1/ });
    const cell = row.querySelectorAll("td")[1]?.firstElementChild;
    const name = cell?.className;
    cleanup();
    expect(name).toBe(toneClass("done"));
  });

  it("tags the status of a refund", () => {
    render(
      refunds({
        rows: [
          {
            id: "f1",
            amount: 1000,
            unmatchedReason: UnmatchedMoneyReason.UNSPECIFIED,
            orderId: "o-1",
            providerTxnId: "t1",
            status: ProviderRefundStatus.FAILED,
            paidByHand: false,
            lastError: ProviderRefundError.UNSPECIFIED,
            tries: 0,
            bankReference: "",
            note: "",
            createdAt: "2026-01-01T00:00:00Z",
          } as unknown as Parameters<typeof RefundsView>[0]["rows"][number],
        ],
      }),
    );
    const name = screen.getAllByRole("row")[1]?.querySelectorAll("td")[4]
      ?.firstElementChild?.firstElementChild?.className;
    cleanup();
    expect(name).toBe(toneClass("refused"));
  });

  it("tags the status of a dispute", () => {
    render(disputes({ disputes: [dispute] }));
    expectTag("Đang chờ xử lý", "waiting");
  });

  it("tags the status of an account", () => {
    render(
      users({
        users: [
          {
            id: "u-9",
            displayName: "An",
            loginHint: "09*",
            roles: ["buyer"],
            status: "banned",
            statusReason: "",
            statusUntil: "",
          } as unknown as Parameters<typeof UsersView>[0]["users"][number],
        ],
      }),
    );
    const name = screen.getByTestId("users-row").querySelectorAll("td")[4]
      ?.firstElementChild?.className;
    cleanup();
    expect(name).toBe(toneClass("refused"));
  });

  it("does not tag an unknown account state as done", () => {
    render(
      users({
        users: [
          {
            id: "u-9",
            displayName: "An",
            loginHint: "09*",
            roles: ["buyer"],
            status: "unknown",
            statusReason: "",
            statusUntil: "",
          } as unknown as Parameters<typeof UsersView>[0]["users"][number],
        ],
      }),
    );
    const name = screen.getByTestId("users-row").querySelectorAll("td")[4]
      ?.firstElementChild?.className;
    cleanup();
    expect(name).toBe(toneClass("stopped"));
  });

  it("tags the status of a payment", () => {
    render(
      <PaymentView
        payment={{
          id: "p1",
          orderId: "o-1",
          buyerId: "b",
          method: PaymentMethod.UNSPECIFIED,
          status: PaymentStatus.FAILED,
          amount: 1000,
          xuAmount: 0,
          refundedAmount: 0,
          refundedXu: 0,
          refunds: [],
          refundable: false,
          remainder: 0,
        }}
        linkBuyer={false}
        refund="none"
      />,
    );
    expectTag("Thanh toán thất bại", "refused");
  });
});

describe("a list shows that it is loading", () => {
  it.each([
    "orders",
    "payments",
    "payouts/refunds",
    "returns",
    "disputes",
    "users",
  ])("has a loading state: %s", (route) => {
    expect(existsSync(resolve(__dirname, route, "loading.tsx"))).toBe(true);
  });
});
