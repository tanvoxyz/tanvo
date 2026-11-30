// The billing items of a quote version, edited and shown: the plans,
// coupons and wallet credits of a subscription order, the add-ons of a
// one-off order. Each item is edited in a sheet; amounts are typed as
// decimals in the quote's currency and stored in its minor unit.
import { createQueryOptions, useQuery, useTransport } from "@connectrpc/connect-query";
import { useQueries } from "@tanstack/react-query";
import { type AddOn, AddOnService } from "@tanvo/proto/tanvo/catalog/v1/add_on_pb";
import type { Charge } from "@tanvo/proto/tanvo/catalog/v1/charge_pb";
import { BillableMetricService } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import type { Plan } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { type Coupon, CouponFrequency, CouponService, CouponType } from "@tanvo/proto/tanvo/coupon/v1/coupon_pb";
import { OrderType } from "@tanvo/proto/tanvo/quote/v1/quote_pb";
import { Button } from "@tanvo/ui/button";
import { Card } from "@tanvo/ui/card";
import { Combobox, type ComboboxItem } from "@tanvo/ui/combobox";
import { DialogClose, Sheet } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Money } from "@tanvo/ui/money";
import { Select } from "@tanvo/ui/select";
import { type ReactNode, useDeferredValue, useState } from "react";
import { FieldRow } from "~/components/page.tsx";
import { type RuleEdit, RulesEditor, ruleValid } from "../customers/$customerId/-wallet.tsx";
import { AddOnPicker } from "../invoices/-pickers.tsx";
import {
  type ChargeEdit,
  ChargeOverride,
  changed,
  editedFixedProperties,
  editedProperties,
  FixedChargeOverride,
  type FixedEdit,
  fixedChanged,
  fixedPropertiesEdited,
  noOverrides,
  overridesValid,
  PlanPicker,
  propertiesEdited,
  usePlan,
} from "../subscriptions/-form.tsx";
import { PlanName } from "../subscriptions/-lib.tsx";
import {
  type ChargeOverrideJson,
  chargeModelName,
  editsOf,
  type FixedChargeOverrideJson,
  fixedChargeModelName,
  propertiesJson,
} from "./-charges.ts";
import {
  type AddOnItem,
  addOnTotal,
  addOnValue,
  type CouponItem,
  centsValid,
  dayEnd,
  dayOfIso,
  fromCents,
  type Items,
  isCountText,
  isDecimalText,
  localId,
  oneOffTotal,
  opt,
  type PlanItem,
  toCents,
  type WalletItem,
} from "./-items.ts";
import { ruleEditOf, ruleJson } from "./-wallets.ts";

type Editing<T> = { index: number; item?: T } | null;

/** Edits the billing items of a version of the order type, in its currency. */
export function ItemsEditor({
  orderType,
  currency,
  value,
  onChange,
}: {
  orderType: OrderType;
  currency: string;
  value: Items;
  onChange: (items: Items) => void;
}) {
  if (orderType === OrderType.ONE_OFF)
    return (
      <AddOnsEditor
        currency={currency}
        value={value.addOns ?? []}
        onChange={(addOns) => onChange({ ...value, addOns })}
      />
    );
  const amending = orderType === OrderType.SUBSCRIPTION_AMENDMENT;
  return (
    <div className="flex flex-col gap-6">
      <PlansEditor
        currency={currency}
        amending={amending}
        value={value.plans ?? []}
        onChange={(plans) => onChange({ ...value, plans })}
      />
      <CouponsEditor
        currency={currency}
        value={value.coupons ?? []}
        onChange={(coupons) => onChange({ ...value, coupons })}
      />
      <WalletsEditor
        currency={currency}
        value={value.walletCredits ?? []}
        onChange={(walletCredits) => onChange({ ...value, walletCredits })}
      />
    </div>
  );
}

function Group({
  title,
  hint,
  add,
  children,
}: {
  title: ReactNode;
  hint: ReactNode;
  add?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-end justify-between gap-3">
        <div className="flex flex-col">
          <h3 className="text-headline text-fg">{title}</h3>
          <p className="text-caption text-fg-muted">{hint}</p>
        </div>
        {add}
      </div>
      {children}
    </div>
  );
}

function Row({
  title,
  meta,
  aside,
  onEdit,
  onRemove,
}: {
  title: ReactNode;
  meta?: ReactNode;
  aside?: ReactNode;
  onEdit?: () => void;
  onRemove?: () => void;
}) {
  const t = useT();
  return (
    <li className="flex items-center gap-3 px-4 py-3">
      <div className="flex min-w-0 flex-1 flex-col">
        <span className="truncate font-medium text-fg">{title}</span>
        {meta && <span className="truncate text-caption text-fg-muted">{meta}</span>}
      </div>
      {aside && <div className="shrink-0 text-right">{aside}</div>}
      {onEdit && <Button variant="ghost" size="sm" icon="edit" aria-label={t("common.edit")} onClick={onEdit} />}
      {onRemove && (
        <Button variant="ghost" size="sm" icon="delete" aria-label={t("common.remove")} onClick={onRemove} />
      )}
    </li>
  );
}

function List({ children, empty }: { children: ReactNode[]; empty: ReactNode }) {
  if (children.length === 0) return <>{empty}</>;
  return (
    <Card padded={false}>
      <ul className="divide-y divide-divider">{children}</ul>
    </Card>
  );
}

const replace = <T,>(list: readonly T[], index: number, item: T) =>
  index < list.length ? list.map((x, i) => (i === index ? item : x)) : [...list, item];

