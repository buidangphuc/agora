import { createHandoffHandler } from "@fe-platform/session";

import { buyerOrigin } from "@/features/handoff/config";
import { peekHandoffCode, redeemHandoffCode } from "@/features/handoff/mint";
import { buyerSession } from "@/lib/gateway/session-cookie";

export const dynamic = "force-dynamic";

export const { GET, HEAD, POST } = createHandoffHandler(buyerSession, {
  origin: buyerOrigin(),
  peek: (code) => peekHandoffCode(code, "buyer"),
  redeem: (code) => redeemHandoffCode(code, "buyer"),
});
