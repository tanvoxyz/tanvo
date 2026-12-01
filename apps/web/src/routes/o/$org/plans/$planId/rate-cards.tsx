import { create } from "@bufbuild/protobuf";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import {
  type PlanRateCard,
  PlanRateCardService,
  RateCardService,
  type RatePhase,
  RatePhaseSchema,
} from "@tanvo/proto/tanvo/catalog/v1/rate_card_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card } from "@tanvo/ui/card";
import { Switch } from "@tanvo/ui/checkbox";
import { Combobox } from "@tanvo/ui/combobox";
import { Confirm, Sheet } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Loader } from "@tanvo/ui/loader";
import { Menu } from "@tanvo/ui/menu";
import { Select } from "@tanvo/ui/select";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { FieldRow, QueryError } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { errorMessage } from "~/lib/query.ts";
import { alreadyPriced, NothingToApply } from "../../products/-rate-card-list.tsx";
import { DECIMAL, INTEGER, str } from "../-kit.tsx";
import {
  type ChargeModelKey,
  chargeModelEnum,
  chargeModelKey,
  chargeModelKeys,
  type PropertiesValues,
  propertiesErrors,
  propertiesOf,
  propertiesValues,
} from "../-lib.ts";
import { PropertiesEditor, usePropertiesMessages } from "../-properties.tsx";
import { usePriceSummary } from "../-summary.tsx";

export const Route = createFileRoute("/o/$org/plans/$planId/rate-cards")({
  component: PlanRateCards,
});

// The rate cards applied to the plan, each with its phases (ramps).
function PlanRateCards() {
  const t = useT();
  const org = useOrg();
  const { planId } = Route.useParams();
  const list = useQuery(PlanRateCardService.method.listPlanRateCards, { planId, pageSize: 1000 });
  const cards = useQuery(RateCardService.method.listRateCards, { pageSize: 1000 });
  const [adding, setAdding] = useState(false);
  const [units, setUnits] = useState<PlanRateCard | null>(null);
  const [phases, setPhases] = useState<PlanRateCard | null>(null);
  const [removing, setRemoving] = useState<PlanRateCard | null>(null);
  const queryClient = useQueryClient();
  const del = useMutation(PlanRateCardService.method.deletePlanRateCard);
  const canEdit = org.can("plans:update");
  const cardOf = (id: string) => cards.data?.rateCards.find((c) => c.id === id);
  const applied = list.data?.planRateCards ?? [];

  if (list.isError) return <QueryError error={list.error} retry={() => list.refetch()} className="my-6" />;
  return (
    <div className="flex flex-col gap-4 px-6 py-6">
      <div className="flex items-start justify-between gap-4">
        <p className="max-w-2xl text-callout text-fg-muted">{t("plans.rateCards.hint")}</p>
        {canEdit && (
          <Button icon="add" onClick={() => setAdding(true)}>
            {t("plans.rateCards.apply")}
          </Button>
        )}
      </div>
      {list.isPending ? (
        <Loader compact className="min-h-24" />
      ) : applied.length === 0 ? (
        <EmptyState
          compact
          icon="rateCards"
          title={t("plans.rateCards.emptyTitle")}
          description={t("plans.rateCards.emptyHint")}
        />
      ) : (
        <Card padded={false}>
          <ul className="divide-y divide-divider">
            {applied.map((a) => {
              const c = cardOf(a.rateCardId);
              return (
                <li key={a.id} className="flex items-center gap-4 px-4 py-3">
                  <div className="flex min-w-0 flex-1 flex-col">
                    {c ? (
                      <Link
                        to="/o/$org/products/rate-cards/$rateCardId"
                        params={{ org: org.id, rateCardId: c.id }}
                        className="truncate font-medium text-fg hover:underline"
                      >
                        {c.name}
                      </Link>
                    ) : (
                      <span className="truncate font-mono text-fg">{a.rateCardId}</span>
                    )}
                    <span className="truncate font-mono text-caption text-fg-muted">
                      {c?.code} {c?.currency && `· ${c.currency}`}
                    </span>
                  </div>
                  {a.units && <Badge>{t("plans.rateCards.unitsValue", { units: a.units })}</Badge>}
                  <Badge tone="info">{t("plans.rateCards.phasesCount", { count: a.ratePhasesCount })}</Badge>
                  <Menu
                    trigger={<Button variant="ghost" size="sm" icon="more" aria-label={t("common.more")} />}
                    items={[
                      { label: t("plans.rateCards.phases"), icon: "list", onClick: () => setPhases(a) },
                      ...(canEdit
                        ? ([
                            { label: t("plans.rateCards.editUnits"), icon: "edit", onClick: () => setUnits(a) },
                            "separator",
                            { label: t("common.remove"), icon: "delete", danger: true, onClick: () => setRemoving(a) },
                          ] as const)
                        : []),
                    ]}
                  />
                </li>
              );
            })}
          </ul>
        </Card>
      )}
      <ApplySheet open={adding} onOpenChange={setAdding} planId={planId} />
      {units && <UnitsSheet planId={planId} applied={units} onClose={() => setUnits(null)} />}
      {phases && (
        <PhasesSheet
          planId={planId}
          applied={phases}
          currency={cardOf(phases.rateCardId)?.currency ?? ""}
          canEdit={canEdit}
          onClose={() => setPhases(null)}
        />
      )}
      <Confirm
        open={!!removing}
        onOpenChange={(o) => !o && setRemoving(null)}
        danger
        title={t("plans.rateCards.removeTitle")}
        description={t("plans.rateCards.removeHint")}
        confirmLabel={t("common.remove")}
        onConfirm={async () => {
          if (!removing) return;
          await del.mutateAsync({ planId, planRateCardId: removing.id });
          await queryClient.invalidateQueries();
          toast(t("plans.rateCards.removed"), { type: "success" });
        }}
      />
    </div>
  );
}

