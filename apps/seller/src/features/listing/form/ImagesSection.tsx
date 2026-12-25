import { getImageUrl } from "@/domain/media";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Image } from "@fe-platform/ui/adapters/Image";
import { Tag } from "@fe-platform/ui/adapters/Tag";
import { Section } from "./Section";
import type { useImageUpload } from "./useImageUpload";

/** Images above this index are below the first screen: lazy loaded. */
const EAGER_IMAGES = 6;

export function ImagesSection({
  upload,
}: { upload: ReturnType<typeof useImageUpload> }) {
  const { imageKeys, setImageKeys, uploading, uploadError, handleFileChange } =
    upload;
  return (
    <Section
      title="Hình ảnh"
      description="Ảnh vuông 1:1, tối thiểu 1 ảnh. Ảnh đầu tiên là ảnh bìa."
    >
      {imageKeys.length > 0 && (
        <ul className="grid grid-cols-2 gap-4 sm:grid-cols-4 xl:grid-cols-5">
          {imageKeys.map((key, idx) => (
            <li key={key} className="relative">
              <Image
                src={getImageUrl(key)}
                alt={`Ảnh sản phẩm ${idx + 1}`}
                aspect="square"
                loading={idx < EAGER_IMAGES ? "eager" : "lazy"}
              />
              {idx === 0 && (
                <span className="absolute bottom-2 left-2">
                  <Tag color="primary">Ảnh bìa</Tag>
                </span>
              )}
              <span className="absolute right-2 top-2">
                <Button
                  size="xs"
                  variant="white"
                  aria-label={`Xoá ảnh ${idx + 1}`}
                  onClick={() =>
                    setImageKeys(imageKeys.filter((_, i) => i !== idx))
                  }
                >
                  ✕
                </Button>
              </span>
            </li>
          ))}
        </ul>
      )}
      <label className="flex min-h-touch cursor-pointer flex-col items-center justify-center gap-2 rounded-2xl border-2 border-dashed border-border-strong bg-surface-muted px-6 py-10 text-center transition hover:border-action-primary focus-within:ring-2 focus-within:ring-focus-ring">
        <span className="text-base font-semibold text-text-primary">
          {uploading ? "Đang tải ảnh lên..." : "Chọn ảnh sản phẩm"}
        </span>
        <span className="text-xs text-text-secondary">
          Chọn nhiều ảnh cùng lúc, tối đa 10MB mỗi ảnh
        </span>
        <input
          type="file"
          accept="image/*"
          multiple
          disabled={uploading}
          onChange={handleFileChange}
          className="sr-only"
        />
      </label>
      {uploadError && <Alert type="error" description={uploadError} />}
    </Section>
  );
}
