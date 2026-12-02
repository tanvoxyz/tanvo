// Values of the API's messages as the console shows and edits them.
import { type Timestamp, timestampDate } from "@bufbuild/protobuf/wkt";
import type { Date as ProtoDate } from "@tanvo/proto/google/type/date_pb";

/** A timestamp as a Date, undefined when unset. */
export function dateOf(ts: Timestamp | undefined): Date | undefined {
  return ts ? timestampDate(ts) : undefined;
}

/** A google.type.Date as YYYY-MM-DD, undefined when unset. */
export function dayOf(d: ProtoDate | undefined): string | undefined {
  if (!d?.year) return undefined;
  return `${String(d.year).padStart(4, "0")}-${String(d.month).padStart(2, "0")}-${String(d.day).padStart(2, "0")}`;
}

/** A YYYY-MM-DD string as a google.type.Date init, undefined when empty. */
export function protoDay(s: string | undefined): { year: number; month: number; day: number } | undefined {
  const m = s?.match(/^(\d{4})-(\d{2})-(\d{2})$/);
  return m ? { year: Number(m[1]), month: Number(m[2]), day: Number(m[3]) } : undefined;
}

/** An enum value's name in lower camel case: CustomerType.COMPANY → company, UNSPECIFIED → unspecified. */
export function enumKey(names: Record<number, string>, value: number): string {
  return (names[value] ?? "unspecified").toLowerCase().replace(/_([a-z0-9])/g, (_, c: string) => c.toUpperCase());
}

/** An enum value's name in lower snake case, as filters take it: InvoiceType.ONE_OFF → one_off. */
export function enumName(names: Record<number, string>, value: number): string {
  return (names[value] ?? "unspecified").toLowerCase();
}

/** The values of an enum other than UNSPECIFIED, in order. */
export function enumValues(names: Record<string, string | number>): number[] {
  return Object.values(names).filter((v): v is number => typeof v === "number" && v !== 0);
}

/** The fields of an update mask from the changed keys of a form, in snake case. */
export function maskOf(keys: readonly string[]): { paths: string[] } {
  return { paths: keys.map((k) => k.replace(/[A-Z]/g, (c) => `_${c.toLowerCase()}`)) };
}
