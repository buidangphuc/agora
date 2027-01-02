import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Select } from "@fe-platform/ui/adapters/Select";
import { Textarea } from "@fe-platform/ui/adapters/Textarea";
import { TITLE_LIMIT } from "../domain/validation";
import { Section } from "./Section";
import type { CategoryOption } from "./types";
import type { ListingFormState } from "./useListingForm";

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
        helperText={`${[...title].length}/${TITLE_LIMIT}`}
        id="title"
        name="title"
        required
        value={title}
        onChange={(e) => {
          noteEdit("title");
          change("title", () => setTitle(e.target.value));
        }}
        onBlur={() => touch("title")}
        placeholder="VD: Điện thoại Cua Đồng C15 256GB - Hàng Chính Hãng"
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
      <Textarea
        label="Mô tả chi tiết"
        id="description"
        name="description"
        rows={5}
        limit={FIELD_LIMITS["listing.description"].max}
        value={description}
        onValueChange={(next) => {
          noteEdit("description");
          setDescription(next);
        }}
        placeholder="Thông số kỹ thuật, chất liệu, kích thước, xuất xứ, chính sách bảo hành..."
      />
    </Section>
  );
}
