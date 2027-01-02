import { useAsyncAction } from "@fe-platform/ui";
import { unstable_rethrow } from "next/navigation";
import { useState } from "react";

import { getUploadUrlAction } from "../actions";
import { UPLOAD_FAILED, imageSizeError } from "../domain/image";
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
            setUploadError("Chỉ chấp nhận file hình ảnh.");
            return;
          }
          const sizeError = imageSizeError(file.size);
          if (sizeError) {
            setUploadError(sizeError);
            return;
          }
          const res = await getUploadUrlAction(file.type, file.size, file.name);
          if (!res.ok || !res.uploadUrl || !res.imageKey) {
            setUploadError(res.message || UPLOAD_FAILED);
            return;
          }
          const uploadRes = await fetch(res.uploadUrl, {
            method: "PUT",
            headers: { "Content-Type": file.type },
            body: file,
          });
          if (!uploadRes.ok) {
            setUploadError(UPLOAD_FAILED);
            return;
          }
          newKeys.push(res.imageKey);
        }
        setImageKeys(newKeys);
      } catch (err: unknown) {
        unstable_rethrow(err);
        console.error("useImageUpload: the upload threw", err);
        setUploadError(UPLOAD_FAILED);
      } finally {
        input.value = "";
      }
    });
  }

  return { imageKeys, setImageKeys, uploading, uploadError, handleFileChange };
}
