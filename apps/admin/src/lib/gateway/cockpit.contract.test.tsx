import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { type CockpitData, CockpitView } from "@/features/admin/CockpitView";
import { fetchCockpit } from "./cockpit";

const golden: Record<"complete" | "degraded", unknown> = JSON.parse(
  readFileSync(
    resolve(
      __dirname,
      "../../../../../edge/gateway/internal/edge/testdata/cockpit.golden.json",
    ),
    "utf8",
  ),
);

const fetchMock = vi.fn();
const answer = (body: unknown, status = 200) =>
  fetchMock.mockResolvedValue(new Response(JSON.stringify(body), { status }));

async function show(name: keyof typeof golden) {
  answer(golden[name]);
  const result = await fetchCockpit("session-token");
  if (result.status !== "ok") throw new Error(`status ${result.status}`);
  render(
    <CockpitView
      data={result.data}
      status="ready"
      pollMs={5000}
      tools={{ jaeger: "http://localhost:16686" }}
      linkListings
      linkReports
      linkUsers
    />,
  );
  return result.data;
}

const cells = (row: HTMLElement) =>
  within(row)
    .getAllByRole("cell")
    .map((c) => c.textContent);

const serviceRow = (name: string) =>
  screen
    .getAllByRole("row")
    .find((r) => within(r).queryByText(name)) as HTMLElement;

beforeEach(() => {
  fetchMock.mockReset();
  vi.stubGlobal("fetch", fetchMock);
});
afterEach(() => {
  vi.unstubAllGlobals();
});

describe("the answer of the gateway in the cockpit page", () => {
  it("shows every figure of a complete answer", async () => {
    await show("complete");
    expect(fetchMock.mock.calls[0][0]).toMatch(/\/api\/admin\/metrics$/);
    expect(fetchMock.mock.calls[0][1].headers).toEqual({
      Authorization: "Bearer session-token",
    });

    expect(screen.getByText("● Prometheus kết nối")).toBeInTheDocument();
    const cards = screen.getByTestId("cockpit_metrics").textContent;
    for (const figure of ["1,234", "98.765.000đ"]) {
      expect(cards).toContain(figure);
    }
    const load = screen.getByTestId("cockpit_load").textContent;
    for (const figure of ["50.0", "27.0"]) {
      expect(load).toContain(figure);
    }

    expect(cells(serviceRow("listing"))).toEqual([
      "listing",
      ":50051",
      "Suy giảm",
      "7.5",
      "40.5 ms",
      "95.5 ms",
      "25.00%",
    ]);
    expect(cells(serviceRow("ai")).slice(2)).toEqual([
      "Không có lưu lượng",
      "0.0",
      "—",
      "—",
      "—",
    ]);
    expect(cells(serviceRow("chat")).slice(2)).toEqual([
      "Không có số liệu",
      "—",
      "—",
      "—",
      "—",
    ]);

    const orders = screen.getByTestId("cockpit_orders");
    expect(orders).toHaveTextContent("order-1");
    expect(orders).toHaveTextContent("15:30:00 (UTC+7)");
    expect(orders).toHaveTextContent("345.000đ");

    const traces = screen.getByTestId("cockpit_traces");
    expect(within(traces).getByRole("link")).toHaveAttribute(
      "href",
      "http://localhost:16686/trace/aaa111",
    );
    expect(traces).toHaveTextContent("POST /api/orders");
    expect(traces).toHaveTextContent("1 spans · 512.5 ms · 14:40:00 (UTC+7)");

    const quality = screen.getByTestId("tracking-quality-panel");
    for (const text of ["Suy giảm", "Ghi nhận chậm", "1.5 s", "400.5 s"]) {
      expect(quality).toHaveTextContent(text);
    }
    expect(within(quality).getByText("31")).toBeInTheDocument();
    expect(within(quality).getByText("92")).toBeInTheDocument();
    expect(quality).toHaveTextContent("2026-10-05 15:30:00 (UTC+7)");
    expect(cells(screen.getByTestId("tracking-quality-row-view"))).toEqual([
      "view",
      "1,201",
      "407",
      "12.5%",
    ]);
  });

  it("shows no figure of a degraded answer", async () => {
    const data = await show("degraded");
    expect(
      screen.getByText(
        "Hệ thống đo lường không trả lời — chưa có số liệu vận hành.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByTestId("cockpit_metrics").textContent).not.toMatch(
      /\d (req|ms|đơn)|\dđ/,
    );
    expect(data.services).not.toHaveLength(0);
    for (const s of data.services ?? []) {
      expect(cells(serviceRow(s.name)).slice(2)).toEqual([
        "Không xác định",
        "—",
        "—",
        "—",
        "—",
      ]);
    }
    expect(screen.queryByTestId("cockpit_traces")).toBeNull();
    expect(screen.getByTestId("cockpit_orders")).toHaveTextContent(
      "Chưa có dữ liệu",
    );
    expect(screen.queryByTestId("tracking-quality-status")).toBeNull();
  });
});

describe("fetchCockpit", () => {
  it.each([
    [401, "unauthenticated"],
    [403, "forbidden"],
    [404, "unavailable"],
    [500, "unavailable"],
    [503, "unavailable"],
  ])("HTTP %i is %s", async (status, expected) => {
    answer({ error: "refused" }, status);
    expect(await fetchCockpit("session-token")).toEqual({ status: expected });
  });

  it.each([
    ["a timeout", new DOMException("timed out", "TimeoutError")],
    ["a refused connection", new TypeError("fetch failed")],
  ])("%s is unavailable", async (_name, error) => {
    fetchMock.mockRejectedValue(error);
    expect(await fetchCockpit("session-token")).toEqual({
      status: "unavailable",
    });
  });

  it("a body that is not JSON is unavailable", async () => {
    fetchMock.mockResolvedValue(new Response("<html>", { status: 200 }));
    expect(await fetchCockpit("session-token")).toEqual({
      status: "unavailable",
    });
  });

  it("the request carries a deadline", async () => {
    answer({} as CockpitData);
    await fetchCockpit("session-token");
    expect(fetchMock.mock.calls[0][1].signal).toBeInstanceOf(AbortSignal);
  });
});
