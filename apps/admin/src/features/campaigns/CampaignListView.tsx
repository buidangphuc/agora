import type { Trail } from "@/domain/cursorTrail";
import { labelOf } from "@/domain/labels";
import { ReadFailure } from "@/features/undos/ReadFailure";
import type {
  CampaignFilterStatus,
  CampaignView,
} from "@/lib/gateway/campaigns";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Card } from "@fe-platform/ui/adapters/Card";
import { FilterBar } from "@fe-platform/ui/adapters/FilterBar";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";

import { CampaignTable } from "./CampaignRow";

export type CampaignFilter = "all" | CampaignFilterStatus;

const FILTERS: { key: CampaignFilter; label: string }[] = [
  { key: "all", label: "Tất cả" },
  { key: "scheduled", label: labelOf("campaignStatus", "scheduled") },
  { key: "active", label: labelOf("campaignStatus", "active") },
  { key: "ended", label: labelOf("campaignStatus", "ended") },
  { key: "cancelled", label: labelOf("campaignStatus", "cancelled") },
];

function href(filter: CampaignFilter): string {
  return filter === "all"
    ? "/admin/campaigns"
    : `/admin/campaigns?status=${filter}`;
}

export function CampaignListView({
  campaigns,
  nextCursor,
  cursor,
  filter,
  flashSaleDisabled,
  error,
  canEdit,
  trail,
}: {
  campaigns: CampaignView[];
  nextCursor: string;
  cursor: string;
  filter: CampaignFilter;
  flashSaleDisabled: boolean;
  error?: "unavailable";
  canEdit: boolean;
  trail?: Trail;
}) {
  return (
    <div className="flex flex-col gap-6 md:gap-8">
      <PageHeader
        app="work"
        title="Chiến dịch flash sale"
        description="Quản lý chiến dịch flash sale trên toàn sàn."
        actions={
          canEdit ? (
            <Link
              href="/admin/campaigns/new"
              variant="primary"
              size="md"
              fullWidth="mobile"
              data-testid="campaign-create-link"
            >
              Tạo flash sale
            </Link>
          ) : undefined
        }
      />

      {flashSaleDisabled ? (
        <Alert
          type="warning"
          data-testid="flash-sale-disabled-banner"
          description="Flash sale is switched off. Chiến dịch vẫn được lưu nhưng người mua chưa thấy giá flash sale."
        />
      ) : null}

      <FilterBar
        label="Lọc theo trạng thái"
        filters={FILTERS.map((f) => ({
          id: f.key,
          label: f.label,
          testId: `campaign-filter-${f.key}`,
        }))}
        current={filter}
        hrefFor={(id) => href(id as CampaignFilter)}
      />

      {error ? (
        <ReadFailure text="Không tải được danh sách chiến dịch. Dịch vụ khuyến mãi đang tạm ngưng hoặc không phản hồi." />
      ) : campaigns.length === 0 ? (
        flashSaleDisabled ? null : (
          <Alert
            type="info"
            data-testid="campaigns-empty"
            description="Không có chiến dịch nào."
          />
        )
      ) : (
        <Card>
          <CampaignTable campaigns={campaigns} canEdit={canEdit} />
        </Card>
      )}

      <Pagination
        pathname={"/admin/campaigns"}
        params={{
          status: filter === "all" ? undefined : filter,
          cursor,
          ...trail,
        }}
        nextCursor={nextCursor}
      />
    </div>
  );
}