function ApplySheet({
  open,
  onOpenChange,
  planId,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
  planId: string;
}) {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const [rateCardId, setRateCardId] = useState("");
  const [units, setUnits] = useState("");
  const [tried, setTried] = useState(false);
  const [priced, setPriced] = useState(false);
  // The rate cards whose product and filter the plan does not price yet.
  const cards = useQuery(
    RateCardService.method.listRateCards,
    { pageSize: 1000, filter: `exclude_priced_on_plan_id = "${planId}"` },
    { enabled: open },
  );
  const apply = useMutation(PlanRateCardService.method.createPlanRateCard, { meta: { silent: true } });
  const unitsInvalid = !!units.trim() && !DECIMAL.test(units.trim());
  const submit = async () => {
    setTried(true);
    if (!rateCardId || unitsInvalid) return;
    try {
      await apply.mutateAsync({ planId, planRateCard: { rateCardId, units: str(units) } });
    } catch (err) {
      if (alreadyPriced(err)) setPriced(true);
      else toast(errorMessage(err), { type: "error" });
      return;
    }
    await queryClient.invalidateQueries();
    toast(t("plans.rateCards.applied"), { type: "success" });
    setRateCardId("");
    setUnits("");
    setTried(false);
    onOpenChange(false);
  };
  const items = (cards.data?.rateCards ?? []).map((c) => ({
    value: c.id,
    label: c.name,
    hint: `${c.code} · ${c.currency}`,
  }));
  return (
    <Sheet
      open={open}
      onOpenChange={onOpenChange}
      title={t("plans.rateCards.apply")}
      description={t("plans.rateCards.applyHint")}
      footer={
        <Button variant="primary" onClick={submit} loading={apply.isPending}>
          {t("plans.rateCards.apply")}
        </Button>
      }
    >
      <div className="flex flex-col gap-4">
        <Field
          label={t("plans.rateCards.rateCard")}
          error={priced ? t("plans.rateCards.alreadyPriced") : tried && !rateCardId ? t("common.required") : undefined}
        >
          <Combobox
            items={items}
            value={items.find((i) => i.value === rateCardId) ?? null}
            onValueChange={(i) => {
              setRateCardId(i?.value ?? "");
              setPriced(false);
            }}
            placeholder={t("common.select")}
          />
        </Field>
        {cards.isSuccess && items.length === 0 && <NothingToApply org={org.id} />}
        <Field
          label={t("plans.fixed.units")}
          description={t("plans.rateCards.unitsHint")}
          optional
          error={tried && unitsInvalid ? t("plans.props.invalidNumber") : undefined}
        >
          <Input mono inputMode="decimal" value={units} onChange={(e) => setUnits(e.target.value)} />
        </Field>
      </div>
    </Sheet>
  );
}

