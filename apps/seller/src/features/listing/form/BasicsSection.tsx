import { FormItem } from "@fe-platform/ui/adapters/FormItem";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Select } from "@fe-platform/ui/adapters/Select";
import { Section } from "./Section";
import type { CategoryOption } from "./types";
import type { ListingFormState } from "./useListingForm";

// Native textarea on the same tokens as Input (no Textarea in the core set yet).
const textareaClass =
  "block min-h-touch w-full rounded-xl border border-border-strong bg-surface-card px-4 py-3 text-base text-text-primary transition duration-150 placeholder:text-text-disabled focus-visible:border-action-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus-ring aria-invalid:border-danger";

export function BasicsSection({
  form,
  categories,
}: { form: ListingFormState; categories: CategoryOption[] }) {
  const {
    title,
    setTitle,
    categoryId,
    changeCategory,
    description,
    setDescription,
    errorOf,
    touch,
    change,
    noteEdit,
  } = form;
  return (
    <Section title="Thông tin cơ bản">
      <Input
        label="Tên sản phẩm"
        error={errorOf("title")}
        id="title"
        name="title"
        required
        value={title}
        onChange={(e) => {
          noteEdit("title");
          change("title", () => setTitle(e.target.value));
        }}
        onBlur={() => touch("title")}
        placeholder="VD: Điện thoại iPhone 15 Pro Max 256GB - Hàng Chính Hãng"
      />
      <Select
        label="Ngành hàng"
        required
        error={errorOf("categoryId")}
        id="categoryId"
        name="categoryId"
        value={categoryId}
        onChange={(e) =>
          change("categoryId", () => changeCategory(e.target.value))
        }
        onBlur={() => touch("categoryId")}
        placeholder="-- Chọn ngành hàng --"
        options={categories.map((c) => ({
          value: c.id,
          label: `${c.iconUrl ? `${c.iconUrl} ` : ""}${c.name}`,
        }))}
      />
      <FormItem label="Mô tả chi tiết">
        <textarea
          id="description"
          name="description"
          rows={5}
          value={description}
          onChange={(e) => {
            noteEdit("description");
            setDescription(e.target.value);
          }}
          className={textareaClass}
          placeholder="Thông số kỹ thuật, chất liệu, kích thước, xuất xứ, chính sách bảo hành..."
        />
      </FormItem>
    </Section>
  );
}
