import {
  type AddressUnitErrors,
  AddressUnitFields,
  type AddressUnits,
} from "@fe-platform/ui/adapters/AddressUnitFields";

export function ShopPlaceFields({
  value,
  onChange,
  errors,
}: {
  value: AddressUnits;
  onChange: (value: AddressUnits) => void;
  errors: AddressUnitErrors;
}) {
  return (
    <fieldset className="space-y-2">
      <legend className="text-sm font-medium text-text-primary">
        Nơi gửi hàng
      </legend>
      <p className="text-sm text-text-secondary">
        Phường / xã không hiển thị cho người mua.
      </p>
      <AddressUnitFields value={value} onChange={onChange} errors={errors} />
    </fieldset>
  );
}
