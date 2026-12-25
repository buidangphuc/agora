import type { XuLiabilityView, XuSource } from "@/lib/gateway/xu";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Card, CardContent, CardHeader } from "@fe-platform/ui/adapters/Card";
import { Statistic } from "@fe-platform/ui/adapters/Statistic";

const SOURCE: Record<XuSource, string> = {
  CHECK_IN: "Điểm danh",
  REFERRAL: "Giới thiệu bạn bè",
  OTHER: "Nguồn khác",
};

const number = new Intl.NumberFormat("vi-VN");
const xu = (amount: number) => `${number.format(amount)} xu`;

export function XuLiabilityCard({ xu: view }: { xu: XuLiabilityView | null }) {
  return (
    <Card data-testid="xu-liability">
      <CardHeader>
        <h2 className="text-base font-semibold text-text-primary">
          Xu của người mua
        </h2>
      </CardHeader>
      <CardContent>
        {view ? (
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <Statistic title="Xu đang lưu hành" value={xu(view.open)} />
            <Statistic
              title="Hết hạn trong 30 ngày tới"
              value={xu(view.expiring)}
            />
            <Statistic
              title="Đang giữ cho đơn chưa đặt xong"
              value={xu(view.held)}
            />
            <Statistic
              title="Đã dùng trong 30 ngày qua"
              value={xu(view.spent)}
            />
            <Statistic
              title="Đã hoàn trong 30 ngày qua"
              value={xu(view.returned)}
            />
            <Statistic
              title="Đã hết hạn trong 30 ngày qua"
              value={xu(view.expired)}
            />
            <div className="flex flex-col gap-1 text-sm">
              <p className="text-text-secondary">Đã phát trong 30 ngày qua</p>
              {view.earned.length === 0 ? (
                <p>Chưa phát xu nào</p>
              ) : (
                <ul>
                  {view.earned.map((e) => (
                    <li key={e.source}>
                      {SOURCE[e.source]}: <strong>{xu(e.amount)}</strong>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </div>
        ) : (
          <Alert
            type="error"
            title="Chưa tải được số xu"
            description="Vui lòng tải lại trang sau."
          />
        )}
      </CardContent>
    </Card>
  );
}
