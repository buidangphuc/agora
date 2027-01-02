import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { BoxLink as Link } from "@fe-platform/ui/adapters/BoxLink";
import { Suspense } from "react";

import { AccountShell } from "@/features/account/AccountShell";
import {
  FollowedFeed,
  FollowedFeedSkeleton,
} from "@/features/account/FollowedFeed";
import { LinkButton } from "@/features/account/LinkButton";
import { listFollowedSellers } from "@/lib/gateway/engagement";
import { getPrincipal } from "@/lib/gateway/session";
import { shopHref, shopLabel } from "@/lib/gateway/shops";
import { Avatar } from "@fe-platform/ui/adapters/Avatar";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Statistic } from "@fe-platform/ui/adapters/Statistic";
import { Tabs } from "@fe-platform/ui/adapters/Tabs";
import { focusRing } from "@fe-platform/ui/adapters/focus";

export const dynamic = "force-dynamic";

export const metadata = {
  title: "Shop đang theo dõi",
};

type FollowingTab = "shops" | "items";

function parseTab(value: string | undefined): FollowingTab {
  return value === "items" ? "items" : "shops";
}

export default async function FollowingPage(props: {
  searchParams?: Promise<{ tab?: string }>;
}) {
  const searchParams = await props.searchParams;
  if (!getPrincipal()) redirectGuestToLogin("/account/following", searchParams);

  const tab = parseTab(searchParams?.tab);
  const followed = await listFollowedSellers();

  return (
    <AccountShell
      current="following"
      title="Shop đang theo dõi"
      description="Các gian hàng và sản phẩm bạn đang theo dõi."
    >
      <Statistic title="Gian hàng đang theo dõi" value={followed.length} />
      <Tabs
        items={[
          { id: "shops", label: "Gian hàng", badge: followed.length },
          { id: "items", label: "Sản phẩm" },
        ]}
        activeId={tab}
        hrefFor={(id) => `/account/following?tab=${id}`}
      />

      {tab === "shops" ? (
        followed.length === 0 ? (
          <Card>
            <Empty
              description="Bạn chưa theo dõi gian hàng nào."
              action={
                <LinkButton href="/search">Khám phá gian hàng</LinkButton>
              }
            />
          </Card>
        ) : (
          <ul className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            {followed.map(({ sellerId, displayName, shopId }) => {
              const label = shopLabel(sellerId, displayName);
              return (
                <li key={sellerId}>
                  <Link
                    href={shopHref(sellerId, shopId)}
                    className={`block rounded-xl ${focusRing}`}
                  >
                    <Card hoverable padded>
                      <div className="flex items-center gap-3">
                        <Avatar name={label} />
                        <span className="min-w-0 truncate text-sm font-medium text-text-primary">
                          {label}
                        </span>
                      </div>
                    </Card>
                  </Link>
                </li>
              );
            })}
          </ul>
        )
      ) : (
        <Suspense fallback={<FollowedFeedSkeleton />}>
          <FollowedFeed sellerIds={followed.map((f) => f.sellerId)} />
        </Suspense>
      )}
    </AccountShell>
  );
}
