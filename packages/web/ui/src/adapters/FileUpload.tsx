"use client";

import { components } from "@fe-platform/tokens";
import { useEffect, useId, useRef, useState } from "react";

import { Button } from "./Button";
import { Progress } from "./Progress";
import { useFormReset } from "./useFormReset";

const { field } = components;

const FAILED = "Tải tệp thất bại, vui lòng thử lại.";
const EMPTY = "Tệp không có dữ liệu.";
const RUNNING = "Đang tải tệp lên.";
const MISSING = "Chọn tệp.";
const MEGABYTE = 1024 * 1024;

export class UploadRejection extends Error {}

export interface UploadedFile {
  key: string;
  name: string;
  previewUrl?: string;
}

export interface FileUploadProps {
  label: string;
  upload: (
    file: File,
    onProgress: (percent: number) => void,
  ) => Promise<string>;
  maxBytes: number;
  maxFiles?: number;
  accept?: string;
  name?: string;
  defaultFiles?: UploadedFile[];
  onChange?: (keys: string[]) => void;
  helperText?: string;
  error?: string;
  required?: boolean;
  disabled?: boolean;
}

interface Item {
  id: string;
  name: string;
  status: "uploading" | "done" | "failed" | "refused";
  percent: number;
  file?: File;
  key?: string;
  preview?: string;
  error?: string;
}

const sizeText = (bytes: number) =>
  bytes < MEGABYTE
    ? `${Math.ceil(bytes / 1024)} KB`
    : `${Number((bytes / MEGABYTE).toFixed(1)).toLocaleString("vi")} MB`;

const stored = (files: UploadedFile[]): Item[] =>
  files.map((file) => ({
    id: file.key,
    key: file.key,
    name: file.name,
    preview: file.previewUrl,
    status: "done",
    percent: 100,
  }));

function release(item: Item) {
  if (item.file && item.preview) URL.revokeObjectURL(item.preview);
}