function ItemSheet({
  title,
  onClose,
  onSave,
  children,
}: {
  title: ReactNode;
  onClose: () => void;
  onSave: () => void;
  children: ReactNode;
}) {
  const t = useT();
  return (
    <Sheet
      open
      onOpenChange={(o) => !o && onClose()}
      title={title}
      footer={
        <>
          <DialogClose />
          <Button variant="primary" onClick={onSave}>
            {t("quotes.saveItem")}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">{children}</div>
    </Sheet>
  );
}

const MoneyCents = ({ cents, currency }: { cents: number | undefined; currency: string }) =>
  cents === undefined ? null : <Money amount={fromCents(cents, currency)} currency={currency} />;

// Plans

function PlansEditor({
  currency,
  amending,
  value,
  onChange,
}: {
  currency: string;
  amending: boolean;
  value: PlanItem[];
  onChange: (v: PlanItem[]) => void;
}) {
  const t = useT();
  const [editing, setEditing] = useState<Editing<PlanItem>>(null);
  const canAdd = !amending || value.length === 0;
  return (
    <Group
      title={t("quotes.items.plans")}
      hint={amending ? t("quotes.items.plansAmendHint") : t("quotes.items.plansHint")}
      add={
        canAdd && (
          <Button size="sm" variant="secondary" icon="add" onClick={() => setEditing({ index: value.length })}>
            {t("quotes.items.addPlan")}
          </Button>
        )
      }
    >
      <List
        empty={
          <EmptyState
            compact
            icon="plans"
            title={t("quotes.items.noPlans")}
            description={t("quotes.items.noPlansHint")}
          />
        }
      >
        {value.map((p, i) => (
          <Row
            key={p.localId ?? p.id}
            title={<PlanName id={p.id} />}
            meta={<PlanMeta item={p} />}
            aside={<MoneyCents cents={p.overrides?.amountCents} currency={currency} />}
            onEdit={() => setEditing({ index: i, item: p })}
            onRemove={() => onChange(value.filter((_, j) => j !== i))}
          />
        ))}
      </List>
      {editing && (
        <PlanSheet
          currency={currency}
          amending={amending}
          item={editing.item}
          onClose={() => setEditing(null)}
          onSave={(item) => {
            onChange(replace(value, editing.index, item));
            setEditing(null);
          }}
        />
      )}
    </Group>
  );
}

function PlanMeta({ item }: { item: PlanItem }) {
  const t = useT();
  const f = useFormat();
  const p = item.payload;
  const negotiated = (item.overrides?.charges?.length ?? 0) + (item.overrides?.fixedCharges?.length ?? 0);
  const parts = [
    p.code,
    p.subscriptionName,
    p.startDate && t("quotes.items.startsOn", { date: f.date(new Date(p.startDate)) }),
    p.endDate && t("quotes.items.endsOn", { date: f.date(new Date(p.endDate)) }),
    item.overrides?.trialPeriod !== undefined && t("quotes.items.trialDays", { count: item.overrides.trialPeriod }),
    negotiated > 0 && t("quotes.items.chargesOverridden", { count: negotiated }),
  ].filter(Boolean);
  return <>{parts.join(" · ")}</>;
}

/**
 * The codes of a plan's billable metrics and add-ons by ID, which name its
 * charges in a quote, and the metrics more than one charge uses, whose
 * overrides would be ambiguous.
 */
function useCodes(plan: Plan | undefined) {
  const transport = useTransport();
  const metricIds = [...new Set(plan?.charges.map((c) => c.billableMetricId) ?? [])];
  const addOnIds = [...new Set(plan?.fixedCharges.map((c) => c.addOnId) ?? [])];
  const metrics = useQueries({
    queries: metricIds.map((id) =>
      createQueryOptions(BillableMetricService.method.getBillableMetric, { billableMetricId: id }, { transport }),
    ),
  });
  const addOns = useQueries({
    queries: addOnIds.map((id) => createQueryOptions(AddOnService.method.getAddOn, { addOnId: id }, { transport })),
  });
  const byId = (ids: string[], codes: (string | undefined)[]) =>
    Object.fromEntries(ids.flatMap((id, i) => (codes[i] ? [[id, codes[i]]] : []))) as Record<string, string>;
  const counts = new Map<string, number>();
  for (const c of plan?.charges ?? []) counts.set(c.billableMetricId, (counts.get(c.billableMetricId) ?? 0) + 1);
  return {
    metrics: byId(
      metricIds,
      metrics.map((q) => q.data?.billableMetric?.code),
    ),
    addOns: byId(
      addOnIds,
      addOns.map((q) => q.data?.addOn?.code),
    ),
    shared: new Set([...counts].filter(([, n]) => n > 1).map(([id]) => id)),
  };
}

function PlanSheet({
  currency,
  amending,
  item,
  onClose,
  onSave,
}: {
  currency: string;
  amending: boolean;
  item?: PlanItem;
  onClose: () => void;
  onSave: (item: PlanItem) => void;
}) {
  const t = useT();
  const [picked, setPicked] = useState<Plan>();
  const full = usePlan(picked?.id ?? item?.id);
  const plan = picked ?? full;
  // The plan with its charges: the picked plan once loaded.
  const charged = full && (!picked || full.id === picked.id) ? full : undefined;
  const codes = useCodes(charged);
  const [chargeEdits, setChargeEdits] = useState<Record<string, ChargeEdit>>();
  const [fixedEdits, setFixedEdits] = useState<Record<string, FixedEdit>>();
  const quotedEdits = !picked && charged && item ? editsOf(charged, item, currency) : undefined;
  const edits = chargeEdits ?? quotedEdits?.charges ?? {};
  const fixed = fixedEdits ?? quotedEdits?.fixedCharges ?? {};
  const setPlan = (p: Plan | undefined) => {
    setPicked(p);
    setChargeEdits({});
    setFixedEdits({});
  };
  const planId = plan?.id ?? item?.id ?? "";
  const planCode = plan?.code ?? item?.payload.code ?? "";
  const o = item?.overrides;
  const [v, setV] = useState(() => ({
    subscriptionName: item?.payload.subscriptionName ?? "",
    subscriptionExternalId: item?.payload.subscriptionExternalId ?? "",
    billingTime: item?.payload.billingTime ?? "",
    startDate: dayOfIso(item?.payload.startDate),
    endDate: dayOfIso(item?.payload.endDate),
    amount: fromCents(o?.amountCents, currency),
    trial: o?.trialPeriod !== undefined ? String(o.trialPeriod) : "",
    invoiceDisplayName: o?.invoiceDisplayName ?? "",
    commitment: fromCents(o?.minimumCommitment?.amountCents, currency),
  }));
  const [tried, setTried] = useState(false);
  const set = (p: Partial<typeof v>) => setV((x) => ({ ...x, ...p }));
  const errors = {
    plan: !planId ? t("common.required") : undefined,
    amount: !centsValid(v.amount, currency) ? t("quotes.items.invalidAmount") : undefined,
    commitment:
      !centsValid(v.commitment, currency) || (v.commitment.trim() && toCents(v.commitment, currency) === 0)
        ? t("quotes.items.invalidAmount")
        : undefined,
    trial: v.trial.trim() && !/^\d+$/.test(v.trial.trim()) ? t("quotes.items.invalidNumber") : undefined,
    endDate: v.startDate && v.endDate && v.endDate < v.startDate ? t("quotes.items.endBeforeStart") : undefined,
    charges:
      !overridesValid({ ...noOverrides(), charges: edits, fixedCharges: fixed }) ||
      Object.values(edits).some((e) => !centsValid(e.minAmount ?? "", currency))
        ? t("quotes.items.invalidAmount")
        : undefined,
  };
  const negotiable = (c: Charge) => !!codes.metrics[c.billableMetricId] && !codes.shared.has(c.billableMetricId);
  const save = () => {
    setTried(true);
    if (Object.values(errors).some(Boolean)) return;
    const cs = charged?.charges ?? [];
    const fcs = charged?.fixedCharges ?? [];
    const edited = cs.filter((c) => changed(edits[c.id]) && !codes.shared.has(c.billableMetricId));
    const editedFixed = fcs.filter((c) => fixedChanged(fixed[c.id]));
    // The codes name the charges at execution; wait for them.
    if (edited.some((c) => !codes.metrics[c.billableMetricId]) || editedFixed.some((c) => !codes.addOns[c.addOnId]))
      return;
    const charges = edited.map((c): ChargeOverrideJson => {
      const e = edits[c.id]!;
      const p = propertiesEdited(e) ? editedProperties(c, e) : undefined;
      return {
        billableMetricCode: codes.metrics[c.billableMetricId]!,
        chargeModel: chargeModelName(c.chargeModel),
        properties: p && propertiesJson(p),
        minAmountCents: e.minAmount?.trim() ? toCents(e.minAmount, currency) : undefined,
        invoiceDisplayName: opt(e.name ?? ""),
      };
    });
    const fixedCharges = editedFixed.map((c): FixedChargeOverrideJson => {
      const e = fixed[c.id]!;
      const p = fixedPropertiesEdited(e) ? editedFixedProperties(c, e) : undefined;
      return {
        addOnCode: codes.addOns[c.addOnId]!,
        units: opt(e.units ?? ""),
        properties: p && propertiesJson(p),
        invoiceDisplayName: opt(e.name ?? ""),
      };
    });
    const overrides: NonNullable<PlanItem["overrides"]> = {
      amountCents: v.amount.trim() ? toCents(v.amount, currency) : undefined,
      trialPeriod: v.trial.trim() ? Number(v.trial) : undefined,
      invoiceDisplayName: opt(v.invoiceDisplayName),
      minimumCommitment: v.commitment.trim() ? { amountCents: toCents(v.commitment, currency) } : undefined,
      charges: charges.length ? charges : undefined,
      fixedCharges: fixedCharges.length ? fixedCharges : undefined,
    };
    // The plan's charges as they are now: the overrides name them by code,
    // and the execution checks they are still the plan's.
    const snapshots = charged
      ? {
          charges: cs
            .filter((c) => codes.metrics[c.billableMetricId])
            .map((c) => ({
              id: c.id,
              billableMetric: { code: codes.metrics[c.billableMetricId]! },
              chargeModel: chargeModelName(c.chargeModel),
            })),
          fixedCharges: fcs
            .filter((c) => codes.addOns[c.addOnId])
            .map((c) => ({
              id: c.id,
              addOn: { code: codes.addOns[c.addOnId]! },
              chargeModel: fixedChargeModelName(c.chargeModel),
            })),
        }
      : { charges: item?.payload.charges, fixedCharges: item?.payload.fixedCharges };
    const hasOverrides = Object.values(overrides).some((x) => x !== undefined);
    onSave({
      id: planId,
      localId: item?.localId ?? localId(),
      type: "plan",
      payload: {
        code: planCode,
        subscriptionName: opt(v.subscriptionName),
        subscriptionExternalId: amending ? undefined : opt(v.subscriptionExternalId),
        billingTime: amending ? undefined : (v.billingTime as "calendar" | "anniversary") || undefined,
        startDate: amending ? undefined : v.startDate || undefined,
        endDate: v.endDate || undefined,
        charges: snapshots.charges?.length ? snapshots.charges : undefined,
        fixedCharges: snapshots.fixedCharges?.length ? snapshots.fixedCharges : undefined,
      },
      overrides: hasOverrides ? overrides : undefined,
    });
  };
  return (
    <ItemSheet title={item ? t("quotes.items.editPlan") : t("quotes.items.addPlan")} onClose={onClose} onSave={save}>
      <Field
        label={t("quotes.items.plan")}
        description={currency ? t("quotes.items.planCurrency", { currency }) : undefined}
        error={tried ? errors.plan : undefined}
      >
        <PlanPicker value={plan} onChange={setPlan} currency={currency || undefined} />
      </Field>
      <FieldRow>
        <Field label={t("quotes.items.subscriptionName")} optional>
          <Input value={v.subscriptionName} onChange={(e) => set({ subscriptionName: e.target.value })} />
        </Field>
        {!amending && (
          <Field
            label={t("quotes.items.subscriptionExternalId")}
            optional
            description={t("quotes.items.externalIdHint")}
          >
            <Input
              mono
              value={v.subscriptionExternalId}
              onChange={(e) => set({ subscriptionExternalId: e.target.value })}
            />
          </Field>
        )}
      </FieldRow>
      {!amending && (
        <Field label={t("quotes.items.billingTime")} optional>
          <Select
            aria-label={t("quotes.items.billingTime")}
            value={v.billingTime || "default"}
            onValueChange={(billingTime) => set({ billingTime: billingTime === "default" ? "" : billingTime })}
            options={[
              { value: "default", label: t("quotes.items.planDefault") },
              { value: "calendar", label: t("quotes.items.calendar") },
              { value: "anniversary", label: t("quotes.items.anniversary") },
            ]}
          />
        </Field>
      )}
      <FieldRow>
        {!amending && (
          <Field label={t("quotes.items.startDate")} optional>
            <Input type="date" value={v.startDate} onChange={(e) => set({ startDate: e.target.value })} />
          </Field>
        )}
        <Field label={t("quotes.items.endDate")} optional error={tried ? errors.endDate : undefined}>
          <Input type="date" value={v.endDate} onChange={(e) => set({ endDate: e.target.value })} />
        </Field>
      </FieldRow>
      <h4 className="mt-2 text-headline text-fg">{t("quotes.items.overrides")}</h4>
      <p className="-mt-3 text-caption text-fg-muted">{t("quotes.items.overridesHint")}</p>
      <FieldRow>
        <Field label={t("quotes.items.price")} optional error={tried ? errors.amount : undefined}>
          <Input
            mono
            inputMode="decimal"
            prefix={currency}
            value={v.amount}
            onChange={(e) => set({ amount: e.target.value })}
          />
        </Field>
        <Field label={t("quotes.items.trialPeriod")} optional error={tried ? errors.trial : undefined}>
          <Input
            mono
            inputMode="numeric"
            suffix={t("common.days")}
            value={v.trial}
            onChange={(e) => set({ trial: e.target.value })}
          />
        </Field>
      </FieldRow>
      <FieldRow>
        <Field label={t("quotes.items.invoiceDisplayName")} optional>
          <Input value={v.invoiceDisplayName} onChange={(e) => set({ invoiceDisplayName: e.target.value })} />
        </Field>
        <Field label={t("quotes.items.minimumCommitment")} optional error={tried ? errors.commitment : undefined}>
          <Input
            mono
            inputMode="decimal"
            prefix={currency}
            value={v.commitment}
            onChange={(e) => set({ commitment: e.target.value })}
          />
        </Field>
      </FieldRow>
      {charged && charged.charges.length > 0 && (
        <>
          <h4 className="mt-2 text-headline text-fg">{t("quotes.items.charges")}</h4>
          <p className="-mt-3 text-caption text-fg-muted">{t("quotes.items.chargesHint")}</p>
          {tried && errors.charges && <p className="-mt-2 text-caption text-danger">{errors.charges}</p>}
          {charged.charges.filter(negotiable).map((c) => (
            <ChargeOverride
              key={c.id}
              c={c}
              currency={currency}
              edit={edits[c.id] ?? {}}
              onChange={(e) => setChargeEdits({ ...edits, [c.id]: e })}
            />
          ))}
          {codes.shared.size > 0 && <p className="text-caption text-fg-muted">{t("quotes.items.sharedMetric")}</p>}
        </>
      )}
      {charged && charged.fixedCharges.length > 0 && (
        <>
          <h4 className="mt-2 text-headline text-fg">{t("quotes.items.fixedCharges")}</h4>
          {charged.fixedCharges.map((c) => (
            <FixedChargeOverride
              key={c.id}
              c={c}
              currency={currency}
              edit={fixed[c.id] ?? {}}
              onChange={(e) => setFixedEdits({ ...fixed, [c.id]: e })}
            />
          ))}
        </>
      )}
    </ItemSheet>
  );
}

// Coupons

const frequencyName = (f: CouponFrequency) =>
  f === CouponFrequency.ONCE
    ? "once"
    : f === CouponFrequency.RECURRING
      ? "recurring"
      : f === CouponFrequency.FOREVER
        ? "forever"
        : undefined;

function CouponPicker({ value, onChange }: { value: Coupon | undefined; onChange: (c: Coupon | undefined) => void }) {
  const t = useT();
  const [text, setText] = useState("");
  const search = useDeferredValue(text);
  const q = useQuery(CouponService.method.listCoupons, {
    search: search || undefined,
    filter: 'status = "active"',
    pageSize: 30,
  });
  const coupons = q.data?.coupons ?? [];
  const items: ComboboxItem[] = coupons.map((c) => ({ value: c.id, label: c.name, hint: c.code }));
  if (value && !items.some((i) => i.value === value.id))
    items.unshift({ value: value.id, label: value.name, hint: value.code });
  return (
    <Combobox
      aria-label={t("quotes.items.coupon")}
      placeholder={t("quotes.items.searchCoupon")}
      items={items}
      value={value ? { value: value.id, label: value.name } : null}
      onValueChange={(i) => onChange(i ? (coupons.find((c) => c.id === i.value) ?? value) : undefined)}
      onInputValueChange={setText}
      loading={q.isFetching}
    />
  );
}

function couponValue(c: CouponItem): { cents?: number; rate?: number } {
  return {
    cents: c.overrides?.amountCents ?? c.payload.amountCents,
    rate: c.overrides?.percentageRate ?? c.payload.percentageRate,
  };
}

function CouponsEditor({
  currency,
  value,
  onChange,
}: {
  currency: string;
  value: CouponItem[];
  onChange: (v: CouponItem[]) => void;
}) {
  const t = useT();
  const [editing, setEditing] = useState<Editing<CouponItem>>(null);
  return (
    <Group
      title={t("quotes.items.coupons")}
      hint={t("quotes.items.couponsHint")}
      add={
        <Button size="sm" variant="secondary" icon="add" onClick={() => setEditing({ index: value.length })}>
          {t("quotes.items.addCoupon")}
        </Button>
      }
    >
      <List empty={null}>
        {value.map((c, i) => {
          const cv = couponValue(c);
          const freq = c.overrides?.frequency ?? c.payload.frequency;
          return (
            <Row
              key={c.localId}
              title={c.payload.name || c.payload.code}
              meta={[c.payload.code, freq && t(`quotes.items.frequency.${freq}`)].filter(Boolean).join(" · ")}
              aside={
                c.payload.type === "percentage" ? (
                  <span className="tabular">{cv.rate}%</span>
                ) : (
                  <MoneyCents cents={cv.cents} currency={currency} />
                )
              }
              onEdit={() => setEditing({ index: i, item: c })}
              onRemove={() => onChange(value.filter((_, j) => j !== i))}
            />
          );
        })}
      </List>
      {editing && (
        <CouponSheet
          currency={currency}
          item={editing.item}
          onClose={() => setEditing(null)}
          onSave={(item) => {
            onChange(replace(value, editing.index, item));
            setEditing(null);
          }}
        />
      )}
    </Group>
  );
}

function CouponSheet({
  currency,
  item,
  onClose,
  onSave,
}: {
  currency: string;
  item?: CouponItem;
  onClose: () => void;
  onSave: (item: CouponItem) => void;
}) {
  const t = useT();
  const [picked, setCoupon] = useState<Coupon>();
  const quoted = useQuery(CouponService.method.getCoupon, { couponId: item?.id ?? "" }, { enabled: !!item && !picked })
    .data?.coupon;
  const coupon = picked ?? quoted;
  const cv = item ? couponValue(item) : {};
  const [v, setV] = useState(() => ({
    amount: fromCents(cv.cents, currency),
    rate: cv.rate !== undefined ? String(cv.rate) : "",
    frequency: item?.overrides?.frequency ?? item?.payload.frequency ?? "once",
    duration: String(item?.overrides?.frequencyDuration ?? item?.payload.frequencyDuration ?? ""),
  }));
  const [tried, setTried] = useState(false);
  const set = (p: Partial<typeof v>) => setV((x) => ({ ...x, ...p }));
  const pick = (c: Coupon | undefined) => {
    setCoupon(c);
    if (!c) return;
    set({
      amount: c.amount ? fromCents(toCents(c.amount.amount, c.amount.currency), currency) : "",
      rate: c.percentageRate || "",
      frequency: frequencyName(c.frequency) ?? "once",
      duration: c.frequencyDuration ? String(c.frequencyDuration) : "",
    });
  };
  const type: CouponItem["payload"]["type"] | undefined = coupon
    ? coupon.couponType === CouponType.PERCENTAGE
      ? "percentage"
      : "fixed_amount"
    : item?.payload.type;
  const errors = {
    coupon: !coupon && !item ? t("common.required") : undefined,
    amount:
      type === "fixed_amount" && (!v.amount.trim() || !centsValid(v.amount, currency))
        ? t("quotes.items.invalidAmount")
        : undefined,
    rate: type === "percentage" && !isDecimalText(v.rate) ? t("quotes.items.invalidNumber") : undefined,
    duration:
      v.frequency === "recurring" && (!v.duration.trim() || !isCountText(v.duration))
        ? t("quotes.items.invalidNumber")
        : undefined,
  };
  const save = () => {
    setTried(true);
    if (Object.values(errors).some(Boolean) || !type) return;
    const payload: CouponItem["payload"] = picked
      ? {
          code: picked.code,
          name: picked.name,
          type,
          amountCents: picked.amount ? toCents(picked.amount.amount, picked.amount.currency) : undefined,
          currency: picked.amount?.currency || undefined,
          percentageRate: picked.percentageRate ? Number(picked.percentageRate) : undefined,
          frequency: frequencyName(picked.frequency),
          frequencyDuration: picked.frequencyDuration || undefined,
        }
      : item!.payload;
    onSave({
      id: picked?.id ?? item!.id,
      localId: item?.localId ?? localId(),
      type: "coupon",
      payload,
      overrides: {
        amountCents: type === "fixed_amount" ? toCents(v.amount, currency) : undefined,
        amountCurrency: type === "fixed_amount" ? currency || undefined : undefined,
        percentageRate: type === "percentage" ? Number(v.rate) : undefined,
        frequency: v.frequency as CouponItem["payload"]["frequency"],
        frequencyDuration: v.frequency === "recurring" ? Number(v.duration) : undefined,
      },
    });
  };
  return (
    <ItemSheet
      title={item ? t("quotes.items.editCoupon") : t("quotes.items.addCoupon")}
      onClose={onClose}
      onSave={save}
    >
      <Field label={t("quotes.items.coupon")} error={tried ? errors.coupon : undefined}>
        <CouponPicker value={coupon} onChange={pick} />
      </Field>
      {type === "fixed_amount" && (
        <Field label={t("quotes.items.discountAmount")} error={tried ? errors.amount : undefined}>
          <Input
            mono
            inputMode="decimal"
            prefix={currency}
            value={v.amount}
            onChange={(e) => set({ amount: e.target.value })}
          />
        </Field>
      )}
      {type === "percentage" && (
        <Field label={t("quotes.items.percentageRate")} error={tried ? errors.rate : undefined}>
          <Input mono inputMode="decimal" suffix="%" value={v.rate} onChange={(e) => set({ rate: e.target.value })} />
        </Field>
      )}
      {type && (
        <FieldRow>
          <Field label={t("quotes.items.frequencyLabel")}>
            <Select
              aria-label={t("quotes.items.frequencyLabel")}
              value={v.frequency}
              onValueChange={(frequency) => set({ frequency })}
              options={(["once", "recurring", "forever"] as const).map((f) => ({
                value: f,
                label: t(`quotes.items.frequency.${f}`),
              }))}
            />
          </Field>
          {v.frequency === "recurring" && (
            <Field label={t("quotes.items.frequencyDuration")} error={tried ? errors.duration : undefined}>
              <Input mono inputMode="numeric" value={v.duration} onChange={(e) => set({ duration: e.target.value })} />
            </Field>
          )}
        </FieldRow>
      )}
    </ItemSheet>
  );
}

// Wallet credits

function WalletsEditor({
  currency,
  value,
  onChange,
}: {
  currency: string;
  value: WalletItem[];
  onChange: (v: WalletItem[]) => void;
}) {
  const t = useT();
  const f = useFormat();
  const [editing, setEditing] = useState<Editing<WalletItem>>(null);
  return (
    <Group
      title={t("quotes.items.wallets")}
      hint={t("quotes.items.walletsHint")}
      add={
        <Button size="sm" variant="secondary" icon="add" onClick={() => setEditing({ index: value.length })}>
          {t("quotes.items.addWallet")}
        </Button>
      }
    >
      <List empty={null}>
        {value.map((w, i) => (
          <Row
            key={w.localId}
            title={w.payload.name || t("quotes.items.wallet")}
            meta={[
              t("quotes.items.credits", { paid: w.payload.paidCredits, granted: w.payload.grantedCredits }),
              w.payload.expirationAt && t("quotes.items.expiresOn", { date: f.date(new Date(w.payload.expirationAt)) }),
            ]
              .filter(Boolean)
              .join(" · ")}
            aside={
              <span className="text-caption text-fg-muted">
                {t("quotes.items.rate", { rate: f.money(w.payload.rateAmount, currency || "USD") })}
              </span>
            }
            onEdit={() => setEditing({ index: i, item: w })}
            onRemove={() => onChange(value.filter((_, j) => j !== i))}
          />
        ))}
      </List>
      {editing && (
        <WalletSheet
          currency={currency}
          item={editing.item}
          onClose={() => setEditing(null)}
          onSave={(item) => {
            onChange(replace(value, editing.index, item));
            setEditing(null);
          }}
        />
      )}
    </Group>
  );
}

function WalletSheet({
  currency,
  item,
  onClose,
  onSave,
}: {
  currency: string;
  item?: WalletItem;
  onClose: () => void;
  onSave: (item: WalletItem) => void;
}) {
  const t = useT();
  const p = item?.payload;
  const [v, setV] = useState(() => ({
    name: p?.name ?? "",
    rate: p?.rateAmount ?? "1",
    paid: p?.paidCredits ?? "0",
    granted: p?.grantedCredits ?? "0",
    expiration: dayOfIso(p?.expirationAt),
  }));
  const [keys] = useState(() => ({ n: 0 }));
  const nextKey = () => ++keys.n;
  const [rules, setRules] = useState<RuleEdit[]>(() =>
    (p?.recurringTransactionRules ?? []).map((r) => ruleEditOf(r, nextKey())),
  );
  const [tried, setTried] = useState(false);
  const set = (x: Partial<typeof v>) => setV((y) => ({ ...y, ...x }));
  const errors = {
    rate: !isDecimalText(v.rate) || Number(v.rate) <= 0 ? t("quotes.items.invalidNumber") : undefined,
    paid: !isDecimalText(v.paid) ? t("quotes.items.invalidNumber") : undefined,
    granted: !isDecimalText(v.granted) ? t("quotes.items.invalidNumber") : undefined,
    rules: rules.every(ruleValid) ? undefined : "invalid",
  };
  const save = () => {
    setTried(true);
    if (Object.values(errors).some(Boolean)) return;
    onSave({
      localId: item?.localId ?? localId(),
      type: "wallet_credit",
      payload: {
        name: opt(v.name),
        rateAmount: v.rate.trim(),
        paidCredits: v.paid.trim(),
        grantedCredits: v.granted.trim(),
        currency: currency || undefined,
        expirationAt: dayEnd(v.expiration),
        recurringTransactionRules: rules.length ? rules.map(ruleJson) : undefined,
      },
    });
  };
  return (
    <ItemSheet
      title={item ? t("quotes.items.editWallet") : t("quotes.items.addWallet")}
      onClose={onClose}
      onSave={save}
    >
      <Field label={t("common.name")} optional>
        <Input value={v.name} onChange={(e) => set({ name: e.target.value })} />
      </Field>
      <Field
        label={t("quotes.items.rateAmount")}
        description={t("quotes.items.rateAmountHint")}
        error={tried ? errors.rate : undefined}
      >
        <Input
          mono
          inputMode="decimal"
          prefix={currency}
          value={v.rate}
          onChange={(e) => set({ rate: e.target.value })}
        />
      </Field>
      <FieldRow>
        <Field label={t("quotes.items.paidCredits")} error={tried ? errors.paid : undefined}>
          <Input mono inputMode="decimal" value={v.paid} onChange={(e) => set({ paid: e.target.value })} />
        </Field>
        <Field label={t("quotes.items.grantedCredits")} error={tried ? errors.granted : undefined}>
          <Input mono inputMode="decimal" value={v.granted} onChange={(e) => set({ granted: e.target.value })} />
        </Field>
      </FieldRow>
      <Field label={t("quotes.items.expiration")} optional>
        <Input type="date" value={v.expiration} onChange={(e) => set({ expiration: e.target.value })} />
      </Field>
      <h4 className="mt-2 text-headline text-fg">{t("quotes.items.walletRules")}</h4>
      <p className="-mt-3 text-caption text-fg-muted">{t("quotes.items.walletRulesHint")}</p>
      <RulesEditor rules={rules} onChange={setRules} nextKey={nextKey} tried={tried} />
    </ItemSheet>
  );
}

// Add-ons

function AddOnsEditor({
  currency,
  value,
  onChange,
}: {
  currency: string;
  value: AddOnItem[];
  onChange: (v: AddOnItem[]) => void;
}) {
  const t = useT();
  const [editing, setEditing] = useState<Editing<AddOnItem>>(null);
  return (
    <Group
      title={t("quotes.items.addOns")}
      hint={t("quotes.items.addOnsHint")}
      add={
        <Button size="sm" variant="secondary" icon="add" onClick={() => setEditing({ index: value.length })}>
          {t("quotes.items.addAddOn")}
        </Button>
      }
    >
      <List
        empty={
          <EmptyState
            compact
            icon="addOns"
            title={t("quotes.items.noAddOns")}
            description={t("quotes.items.noAddOnsHint")}
          />
        }
      >
        {value.map((a, i) => (
          <Row
            key={a.localId}
            title={a.payload.name || a.payload.code}
            meta={<AddOnMeta item={a} currency={currency} />}
            aside={<MoneyCents cents={addOnValue(a, "totalAmountCents")} currency={currency} />}
            onEdit={() => setEditing({ index: i, item: a })}
            onRemove={() => onChange(value.filter((_, j) => j !== i))}
          />
        ))}
      </List>
      {value.length > 0 && <TotalRow cents={oneOffTotal({ addOns: value })} currency={currency} />}
      {editing && (
        <AddOnSheet
          currency={currency}
          item={editing.item}
          onClose={() => setEditing(null)}
          onSave={(item) => {
            onChange(replace(value, editing.index, item));
            setEditing(null);
          }}
        />
      )}
    </Group>
  );
}

function TotalRow({ cents, currency }: { cents: number; currency: string }) {
  const t = useT();
  return (
    <div className="flex items-center justify-end gap-3 px-4 py-1 text-body">
      <span className="text-fg-muted">{t("quotes.items.total")}</span>
      <span className="font-medium text-fg tabular">
        <MoneyCents cents={cents} currency={currency} />
      </span>
    </div>
  );
}

function AddOnMeta({ item, currency }: { item: AddOnItem; currency: string }) {
  const t = useT();
  const f = useFormat();
  const from = addOnValue(item, "fromDatetime");
  const to = addOnValue(item, "toDatetime");
  const unit = addOnValue(item, "unitAmountCents");
  return (
    <>
      {[
        item.payload.code,
        t("quotes.items.unitsTimes", {
          units: String(addOnValue(item, "units")),
          price: f.money(fromCents(unit, currency) || "0", currency || "USD"),
        }),
        from && to && t("quotes.items.period", { from: f.date(new Date(from)), to: f.date(new Date(to)) }),
      ]
        .filter(Boolean)
        .join(" · ")}
    </>
  );
}

function AddOnSheet({
  currency,
  item,
  onClose,
  onSave,
}: {
  currency: string;
  item?: AddOnItem;
  onClose: () => void;
  onSave: (item: AddOnItem) => void;
}) {
  const t = useT();
  const [addOn, setAddOn] = useState<AddOn>();
  const [v, setV] = useState(() => ({
    units: item ? String(addOnValue(item, "units")) : "1",
    unit: item ? fromCents(addOnValue(item, "unitAmountCents"), currency) : "",
    description: (item && addOnValue(item, "description")) ?? "",
    invoiceDisplayName: (item && addOnValue(item, "invoiceDisplayName")) ?? "",
    from: dayOfIso(item && addOnValue(item, "fromDatetime")),
    to: dayOfIso(item && addOnValue(item, "toDatetime")),
  }));
  const [tried, setTried] = useState(false);
  const set = (x: Partial<typeof v>) => setV((y) => ({ ...y, ...x }));
  const pick = (a: AddOn | undefined) => {
    setAddOn(a);
    if (a)
      set({
        unit: a.amount ? fromCents(toCents(a.amount.amount, a.amount.currency), currency) : v.unit,
        invoiceDisplayName: v.invoiceDisplayName || a.invoiceDisplayName,
        description: v.description || a.description,
      });
  };
  const id = addOn?.id ?? item?.id ?? "";
  const unitCents = toCents(v.unit, currency);
  const units = Number(v.units);
  const errors = {
    addOn: !id ? t("common.required") : undefined,
    units: !isDecimalText(v.units) || units <= 0 ? t("quotes.items.invalidNumber") : undefined,
    unit: unitCents === undefined ? t("quotes.items.invalidAmount") : undefined,
    from: (v.from && !v.to) || (!v.from && v.to) ? t("quotes.items.bothDates") : undefined,
    to: v.from && v.to && v.to < v.from ? t("quotes.items.endBeforeStart") : undefined,
  };
  const total = !errors.units && unitCents !== undefined ? addOnTotal(units, unitCents) : undefined;
  const save = () => {
    setTried(true);
    if (Object.values(errors).some(Boolean) || unitCents === undefined || total === undefined) return;
    onSave({
      id,
      localId: item?.localId ?? localId(),
      type: "add_on",
      payload: {
        code: addOn?.code ?? item?.payload.code ?? "",
        name: addOn?.name ?? item?.payload.name,
        units,
        unitAmountCents: unitCents,
        totalAmountCents: total,
        description: opt(v.description),
        invoiceDisplayName: opt(v.invoiceDisplayName),
        fromDatetime: v.from ? `${v.from}T00:00:00Z` : undefined,
        toDatetime: dayEnd(v.to),
      },
    });
  };
  return (
    <ItemSheet title={item ? t("quotes.items.editAddOn") : t("quotes.items.addAddOn")} onClose={onClose} onSave={save}>
      <Field label={t("quotes.items.addOn")} error={tried ? errors.addOn : undefined}>
        <AddOnPicker aria-label={t("quotes.items.addOn")} value={id} onChange={pick} />
      </Field>
      <FieldRow>
        <Field label={t("quotes.items.units")} error={tried ? errors.units : undefined}>
          <Input mono inputMode="decimal" value={v.units} onChange={(e) => set({ units: e.target.value })} />
        </Field>
        <Field label={t("quotes.items.unitPrice")} error={tried ? errors.unit : undefined}>
          <Input
            mono
            inputMode="decimal"
            prefix={currency}
            value={v.unit}
            onChange={(e) => set({ unit: e.target.value })}
          />
        </Field>
      </FieldRow>
      {total !== undefined && (
        <p className="text-callout text-fg-muted">
          {t("quotes.items.total")}: <MoneyCents cents={total} currency={currency} />
        </p>
      )}
      <Field label={t("quotes.items.invoiceDisplayName")} optional>
        <Input value={v.invoiceDisplayName} onChange={(e) => set({ invoiceDisplayName: e.target.value })} />
      </Field>
      <Field label={t("common.description")} optional>
        <Input value={v.description} onChange={(e) => set({ description: e.target.value })} />
      </Field>
      <FieldRow>
        <Field label={t("quotes.items.from")} optional error={tried ? errors.from : undefined}>
          <Input type="date" value={v.from} onChange={(e) => set({ from: e.target.value })} />
        </Field>
        <Field label={t("quotes.items.to")} optional error={tried ? errors.to : undefined}>
          <Input type="date" value={v.to} onChange={(e) => set({ to: e.target.value })} />
        </Field>
      </FieldRow>
    </ItemSheet>
  );
}

// The read-only view

/** Shows what a version sells, as the order form and order show it. */
export function ItemsView({ orderType, items, currency }: { orderType: OrderType; items: Items; currency: string }) {
  const t = useT();
  const f = useFormat();
  if (orderType === OrderType.ONE_OFF) {
    const addOns = items.addOns ?? [];
    if (addOns.length === 0) return <p className="text-callout text-fg-subtle">{t("quotes.items.nothing")}</p>;
    return (
      <div className="flex flex-col">
        <List empty={null}>
          {addOns.map((a) => (
            <Row
              key={a.localId}
              title={a.payload.name || a.payload.code}
              meta={<AddOnMeta item={a} currency={currency} />}
              aside={<MoneyCents cents={addOnValue(a, "totalAmountCents")} currency={currency} />}
            />
          ))}
        </List>
        <TotalRow cents={oneOffTotal(items)} currency={currency} />
      </div>
    );
  }
  const plans = items.plans ?? [];
  const coupons = items.coupons ?? [];
  const wallets = items.walletCredits ?? [];
  if (plans.length + coupons.length + wallets.length === 0)
    return <p className="text-callout text-fg-subtle">{t("quotes.items.nothing")}</p>;
  return (
    <div className="flex flex-col gap-4">
      {plans.length > 0 && (
        <ViewGroup title={t("quotes.items.plans")}>
          {plans.map((p) => (
            <Row
              key={p.localId ?? p.id}
              title={<PlanName id={p.id} />}
              meta={<PlanMeta item={p} />}
              aside={<MoneyCents cents={p.overrides?.amountCents} currency={currency} />}
            />
          ))}
        </ViewGroup>
      )}
      {coupons.length > 0 && (
        <ViewGroup title={t("quotes.items.coupons")}>
          {coupons.map((c) => {
            const cv = couponValue(c);
            const freq = c.overrides?.frequency ?? c.payload.frequency;
            return (
              <Row
                key={c.localId}
                title={c.payload.name || c.payload.code}
                meta={[c.payload.code, freq && t(`quotes.items.frequency.${freq}`)].filter(Boolean).join(" · ")}
                aside={
                  c.payload.type === "percentage" ? (
                    <span className="tabular">{cv.rate}%</span>
                  ) : (
                    <MoneyCents cents={cv.cents} currency={currency} />
                  )
                }
              />
            );
          })}
        </ViewGroup>
      )}
      {wallets.length > 0 && (
        <ViewGroup title={t("quotes.items.wallets")}>
          {wallets.map((w) => (
            <Row
              key={w.localId}
              title={w.payload.name || t("quotes.items.wallet")}
              meta={t("quotes.items.credits", { paid: w.payload.paidCredits, granted: w.payload.grantedCredits })}
              aside={
                <span className="text-caption text-fg-muted">
                  {t("quotes.items.rate", { rate: f.money(w.payload.rateAmount, currency || "USD") })}
                </span>
              }
            />
          ))}
        </ViewGroup>
      )}
    </div>
  );
}

function ViewGroup({ title, children }: { title: ReactNode; children: ReactNode[] }) {
  return (
    <div className="flex flex-col gap-2">
      <h3 className="text-callout font-medium text-fg-muted">{title}</h3>
      <List empty={null}>{children}</List>
    </div>
  );
}
