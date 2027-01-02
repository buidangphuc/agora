"use client";

import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { FileUpload } from "@fe-platform/ui/adapters/FileUpload";
import { useCallback } from "react";

import type { PicturePurposeName } from "@/lib/upload/actions";
import { uploadPicture } from "@/lib/upload/pictures";

const TYPES = "image/jpeg,image/png,image/webp";

export function PictureField({
  purpose,
  label,
  disabled,
  onChange,
}: {
  purpose: PicturePurposeName;
  label: string;
  disabled?: boolean;
  onChange: (keys: string[]) => void;
}) {
  const upload = useCallback(
    (file: File, onProgress: (percent: number) => void) =>
      uploadPicture(purpose, file, onProgress),
    [purpose],
  );

  return (
    <FileUpload
      label={label}
      upload={upload}
      accept={TYPES}
      maxBytes={FIELD_LIMITS["engagement.picture_size"].max}
      maxFiles={FIELD_LIMITS["engagement.pictures"].max}
      disabled={disabled}
      onChange={onChange}
    />
  );
}

const UNSENT = "Có ảnh chưa tải lên được. Hãy thử lại hoặc xóa ảnh đó.";

export function unsentPictureText(form: HTMLFormElement | null): string {
  const input = form?.querySelector<HTMLInputElement>('input[type="file"]');
  if (input?.validity.customError) return input.validationMessage;
  const left = form?.querySelector(
    '[data-upload="failed"], [data-upload="refused"]',
  );
  return left ? UNSENT : "";
}