function UnitsSheet({ planId, applied, onClose }: { planId: string; applied: PlanRateCard; onClose: () => void }) {
  const t = useT();
  const queryClient = useQueryClient();
  const [units, setUnits] = useState(applied.units);
  const update = useMutation(PlanRateCardService.method.updatePlanRateCard);
  const invalid = !!units.trim() && !DECIMAL.test(units.trim());
  return (
    <Sheet
      open
      onOpenChange={(o) => !o && onClose()}
      title={t("plans.rateCards.editUnits")}
      footer={
        <Button
          variant="primary"
          loading={update.isPending}
          onClick={async () => {
            if (invalid) return;
            try {
              await update.mutateAsync({
                planId,
                planRateCard: { id: applied.id, rateCardId: applied.rateCardId, units: str(units) },
                updateMask: { paths: ["units"] },
              });
            } catch {
              return;
            }
            await queryClient.invalidateQueries();
            toast(t("common.saved"), { type: "success" });
            onClose();
          }}
        >
          {t("common.save")}
        </Button>
      }
    >
      <Field label={t("plans.fixed.units")} error={invalid ? t("plans.props.invalidNumber") : undefined}>
        <Input mono inputMode="decimal" value={units} onChange={(e) => setUnits(e.target.value)} />
      </Field>
    </Sheet>
  );
}

type PhaseValues = {
  code: string;
  name: string;
  cycles: string;
  override: boolean;
  model: ChargeModelKey;
  properties: PropertiesValues;
  minAmount: string;
};

function phaseValues(p?: RatePhase): PhaseValues {
  const o = p?.rateOverride;
  return {
    code: p?.code ?? "",
    name: p?.name ?? "",
    cycles: p?.billingIntervalCycleCount ? String(p.billingIntervalCycleCount) : "",
    override: !!o,
    model: o ? chargeModelKey(o.rateModel) : "standard",
    properties: propertiesValues(o?.properties),
    minAmount: o?.minAmount ?? "",
  };
}

function PhasesSheet({
  planId,
  applied,
  currency,
  canEdit,
  onClose,
}: {
  planId: string;
  applied: PlanRateCard;
  currency: string;
  canEdit: boolean;
  onClose: () => void;
}) {
  const t = useT();
  const summary = usePriceSummary();
  const queryClient = useQueryClient();
  const key = { planId, planRateCardId: applied.id };
  const phases = useQuery(PlanRateCardService.method.listRatePhases, key);
  const [editing, setEditing] = useState<RatePhase | "new" | null>(null);
  const del = useMutation(PlanRateCardService.method.deleteRatePhase);
  return (
    <Sheet open onOpenChange={(o) => !o && onClose()} title={t("plans.rateCards.phases")} width="lg">
      {editing ? (
        <PhaseForm
          planId={planId}
          applied={applied}
          phase={editing === "new" ? undefined : editing}
          currency={currency}
          onDone={() => setEditing(null)}
        />
      ) : (
        <div className="flex flex-col gap-3">
          <p className="text-callout text-fg-muted">{t("plans.rateCards.phasesHint")}</p>
          {(phases.data?.ratePhases ?? []).map((p) => (
            <Card key={p.id} className="flex items-center gap-3">
              <span className="flex size-7 shrink-0 items-center justify-center rounded-full bg-fill font-mono text-caption text-fg-muted">
                {p.position}
              </span>
              <div className="flex min-w-0 flex-1 flex-col">
                <span className="truncate font-medium text-fg">{p.name || p.code}</span>
                <span className="text-caption text-fg-muted">
                  {p.billingIntervalCycleCount
                    ? t("plans.rateCards.cycles", { count: p.billingIntervalCycleCount })
                    : t("plans.rateCards.openEnded")}
                  {" · "}
                  {p.rateOverride ? summary(p.rateOverride.properties, currency) : t("plans.rateCards.cardPrices")}
                </span>
              </div>
              {canEdit && (
                <>
                  <Button
                    variant="ghost"
                    size="sm"
                    icon="edit"
                    aria-label={t("common.edit")}
                    onClick={() => setEditing(p)}
                  />
                  <Button
                    variant="ghost"
                    size="sm"
                    icon="delete"
                    aria-label={t("common.delete")}
                    onClick={async () => {
                      await del.mutateAsync({ ...key, ratePhaseId: p.id });
                      await queryClient.invalidateQueries();
                    }}
                  />
                </>
              )}
            </Card>
          ))}
          {canEdit && (
            <div>
              <Button variant="secondary" size="sm" icon="add" onClick={() => setEditing("new")}>
                {t("plans.rateCards.addPhase")}
              </Button>
            </div>
          )}
        </div>
      )}
    </Sheet>
  );
}

