// Exact arithmetic on the API's decimal strings, for amounts sent back to
// the server: sums, differences, minimums and comparisons.

const SCALE = 12;
const FACTOR = 10n ** BigInt(SCALE);
const pattern = /^(-)?(\d*)(?:\.(\d*))?$/;

/** Whether a string is a non-negative decimal. */
export const isDecimal = (s: string) => /^\d+(\.\d+)?$/.test(s.trim());

function units(s: string | undefined): bigint {
  const m = (s ?? "").trim().match(pattern);
  if (!m) return 0n;
  const whole = BigInt(m[2] || "0");
  const frac = BigInt((m[3] ?? "").slice(0, SCALE).padEnd(SCALE, "0") || "0");
  const v = whole * FACTOR + frac;
  return m[1] ? -v : v;
}

function text(v: bigint): string {
  const neg = v < 0n;
  const a = neg ? -v : v;
  const whole = a / FACTOR;
  const frac = (a % FACTOR).toString().padStart(SCALE, "0").replace(/0+$/, "");
  return `${neg ? "-" : ""}${whole}${frac ? `.${frac}` : ""}`;
}

/** The sum of decimals. */
export const add = (...xs: (string | undefined)[]) => text(xs.reduce((s, x) => s + units(x), 0n));

/** a − b. */
export const sub = (a: string | undefined, b: string | undefined) => text(units(a) - units(b));

/** The smaller of two decimals. */
export const min = (a: string | undefined, b: string | undefined) =>
  units(a) <= units(b) ? text(units(a)) : text(units(b));

/** Compares two decimals: −1, 0 or 1. */
export const cmp = (a: string | undefined, b: string | undefined) => {
  const d = units(a) - units(b);
  return d < 0n ? -1 : d > 0n ? 1 : 0;
};

/** a × b, rounded down to the scale. */
export const mul = (a: string | undefined, b: string | undefined) => text((units(a) * units(b)) / FACTOR);
