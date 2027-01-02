import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { Cockpit } from "./Cockpit";
import type { CockpitData } from "./CockpitView";

// Values the old view fabricated when data was missing. None may ever render
// from a missing/empty source.
const FABRICATED = [
  "485.2",
  "18.4",
  "1,420",
  "1420",
  "384,500,000",
  "384500000",
  "ord_d8f201",
  "ord_a71c99",
  "buyer_hcm@market.vn",
  "28,990,000",
  "4bf92f3577b3",
  "14%",
  "Flash sale",
  "10 Autonomous Services",
];

const eventSource = vi.fn();

function mockFetch(impl: () => Promise<Partial<Response>>) {
  vi.stubGlobal("fetch", vi.fn(impl));
}

function expectNoFabricated() {
  const text = document.body.textContent ?? "";
  for (const f of FABRICATED) expect(text).not.toContain(f);
}

beforeEach(() => {
  vi.stubGlobal("EventSource", eventSource);
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  eventSource.mockClear();
});

const TOOLS = {
  jaeger: "http://localhost:16686",
  kafkaUi: "http://localhost:8088",
  grafana: "http://localhost:3003",
};

const EMPTY: CockpitData = {
  timestamp: "2026-10-05T00:00:00Z",
  prometheus_available: false,
  total_rps: 0,
  avg_latency_ms: null,
  total_orders_24h: null,
  total_revenue_24h: null,
  services: [
    {
      name: "order",
      port: 50055,
      status: "UNKNOWN",
      rps: 0,
      p95_latency_ms: null,
      p99_latency_ms: null,
      error_rate: null,
    },
  ],
  recent_orders: [],
  recent_traces: [],
};

describe("CockpitView without data", () => {
  it("renders no hard-coded numbers before the first response", () => {
    mockFetch(() => new Promise(() => {}));
    render(<Cockpit linkListings linkReports linkUsers initial={null} />);
    expectNoFabricated();
    const cards = screen.getByTestId("cockpit_metrics");
    const load = screen.getByTestId("cockpit_load");
    expect(within(cards).getAllByText("—").length).toBeGreaterThanOrEqual(2);
    expect(within(load).getAllByText("—").length).toBeGreaterThanOrEqual(2);
  });

  it("shows an unavailable state when the gateway is unreachable", async () => {
    mockFetch(() => Promise.reject(new Error("network")));
    render(<Cockpit linkListings linkReports linkUsers initial={null} />);
    await screen.findByText(/Không kết nối được gateway/);
    expectNoFabricated();
    expect(screen.getByText("Chưa có dữ liệu service.")).toBeTruthy();
  });

  it("shows no numbers when every source is down (server-fetched payload)", () => {
    mockFetch(() => new Promise(() => {}));
    render(<Cockpit linkListings linkReports linkUsers initial={EMPTY} />);
    expectNoFabricated();
    const cards = screen.getByTestId("cockpit_metrics");
    expect(screen.getByTestId("cockpit_load").textContent).not.toMatch(
      /\d+\.\d/,
    );
    expect(cards.textContent).not.toMatch(/\d+\.\d/);
    expect(cards.textContent).not.toMatch(/\d,\d{3}/);
    const health = screen.getByTestId("cockpit_health");
    const row = within(health).getByText("order").closest("tr");
    expect(row?.textContent).not.toMatch(/\d+(\.\d+)?\s*(ms|%)/);
    expect(
      within(screen.getByTestId("cockpit_orders")).getByText("Chưa có dữ liệu"),
    ).toBeTruthy();
    expect(screen.queryByTestId("cockpit_traces")).toBeNull();
    expect(screen.getAllByText(/Chưa có dữ liệu/).length).toBeGreaterThan(2);
    expect(screen.getByText(/Hệ thống đo lường không trả lời/)).toBeTruthy();
    expect(screen.queryByText(/Prometheus không khả dụng —/)).toBeNull();
  });

  it("does not open the unused ops:orders SSE stream", () => {
    mockFetch(() => new Promise(() => {}));
    render(<Cockpit linkListings linkReports linkUsers initial={EMPTY} />);
    expect(eventSource).not.toHaveBeenCalled();
    expect(screen.queryByText(/ops:orders/)).toBeNull();
    expect(screen.queryByText(/SSE/)).toBeNull();
  });

  it("says so when the session is rejected on refresh", async () => {
    mockFetch(() => Promise.resolve({ ok: false, status: 403 }));
    render(<Cockpit linkListings linkReports linkUsers initial={null} />);
    await screen.findByText(/tài khoản không có quyền\./);
    expectNoFabricated();
  });
});

