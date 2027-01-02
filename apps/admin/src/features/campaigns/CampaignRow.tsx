"use client";

import { campaignMeaning } from "@/domain/statusMeaning";
import { labelOf } from "@fe-platform/contract/views/labels";
import { StatusTag } from "@fe-platform/ui/adapters/StatusTag";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";
import { type FormEvent, useState } from "react";

import { toVnDateTimeLocal } from "@/domain/dateTime";
import { formatCampaignTime } from "@/features/admin/domain/campaignForm";
import type { CampaignView } from "@/lib/gateway/campaigns";
import { formatMoney, useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Modal } from "@fe-platform/ui/adapters/Modal";

import { cancelCampaignAction, updateCampaignAction } from "./actions";
import type {
  CampaignEditErrors,
  CampaignEditValues,
} from "./domain/campaignForm";

const EDIT_FIELDS: {
  key: keyof CampaignEditValues;
  label: string;
  type: "number" | "datetime-local";
}[] = [
  { key: "salePrice", label: "Giá flash sale (đ)", type: "number" },
  { key: "stockCap", label: "Số lượng tối đa", type: "number" },
  { key: "perBuyerLimit", label: "Giới hạn mỗi người mua", type: "number" },
  { key: "startsAt", label: "Bắt đầu (giờ Việt Nam)", type: "datetime-local" },
  { key: "endsAt", label: "Kết thúc (giờ Việt Nam)", type: "datetime-local" },
];

function editValues(c: CampaignView): CampaignEditValues {
  return {
    salePrice: String(c.salePrice),
    stockCap: String(c.stockCap),
    perBuyerLimit: c.perBuyerLimit > 0 ? String(c.perBuyerLimit) : "",
    startsAt: toVnDateTimeLocal(c.startsAt),
    endsAt: toVnDateTimeLocal(c.endsAt),
  };
}

function CampaignActions({
  campaign,
  onChange: setCampaign,
}: {
  campaign: CampaignView;
  onChange: (campaign: CampaignView) => void;
}) {
  const [cancelOpen, setCancelOpen] = useState(false);
  const [editOpen, setEditOpen] = useState(false);
  const [values, setValues] = useState<CampaignEditValues>(
    editValues(campaign),
  );
  const [fieldErrors, setFieldErrors] = useState<CampaignEditErrors>({});
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();

  const cancellable =
    campaign.status === "scheduled" || campaign.status === "active";
  const editable = campaign.status === "scheduled";

  function closeCancel() {
    if (pending) return;
    setError("");
    setCancelOpen(false);
  }

  function closeEdit() {
    if (pending) return;
    setError("");
    setFieldErrors({});
    setEditOpen(false);
  }

  async function onCancel() {
    if (pending) return;
    setError("");
    const result = await run(() => cancelCampaignAction(campaign.id));
    if (!result.ok) return;
    const res = result.value;
    if (res.ok) {
      setCampaign(res.campaign);
      setCancelOpen(false);
      return;
    }
    setError(res.error);
  }

  async function onEdit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (pending) return;
    setError("");
    setFieldErrors({});
    const result = await run(() => updateCampaignAction(campaign.id, values));
    if (!result.ok) return;
    const res = result.value;
    if (res.ok) {
      setCampaign(res.campaign);
      setValues(editValues(res.campaign));
      setEditOpen(false);
      return;
    }
    setError(res.error);
    if (res.fieldErrors) setFieldErrors(res.fieldErrors as CampaignEditErrors);
  }

  return (
    <>
      <div className="flex gap-2">
        {editable ? (
          <Button
            variant="secondary"
            size="sm"
            data-testid="campaign-edit"
            onClick={() => setEditOpen(true)}
          >
            Sửa
          </Button>
        ) : null}
        {cancellable ? (
          <Button
            variant="danger"
            size="sm"
            data-testid="campaign-cancel"
            onClick={() => setCancelOpen(true)}
          >
            Hủy
          </Button>
        ) : null}
      </div>
      <Modal
        isOpen={cancelOpen}
        onClose={closeCancel}
        size="sm"
        title="Hủy flash sale"
        description={`Chiến dịch ${campaign.id} sẽ dừng ngay và không hoàn tác được.`}
        footer={
          <>
            <Button
              variant="secondary"
              onClick={closeCancel}
              disabled={pending}
            >
              Quay lại
            </Button>
            <Button
              variant="danger"
              data-testid="campaign-cancel-confirm"
              onClick={onCancel}
              isLoading={pending}
              disabled={pending}
            >
              Xác nhận hủy
            </Button>
          </>
        }
      >
        {error ? <Alert type="error" description={error} /> : null}
      </Modal>
      <Modal
        isOpen={editOpen}
        onClose={closeEdit}
        size="sm"
        title="Sửa flash sale"
        footer={
          <>
            <Button variant="secondary" onClick={closeEdit} disabled={pending}>
              Quay lại
            </Button>
            <Button
              type="submit"
              form={`campaign-edit-${campaign.id}`}
              isLoading={pending}
              disabled={pending}
            >
              Lưu thay đổi
            </Button>
          </>
        }
      >
        <form
          id={`campaign-edit-${campaign.id}`}
          noValidate
          onSubmit={onEdit}
          className="flex flex-col gap-4"
        >
          {EDIT_FIELDS.map((f) => (
            <Input
              key={f.key}
              name={f.key}
              label={f.label}
              type={f.type}
              value={values[f.key]}
              onChange={(e) =>
                setValues((v) => ({ ...v, [f.key]: e.target.value }))
              }
              error={fieldErrors[f.key]}
            />
          ))}
          {error ? <Alert type="error" description={error} /> : null}
        </form>
      </Modal>
    </>
  );
}

