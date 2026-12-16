import { describe, expect, it } from "vitest";
import { scanFile, scanImports, scanState, viewAllows } from "./index.mjs";

const view = "team-frontend/src/features/order/OrderDetailView.tsx";

function specs(file, lines) {
  return scanImports(file, lines.join("\n")).map((h) => [h.rule, h.spec]);
}

describe("view rule on an app layout", () => {
  it("allows components of the same and other features, shared components and domain", () => {
    expect(
      specs(view, [
        'import { OrderStatusBadge } from "./OrderStatusBadge";',
        'import { Thumb } from "./parts/OrderItemThumb";',
        'import { ListingGrid } from "@/features/listing/ListingGrid";',
        'import { Button } from "@/components/ui/Button";',
        'import { orderSteps } from "./domain/lifecycle";',
        'import { mediaUrl } from "@/domain/media";',
        'import type { Order } from "@/generated/platform/order/v1/order_pb.js";',
      ]),
    ).toEqual([]);
  });

  it("flags actions, lib, generated code, data hooks and same-folder helpers", () => {
    expect(
      specs(view, [
        'import { cancelOrder } from "./actions";',
        'import { banUser } from "./userActions";',
        'import { logout } from "@/features/auth/actions";',
        'import { track } from "@/lib/analytics";',
        'import { guard } from "../../lib/guard";',
        'import { OrderStatus } from "@/generated/platform/order/v1/order_pb.js";',
        'import { usePending } from "@/features/order/usePending";',
        'import { orderSteps } from "./lifecycle";',
      ]).map(([rule, spec]) => `${rule} ${spec}`),
    ).toEqual(
      [
        "./actions",
        "./userActions",
        "@/features/auth/actions",
        "@/lib/analytics",
        "../../lib/guard",
        "@/generated/platform/order/v1/order_pb.js",
        "@/features/order/usePending",
        "./lifecycle",
      ].map((s) => `view-imports-data ${s}`),
    );
  });

  it("answers viewAllows for single specifiers", () => {
    expect(viewAllows("@fe-platform/ui")).toBe(true);
    expect(viewAllows("./KycRejectDialog")).toBe(true);
    expect(viewAllows("./kycActions")).toBe(false);
    expect(viewAllows("@/lib/usePending")).toBe(false);
  });
});

describe("import detection", () => {
  it("does not read a JSX attribute value as an import", () => {
    const text = [
      '<Field label="Từ ngày" name="from" type="date" value={params.from} />',
      '<Field name="import" kind="x" />',
    ].join("\n");
    expect(scanImports(view, text)).toEqual([]);
  });
});

describe("scanState", () => {
  it("flags boolean in-flight flags by name", () => {
    const text = [
      "const [pending, setPending] = useState(false);",
      "const [isLoading, setIsLoading] = useState<boolean>(true);",
      "const [uploading, setUploading] = useState<boolean>();",
    ].join("\n");
    expect(scanState("src/features/x/Form.tsx", text)).toEqual([
      { line: 1, rule: "async-boolean-state", spec: "pending" },
      { line: 2, rule: "async-boolean-state", spec: "isLoading" },
      { line: 3, rule: "async-boolean-state", spec: "uploading" },
    ]);
  });

  it("leaves visibility toggles, non-boolean state and test files alone", () => {
    const text = [
      "const [open, setOpen] = useState(false);",
      "const [collapsed, setCollapsed] = useState(true);",
      'const [status, setStatus] = useState("idle");',
      "const [loading, setLoading] = useState<Status>(initial);",
    ].join("\n");
    expect(scanState("src/features/x/Form.tsx", text)).toEqual([]);
    expect(
      scanState(
        "src/features/x/Form.test.tsx",
        "const [pending, setPending] = useState(false);",
      ),
    ).toEqual([]);
  });

  it("is part of scanFile, ordered by line", () => {
    const text = [
      'import { track } from "@/lib/analytics";',
      "const [saving, setSaving] = useState(false);",
    ].join("\n");
    expect(scanFile(view, text).map((h) => h.rule)).toEqual([
      "view-imports-data",
      "async-boolean-state",
    ]);
  });
});
