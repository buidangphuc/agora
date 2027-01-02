import { ReferralRewardReason } from "@fe-platform/contract/platform/referral/v1/referral_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { formatXu } from "@fe-platform/ui";
import { BoxLink as Link } from "@fe-platform/ui/adapters/BoxLink";

import { AccountShell } from "@/features/account/AccountShell";
import { CopyCodeButton } from "@/features/account/referral/CopyCodeButton";
import { RedeemReferralForm } from "@/features/account/referral/RedeemReferralForm";
import { ShareInviteButton } from "@/features/account/referral/ShareInviteButton";
import { SharedLinks } from "@/features/account/referral/SharedLinks";
import { getMyReferral, listReferralRewards } from "@/lib/gateway/referral";
import { getPrincipal } from "@/lib/gateway/session";
import { listMyShareLinks } from "@/lib/gateway/sharing";
import { Badge } from "@fe-platform/ui/adapters/Badge";
import { Card, CardContent, CardHeader } from "@fe-platform/ui/adapters/Card";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Statistic } from "@fe-platform/ui/adapters/Statistic";
import { Timeline } from "@fe-platform/ui/adapters/Timeline";

export const dynamic = "force-dynamic";

export const metadata = {
  title: "Mời bạn bè",
};

const STATUS = {
  PENDING: { variant: "warning", tone: "warning" },
  HELD: { variant: "warning", tone: "warning" },
  RELEASED: { variant: "success", tone: "success" },
  VOID: { variant: "neutral", tone: "neutral" },
  UNKNOWN: { variant: "neutral", tone: "neutral" },
} as const;

function SectionTitle({ children }: { children: string }) {
  return (
    <CardHeader>
      <h2 className="text-base font-semibold text-text-primary">{children}</h2>
    </CardHeader>
  );
}

export default async function ReferralPage({
  searchParams,
}: {
  searchParams?: Promise<Record<string, string | string[] | undefined>>;
}) {
  if (!getPrincipal()) redirectGuestToLogin("/account/referral");

  const cursor = (await searchParams)?.links;
  const [referral, rewards, sharedLinks] = await Promise.all([
    getMyReferral(),
    listReferralRewards(),
    listMyShareLinks(typeof cursor === "string" ? cursor : ""),
  ]);

  return (
    <AccountShell
      current="referral"
      title="Mời bạn bè"
      description="Chia sẻ mã giới thiệu của bạn để nhận thưởng khi bạn bè tham gia."
    >
      <Card>
        <SectionTitle>Mã giới thiệu của bạn</SectionTitle>
        <CardContent>
          <div className="space-y-4">
            <Descriptions
              column={1}
              items={[
                {
                  key: "code",
                  label: "Mã giới thiệu",
                  children: referral.code ? (
                    <span className="flex flex-wrap items-center gap-3">
                      <span
                        data-testid="referral-code"
                        className="font-mono text-xl font-bold tracking-wider text-action-primary"
                      >
                        {referral.code}
                      </span>
                      <CopyCodeButton code={referral.code} />
                      <ShareInviteButton code={referral.code} />
                    </span>
                  ) : (
                    <span className="flex flex-wrap items-center gap-3">
                      <span className="font-normal text-text-secondary">
                        Bạn chưa có mã giới thiệu.
                      </span>
                      <ShareInviteButton code="" />
                    </span>
                  ),
                },
              ]}
            />
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
              <Statistic title="Đã mời" value={referral.invitedCount} />
              <Statistic
                title="Xu đang chờ"
                value={
                  <span className="text-action-primary">
                    {formatXu(referral.pendingXu)}
                  </span>
                }
              />
              <Statistic
                title="Xu đã nhận"
                value={
                  <span className="text-action-primary">
                    {formatXu(referral.releasedXu)}
                  </span>
                }
              />
            </div>
            <Link href="/account/xu" className="text-sm underline">
              Xem số dư và lịch sử xu
            </Link>
          </div>
        </CardContent>
      </Card>

      <Card>
        <SectionTitle>Nhập mã của bạn bè</SectionTitle>
        <CardContent>
          <RedeemReferralForm
            maxAccountAgeSeconds={referral.redeemMaxAccountAgeSeconds}
          />
        </CardContent>
      </Card>

      <Card>
        <SectionTitle>Lịch sử thưởng</SectionTitle>
        <CardContent>
          <Timeline
            emptyText="Chưa có phần thưởng nào."
            items={rewards.map((r) => ({
              key: r.id,
              title: labelOf(
                "referralRewardReason",
                ReferralRewardReason[r.reason],
              ),
              time: r.createdAt,
              tone: STATUS[r.status].tone,
              description: (
                <span className="flex flex-wrap items-center gap-2">
                  <span
                    className={
                      r.status === "VOID"
                        ? "font-semibold text-text-secondary line-through"
                        : "font-semibold text-action-primary"
                    }
                  >
                    +{formatXu(r.amount)}
                  </span>
                  <Badge variant={STATUS[r.status].variant}>
                    {labelOf("referralRewardBuyer", r.status)}
                  </Badge>
                  {r.status === "PENDING" && r.releaseAt ? (
                    <span className="text-sm text-text-secondary">
                      Dự kiến nhận: {r.releaseAt}
                    </span>
                  ) : null}
                </span>
              ),
            }))}
          />
        </CardContent>
      </Card>

      <Card>
        <SectionTitle>Link đã chia sẻ</SectionTitle>
        <CardContent>
          <SharedLinks page={sharedLinks} />
        </CardContent>
      </Card>
    </AccountShell>
  );
}
