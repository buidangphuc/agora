import { useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import { getUploadUrlAction } from "../actions";
import { imageSizeError } from "../domain/image";
import type { ListingDefaults } from "./types";

export function useImageUpload(defaults: ListingDefaults) {
  const [imageKeys, setImageKeys] = useState<string[]>(
    Array.isArray(defaults.imageKeys) ? defaults.imageKeys : [],
  );
  const [uploadError, setUploadError] = useState("");
  const { isRunning: uploading, run: runUpload } = useAsyncAction();

  async function handleFileChange(e: React.ChangeEvent<HTMLInputElement>) {
    const input = e.target;
    const files = input.files;
    if (!files || files.length === 0) return;
    setUploadError("");
    await runUpload(async () => {
      try {
        const newKeys = [...imageKeys];
        for (const file of Array.from(files)) {
          if (!file.type.startsWith("image/")) {
            throw new Error("Chỉ chấp nhận file hình ảnh.");
          }
          const sizeError = imageSizeError(file.size);
          if (sizeError) throw new Error(sizeError);
          const res = await getUploadUrlAction(file.type, file.size, file.name);
          if (!res.ok || !res.uploadUrl || !res.imageKey) {
            throw new Error(res.message || "Không xin được URL upload.");
          }
          const uploadRes = await fetch(res.uploadUrl, {
            method: "PUT",
            headers: { "Content-Type": file.type },
            body: file,
          });
          if (!uploadRes.ok) {
            throw new Error(`Upload thất bại: HTTP ${uploadRes.status}`);
          }
          newKeys.push(res.imageKey);
        }
        setImageKeys(newKeys);
      } catch (err: unknown) {
        setUploadError(
          err instanceof Error ? err.message : "Có lỗi xảy ra khi tải ảnh.",
        );
      } finally {
        input.value = "";
      }
    });
  }

  return { imageKeys, setImageKeys, uploading, uploadError, handleFileChange };
}
