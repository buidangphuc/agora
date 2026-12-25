import { settle } from "@/features/account/domain/settle";
import { LoyaltyWidget } from "@/features/engagement/LoyaltyWidget";
import { getPrincipal } from "@/lib/gateway/session";
import { getMyXu } from "@/lib/gateway/xu";

/** Daily check-in widget for signed-in buyers only. */
export async function LoyaltyBlock() {
  if (!getPrincipal()) return null;
  const xu = await settle(getMyXu);
  return <LoyaltyWidget initial={xu.data} />;
}
