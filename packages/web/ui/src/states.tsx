import { UndoChannel } from "@fe-platform/contract/platform/order/v1/order_pb";
import type { ReactNode } from "react";
import { ConfirmDialog } from "./adapters/ConfirmDialog";
import { FileUpload } from "./adapters/FileUpload";
import { MoneyField } from "./adapters/MoneyField";
import { ReasonField } from "./adapters/ReasonField";
import { RefundQuote } from "./adapters/RefundQuote";
import { Textarea } from "./adapters/Textarea";
import {
  Alert,
  Avatar,
  Badge,
  Breadcrumb,
  Button,
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
  Checkbox,
  ClosableTag,
  Descriptions,
  Dialog,
  Drawer,
  Empty,
  Image,
  Input,
  Link,
  NativeSelect,
  PageSkeleton,
  Pagination,
  PriceTag,
  Progress,
  Result,
  Select,
  Skeleton,
  Statistic,
  Stepper,
  Table,
  Tabs,
  Tag,
  Timeline,
  ToastProvider,
} from "./index";

const tabItems = [
  { id: "all", label: "All", content: <p>All orders</p> },
  { id: "open", label: "Open", badge: 3, content: <p>Open orders</p> },
  { id: "done", label: "Done", disabled: true },
];

const steps = [
  { id: 1, title: "Cart", status: "complete" as const, href: "/cart" },
  { id: 2, title: "Payment", status: "current" as const },
  { id: 3, title: "Done", status: "upcoming" as const },
];

const options = [
  { value: "a", label: "Alpha" },
  { value: "b", label: "Beta" },
];

const details = [
  { key: "name", label: "Name", children: "Desk lamp" },
  { key: "qty", label: "Qty", children: "2" },
];

