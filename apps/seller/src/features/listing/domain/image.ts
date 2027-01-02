import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";

const MAX_IMAGE_BYTES = FIELD_LIMITS["listing.image_size"].max;

export const UPLOAD_FAILED = "Tải tệp thất bại, vui lòng thử lại.";

export function imageSizeError(sizeBytes: number): string | undefined {
  if (sizeBytes > MAX_IMAGE_BYTES)
    return "Kích thước file không vượt quá 10MB.";
  if (!Number.isInteger(sizeBytes) || sizeBytes < 1) {
    return "File ảnh không có dữ liệu.";
  }
  return undefined;
}
