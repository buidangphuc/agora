import { type Server, createServer } from "node:http";
import type { AddressInfo } from "node:net";

import { Code, ConnectError, createPromiseClient } from "@connectrpc/connect";
import { connectNodeAdapter } from "@connectrpc/connect-node";
import { ListingService } from "@fe-platform/contract/platform/listing/v1/listing_connect";
import {
  afterAll,
  beforeAll,
  beforeEach,
  describe,
  expect,
  it,
  vi,
} from "vitest";

import type { GatewayTransportOptions } from "./transport";

vi.mock("next/headers", () => ({
  headers: async () => {
    throw new Error("outside a request scope");
  },
}));

const seen: Headers[] = [];
let server: Server;
let gatewayTransport: (
  options?: GatewayTransportOptions,
) => ReturnType<typeof import("./transport")["gatewayTransport"]>;

const getListing = (options?: GatewayTransportOptions) =>
  createPromiseClient(ListingService, gatewayTransport(options)).getListing({
    id: "l1",
  });

beforeAll(async () => {
  server = createServer(
    connectNodeAdapter({
      routes: (router) =>
        router.service(ListingService, {
          getListing: (_req, ctx) => {
            seen.push(ctx.requestHeader);
            if (ctx.requestHeader.has("authorization")) {
              throw new ConnectError("expired", Code.Unauthenticated);
            }
            return { listing: { id: "l1" } };
          },
        }),
    }),
  );
  await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
  const { port } = server.address() as AddressInfo;
  vi.stubEnv("GATEWAY_URL", `http://127.0.0.1:${port}`);
  vi.resetModules();
  ({ gatewayTransport } = await import("./transport"));
});

beforeEach(() => {
  seen.length = 0;
});

afterAll(async () => {
  vi.unstubAllEnvs();
  server.closeAllConnections();
  await new Promise((done) => server.close(done));
});

describe("gatewayTransport", () => {
  it("retries once without the bearer on Unauthenticated when fallback is on", async () => {
    const res = await getListing({ token: "stale", anonymousFallback: true });
    expect(res.listing?.id).toBe("l1");
    expect(seen.map((h) => h.get("authorization"))).toEqual([
      "bearer stale",
      null,
    ]);
  });

  it("surfaces Unauthenticated when fallback is off", async () => {
    await expect(getListing({ token: "stale" })).rejects.toMatchObject({
      code: Code.Unauthenticated,
    });
    expect(seen.map((h) => h.get("authorization"))).toEqual(["bearer stale"]);
  });

  it("passes timeoutMs on as the call deadline", async () => {
    await getListing({ timeoutMs: 4321 });
    await getListing();
    expect(seen.map((h) => h.get("connect-timeout-ms"))).toEqual([
      "4321",
      null,
    ]);
  });
});
