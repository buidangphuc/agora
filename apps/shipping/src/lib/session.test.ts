import { beforeEach, describe, expect, it, vi } from "vitest";

import { FakeJar, notFound, redirect, token } from "@/test/next";

const jar = new FakeJar();

vi.mock("next/headers", () => ({
  cookies: async () => jar,
  headers: async () => jar.headers(),
}));
vi.mock("next/navigation", () => ({ redirect, notFound }));
vi.mock("@/lib/clients", () => ({ makeClients: () => ({}) }));

import { load } from "./session";

const call = () => load("/overview", async () => "data");

beforeEach(() => jar.reset());

describe("entering a page of the shipping app", () => {
  it("sends a guest to the sign-in", async () => {
    await expect(call()).rejects.toThrow(
      "NEXT_REDIRECT:/login?next=%2Foverview",
    );
  });

  it("asks for the new password before it asks for shipment.view", async () => {
    jar.set("shipping_session", token([]));
    jar.set("shipping_session.mcp", "1");
    await expect(call()).rejects.toThrow("NEXT_REDIRECT:/change-password");
  });

  it("turns away an account without shipment.view", async () => {
    jar.set("shipping_session", token(["order.view"]));
    await expect(call()).rejects.toThrow("NEXT_REDIRECT:/forbidden");
  });

  it("lets an account with shipment.view in", async () => {
    jar.set("shipping_session", token(["shipment.view"]));
    await expect(call()).resolves.toEqual({ ok: true, value: "data" });
  });

  it("does not read the cookie of the admin app", async () => {
    jar.set("admin_session", token(["shipment.view"]));
    await expect(call()).rejects.toThrow("NEXT_REDIRECT:/login");
  });
});
