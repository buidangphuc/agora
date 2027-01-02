import type { ReactNode } from "react";

import { ConsumerShell } from "@/components/shell/ConsumerShell";
import { AuthEventBeacon } from "@/features/auth/AuthEventBeacon";
import { FavoritesProvider } from "@/features/engagement/FavoritesProvider";
import { getPrincipal } from "@/lib/gateway/session";

/** Consumer chrome for every route except checkout. */
export default function ShopLayout({ children }: { children: ReactNode }) {
  return (
    <FavoritesProvider userId={getPrincipal()?.id ?? null}>
      <ConsumerShell>
        <AuthEventBeacon />
        {children}
      </ConsumerShell>
    </FavoritesProvider>
  );
}
