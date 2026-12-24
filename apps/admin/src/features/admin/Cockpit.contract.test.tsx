import { render, screen, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";

import { fetchCockpit } from "@/lib/gateway/cockpit";
import { Cockpit } from "./Cockpit";
import golden from "./testdata/cockpit.json";

afterEach(() => vi.unstubAllGlobals());

it("renders the gateway golden", async () => {
  const fetchMock = vi.fn(async () => Response.json(golden));
  vi.stubGlobal("fetch", fetchMock);
  const result = await fetchCockpit("admin-token");
  expect(fetchMock).toHaveBeenCalledWith(
    expect.stringMatching(/\/api\/admin\/metrics$/),
    expect.objectContaining({
      headers: { Authorization: "Bearer admin-token" },
    }),
  );
  if (result.status !== "ok") throw new Error(result.status);
  render(<Cockpit initial={result.data} />);

  const card = (title: string) =>
    within(screen.getByTestId("cockpit_metrics")).getByText(title)
      .parentElement;
  expect(card("24h Paid Orders")).toHaveTextContent("7 đơn");
  expect(card("24h Gross Revenue (GMV)")).toHaveTextContent("2,100,000 ₫");
  expect(card("Total Gateway Throughput")).toHaveTextContent("42.5 req/sec");
  expect(card("Average gRPC P95 Latency")).toHaveTextContent("13.2 ms");

  const search = within(screen.getByTestId("cockpit_health"))
    .getByText("search")
    .closest("tr");
  expect(search).toHaveTextContent("HEALTHY");
  expect(search).toHaveTextContent("27.9 ms");
  expect(search).toHaveTextContent("1.00%");

  const orders = within(screen.getByTestId("cockpit_orders")).getAllByRole(
    "listitem",
  );
  expect(orders).toHaveLength(2);
  expect(orders[0]).toHaveTextContent("o-9");
  expect(orders[0]).toHaveTextContent("15:30:00 (UTC+7)");
  expect(orders[0]).toHaveTextContent("300,000 ₫");

  const traces = within(screen.getByTestId("cockpit_traces")).getAllByRole(
    "link",
  );
  expect(traces.map((a) => a.getAttribute("href"))).toEqual([
    "http://localhost:16686/trace/bbb222",
    "http://localhost:16686/trace/aaa111",
  ]);
  expect(traces[0]).toHaveTextContent("GET /api/search");
  expect(traces[0]).toHaveTextContent("1 spans · 20.0 ms");

  expect(screen.getByTestId("tracking-quality-status")).toHaveTextContent(
    "DEGRADED",
  );
  const view = within(screen.getByTestId("tracking-quality-row-view"));
  expect(view.getAllByRole("cell").map((c) => c.textContent)).toEqual([
    "view",
    "12",
    "4",
    "25.0%",
  ]);
});