describe("CockpitView with real data", () => {
  const REAL: CockpitData = {
    ...EMPTY,
    prometheus_available: true,
    total_rps: 3.5,
    avg_latency_ms: 12.3,
    total_orders_24h: 7,
    total_revenue_24h: 2100000,
    services: [
      {
        name: "search",
        port: 50052,
        status: "HEALTHY",
        rps: 3.5,
        p95_latency_ms: 12.3,
        p99_latency_ms: 20,
        error_rate: 0.1,
      },
      {
        name: "chat",
        port: 50057,
        status: "IDLE",
        rps: 0,
        p95_latency_ms: null,
        p99_latency_ms: null,
        error_rate: null,
      },
    ],
    recent_orders: [
      {
        order_id: "ord-real-9",
        seller_id: "s-1",
        total: 300000,
        paid_at: "2026-10-05T08:30:15Z",
      },
    ],
    recent_traces: [
      {
        trace_id: "abc123def456",
        operation: "POST /api/orders",
        span_count: 4,
        duration_ms: 512.3,
        started_at: "2026-10-05T08:29:00Z",
        jaeger_url: "http://localhost:16686/trace/abc123def456",
      },
    ],
  };

  it("renders Prometheus values and honest per-row nulls", () => {
    mockFetch(() => new Promise(() => {}));
    render(<Cockpit linkListings linkReports linkUsers initial={REAL} />);
    const load = screen.getByTestId("cockpit_load");
    expect(load.textContent).toContain("3.5");
    expect(load.textContent).toContain("12.3");
    const health = screen.getByTestId("cockpit_health");
    expect(within(health).getByText("10.00%")).toBeTruthy();
    expectNoFabricated();
  });

  it("shows no request rate for a service reporting NO_DATA", () => {
    mockFetch(() => new Promise(() => {}));
    render(
      <Cockpit
        linkListings
        linkReports
        linkUsers
        initial={{
          ...REAL,
          services: [
            {
              name: "audit",
              port: 50063,
              status: "NO_DATA",
              rps: 9.9,
              p95_latency_ms: null,
              p99_latency_ms: null,
              error_rate: null,
            },
          ],
        }}
      />,
    );
    const row = within(screen.getByTestId("cockpit_health"))
      .getByText("audit")
      .closest("tr");
    expect(row).toHaveTextContent("Không có số liệu");
    expect(row?.textContent).not.toContain("9.9");
  });

  it("renders the order count, GMV, recent orders and traces from the payload", () => {
    mockFetch(() => new Promise(() => {}));
    render(
      <Cockpit
        linkListings
        linkReports
        linkUsers
        tools={TOOLS}
        initial={REAL}
      />,
    );
    const cards = screen.getByTestId("cockpit_metrics");
    expect(cards.textContent).toContain("7");
    expect(cards.textContent).toContain("2.100.000đ");
    expect(cards.textContent).not.toContain("Chưa có dữ liệu");

    const orders = screen.getByTestId("cockpit_orders");
    expect(within(orders).getByText(/ord-real-9/)).toBeTruthy();
    expect(orders.textContent).toContain("300.000đ");
    expect(orders.textContent).toContain("15:30:15 (UTC+7)");

    const traces = screen.getByTestId("cockpit_traces");
    expect(within(traces).getByText("POST /api/orders")).toBeTruthy();
    expect(traces.textContent).toContain("4 spans");
    expect(traces.textContent).toContain("512.3 ms");
    expect(within(traces).getByRole("link").getAttribute("href")).toBe(
      "http://localhost:16686/trace/abc123def456",
    );
    expectNoFabricated();
  });

  it("renders a legitimate zero as 0, not as missing", () => {
    mockFetch(() => new Promise(() => {}));
    render(
      <Cockpit
        linkListings
        linkReports
        linkUsers
        initial={{ ...REAL, total_orders_24h: 0, total_revenue_24h: 0 }}
      />,
    );
    const cards = screen.getByTestId("cockpit_metrics");
    expect(cards.textContent).toContain("0 đơn");
    expect(cards.textContent).not.toContain("Chưa có dữ liệu");
  });

  it("refreshes through the same-origin route handler, not the gateway", async () => {
    const fetchMock = vi.fn(() => new Promise(() => {}));
    vi.stubGlobal("fetch", fetchMock);
    render(<Cockpit linkListings linkReports linkUsers initial={null} />);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/admin/metrics",
      expect.anything(),
    );
  });

  it("puts the engineer tools under their own heading", () => {
    mockFetch(() => new Promise(() => {}));
    render(
      <Cockpit
        linkListings
        linkReports
        linkUsers
        tools={TOOLS}
        initial={REAL}
      />,
    );
    const engineers = screen.getByRole("region", {
      name: "Công cụ cho kỹ sư",
    });
    const hrefs = within(engineers)
      .getAllByRole("link")
      .map((a) => a.getAttribute("href"));
    expect(hrefs).toEqual(
      expect.arrayContaining([
        "http://localhost:16686",
        "http://localhost:8088",
        "http://localhost:3003",
        "http://localhost:16686/search?service=gateway",
      ]),
    );
    expect(within(engineers).getByTestId("cockpit_health")).toBeTruthy();
    expect(within(engineers).queryByTestId("cockpit_orders")).toBeNull();
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(
      "Tổng quan",
    );
  });

  it("offers no tool whose address is not configured", () => {
    mockFetch(() => new Promise(() => {}));
    render(
      <Cockpit
        linkListings
        linkReports
        linkUsers
        tools={{ grafana: "https://grafana.example" }}
        initial={REAL}
      />,
    );
    const external = screen
      .getAllByRole("link")
      .map((a) => a.getAttribute("href"))
      .filter((href) => href?.startsWith("http"));
    expect(external).toEqual(["https://grafana.example"]);
    expect(screen.queryByTestId("cockpit_traces")).toBeNull();
    expect(screen.queryByText(/Jaeger/)).toBeNull();
  });

  it("claims no time window for the recent orders and dates each one", () => {
    mockFetch(() => new Promise(() => {}));
    render(
      <Cockpit
        linkListings
        linkReports
        linkUsers
        initial={{
          ...REAL,
          recent_orders: [
            {
              order_id: "ord-old",
              seller_id: "s-1",
              total: 1000,
              paid_at: "2026-10-01T03:04:05Z",
            },
          ],
        }}
      />,
    );
    const card = screen.getByTestId("cockpit_orders");
    expect(card.textContent).not.toContain("24 giờ");
    expect(card.textContent).toContain("01/10/2026 10:04");
  });

  it("names the figure as the goods value of all sellers", () => {
    mockFetch(() => new Promise(() => {}));
    render(<Cockpit linkListings linkReports linkUsers initial={REAL} />);
    const cards = screen.getByTestId("cockpit_metrics");
    expect(cards.textContent).toContain("Giá trị hàng bán trong 24 giờ");
    expect(cards.textContent).toContain(
      "Tiền hàng của mọi người bán, không phải phí sàn thu",
    );
    expect(cards.textContent).not.toContain("Doanh thu");
  });

  it("links each trace under the configured Jaeger address", () => {
    mockFetch(() => new Promise(() => {}));
    render(
      <Cockpit
        linkListings
        linkReports
        linkUsers
        tools={{ jaeger: "https://jaeger.example" }}
        initial={REAL}
      />,
    );
    const traces = screen.getByTestId("cockpit_traces");
    expect(within(traces).getByRole("link")).toHaveAttribute(
      "href",
      "https://jaeger.example/trace/abc123def456",
    );
  });

  it("speaks Vietnamese to staff", () => {
    mockFetch(() => new Promise(() => {}));
    render(<Cockpit linkListings linkReports linkUsers initial={REAL} />);
    const text = document.body.textContent ?? "";
    for (const english of [
      "Operations",
      "Throughput",
      "Latency",
      "Paid Orders",
      "Gross Revenue",
      "Health",
      "Service Name",
      "Error Rate",
      "Distributed",
      "Event type",
      "Missing listing id",
      "Last ingested",
      "Decode failures",
      "Duplicates skipped",
      "Tracking data quality",
    ]) {
      expect(text).not.toContain(english);
    }
  });
});

