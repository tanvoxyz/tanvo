// The resources an API key is granted, and the overlaps of a rotation.
import { create } from "@bufbuild/protobuf";
import { DurationSchema } from "@bufbuild/protobuf/wkt";
import { ApiAccessLevel, type ApiKeyGrant, ApiResource } from "@tanvo/proto/tanvo/access/v1/api_key_pb";
import type { MessageKey } from "@tanvo/ui/i18n";
import { enumValues } from "~/lib/proto.ts";

/** The resources of the API, in enum order. */
export const resources: readonly ApiResource[] = enumValues(ApiResource);

const pascal = (s: string) =>
  s
    .toLowerCase()
    .split("_")
    .map((w) => w.charAt(0).toUpperCase() + w.slice(1))
    .join("");

/** The label of a resource. */
export function resourceLabel(r: ApiResource): MessageKey {
  return `developers.res${pascal(ApiResource[r] ?? "")}` as MessageKey;
}

/** A level of a grant in the form: none, read or write. */
export type Level = "none" | "read" | "write";

/** The levels of the grants, by resource; every resource is none without grants. */
export function levelsOf(grants: readonly ApiKeyGrant[]): Record<number, Level> {
  const out: Record<number, Level> = {};
  for (const r of resources) out[r] = "none";
  for (const g of grants) out[g.resource] = g.level === ApiAccessLevel.WRITE ? "write" : "read";
  return out;
}

/** The grants of the levels. */
export function grantsOf(levels: Record<number, Level>): { resource: ApiResource; level: ApiAccessLevel }[] {
  return resources.flatMap((r) =>
    levels[r] === "none" || !levels[r]
      ? []
      : [{ resource: r, level: levels[r] === "write" ? ApiAccessLevel.WRITE : ApiAccessLevel.READ }],
  );
}

/** The overlaps a rotated key keeps working for. */
export const overlaps = [
  { value: "0", label: "developers.overlapNow", seconds: 0 },
  { value: "3600", label: "developers.overlapHour", seconds: 3600 },
  { value: "86400", label: "developers.overlapDay", seconds: 86_400 },
  { value: "604800", label: "developers.overlapWeek", seconds: 604_800 },
  { value: "2592000", label: "developers.overlapMonth", seconds: 2_592_000 },
] as const satisfies readonly { value: string; label: MessageKey; seconds: number }[];

/** The duration of an overlap. */
export function durationOf(seconds: number) {
  return create(DurationSchema, { seconds: BigInt(seconds) });
}
