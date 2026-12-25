import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const rpc = vi.hoisted(() => ({ getFlashSaleStock: vi.fn() }));

vi.mock("@connectrpc/connect", async (importOriginal) => {
  const orig = await importOriginal<typeof import("@connectrpc/connect")>();
  return { ...orig, createPromiseClient: () => rpc };
});
vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => ({}),
}));
vi.mock("@/lib/gateway/session", () => ({
  getToken: vi.fn(() => "test-token"),
  getPrincipal: vi.fn(() => null),
  SESSION_COOKIE: "session",
}));

import { LiveFlashSaleStock } from "./LiveFlashSaleStock";

const POLL_MS = 5000;
const campaign = {
  id: "campaign-1",
  salePrice: 90_000,
  stockCap: 10,
  perBuyerLimit: 0,
  stockSold: 3,
  remaining: 7,
};

const stockOf = (remaining: number) => ({
  remaining: BigInt(remaining),
  stockCap: 10n,
});

const wait = (ms: number) =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });

describe("LiveFlashSaleStock", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    rpc.getFlashSaleStock.mockReset();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("keeps the last known stock while the lookup fails and recovers after it", async () => {
    rpc.getFlashSaleStock.mockResolvedValueOnce(stockOf(6));
    render(<LiveFlashSaleStock listingId="listing-1" campaign={campaign} />);
    await wait(0);
    expect(screen.getByText("Còn 6 sản phẩm")).toBeInTheDocument();

    rpc.getFlashSaleStock.mockRejectedValueOnce(new Error("unavailable"));
    await wait(POLL_MS);
    expect(rpc.getFlashSaleStock).toHaveBeenCalledTimes(2);
    expect(screen.getByText("Còn 6 sản phẩm")).toBeInTheDocument();
    expect(screen.getByText("ĐÃ BÁN 4 / 10")).toBeInTheDocument();
    expect(screen.queryByText("ĐÃ BÁN HẾT")).toBeNull();

    rpc.getFlashSaleStock.mockResolvedValueOnce(stockOf(5));
    await wait(POLL_MS);
    expect(screen.getByText("Còn 5 sản phẩm")).toBeInTheDocument();
  });

  it("keeps the stock of the page when the first lookup fails", async () => {
    rpc.getFlashSaleStock.mockRejectedValue(new Error("unavailable"));
    render(<LiveFlashSaleStock listingId="listing-1" campaign={campaign} />);
    await wait(0);
    expect(rpc.getFlashSaleStock).toHaveBeenCalledTimes(1);
    expect(screen.getByText("Còn 7 sản phẩm")).toBeInTheDocument();
  });

  it("shows sold out when the service reports no stock left", async () => {
    rpc.getFlashSaleStock.mockResolvedValue(stockOf(0));
    render(<LiveFlashSaleStock listingId="listing-1" campaign={campaign} />);
    await wait(0);
    expect(screen.getByText("ĐÃ BÁN HẾT")).toBeInTheDocument();
    expect(screen.getByText("Còn 0 sản phẩm")).toBeInTheDocument();
  });

  it("renders nothing and asks for nothing without a campaign", async () => {
    const { container } = render(
      <LiveFlashSaleStock listingId="listing-1" campaign={null} />,
    );
    await wait(POLL_MS);
    expect(container).toBeEmptyDOMElement();
    expect(rpc.getFlashSaleStock).not.toHaveBeenCalled();
  });

  it("stops asking after the page is left", async () => {
    rpc.getFlashSaleStock.mockResolvedValue(stockOf(6));
    const { unmount } = render(
      <LiveFlashSaleStock listingId="listing-1" campaign={campaign} />,
    );
    await wait(0);
    unmount();
    await wait(3 * POLL_MS);
    expect(rpc.getFlashSaleStock).toHaveBeenCalledTimes(1);
  });
});