export const stateMatrix: Record<string, Record<string, ReactNode>> = {
  Skeleton: {
    text: <Skeleton lines={2} />,
    avatar: <Skeleton variant="avatar" size="lg" />,
    image: <Skeleton variant="image" aspect="4/3" />,
    card: <Skeleton variant="card" />,
  },
  PageSkeleton: {
    default: <PageSkeleton />,
  },
  Progress: {
    default: <Progress label="Upload" percent={40} />,
    success: <Progress label="Upload" percent={100} status="success" />,
    danger: <Progress label="Upload" percent={60} status="danger" size="sm" />,
    hiddenInfo: <Progress label="Upload" percent={20} showInfo={false} />,
  },
  Descriptions: {
    default: <Descriptions title="Order" items={details} />,
    oneColumn: <Descriptions items={details} column={1} bordered={false} />,
    loading: <Descriptions items={details} loading />,
    empty: <Descriptions items={[]} emptyText="No details" />,
    fallback: <Descriptions items={details} fallback={<p>Failed</p>} />,
  },
  Statistic: {
    default: <Statistic title="Revenue" value="1,200" prefix="$" />,
    trend: (
      <Statistic
        title="Orders"
        value="12"
        trend={{ value: "5%", isUp: true, label: "vs last week" }}
      />
    ),
    danger: <Statistic title="Overdue" value="3" tone="danger" />,
    loading: (
      <Statistic title="Orders" value="12" trend={{ value: "5%" }} loading />
    ),
    fallback: <Statistic title="Orders" value="12" fallback={<p>Failed</p>} />,
  },
  Tabs: {
    underline: <Tabs items={tabItems} />,
    pills: <Tabs items={tabItems} variant="pills" activeId="open" />,
    links: (
      <Tabs
        items={tabItems}
        activeId="open"
        hrefFor={(id) => `/orders/${id}`}
      />
    ),
  },
  Pagination: {
    first: <Pagination current={1} total={50} hrefFor={(p) => `/?page=${p}`} />,
    middle: (
      <Pagination current={10} total={200} hrefFor={(p) => `/?page=${p}`} />
    ),
    last: <Pagination current={5} total={50} hrefFor={(p) => `/?page=${p}`} />,
  },
  Breadcrumb: {
    default: (
      <Breadcrumb
        items={[
          { label: "Home", href: "/" },
          { label: "Phones", href: "/phones" },
          { label: "Pixel" },
        ]}
      />
    ),
  },
  Stepper: {
    horizontal: <Stepper steps={steps} />,
    vertical: (
      <Stepper
        orientation="vertical"
        steps={[
          ...steps.slice(0, 2),
          { id: 3, title: "Failed", status: "failed", description: "Retry" },
        ]}
      />
    ),
    inert: (
      <Stepper steps={[{ ...steps[0], disabled: true }, ...steps.slice(1)]} />
    ),
  },
  Timeline: {
    default: (
      <Timeline
        items={[
          { key: "1", title: "Ordered", time: "10:00", tone: "success" },
          {
            key: "2",
            title: "Shipping",
            description: "With the carrier",
            tone: "primary",
            current: true,
          },
        ]}
      />
    ),
  },
  PriceTag: {
    default: <PriceTag price={29990000} />,
    discounted: (
      <PriceTag price={29990000} originalPrice={34990000} size="xl" />
    ),
    small: <PriceTag price={1000} size="sm" />,
  },
  Image: {
    default: <Image src="/lamp.jpg" alt="Desk lamp" aspect="square" />,
    empty: <Image src="" alt="Desk lamp" aspect="4/3" radius="none" />,
  },
  Avatar: {
    initials: <Avatar name="Ada Lovelace" />,
    anonymous: <Avatar size="xl" shape="square" />,
    picture: <Avatar name="Ada Lovelace" src="/ada.jpg" size="lg" />,
  },
  Drawer: {
    closed: (
      <Drawer open={false} onClose={() => {}} title="Filters">
        Body
      </Drawer>
    ),
    open: (
      <Drawer
        open
        onClose={() => {}}
        title="Filters"
        description="Narrow the results"
        footer={<Button>Apply</Button>}
      >
        Body
      </Drawer>
    ),
    untitled: (
      <Drawer open onClose={() => {}} placement="left" size="sm">
        Body
      </Drawer>
    ),
  },
  Link: {
    default: <Link href="/shop">Back to shop</Link>,
    subtle: (
      <Link href="/help" variant="subtle">
        Help centre
      </Link>
    ),
    button: (
      <Link href="/checkout" variant="primary">
        Continue
      </Link>
    ),
  },
  Card: {
    default: <Card>Desk lamp</Card>,
    hoverable: <Card hoverable>Desk lamp</Card>,
    loading: <Card loading>Desk lamp</Card>,
    composed: (
      <Card padded={false}>
        <CardHeader>
          <CardTitle>Desk lamp</CardTitle>
        </CardHeader>
        <CardContent>
          <CardDescription>Warm light</CardDescription>
        </CardContent>
        <CardFooter>Free returns</CardFooter>
      </Card>
    ),
  },
  Button: {
    default: <Button>Save</Button>,
    secondary: <Button variant="secondary">Cancel</Button>,
    ghost: <Button variant="ghost">More</Button>,
    danger: <Button variant="danger">Delete</Button>,
    extraSmall: <Button size="xs">Save</Button>,
    fullWidth: <Button fullWidth>Save</Button>,
    fullWidthMobile: <Button fullWidth="mobile">Save</Button>,
    icons: (
      <Button
        leftIcon={<span aria-hidden="true">+</span>}
        rightIcon={<span aria-hidden="true">&gt;</span>}
      >
        Add
      </Button>
    ),
    disabled: <Button disabled>Save</Button>,
    loading: <Button loading>Saving</Button>,
  },
  Input: {
    default: <Input label="Name" />,
    help: <Input label="Name" helpText="As on your ID" />,
    error: <Input label="Name" errorText="Name is required" />,
    disabled: <Input label="Name" disabled />,
    required: <Input label="Name" required />,
  },
  Checkbox: {
    default: <Checkbox label="Accept" />,
    checked: <Checkbox label="Accept" defaultChecked />,
    error: <Checkbox label="Accept" errorText="Required" />,
    disabled: <Checkbox label="Accept" disabled />,
    indeterminate: <Checkbox label="Accept all" checked="indeterminate" />,
  },
  Select: {
    default: <Select label="Letter" options={options} />,
    selected: <Select label="Letter" options={options} defaultValue="a" />,
    error: <Select label="Letter" options={options} errorText="Pick one" />,
    disabled: <Select label="Letter" options={options} disabled />,
  },
  NativeSelect: {
    default: <NativeSelect label="Letter" options={options} />,
    placeholder: (
      <NativeSelect label="Letter" options={options} placeholder="Pick" />
    ),
    help: <NativeSelect label="Letter" options={options} helpText="Any" />,
    error: (
      <NativeSelect label="Letter" options={options} errorText="Pick one" />
    ),
    disabled: <NativeSelect label="Letter" options={options} disabled />,
    required: <NativeSelect label="Letter" options={options} required />,
    hidden: <NativeSelect label="Letter" options={options} labelHidden />,
  },
  Dialog: {
    closed: (
      <Dialog triggerLabel="Open" title="Confirm" description="Are you sure?" />
    ),
    open: (
      <Dialog
        triggerLabel="Open"
        title="Confirm"
        description="Are you sure?"
        open
      />
    ),
    withFooter: (
      <Dialog
        title="Confirm"
        open
        onOpenChange={() => {}}
        size="sm"
        footer={<Button>Confirm</Button>}
      >
        Body
      </Dialog>
    ),
  },
  ConfirmDialog: {
    closed: (
      <ConfirmDialog
        isOpen={false}
        onClose={() => {}}
        title="Khóa tài khoản?"
        consequence="Người này không đăng nhập được nữa."
        confirmText="Khóa tài khoản"
        onConfirm={async () => ({ ok: true })}
      />
    ),
    danger: (
      <ConfirmDialog
        isOpen
        onClose={() => {}}
        title="Khóa tài khoản?"
        consequence="Người này không đăng nhập được nữa."
        facts={[{ label: "Tài khoản", value: "Shop A" }]}
        confirmText="Khóa tài khoản"
        tone="danger"
        onConfirm={async () => ({ ok: true })}
      />
    ),
  },
  RefundQuote: {
    default: (
      <RefundQuote
        quote={{
          goods: 100000,
          shipping: 30000,
          money: 130000,
          xu: 0,
          platformVoucher: 15000,
          channel: UndoChannel.PROVIDER,
        }}
      />
    ),
    nothing: (
      <RefundQuote quote={{ money: 0, xu: 0, channel: UndoChannel.PROVIDER }} />
    ),
  },
  Textarea: {
    empty: <Textarea label="Ghi chú" limit={500} helperText="Nội bộ" />,
    failed: <Textarea label="Ghi chú" error="Nhập ghi chú." required />,
    disabled: <Textarea label="Ghi chú" defaultValue="Đã gửi" disabled />,
  },
  MoneyField: {
    empty: <MoneyField label="Số tiền" name="amount" />,
    filled: <MoneyField label="Số tiền" defaultValue={1500000} />,
    failed: <MoneyField label="Số tiền" error="Quá số dư." required />,
  },
  FileUpload: {
    empty: (
      <FileUpload label="Ảnh" maxBytes={10485760} upload={async () => "key"} />
    ),
    stored: (
      <FileUpload
        label="Ảnh"
        maxBytes={10485760}
        maxFiles={5}
        upload={async () => "key"}
        defaultFiles={[{ key: "key", name: "anh.png" }]}
      />
    ),
  },
  ReasonField: {
    empty: <ReasonField codes={[{ value: "OTHER", label: "Khác" }]} />,
    other: (
      <ReasonField
        codes={[{ value: "OTHER", label: "Khác" }]}
        value={{ code: "OTHER", note: "" }}
        noteError="Nhập ghi chú."
      />
    ),
  },
  Table: {
    rows: (
      <Table
        caption="Items"
        columns={[
          { key: "name", header: "Name" },
          { key: "qty", header: "Qty" },
        ]}
        rows={[{ id: 1, name: "Pen", qty: 2 }]}
      />
    ),
    empty: (
      <Table
        caption="Items"
        columns={[{ key: "name", header: "Name" }]}
        rows={[]}
      />
    ),
    loading: (
      <Table
        caption="Items"
        captionHidden
        columns={[{ key: "name", header: "Name" }]}
        rows={[]}
        loading
      />
    ),
    error: (
      <Table
        caption="Items"
        columns={[{ key: "name", header: "Name" }]}
        rows={[]}
        error="Could not load items"
        onRetry={() => undefined}
      />
    ),
  },
  Tag: {
    default: <Tag>New</Tag>,
    success: <Tag tone="success">Paid</Tag>,
    danger: <Tag tone="danger">Cancelled</Tag>,
    closable: (
      <ClosableTag tone="primary" closeLabel="Remove filter Price">
        Price
      </ClosableTag>
    ),
  },
  Badge: {
    default: <Badge>3</Badge>,
    neutral: <Badge tone="neutral">12</Badge>,
    solid: (
      <Badge tone="danger" solid>
        Mall
      </Badge>
    ),
    pill: (
      <Badge pill size="md">
        2
      </Badge>
    ),
  },
  Empty: {
    default: <Empty description="No orders yet" />,
    action: (
      <Empty
        description="Your cart is empty"
        action={<Link href="/shop">Start shopping</Link>}
      />
    ),
  },
  Result: {
    success: (
      <Result status="success" title="Order placed" subTitle="Order 123" />
    ),
    error: <Result status="error" title="Payment failed" />,
    notFound: (
      <Result
        status="404"
        title="Page not found"
        extra={<Link href="/">Home</Link>}
      >
        <p>Check the address</p>
      </Result>
    ),
  },
  Toast: {
    provider: (
      <ToastProvider>
        <p>App</p>
      </ToastProvider>
    ),
    top: (
      <ToastProvider position="top" label="Thông báo" dismissLabel="Đóng">
        <p>App</p>
      </ToastProvider>
    ),
  },
  Alert: {
    info: <Alert tone="info" title="Heads up" />,
    success: <Alert tone="success" description="Saved" />,
    warning: (
      <Alert tone="warning" title="Low stock" description="2 items left" />
    ),
    danger: <Alert tone="danger" title="Payment failed" />,
    action: (
      <Alert
        tone="danger"
        title="Payment failed"
        action={<Button size="sm">Retry</Button>}
      />
    ),
    closable: <Alert tone="success" title="Saved" closable />,
  },
};
