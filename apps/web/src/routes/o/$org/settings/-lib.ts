// Helpers of the settings pages: form values of addresses, update masks and
// files read for upload.
import type { Address } from "@tanvo/proto/tanvo/common/v1/types_pb";

/** The form values of an address. */
export type AddressValues = {
  line1: string;
  line2: string;
  city: string;
  state: string;
  zipcode: string;
  country: string;
};

const addressKeys = ["line1", "line2", "city", "state", "zipcode", "country"] as const;

/** The form values of an address, empty strings for unset parts. */
export function addressValues(a: Address | undefined): AddressValues {
  return {
    line1: a?.line1 ?? "",
    line2: a?.line2 ?? "",
    city: a?.city ?? "",
    state: a?.state ?? "",
    zipcode: a?.zipcode ?? "",
    country: a?.country ?? "",
  };
}

/** The address of the values, its empty parts unset; undefined when all are. */
export function addressOf(a: AddressValues): Partial<Record<(typeof addressKeys)[number], string>> | undefined {
  const parts = addressKeys.flatMap((k) => (a[k].trim() ? [[k, a[k].trim()] as const] : []));
  return parts.length ? Object.fromEntries(parts) : undefined;
}

/** A trimmed string, undefined when empty: a set empty string is a value most fields reject. */
export const str = (s: string) => s.trim() || undefined;

/** The update mask of the keys of values that differ from initial, mapped to message fields. */
export function changedPaths<V extends Record<string, unknown>>(
  initial: V,
  values: V,
  fields: Partial<Record<keyof V, string>>,
): string[] {
  const paths = new Set<string>();
  for (const key of Object.keys(fields) as (keyof V)[]) {
    if (JSON.stringify(initial[key]) !== JSON.stringify(values[key])) {
      const f = fields[key];
      if (f) paths.add(f);
    }
  }
  return [...paths];
}

/** The bytes of a file chosen for upload. */
export async function fileBytes(file: File): Promise<Uint8Array> {
  return new Uint8Array(await file.arrayBuffer());
}

/** An AIP-160 string literal. */
export function quote(s: string): string {
  return `"${s.replaceAll("\\", "\\\\").replaceAll('"', '\\"')}"`;
}

/** An AIP-160 filter of the clauses that are set, joined by AND. */
export function filterOf(clauses: (string | false | undefined | null)[]): string | undefined {
  const set = clauses.filter(Boolean);
  return set.length ? set.join(" AND ") : undefined;
}
