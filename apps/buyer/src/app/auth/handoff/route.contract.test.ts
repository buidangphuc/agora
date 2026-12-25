import { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { cookies } from "next/headers";
import { beforeEach, expect, it, vi } from "vitest";

import { AuthService } from "@fe-platform/contract/platform/identity/v1/identity_connect";
import {
  type RedeemHandoffCodeRequest,
  RedeemHandoffCodeResponse,
} from "@fe-platform/contract/platform/identity/v1/identity_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));

import { buyerOrigin } from "@/features/handoff/config";
import { POST } from "./route";

const CODE = "CODE-ABC-123";
const EXPIRES = new Date("2026-12-31T00:00:00.000Z");
const requests: RedeemHandoffCodeRequest[] = [];

function post() {
  return POST(
    new Request(`${buyerOrigin()}/auth/handoff`, {
      method: "POST",
      headers: {
        origin: buyerOrigin(),
        "content-type": "application/x-www-form-urlencoded",
      },
      body: new URLSearchParams({ code: CODE, next: "/cart?from=seller" }),
    }),
  );
}

beforeEach(async () => {
  vi.clearAllMocks();
  requests.length = 0;
  wire.transport = createRouterTransport(({ service }) => {
    service(AuthService, {
      redeemHandoffCode: (req) => {
        requests.push(req);
        if (req.code !== CODE) {
          throw new ConnectError("invalid code", Code.Unauthenticated);
        }
        return new RedeemHandoffCodeResponse({
          result: {
            token: "access-1",
            refreshToken: "refresh-1",
            refreshExpiresAt: Timestamp.fromDate(EXPIRES),
          },
        });
      },
    });
  });
});

it("a same-origin POST redeems the code for the buyer app and sets the buyer cookies", async () => {
  const res = await post();

  expect(requests.map((r) => r.toJson())).toEqual([
    { code: CODE, targetApp: "HANDOFF_APP_BUYER" },
  ]);
  expect(res.status).toBe(303);
  expect(res.headers.get("location")).toBe("/cart?from=seller");
  expect(res.headers.get("location")).not.toContain(CODE);
  const jar = await cookies();
  expect(vi.mocked(jar.set).mock.calls).toEqual([
    [
      "session",
      "access-1",
      expect.objectContaining({ httpOnly: true, sameSite: "lax", path: "/" }),
    ],
    [
      "agora_refresh",
      "refresh-1",
      expect.objectContaining({ httpOnly: true, expires: EXPIRES }),
    ],
  ]);
});
