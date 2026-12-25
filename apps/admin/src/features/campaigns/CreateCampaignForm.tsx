"use client";

import { type FormEvent, useState } from "react";

import { formatPrice } from "@/components/ui/format";
import { CampaignDetails } from "@/features/admin/CampaignDetails";
import {
  type CampaignDraft,
  type CampaignField,
  type CampaignFieldErrors,
  EMPTY_DRAFT,
  formatCampaignTime,
  parseCampaignDraft,
  perBuyerLimitText,
} from "@/features/admin/domain/campaignForm";
import type {
  CampaignView,
  CreateCampaignInput,
} from "@/lib/gateway/campaigns";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Modal } from "@fe-platform/ui/adapters/Modal";

import { createCampaignAction } from "./actions";

function newKey(): string {
  return globalThis.crypto.randomUUID();
}

const FIELDS: {
  key: CampaignField;
  label: string;
  type: "text" | "number" | "datetime-local";
  required: boolean;
  help?: string;
}[] = [
  { key: "listingId", label: "Mã tin đăng", type: "text", required: true },
  {
    key: "variantId",
    label: "Mã phân loại",
    type: "text",
    required: false,
    help: "Để trống để áp dụng cho mọi phân loại của tin.",
  },
  {
    key: "salePrice",
    label: "Giá flash sale (₫)",
    type: "number",
    required: true,
  },
  {
    key: "stockCap",
    label: "Số lượng tối đa",
    type: "number",
    required: true,
  },
  {
    key: "perBuyerLimit",
    label: "Giới hạn mỗi người mua",
    type: "number",
    required: false,
    help: "Số sản phẩm mỗi người được mua với giá flash sale. Để trống nếu không giới hạn.",
  },
  {
    key: "startsAt",
    label: "Bắt đầu (giờ Việt Nam)",
    type: "datetime-local",
    required: true,
  },
  {
    key: "endsAt",
    label: "Kết thúc (giờ Việt Nam)",
    type: "datetime-local",
    required: true,
  },
];

function Summary({ value }: { value: CreateCampaignInput }) {
  return (
    <Descriptions
      data-testid="campaign-confirm-summary"
      column={1}
      items={[
        { key: "listing", label: "Mã tin đăng", children: value.listingId },
        {
          key: "variant",
          label: "Mã phân loại",
          children: value.variantId || "Tất cả phân loại",
        },
        {
          key: "price",
          label: "Giá flash sale",
          children: formatPrice(value.salePrice),
        },
        { key: "stock", label: "Số lượng tối đa", children: value.stockCap },
        {
          key: "perBuyer",
          label: "Giới hạn mỗi người mua",
          children: perBuyerLimitText(value.perBuyerLimit),
        },
        {
          key: "starts",
          label: "Bắt đầu",
          children: formatCampaignTime(value.startsAt.toISOString()),
        },
        {
          key: "ends",
          label: "Kết thúc",
          children: formatCampaignTime(value.endsAt.toISOString()),
        },
      ]}
    />
  );
}

export function CreateCampaignForm() {
  const [draft, setDraft] = useState<CampaignDraft>(EMPTY_DRAFT);
  const [fieldErrors, setFieldErrors] = useState<CampaignFieldErrors>({});
  const [review, setReview] = useState<CreateCampaignInput | null>(null);
  const [error, setError] = useState("");
  const [warning, setWarning] = useState("");
  const [created, setCreated] = useState<CampaignView | null>(null);
  const [key, setKey] = useState(newKey);
  const { isRunning: pending, run } = useAsyncAction();

  function onReview(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setWarning("");
    const parsed = parseCampaignDraft(draft);
    if (!parsed.ok) {
      setFieldErrors(parsed.errors);
      return;
    }
    setFieldErrors({});
    setError("");
    setReview(parsed.value);
  }

  function closeReview() {
    if (pending) return;
    setError("");
    setReview(null);
  }

  async function onConfirm() {
    if (pending || !review) return;
    setError("");
    const result = await run(() => createCampaignAction(draft, key));
    if (!result.ok) return;
    const res = result.value;
    if (res.ok) {
      setCreated(res.campaign);
      setReview(null);
      setDraft(EMPTY_DRAFT);
      setKey(newKey());
      return;
    }
    if (res.fieldErrors) setFieldErrors(res.fieldErrors);
    if (res.uncertain || res.fieldErrors) {
      setReview(null);
      setWarning(res.error);
      return;
    }
    setError(res.error);
  }

  if (created) {
    return (
      <div className="flex flex-col gap-6">
        <Alert
          type="success"
          data-testid="campaign-created-status"
          description="Đã tạo chiến dịch flash sale. Thông tin dưới đây do hệ thống trả về."
        />
        <Card padded>
          <CampaignDetails
            campaign={created}
            title="Chiến dịch vừa tạo"
            testId="campaign-created"
          />
        </Card>
        <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap">
          <Link
            href="/admin/campaigns"
            variant="outline"
            size="md"
            fullWidth="mobile"
          >
            Xem danh sách chiến dịch
          </Link>
          <Button
            variant="secondary"
            fullWidth="mobile"
            onClick={() => setCreated(null)}
          >
            Tạo chiến dịch khác
          </Button>
        </div>
      </div>
    );
  }

  return (
    <>
      <Card padded>
        <form
          noValidate
          onSubmit={onReview}
          data-testid="campaign-form"
          className="grid grid-cols-1 gap-5 md:grid-cols-2 md:gap-6"
        >
          {FIELDS.map((f) => (
            <Input
              key={f.key}
              name={f.key}
              label={f.label}
              type={f.type}
              required={f.required}
              min={f.type === "number" ? 1 : undefined}
              step={f.type === "number" ? 1 : undefined}
              inputMode={f.type === "number" ? "numeric" : undefined}
              value={draft[f.key]}
              onChange={(e) =>
                setDraft((d) => ({ ...d, [f.key]: e.target.value }))
              }
              helperText={f.help}
              error={fieldErrors[f.key]}
            />
          ))}
          <div className="flex flex-col gap-4 border-t border-border-subtle pt-6 md:col-span-2">
            {warning ? (
              <Alert
                type="warning"
                data-testid="campaign-form-warning"
                description={warning}
              />
            ) : null}
            <div>
              <Button type="submit" fullWidth="mobile">
                Xem lại trước khi tạo
              </Button>
            </div>
          </div>
        </form>
      </Card>

      <Modal
        isOpen={review !== null}
        onClose={closeReview}
        size="sm"
        title="Xác nhận tạo flash sale"
        description="Chiến dịch áp dụng cho người mua trên toàn sàn. Bạn có thể sửa khi chiến dịch chưa chạy và huỷ khi cần."
        footer={
          <>
            <Button variant="outline" onClick={closeReview} disabled={pending}>
              Quay lại sửa
            </Button>
            <Button onClick={onConfirm} isLoading={pending} disabled={pending}>
              Xác nhận tạo
            </Button>
          </>
        }
      >
        <div className="flex flex-col gap-4">
          {review ? <Summary value={review} /> : null}
          {error ? (
            <Alert
              type="error"
              data-testid="campaign-confirm-error"
              description={error}
            />
          ) : null}
        </div>
      </Modal>
    </>
  );
}
