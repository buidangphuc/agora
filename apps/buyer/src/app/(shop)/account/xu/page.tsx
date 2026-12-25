import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import Link from "next/link";

import { formatXu } from "@/components/ui/format";
import { AccountShell } from "@/features/account/AccountShell";
import { RetryButton } from "@/features/account/RetryButton";
import { settle } from "@/features/account/domain/settle";
import { getPrincipal } from "@/lib/gateway/session";
import {
  type ViewXuEntryKind,
  getMyXu,
  listMyXuEntries,
} from "@/lib/gateway/xu";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Card, CardContent, CardHeader } from "@fe-platform/ui/adapters/Card";
import { Statistic } from "@fe-platform/ui/adapters/Statistic";
import { Timeline } from "@fe-platform/ui/adapters/Timeline";

export const dynamic = "force-dynamic";

export const metadata = {
  title: "Xu của tôi",
};

const MAX_CURSOR = 512;

const LABEL: Record<ViewXuEntryKind, string> = {
  CHECK_IN: "Điểm danh hằng ngày",
  REFERRAL: "Thưởng giới thiệu bạn bè",
  EXPIRE: "Xu hết hạn",
  SPEND: "Dùng xu cho đơn hàng",
  RETURN: "Hoàn xu",
  OTHER: "Thay đổi khác",
};

const RULES = [
  "Điểm danh mỗi ngày và mời bạn bè để nhận xu.",
  "1 xu = 1đ khi đặt hàng, sau khi bạn hoàn thành một đơn có trả bằng tiền.",
  "Xu có hạn dùng 12 tháng kể từ ngày nhận.",
  "Khi đơn bị hủy hoặc trả hàng, phần đã trả bằng xu được hoàn lại bằng xu.",
  "Xu không đổi được thành tiền mặt.",
];

function SectionTitle({ children }: { children: string }) {
  return (
    <CardHeader>
      <h2 className="text-base font-semibold text-text-primary">{children}</h2>
    </CardHeader>
  );
}

export default async function XuPage(props: {
  searchParams?: Promise<{ cursor?: string | string[] }>;
}) {
  if (!getPrincipal()) redirectGuestToLogin("/account/xu");
  const raw = (await props.searchParams)?.cursor;
  const cursor = typeof raw === "string" && raw.length <= MAX_CURSOR ? raw : "";

  const [account, history] = await Promise.all([
    settle(getMyXu),
    settle(() => listMyXuEntries(cursor)),
  ]);

  return (
    <AccountShell
      current="xu"
      title="Xu của tôi"
      description="Xu nhận được có hạn dùng 12 tháng."
    >
      <Card>
        <SectionTitle>Số dư</SectionTitle>
        <CardContent>
          {account.failed ? (
            <Alert
              type="error"
              description="Chưa tải được số xu."
              action={<RetryButton />}
            />
          ) : (
            <div className="space-y-3">
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <Statistic
                  title="Xu hiện có"
                  value={
                    <span className="text-action-primary">
                      {formatXu(account.data.balance)}
                    </span>
                  }
                />
                <Statistic
                  title="Chuỗi điểm danh"
                  value={`${account.data.streak} ngày`}
                />
              </div>
              {account.data.nextExpiryXu > 0 ? (
                <p className="text-sm text-text-secondary">
                  {formatXu(account.data.nextExpiryXu)} hết hạn ngày{" "}
                  {account.data.nextExpiryDate}
                </p>
              ) : null}
            </div>
          )}
        </CardContent>
      </Card>

      <Card>
        <SectionTitle>Lịch sử xu</SectionTitle>
        <CardContent>
          {history.failed ? (
            <Alert
              type="error"
              description="Chưa tải được lịch sử xu."
              action={<RetryButton />}
            />
          ) : (
            <div className="space-y-4">
              <Timeline
                emptyText="Chưa có giao dịch xu nào."
                items={history.data.entries.map((e) => ({
                  key: e.id,
                  title: LABEL[e.kind],
                  time: e.createdAt,
                  tone: e.amount > 0 ? "success" : "neutral",
                  description: (
                    <span className="inline-flex flex-wrap gap-2">
                      <span
                        className={
                          e.amount > 0
                            ? "font-semibold text-action-primary"
                            : "font-semibold text-text-secondary"
                        }
                      >
                        {e.amount > 0 ? "+" : ""}
                        {formatXu(e.amount)}
                      </span>
                      {e.orderId ? (
                        <Link
                          href={`/account/orders/${e.orderId}`}
                          className="underline"
                        >
                          Đơn #{e.orderId.slice(0, 8)}
                        </Link>
                      ) : null}
                    </span>
                  ),
                }))}
              />
              {cursor || history.data.nextCursor ? (
                <div className="flex gap-4 text-sm">
                  {cursor ? (
                    <Link href="/account/xu" className="underline">
                      Trang đầu
                    </Link>
                  ) : null}
                  {history.data.nextCursor ? (
                    <Link
                      href={`/account/xu?cursor=${encodeURIComponent(history.data.nextCursor)}`}
                      className="underline"
                    >
                      Trang sau
                    </Link>
                  ) : null}
                </div>
              ) : null}
            </div>
          )}
        </CardContent>
      </Card>

      <Card>
        <SectionTitle>Cách dùng xu</SectionTitle>
        <CardContent>
          <ul
            aria-label="Cách dùng xu"
            className="list-disc space-y-1 pl-5 text-sm text-text-secondary"
          >
            {RULES.map((rule) => (
              <li key={rule}>{rule}</li>
            ))}
          </ul>
        </CardContent>
      </Card>
    </AccountShell>
  );
}