export function FileUpload({
  label,
  upload,
  maxBytes,
  maxFiles = 1,
  accept,
  name,
  defaultFiles = [],
  onChange,
  helperText,
  error,
  required = false,
  disabled = false,
}: FileUploadProps) {
  const inputId = useId();
  const helpId = `${inputId}-help`;
  const errorId = `${inputId}-error`;
  const input = useRef<HTMLInputElement>(null);
  const serial = useRef(0);
  const [items, setItems] = useState<Item[]>(() => stored(defaultFiles));
  const [notice, setNotice] = useState("");
  const latest = useRef(items);
  latest.current = items;

  const keys = items.flatMap((item) => (item.key ? [item.key] : []));
  const joined = JSON.stringify(keys);
  const reported = useRef(joined);
  useEffect(() => {
    if (reported.current === joined) return;
    reported.current = joined;
    onChange?.(JSON.parse(joined));
  }, [joined, onChange]);

  const busy = items.some((item) => item.status === "uploading");
  const missing = required && keys.length === 0;
  useEffect(() => {
    input.current?.setCustomValidity(busy ? RUNNING : missing ? MISSING : "");
  }, [busy, missing]);

  useEffect(
    () => () => {
      for (const item of latest.current) release(item);
    },
    [],
  );

  useFormReset(input, () => {
    for (const item of latest.current) release(item);
    setItems(stored(defaultFiles));
    setNotice("");
  });

  const update = (id: string, change: Partial<Item>) =>
    setItems((all) =>
      all.map((item) => (item.id === id ? { ...item, ...change } : item)),
    );

  async function send(id: string, file: File) {
    update(id, { status: "uploading", percent: 0, error: undefined });
    try {
      const key = await upload(file, (percent) => update(id, { percent }));
      if (maxFiles === 1 && latest.current.some((item) => item.id === id)) {
        for (const item of latest.current) {
          if (item.id !== id) release(item);
        }
        setItems((all) => all.filter((item) => item.id === id));
      }
      update(id, { status: "done", percent: 100, key });
    } catch (thrown) {
      console.error("FileUpload: the upload threw", thrown);
      update(id, {
        status: "failed",
        error: thrown instanceof UploadRejection ? thrown.message : FAILED,
      });
    }
  }

  function pick(files: File[]) {
    if (files.length === 0) return;
    const single = maxFiles === 1;
    let room = single
      ? 1
      : maxFiles - items.filter((item) => item.status !== "refused").length;
    let overflow = false;
    const added: Item[] = [];
    for (const file of files) {
      serial.current += 1;
      const base = {
        id: `new-${serial.current}`,
        name: file.name,
        percent: 0,
      };
      const refusal =
        file.size > maxBytes
          ? `Tệp lớn hơn ${sizeText(maxBytes)}.`
          : file.size === 0
            ? EMPTY
            : "";
      if (refusal) {
        added.push({ ...base, status: "refused", error: refusal });
      } else if (room > 0) {
        room -= 1;
        added.push({
          ...base,
          file,
          status: "uploading",
          preview: file.type.startsWith("image/")
            ? URL.createObjectURL(file)
            : undefined,
        });
      } else {
        overflow = true;
      }
    }
    const replaced = single && added.some((item) => item.file);
    const held = items.filter((item) =>
      replaced ? item.key : item.status !== "refused",
    );
    for (const item of items) {
      if (!held.includes(item)) release(item);
    }
    setNotice(overflow ? `Chỉ được chọn tối đa ${maxFiles} tệp.` : "");
    setItems([...held, ...added]);
    for (const item of added) {
      if (item.file) void send(item.id, item.file);
    }
  }

  function remove(target: Item) {
    release(target);
    setNotice("");
    setItems((all) => all.filter((item) => item.id !== target.id));
  }

  return (
    <div className="flex flex-col gap-2">
      <label htmlFor={inputId} className={field.label}>
        {label}
        {required && (
          <span aria-hidden="true" className={field.required}>
            *
          </span>
        )}
      </label>
      <input
        ref={input}
        id={inputId}
        type="file"
        accept={accept}
        multiple={maxFiles > 1}
        disabled={disabled}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? `${helpId} ${errorId}` : helpId}
        className="min-h-touch w-full text-sm text-text-primary focus-visible:ring-2 focus-visible:ring-focus-ring"
        onChange={(e) => {
          pick(Array.from(e.target.files ?? []));
          e.target.value = "";
        }}
      />
      <div id={helpId} className={field.help}>
        <p>{`Tối đa ${maxFiles} tệp, mỗi tệp ${sizeText(maxBytes)}.`}</p>
        {helperText && <p>{helperText}</p>}
      </div>
      {error && (
        <p id={errorId} className={field.error}>
          {error}
        </p>
      )}
      {notice && (
        <p role="alert" className={field.error}>
          {notice}
        </p>
      )}
      {items.length > 0 && (
        <ul className="space-y-2">
          {items.map((item) => (
            <li
              key={item.id}
              data-upload={item.status}
              className="flex items-center gap-3"
            >
              {item.preview && (
                <img
                  src={item.preview}
                  alt={item.name}
                  className="h-14 w-14 rounded-lg object-cover"
                />
              )}
              <div className="min-w-0 flex-1">
                <p className="truncate text-sm text-text-primary">
                  {item.name}
                </p>
                {item.status === "uploading" && (
                  <Progress
                    label={`Đang tải ${item.name}`}
                    percent={item.percent}
                  />
                )}
                {item.error && (
                  <p role="alert" className={field.error}>
                    {item.error}
                  </p>
                )}
              </div>
              {item.status === "failed" && item.file && (
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={disabled}
                  aria-label={`Thử lại ${item.name}`}
                  onClick={() => void send(item.id, item.file as File)}
                >
                  Thử lại
                </Button>
              )}
              <Button
                size="sm"
                variant="ghost"
                disabled={disabled}
                aria-label={`Xóa ${item.name}`}
                onClick={() => remove(item)}
              >
                Xóa
              </Button>
            </li>
          ))}
        </ul>
      )}
      {name &&
        keys.map((key) => (
          <input
            key={key}
            type="hidden"
            name={name}
            value={key}
            disabled={disabled}
          />
        ))}
    </div>
  );
}
