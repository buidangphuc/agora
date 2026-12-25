const MAX_IMAGE_BYTES = 10 * 1024 * 1024;

export function imageSizeError(sizeBytes: number): string | undefined {
  if (sizeBytes > MAX_IMAGE_BYTES)
    return "Kích thước file không vượt quá 10MB.";
  if (!Number.isInteger(sizeBytes) || sizeBytes < 1) {
    return "File ảnh không có dữ liệu.";
  }
  return undefined;
}
