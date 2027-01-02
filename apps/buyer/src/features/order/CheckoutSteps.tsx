import { AddressSelectorModal } from "@/features/address/AddressSelectorModal";
import { formatAddress } from "@/features/address/domain/formatAddress";
import type { ViewAddress } from "@/lib/gateway/addresses";
import type { ViewCartItem } from "@/lib/gateway/cart";
import type {
  ViewCheckoutGroup,
  ViewCheckoutXu,
  ViewVoucherQuote,
} from "@/lib/gateway/orders";
import type { ViewVoucher } from "@/lib/gateway/promotion";
import type { EcommerceItem } from "@fe-platform/analytics";
import type { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { formatMoney } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@fe-platform/ui/adapters/Card";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Radio } from "@fe-platform/ui/adapters/Radio";
import { Tag } from "@fe-platform/ui/adapters/Tag";
import { CheckoutGroups } from "./CheckoutGroups";
import { PaymentOptionsGrid } from "./PaymentOptionsGrid";
import { PlaceOrderForm } from "./PlaceOrderForm";
import { VoucherModal } from "./VoucherModal";
import { XuSwitch } from "./XuSwitch";
import { type CheckoutState, checkoutHref } from "./domain/checkoutParams";
import { paymentOptionFor } from "./domain/paymentOptions";
import type { ShippingFee } from "./domain/shippingCopy";

const NOTHING_TO_PAY = "Đơn này không cần thanh toán";

function StepActions({
  backHref,
  nextHref,
}: {
  backHref?: string;
  /** Omit to render a disabled "Tiếp tục". */
  nextHref?: string;
}) {
  return (
    <div className="flex items-center justify-between gap-3">
      {backHref ? (
        <span className="text-sm font-medium text-text-secondary">
          <Link href={backHref} variant="subtle">
            Quay lại
          </Link>
        </span>
      ) : (
        <span />
      )}
      <span className="hidden lg:block">
        {nextHref ? (
          <Link href={nextHref} variant="primary">
            Tiếp tục
          </Link>
        ) : (
          <Button size="lg" disabled>
            Tiếp tục
          </Button>
        )}
      </span>
    </div>
  );
}

export function AddressStep({
  addresses,
  state,
}: {
  addresses: ViewAddress[];
  state: CheckoutState;
}) {
  return (
    <div className="space-y-4">
      <AddressSelectorModal addresses={addresses} selectedId={state.addr} />
      <StepActions
        nextHref={
          state.addr ? checkoutHref({ ...state, step: "shipping" }) : undefined
        }
      />
    </div>
  );
}

export function ShippingStep({
  shipping,
  state,
  groups,
  items,
}: {
  shipping: ShippingFee;
  state: CheckoutState;
  groups: ViewCheckoutGroup[];
  items: ViewCartItem[];
}) {
  return (
    <div className="space-y-4">
      <Card>
        <CardHeader>
          <CardTitle>Phương thức vận chuyển</CardTitle>
        </CardHeader>
        <CardContent>
          <div className="space-y-4">
            <Radio
              name="shippingMethod"
              value="standard"
              checked
              readOnly
              label="Giao hàng tiêu chuẩn"
              description="Phí vận chuyển ước tính theo địa chỉ nhận hàng."
            />
            <CheckoutGroups groups={groups} items={items} shippingQuoted />
          </div>
        </CardContent>
      </Card>
      <StepActions
        backHref={checkoutHref({ ...state, step: "address" })}
        nextHref={checkoutHref({ ...state, step: "payment" })}
      />
    </div>
  );
}

export function PaymentStep({
  state,
  groups,
  quotes,
  enabledMethods,
  available,
  myVouchers,
  shopNames,
  xu,
  total,
}: {
  state: CheckoutState;
  groups: ViewCheckoutGroup[];
  quotes: ViewVoucherQuote[];
  /** Null when the methods could not be read. */
  enabledMethods: PaymentMethod[] | null;
  available?: Record<string, ViewVoucher[]>;
  myVouchers?: ViewVoucher[];
  xu: ViewCheckoutXu;
  total: number;
  shopNames?: Record<string, string>;
}) {
  return (
    <div className="space-y-4">
      <Card>
        <CardHeader>
          <CardTitle>Phương thức thanh toán</CardTitle>
        </CardHeader>
        <CardContent>
          <div className="space-y-4">
            {total === 0 ? (
              <p className="text-sm text-text-primary">{NOTHING_TO_PAY}</p>
            ) : (
              <>
                {enabledMethods === null && (
                  <Alert
                    type="warning"
                    description="Thanh toán trực tuyến hiện không khả dụng. Bạn vẫn có thể thanh toán khi nhận hàng."
                  />
                )}
                <PaymentOptionsGrid
                  methods={enabledMethods}
                  selected={state.pay}
                />
              </>
            )}
          </div>
        </CardContent>
      </Card>
      <VoucherModal
        state={state}
        groups={groups}
        quotes={quotes}
        available={available}
        myVouchers={myVouchers}
        shopNames={shopNames}
      />
      <Card>
        <CardHeader>
          <CardTitle>Xu</CardTitle>
        </CardHeader>
        <CardContent>
          <XuSwitch xu={xu} on={state.xu} />
        </CardContent>
      </Card>
      <StepActions
        backHref={checkoutHref({ ...state, step: "shipping" })}
        nextHref={checkoutHref({ ...state, step: "confirm" })}
      />
    </div>
  );
}

export function ConfirmStep({
  state,
  address,
  items,
  groups,
  shippingQuoted,
  shipping,
  total,
  xuAmount,
  trackItems,
  vouchers,
  payUnavailable,
}: {
  state: CheckoutState;
  address: Pick<
    ViewAddress,
    | "id"
    | "recipientName"
    | "phone"
    | "street"
    | "province"
    | "provinceName"
    | "wardCode"
    | "wardName"
  >;
  items: ViewCartItem[];
  groups: ViewCheckoutGroup[];
  shippingQuoted: boolean;
  shipping: ShippingFee;
  total: number;
  xuAmount: number;
  trackItems: EcommerceItem[];
  vouchers: ViewVoucherQuote[];
  payUnavailable: boolean;
}) {
  const payment = paymentOptionFor(state.pay);
  return (
    <div className="space-y-4">
      <Card>
        <CardHeader>
          <CardTitle>Xác nhận đơn hàng</CardTitle>
        </CardHeader>
        <CardContent>
          <div className="space-y-4">
            {payUnavailable && total > 0 && (
              <Alert
                type="warning"
                description="Phương thức thanh toán đã chọn hiện không khả dụng. Đơn hàng sẽ được thanh toán khi nhận hàng."
              />
            )}
            <Descriptions
              column={1}
              items={[
                {
                  key: "recipient",
                  label: "Người nhận",
                  children: `${address.recipientName} · ${address.phone}`,
                },
                {
                  key: "address",
                  label: "Địa chỉ",
                  children: formatAddress(address),
                },
                {
                  key: "shipping",
                  label: "Vận chuyển",
                  children: (
                    <span className="inline-flex flex-wrap items-center gap-2">
                      Giao hàng tiêu chuẩn
                      {shipping.isFree ? (
                        <Tag color="success">Freeship</Tag>
                      ) : (
                        formatMoney(shipping.fee)
                      )}
                    </span>
                  ),
                },
                {
                  key: "payment",
                  label: "Thanh toán",
                  children: total === 0 ? NOTHING_TO_PAY : payment.title,
                },
                {
                  key: "voucher",
                  label: "Mã giảm giá",
                  children: state.pv ?? "-",
                },
              ]}
            />
            <CheckoutGroups
              groups={groups}
              items={items}
              shippingQuoted={shippingQuoted}
            />
          </div>
        </CardContent>
      </Card>
      <PlaceOrderForm
        addressId={address.id}
        method={state.pay}
        vouchers={vouchers}
        itemIds={items.map((it) => it.id)}
        confirmedAddress={{
          recipientName: address.recipientName,
          phone: address.phone,
          street: address.street,
          province: address.province,
          wardCode: address.wardCode,
        }}
        total={total}
        xuAmount={xuAmount}
        shippingTier={shipping.isFree ? "FREE" : "STANDARD"}
        items={trackItems}
        backHref={checkoutHref({ ...state, step: "payment" })}
      />
    </div>
  );
}
