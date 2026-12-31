import { labelOf } from "@fe-platform/contract/views/labels";
import { FormItem } from "@fe-platform/ui/adapters/FormItem";
import { RadioGroup } from "@fe-platform/ui/adapters/Radio";
import { Section } from "./Section";
import type { ListingFormState } from "./useListingForm";

const STATUS_OPTIONS = [
  {
    value: "published",
    label: labelOf("listingStatus", "PUBLISHED"),
    description: "Hiển thị công khai cho người mua",
  },
  {
    value: "draft",
    label: "Lưu bản nháp",
    description: "Chỉ bạn nhìn thấy sản phẩm này",
  },
];

export function StatusSection({ form }: { form: ListingFormState }) {
  const { status, setStatus } = form;
  return (
    <Section title="Trạng thái">
      <FormItem label="Hiển thị" group>
        <RadioGroup
          name="status"
          value={status}
          onChange={setStatus}
          options={STATUS_OPTIONS}
        />
      </FormItem>
    </Section>
  );
}