describe("CockpitView audit link", () => {
  it("links to the audit log (Cockpit shows the audit link)", () => {
    mockFetch(() => new Promise(() => {}));
    render(
      <Cockpit linkAudit linkListings linkReports linkUsers initial={EMPTY} />,
    );
    const link = screen.getByRole("link", { name: "Nhật ký kiểm toán" });
    expect(link.getAttribute("href")).toBe("/admin/audit");
  });
});

describe("CockpitView users link", () => {
  it("shows the users link (Users UI: Cockpit shows the users link)", () => {
    mockFetch(() => new Promise(() => {}));
    render(<Cockpit linkListings linkReports linkUsers initial={EMPTY} />);
    const links = screen.getAllByRole("link", { name: "Quản lý người dùng" });
    expect(links).toHaveLength(1);
    expect(links[0].getAttribute("href")).toBe("/admin/users");
  });

  it("draws no users link without user.view (Users UI: Cockpit without user.view draws no users link)", () => {
    mockFetch(() => new Promise(() => {}));
    render(
      <Cockpit linkListings linkReports linkUsers={false} initial={EMPTY} />,
    );
    expect(
      screen.queryByRole("link", { name: "Quản lý người dùng" }),
    ).toBeNull();
  });
});

describe("CockpitView moderation links", () => {
  it("shows the moderation links (Moderation UI: Cockpit shows both links)", () => {
    mockFetch(() => new Promise(() => {}));
    render(
      <Cockpit
        linkListings
        linkReports
        linkUsers
        linkDisputes
        linkAudit
        linkReferrals
        initial={EMPTY}
      />,
    );
    const listings = screen.getAllByRole("link", {
      name: "Kiểm duyệt tin đăng",
    });
    expect(listings).toHaveLength(1);
    expect(listings[0].getAttribute("href")).toBe("/admin/listings");
    const disputes = screen.getAllByRole("link", { name: "Khiếu nại" });
    expect(disputes).toHaveLength(1);
    expect(disputes[0].getAttribute("href")).toBe("/admin/disputes");
    const rewards = screen.getAllByRole("link", { name: "Thưởng giới thiệu" });
    expect(rewards).toHaveLength(1);
    expect(rewards[0].getAttribute("href")).toBe("/admin/referrals");
  });

  it("links the disputes only with dispute.view", () => {
    mockFetch(() => new Promise(() => {}));
    render(<Cockpit linkListings linkReports linkUsers initial={EMPTY} />);
    expect(screen.queryByRole("link", { name: "Khiếu nại" })).toBeNull();
  });

  it("links a moderation page only with its permission", () => {
    mockFetch(() => new Promise(() => {}));
    const { rerender } = render(
      <Cockpit
        linkListings={false}
        linkReports={false}
        linkUsers
        initial={EMPTY}
      />,
    );
    const listings = () =>
      screen.queryByRole("link", { name: "Kiểm duyệt tin đăng" });
    const reports = () =>
      screen.queryByRole("link", { name: "Báo cáo vi phạm" });
    expect([listings(), reports()]).toEqual([null, null]);
    rerender(
      <Cockpit linkListings={false} linkReports linkUsers initial={EMPTY} />,
    );
    expect(listings()).toBeNull();
    expect(reports()).toHaveAttribute("href", "/admin/reports");
  });
});