function PhaseForm({
  planId,
  applied,
  phase,
  currency,
  onDone,
}: {
  planId: string;
  applied: PlanRateCard;
  phase?: RatePhase;
  currency: string;
  onDone: () => void;
}) {
  const t = useT();
  const messages = usePropertiesMessages();
  const queryClient = useQueryClient();
  const [v, setV] = useState(() => phaseValues(phase));
  const [tried, setTried] = useState(false);
  const createPhase = useMutation(PlanRateCardService.method.createRatePhase);
  const updatePhase = useMutation(PlanRateCardService.method.updateRatePhase);
  const errors = v.override ? propertiesErrors(v.model, v.properties, messages) : {};
  const codeError = !v.code.trim() ? t("common.required") : undefined;
  const cyclesError = v.cycles.trim() && !INTEGER.test(v.cycles.trim()) ? t("plans.props.invalidNumber") : undefined;
  const minError = v.minAmount.trim() && !DECIMAL.test(v.minAmount.trim()) ? t("plans.props.invalidNumber") : undefined;
  const set = (patch: Partial<PhaseValues>) => setV((x) => ({ ...x, ...patch }));
  const submit = async () => {
    setTried(true);
    if (codeError || cyclesError || minError || Object.keys(errors).length) return;
    const ratePhase = create(RatePhaseSchema, {
      id: phase?.id,
      code: v.code.trim(),
      name: str(v.name),
      billingIntervalCycleCount: v.cycles.trim() ? Number(v.cycles) : undefined,
      rateOverride: v.override
        ? {
            rateModel: chargeModelEnum(v.model),
            properties: propertiesOf(v.model, v.properties),
            minAmount: str(v.minAmount),
          }
        : undefined,
    });
    const key = { planId, planRateCardId: applied.id };
    try {
      if (phase)
        await updatePhase.mutateAsync({
          ...key,
          ratePhase,
          updateMask: { paths: ["code", "name", "billing_interval_cycle_count", "rate_override"] },
        });
      else await createPhase.mutateAsync({ ...key, ratePhase });
    } catch {
      return;
    }
    await queryClient.invalidateQueries();
    toast(t("common.saved"), { type: "success" });
    onDone();
  };
  return (
    <div className="flex flex-col gap-4">
      <FieldRow>
        <Field label={t("common.code")} error={tried ? codeError : undefined}>
          <Input mono value={v.code} onChange={(e) => set({ code: e.target.value })} />
        </Field>
        <Field label={t("common.name")} optional>
          <Input value={v.name} onChange={(e) => set({ name: e.target.value })} />
        </Field>
      </FieldRow>
      <Field
        label={t("plans.rateCards.cycleCount")}
        description={t("plans.rateCards.cycleCountHint")}
        optional
        error={tried ? cyclesError : undefined}
      >
        <Input mono inputMode="numeric" value={v.cycles} onChange={(e) => set({ cycles: e.target.value })} />
      </Field>
      <Switch
        label={t("plans.rateCards.override")}
        description={t("plans.rateCards.overrideHint")}
        checked={v.override}
        onCheckedChange={(override) => set({ override })}
      />
      {v.override && (
        <Card className="flex flex-col gap-4 bg-fill/40">
          <Field label={t("plans.charges.model")}>
            <Select
              options={chargeModelKeys.map((k) => ({ value: k, label: t(`plans.model.${k}`) }))}
              value={v.model}
              onValueChange={(model) => set({ model })}
            />
          </Field>
          <PropertiesEditor
            model={v.model}
            value={v.properties}
            onChange={(properties) => set({ properties })}
            unit={currency}
            errors={errors}
            show={tried}
          />
          <Field label={t("plans.charges.minAmount")} optional error={tried ? minError : undefined}>
            <Input
              mono
              inputMode="decimal"
              prefix={currency}
              value={v.minAmount}
              onChange={(e) => set({ minAmount: e.target.value })}
            />
          </Field>
        </Card>
      )}
      <div className="flex justify-end gap-2">
        <Button variant="ghost" onClick={onDone}>
          {t("common.cancel")}
        </Button>
        <Button variant="primary" onClick={submit} loading={createPhase.isPending || updatePhase.isPending}>
          {t("common.save")}
        </Button>
      </div>
    </div>
  );
}
