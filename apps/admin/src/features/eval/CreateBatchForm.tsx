"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { type FormEvent, useId, useState } from "react";

import type { AudienceName } from "@/lib/gateway/eval";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Select } from "@fe-platform/ui/adapters/Select";

import { createBatchAction } from "./batchActions";
import { CRITERIA, FEATURES } from "./batchLists";

const AUDIENCES: readonly [AudienceName, string][] = [
  ["synthetic", "Tổng hợp"],
  ["real", "Thực"],
  ["both", "Cả hai"],
];

const RATIOS = [
  ["goldRatio", "Tỷ lệ gold"],
  ["repeatRatio", "Tỷ lệ lặp lại"],
  ["doubleRatio", "Tỷ lệ gán đôi"],
] as const;

type RatioKey = (typeof RATIOS)[number][0];

const toOptions = (list: readonly (readonly [string, string])[]) =>
  list.map(([value, label]) => ({ value, label }));

const toNumber = (v: string) => (v.trim() === "" ? Number.NaN : Number(v));

export function CreateBatchForm() {
  const id = useId();
  const [size, setSize] = useState("");
  const [criterion, setCriterion] = useState(CRITERIA[0][0]);
  const [audience, setAudience] = useState<AudienceName>(AUDIENCES[0][0]);
  const [features, setFeatures] = useState<string[]>([]);
  const [ratios, setRatios] = useState<Record<RatioKey, string>>({
    goldRatio: "0",
    repeatRatio: "0",
    doubleRatio: "0",
  });
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [batchId, setBatchId] = useState("");
  const { isRunning: pending, run } = useAsyncAction();

  function toggleFeature(value: string, checked: boolean) {
    setFeatures((prev) =>
      FEATURES.map(([f]) => f).filter((f) =>
        f === value ? checked : prev.includes(f),
      ),
    );
  }

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (pending) return;
    setError("");
    setFieldErrors({});
    setBatchId("");
    const ran = await run(() =>
      createBatchAction({
        size: toNumber(size),
        criterion,
        audience,
        features,
        goldRatio: toNumber(ratios.goldRatio),
        repeatRatio: toNumber(ratios.repeatRatio),
        doubleRatio: toNumber(ratios.doubleRatio),
      }),
    );
    if (!ran.ok) return;
    const res = ran.value;
    if (res.ok) {
      setBatchId(res.data.batchId);
      return;
    }
    if (res.fieldErrors && Object.keys(res.fieldErrors).length > 0) {
      setFieldErrors(res.fieldErrors);
    } else {
      setError(res.error);
    }
  }

  const errId = (name: string) => `${id}-${name}-error`;
  const describe = (name: string) =>
    fieldErrors[name] ? errId(name) : undefined;
  const fieldError = (name: string) =>
    fieldErrors[name] ? (
      <p id={errId(name)} className="text-sm text-danger">
        {fieldErrors[name]}
      </p>
    ) : null;

  return (
    <div className="flex flex-col gap-4">
      <form onSubmit={onSubmit} className="flex flex-col gap-4" noValidate>
        <Input
          label="Kích thước lô"
          type="text"
          inputMode="numeric"
          value={size}
          onChange={(e) => setSize(e.target.value)}
          error={fieldErrors.size}
          helperText={fieldErrors.size ? undefined : "Từ 1 đến 500"}
        />
        <Select
          label="Tiêu chí"
          options={toOptions(CRITERIA)}
          value={criterion}
          onChange={(e) => setCriterion(e.target.value)}
          error={fieldErrors.criterion}
        />
        <Select
          label="Đối tượng"
          options={toOptions(AUDIENCES)}
          value={audience}
          onChange={(e) => setAudience(e.target.value as AudienceName)}
          error={fieldErrors.audience}
          helperText="Lô giao cho người gán nhãn chỉ dùng dữ liệu tổng hợp, bất kể đối tượng đã chọn."
        />
        <fieldset
          className="flex flex-col gap-2"
          aria-describedby={describe("features")}
        >
          <legend className="text-sm">Tính năng</legend>
          {FEATURES.map(([value, label]) => (
            <label key={value} className="flex items-center gap-3 text-sm">
              <input
                type="checkbox"
                value={value}
                checked={features.includes(value)}
                onChange={(e) => toggleFeature(value, e.target.checked)}
                className="h-5 w-5"
              />
              {label}
            </label>
          ))}
          {fieldError("features")}
        </fieldset>
        {RATIOS.map(([key, label]) => (
          <Input
            key={key}
            label={label}
            type="text"
            inputMode="decimal"
            value={ratios[key]}
            onChange={(e) =>
              setRatios((prev) => ({ ...prev, [key]: e.target.value }))
            }
            error={fieldErrors[key]}
            helperText={fieldErrors[key] ? undefined : "Từ 0 đến 0.5"}
          />
        ))}
        {error ? <Alert type="error" description={error} /> : null}
        <Button type="submit" isLoading={pending}>
          Tạo lô
        </Button>
      </form>
      {batchId ? (
        <Alert
          type="success"
          title="Đã tạo lô"
          description={
            <span>
              Mã lô: <code data-testid="batch-id">{batchId}</code>
            </span>
          }
        />
      ) : null}
    </div>
  );
}