const COLUMNS: TableColumn<CampaignView>[] = [
  { key: "id", title: "Mã chiến dịch", dataIndex: "id" },
  { key: "listing", title: "Mã tin đăng", dataIndex: "listingId" },
  {
    key: "price",
    title: "Giá flash sale",
    align: "right",
    render: (c) => formatMoney(c.salePrice),
  },
  {
    key: "sold",
    title: "Đã bán / tối đa",
    render: (c) => `${c.stockSold} / ${c.stockCap}`,
  },
  {
    key: "time",
    title: "Thời gian",
    render: (c) =>
      `${formatCampaignTime(c.startsAt)} – ${formatCampaignTime(c.endsAt)}`,
  },
  {
    key: "status",
    title: "Trạng thái",
    render: (c) => (
      <span data-testid="campaign-status" data-status={c.status}>
        <StatusTag meaning={campaignMeaning(c.status)}>
          {labelOf("campaignStatus", c.status)}
        </StatusTag>
      </span>
    ),
  },
];

export function CampaignTable({
  campaigns,
  canEdit,
}: {
  campaigns: CampaignView[];
  canEdit: boolean;
}) {
  const [changed, setChanged] = useState<{
    source: CampaignView[];
    rows: Record<string, CampaignView>;
  }>({ source: campaigns, rows: {} });
  const overrides = changed.source === campaigns ? changed.rows : {};
  const rows = campaigns.map((c) => overrides[c.id] ?? c);
  const actions: TableColumn<CampaignView> = {
    key: "actions",
    title: "Thao tác",
    render: (c) => (
      <CampaignActions
        campaign={c}
        onChange={(next) =>
          setChanged((all) => ({
            source: campaigns,
            rows: {
              ...(all.source === campaigns ? all.rows : {}),
              [next.id]: next,
            },
          }))
        }
      />
    ),
  };
  return (
    <Table<CampaignView>
      caption="Chiến dịch flash sale"
      columns={canEdit ? [...COLUMNS, actions] : COLUMNS}
      dataSource={rows}
      rowKey="id"
      rowProps={() => ({ "data-testid": "campaign-row" })}
    />
  );
}
