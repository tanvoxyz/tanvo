// The filters of the log and event lists: a period kept in the URL, and the
// AIP-160 bounds it makes.
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Select } from "@tanvo/ui/select";
import { useEffect, useState } from "react";

/** The periods a list can show. */
export const periods = ["1d", "7d", "30d", "90d"] as const;
/** A period of a list. */
export type Period = (typeof periods)[number];

const days: Record<Period, number> = { "1d": 1, "7d": 7, "30d": 30, "90d": 90 };

/** The period of the search params; 7 days when unset. */
export function periodOf(v: unknown): Period | undefined {
  return periods.includes(v as Period) ? (v as Period) : undefined;
}

/** The end of the lists' periods: the time the page opened, moved to now by refresh. */
export function useNow(): [Date, () => void] {
  const [now, setNow] = useState(() => new Date());
  return [now, () => setNow(new Date())];
}

/** The AIP-160 bounds of a period ending at now, on a timestamp field. */
export function periodFilter(field: string, period: Period | undefined, now: Date): string {
  const from = new Date(now.getTime() - days[period ?? "7d"] * 86_400_000);
  return `${field} >= "${from.toISOString()}" AND ${field} <= "${now.toISOString()}"`;
}

/** A select of the period, and a button moving its end to now. */
export function PeriodFilter({
  value,
  onChange,
  onRefresh,
}: {
  value: Period | undefined;
  onChange: (p: Period | undefined) => void;
  onRefresh: () => void;
}) {
  const t = useT();
  return (
    <div className="flex items-center gap-2">
      <div className="w-40">
        <Select
          size="sm"
          aria-label={t("developers.period")}
          value={value ?? "7d"}
          onValueChange={(v) => onChange(v === "7d" ? undefined : (v as Period))}
          options={periods.map((p) => ({ value: p, label: t(`developers.period${p}`) }))}
        />
      </div>
      <Button size="sm" variant="secondary" icon="refresh" aria-label={t("developers.refresh")} onClick={onRefresh} />
    </div>
  );
}

/** A select over a few values, with an "all" choice; for the filters of a toolbar. */
export function FilterSelect({
  label,
  value,
  options,
  onChange,
  width = "w-40",
}: {
  label: string;
  value: string | undefined;
  options: { value: string; label: string }[];
  onChange: (v: string | undefined) => void;
  width?: string;
}) {
  const t = useT();
  return (
    <div className={width}>
      <Select
        size="sm"
        aria-label={label}
        value={value ?? ""}
        onValueChange={(v) => onChange(v || undefined)}
        options={[{ value: "", label: `${label}: ${t("common.all")}` }, ...options]}
      />
    </div>
  );
}

/** A text filter of a toolbar: calls onChange after typing pauses. */
export function TextFilter({
  label,
  value,
  onChange,
  mono,
  width = "w-48",
}: {
  label: string;
  value: string | undefined;
  onChange: (v: string | undefined) => void;
  mono?: boolean;
  width?: string;
}) {
  const [text, setText] = useState(value ?? "");
  useEffect(() => setText(value ?? ""), [value]);
  useEffect(() => {
    if (text.trim() === (value ?? "")) return;
    const timer = setTimeout(() => onChange(text.trim() || undefined), 300);
    return () => clearTimeout(timer);
  }, [text, value, onChange]);
  return (
    <div className={width}>
      <Input
        size="sm"
        value={text}
        onChange={(e) => setText(e.target.value)}
        placeholder={label}
        aria-label={label}
        className={mono ? "font-mono" : undefined}
      />
    </div>
  );
}
