import { UploadRejection } from "@fe-platform/ui/adapters/FileUpload";

import { type PicturePurposeName, createPictureUploadAction } from "./actions";

const TIMEOUT_MS = 120_000;

export class UploadRefused extends UploadRejection {}

function put(
  url: string,
  file: File,
  onProgress: (percent: number) => void,
): Promise<void> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    const failed = () => reject(new Error(`picture upload: ${xhr.status}`));
    xhr.open("PUT", url);
    xhr.timeout = TIMEOUT_MS;
    xhr.setRequestHeader("Content-Type", file.type);
    xhr.setRequestHeader("If-None-Match", "*");
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) {
        onProgress(Math.round((e.loaded / e.total) * 100));
      }
    };
    xhr.onload = () =>
      xhr.status >= 200 && xhr.status < 300 ? resolve() : failed();
    xhr.onerror = failed;
    xhr.ontimeout = failed;
    xhr.send(file);
  });
}

export async function uploadPicture(
  purpose: PicturePurposeName,
  file: File,
  onProgress: (percent: number) => void,
): Promise<string> {
  const grant = await createPictureUploadAction({
    purpose,
    contentType: file.type,
    size: file.size,
  });
  if (!grant.ok) throw new UploadRefused(grant.error);
  if (!grant.data) throw new Error("picture upload: no address");
  await put(grant.data.url, file, onProgress);
  return grant.data.key;
}
