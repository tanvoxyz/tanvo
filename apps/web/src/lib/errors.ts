// The details of the API's errors: google.rpc.ErrorInfo (the stable code)
// and google.rpc.BadRequest (the invalid fields), read off the wire.
import { BinaryReader } from "@bufbuild/protobuf/wire";
import { ConnectError } from "@connectrpc/connect";

/** An invalid field of a request. */
export type FieldViolation = { field: string; reason: string; description: string };

function strings(bytes: Uint8Array, fields: Record<number, string>): Record<string, string> {
  const out: Record<string, string> = {};
  const r = new BinaryReader(bytes);
  while (r.pos < r.len) {
    const [no, wire] = r.tag();
    if (fields[no] && wire === 2) out[fields[no]] = r.string();
    else r.skip(wire);
  }
  return out;
}

function details(err: unknown, type: string): Uint8Array[] {
  if (!(err instanceof ConnectError)) return [];
  return err.details.flatMap((d) => ("type" in d && d.type === type ? [d.value] : []));
}

/** The invalid fields of an InvalidArgument error. */
export function fieldViolations(err: unknown): FieldViolation[] {
  return details(err, "google.rpc.BadRequest").flatMap((bytes) => {
    const out: FieldViolation[] = [];
    const r = new BinaryReader(bytes);
    while (r.pos < r.len) {
      const [no, wire] = r.tag();
      if (no === 1 && wire === 2) {
        const v = strings(r.bytes(), { 1: "field", 2: "description", 3: "reason" });
        out.push({ field: v.field ?? "", reason: v.reason ?? "", description: v.description ?? "" });
      } else r.skip(wire);
    }
    return out;
  });
}

/** The stable code of an error (ErrorInfo's reason), such as "value_already_exist". */
export function errorReason(err: unknown): string | undefined {
  for (const bytes of details(err, "google.rpc.ErrorInfo")) {
    const v = strings(bytes, { 1: "reason", 2: "domain" });
    if (v.reason) return v.reason;
  }
  return undefined;
}
