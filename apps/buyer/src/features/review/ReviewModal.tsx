"use client";

import { unstable_rethrow } from "next/navigation";

import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import { useAsyncAction } from "@fe-platform/ui";
import { useId, useRef, useState } from "react";

import { PictureField, unsentPictureText } from "@/components/PictureField";
import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";

import { Rate } from "@/components/ui/Rate";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { Textarea } from "@fe-platform/ui/adapters/Textarea";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { createReviewAction } from "./actions";

const RATING_LABELS: Record<number, string> = {
  5: "Tuyệt vời (5/5)",
  4: "Hài lòng (4/5)",
  3: "Bình thường (3/5)",
  2: "Không hài lòng (2/5)",
  1: "Rất tệ (1/5)",
};

/**
 * "Viết đánh giá": a Modal with a `Rate` input, a comment and optional
 * pictures. Submit shows `isLoading` and disables the controls, then a success
 * toast and close; a failure keeps the modal open with an inline `Alert`.
 */
export function ReviewModal({
  listingId,
  orderId,
  productTitle,
  onClose,
  onSuccess,
}: {
  listingId: string;
  orderId: string;
  productTitle?: string;
  onClose: () => void;
  onSuccess?: () => void;
}) {
  const formId = useId();
  const form = useRef<HTMLFormElement>(null);
  const toast = useToast();
  const [rating, setRating] = useState(5);
  const [comment, setComment] = useState("");
  const [pictures, setPictures] = useState<string[]>([]);
  const submission = useAsyncAction();
  const submitting = submission.isRunning;
  const [error, setError] = useState("");

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (submitting) return;
    if (!comment.trim()) {
      setError("Vui lòng nhập nội dung đánh giá.");
      return;
    }
    const unsent = unsentPictureText(form.current);
    if (unsent) {
      setError(unsent);
      return;
    }
    setError("");
    await submission.run(async () => {
      try {
        const res = await createReviewAction(
          listingId,
          rating,
          comment.trim(),
          orderId,
          pictures,
        );
        if (!res.ok) {
          setError(res.error);
          return;
        }
        toast.success("Đánh giá sản phẩm thành công!");
        onSuccess?.();
        onClose();
      } catch (thrown) {
        unstable_rethrow(thrown);

        setError(GENERIC_ERROR_MESSAGE);
      }
    });
  }

  return (
    <Modal
      isOpen
      onClose={() => {
        if (!submitting) onClose();
      }}
      title="Đánh giá sản phẩm"
      description={productTitle ? `Sản phẩm: ${productTitle}` : undefined}
      footer={
        <>
          <Button
            variant="outline"
            size="md"
            disabled={submitting}
            onClick={onClose}
          >
            Hủy
          </Button>
          <Button
            type="submit"
            form={formId}
            variant="primary"
            size="md"
            isLoading={submitting}
          >
            Hoàn thành
          </Button>
        </>
      }
    >
      <form
        ref={form}
        id={formId}
        onSubmit={handleSubmit}
        noValidate
        className="space-y-4"
      >
        <div>
          <div className="text-sm font-medium text-text-primary">
            Chất lượng sản phẩm
          </div>
          <div className="mt-2 flex items-center gap-3">
            <Rate
              value={rating}
              onChange={setRating}
              size="lg"
              disabled={submitting}
              label="Chất lượng sản phẩm"
            />
            <span className="text-sm font-medium text-text-secondary">
              {RATING_LABELS[rating]}
            </span>
          </div>
        </div>

        <Textarea
          label="Nhận xét chi tiết"
          rows={4}
          value={comment}
          limit={FIELD_LIMITS["engagement.review_comment"].max}
          disabled={submitting}
          onValueChange={setComment}
          placeholder="Hãy chia sẻ trải nghiệm về sản phẩm, chất lượng đóng gói và thời gian giao hàng nhé..."
        />

        <PictureField
          purpose="REVIEW"
          label="Ảnh đánh giá (tùy chọn)"
          disabled={submitting}
          onChange={setPictures}
        />

        <p className="text-sm text-text-secondary">
          Sau khi gửi, bạn không thể sửa đánh giá.
        </p>

        {error && <Alert type="error" title={error} />}
      </form>
    </Modal>
  );
}
