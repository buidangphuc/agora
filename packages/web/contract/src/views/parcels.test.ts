import { type EnumType, Timestamp, proto3 } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import {
  GetTrackingResponse,
  MoveRefusal,
  ParcelDirection,
  ParcelReason,
  ParcelState,
} from "../generated/platform/logistics/v1/logistics_pb";
import {
  SHIPPING_BRAND,
  mapTracking,
  moveRefusalText,
  parcelDirectionText,
  parcelMoveText,
  parcelReasonText,
  parcelStateText,
} from "./parcels";

type Lookup = (value: number, lang: "vi" | "en") => string;

const tables: [string, EnumType, Lookup][] = [
  ["state", proto3.getEnumType(ParcelState), parcelStateText],
  ["reason", proto3.getEnumType(ParcelReason), parcelReasonText],
  ["direction", proto3.getEnumType(ParcelDirection), parcelDirectionText],
  ["refusal", proto3.getEnumType(MoveRefusal), moveRefusalText],
  [
    "move",
    proto3.getEnumType(ParcelState),
    (to, lang) => parcelMoveText(to, lang),
  ],
];

const UNKNOWN = { vi: "Không xác định", en: "Unknown" } as const;

describe.each(tables)("parcel %s words", (_name, type, lookup) => {
  it.each(["vi", "en"] as const)(
    "has its own %s text for every value of the contract",
    (lang) => {
      const texts = type.values
        .filter((v) => v.no !== 0)
        .map((v) => lookup(v.no, lang));
      expect(texts).not.toContain(UNKNOWN[lang]);
      expect(texts).not.toContain(undefined);
      expect(new Set(texts).size).toBe(texts.length);
    },
  );

  it.each(["vi", "en"] as const)("reads an unknown value in %s", (lang) => {
    expect(lookup(0, lang)).toBe(UNKNOWN[lang]);
    expect(lookup(99, lang)).toBe(UNKNOWN[lang]);
  });
});

describe("parcel move words", () => {
  it("calls a second delivery Giao lại and nothing else", () => {
    const to = ParcelState.OUT_FOR_DELIVERY;
    expect(parcelMoveText(to, "vi", ParcelState.DELIVERY_FAILED)).toBe(
      "Giao lại",
    );
    expect(parcelMoveText(to, "vi", ParcelState.IN_TRANSIT)).not.toBe(
      "Giao lại",
    );
    expect(parcelMoveText(ParcelState.RETURNING, "vi")).toBe("Hoàn về shop");
  });

  it("names the brand in both languages", () => {
    expect(SHIPPING_BRAND).toEqual({ vi: "Chuồn Chuồn", en: "Chuồn Chuồn" });
  });
});

describe("parcel tracking view", () => {
  const at = (sec: number) => new Timestamp({ seconds: BigInt(sec) });

  it("maps a tracking answer to codes and times", () => {
    const res = new GetTrackingResponse({
      parcels: [
        {
          code: "CC1",
          direction: ParcelDirection.TO_BUYER,
          state: ParcelState.DELIVERY_FAILED,
          attempts: 1,
          promisedAt: at(1_700_000_000),
          steps: [
            {
              state: ParcelState.PICKED_UP,
              occurredAt: at(1_700_000_100),
            },
            {
              state: ParcelState.DELIVERY_FAILED,
              reason: ParcelReason.NO_ANSWER,
              occurredAt: at(1_700_000_200),
            },
          ],
        },
        {
          code: "CC2",
          direction: ParcelDirection.TO_SHOP,
          state: 99 as ParcelState,
          deliveredAt: at(1_700_000_300),
          steps: [{ state: 99 as ParcelState }],
        },
      ],
    });
    expect(mapTracking(res)).toEqual([
      {
        code: "CC1",
        direction: ParcelDirection.TO_BUYER,
        state: ParcelState.DELIVERY_FAILED,
        attempts: 1,
        promisedAt: "2023-11-14T22:13:20.000Z",
        deliveredAt: "",
        steps: [
          {
            state: ParcelState.PICKED_UP,
            reason: ParcelReason.UNSPECIFIED,
            occurredAt: "2023-11-14T22:15:00.000Z",
          },
          {
            state: ParcelState.DELIVERY_FAILED,
            reason: ParcelReason.NO_ANSWER,
            occurredAt: "2023-11-14T22:16:40.000Z",
          },
        ],
      },
      {
        code: "CC2",
        direction: ParcelDirection.TO_SHOP,
        state: 99,
        attempts: 0,
        promisedAt: "",
        deliveredAt: "2023-11-14T22:18:20.000Z",
        steps: [
          {
            state: 99,
            reason: ParcelReason.UNSPECIFIED,
            occurredAt: "",
          },
        ],
      },
    ]);
  });
});
