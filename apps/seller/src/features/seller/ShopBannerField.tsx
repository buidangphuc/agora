"use client";

import { unstable_rethrow } from "next/navigation";

import { useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import { UPLOAD_FAILED, imageSizeError } from "@/features/listing/domain/image";

import { getShopBannerUploadAction } from "./actions";

const TYPES = ["image/jpeg", "image/png", "image/webp"];

export function ShopBannerField({
  shopId,
  value,
  onChange,
}: {
  shopId: string;
  value: string;
  onChange: (key: string, preview: string) => void;
}) {
  const [error, setError] = useState("");
  const { isRunning: uploading, run } = useAsyncAction();

  async function handleChange(e: React.ChangeEvent<HTMLInputElement>) {
    const input = e.target;
    const file = input.files?.[0];
    if (!file) return;
    setError("");
    if (!TYPES.includes(file.type)) {
      setError("Chỉ chấp nhận ảnh JPEG, PNG hoặc WebP.");
      return;
    }
    const sizeError = imageSizeError(file.size);
    if (sizeError) {
      setError(sizeError);
      return;
    }
    await run(async () => {
      try {
        const res = await getShopBannerUploadAction(
          shopId,
          file.type,
          file.size,
        );
        if (!res.ok || !res.data) {
          setError(res.ok ? UPLOAD_FAILED : res.error);
          return;
        }
        const up = await fetch(res.data.uploadUrl, {
          method: "PUT",
          headers: { "Content-Type": file.type },
          body: file,
        });
        if (!up.ok) {
          setError(UPLOAD_FAILED);
          return;
        }
        onChange(res.data.imageKey, URL.createObjectURL(file));
      } catch (err: unknown) {
        unstable_rethrow(err);

        console.error("ShopBannerField: the upload threw", err);
        setError(UPLOAD_FAILED);
      } finally {
        input.value = "";
      }
    });
  }

  return (
    <div className="space-y-2">
      {value && (
        // eslint-disable-next-line @next/next/no-img-element
        <img
          src={value}
          alt="Banner gian hàng"
          className="max-h-40 w-full rounded-lg object-cover"
        />
      )}
      <label className="block text-sm font-medium text-text-primary">
        Banner gian hàng
        <input
          type="file"
          accept="image/jpeg,image/png,image/webp"
          disabled={uploading}
          onChange={handleChange}
          className="mt-1 block text-sm"
        />
      </label>
      {uploading && <p className="text-xs">Đang tải ảnh lên...</p>}
      {value && (
        <button
          type="button"
          onClick={() => onChange("", "")}
          className="text-sm text-action-danger underline"
        >
          Xóa banner
        </button>
      )}
      {error && (
        <p role="alert" className="text-sm text-action-danger">
          {error}
        </p>
      )}
    </div>
  );
}
