"use client";

import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { FileUpload } from "@fe-platform/ui/adapters/FileUpload";
import { useCallback, useState } from "react";

import type { PicturePurposeName } from "@/lib/upload/actions";
import { UploadRefused, uploadPicture } from "@/lib/upload/pictures";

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
  const [refusal, setRefusal] = useState("");
  const upload = useCallback(
    async (file: File, onProgress: (percent: number) => void) => {
      setRefusal("");
      try {
        return await uploadPicture(purpose, file, onProgress);
      } catch (err) {
        if (err instanceof UploadRefused) setRefusal(err.message);
        throw err;
      }
    },
    [purpose],
  );

  return (
    <FileUpload
      label={label}
      upload={upload}
      accept={TYPES}
      maxBytes={FIELD_LIMITS["engagement.picture_size"].max}
      maxFiles={FIELD_LIMITS["engagement.pictures"].max}
      error={refusal || undefined}
      disabled={disabled}
      onChange={onChange}
    />
  );
}

export function uploadingText(form: HTMLFormElement | null): string {
  const input = form?.querySelector<HTMLInputElement>('input[type="file"]');
  return input?.validity.customError ? input.validationMessage : "";
}
