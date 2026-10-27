// The parts of the analytics breakdown tables: amounts with their share,
// plans, billing intervals and the footer that loads more rows.
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { enumKey } from "~/lib/proto.ts";
import { Share } from "./-charts.tsx";

/** An amount with its share of the whole. */
export function Amount({ money, share }: { money?: { amount: string; currency: string }; share?: string }) {
  const f = useFormat();
  return (
    <span className="flex flex-col items-end">
      <span className="text-fg tabular">{money ? f.money(money.amount, money.currency) : "—"}</span>
      {share !== undefined && <Share value={share} />}
    </span>
  );
}

/** The footer of a breakdown: how many rows show, and a button for more. */
export function More({
  shown,
  total,
  onMore,
  loading,
}: {
  shown: number;
  total: number;
  onMore: () => void;
  loading?: boolean;
}) {
  const t = useT();
  if (total <= shown) return null;
  return (
    <div className="flex items-center justify-between gap-3 px-5 py-3 text-caption text-fg-muted">
      {t("analytics.showing", { shown, total })}
      <Button size="sm" variant="secondary" loading={loading} onClick={onMore}>
        {t("common.loadMore")}
      </Button>
    </div>
  );
}

/** A plan of a report: its name, code and whether it is deleted. */
export function PlanCell({ plan }: { plan?: { planName: string; planCode: string; planDeleted: boolean } }) {
  const t = useT();
  return (
    <span className="flex min-w-0 flex-col">
      <span className="flex items-center gap-2 truncate font-medium text-fg">
        {plan?.planName || plan?.planCode}
        {plan?.planDeleted && <Badge>{t("analytics.deleted")}</Badge>}
      </span>
      <span className="truncate font-mono text-caption text-fg-subtle">{plan?.planCode}</span>
    </span>
  );
}

const intervalKeys = {
  weekly: "analytics.intervalWeekly",
  monthly: "analytics.intervalMonthly",
  quarterly: "analytics.intervalQuarterly",
  semiannual: "analytics.intervalSemiannual",
  yearly: "analytics.intervalYearly",
} as const;

const intervalNames: Record<number, string> = {
  1: "WEEKLY",
  2: "MONTHLY",
  3: "QUARTERLY",
  4: "SEMIANNUAL",
  5: "YEARLY",
};

/** A plan's billing interval. */
export function IntervalLabel({ value }: { value: number }) {
  const t = useT();
  const k = enumKey(intervalNames, value) as keyof typeof intervalKeys;
  return intervalKeys[k] ? <span className="text-fg-muted">{t(intervalKeys[k])}</span> : <span>—</span>;
}
