import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { FakeJar, notFound, redirect, token } from "@/test/next";

const jar = new FakeJar();
const getParcelStats = vi.fn();

vi.mock("next/headers", () => ({
  cookies: async () => jar,
  headers: async () => jar.headers(),
}));
vi.mock("next/navigation", () => ({ redirect, notFound }));
vi.mock("@/lib/clients", () => ({
  makeClients: () => ({ logistics: { getParcelStats } }),
}));

import OverviewPage from "../(shipping)/overview/page";
import LoginPage from "./page";

beforeEach(() => {
  jar.reset();
  vi.clearAllMocks();
  jar.set("shipping_session", token(["shipment.view"]));
});

async function followRedirect(run: () => Promise<unknown>) {
  await expect(run()).rejects.toThrow("NEXT_REDIRECT:/login?");
  const to = new URL(
    String(redirect.mock.lastCall?.[0]),
    "http://shipping.test",
  );
  return Object.fromEntries(to.searchParams);
}

describe("a session that the server revoked", () => {
  beforeEach(() => {
    getParcelStats.mockRejectedValue(
      new ConnectError("revoked", Code.Unauthenticated),
    );
  });

  it("shows the sign-in form instead of going back to the page", async () => {
    const params = await followRedirect(() => OverviewPage());
    expect(params.next).toBe("/overview");
    await expect(
      LoginPage({ searchParams: Promise.resolve(params) }),
    ).resolves.toBeTruthy();
  });

  it("shows the sign-in form although a password change is pending", async () => {
    jar.set("shipping_session.mcp", "1");
    await expect(
      LoginPage({ searchParams: Promise.resolve({ expired: "1" }) }),
    ).resolves.toBeTruthy();
  });
});
