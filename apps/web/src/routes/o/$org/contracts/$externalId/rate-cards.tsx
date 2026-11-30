import { create } from "@bufbuild/protobuf";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import { RateCardService, type RatePhase, RatePhaseSchema } from "@tanvo/proto/tanvo/catalog/v1/rate_card_pb";
import type { Contract, ContractRateCard } from "@tanvo/proto/tanvo/subscription/v1/contract_pb";
import { ContractService } from "@tanvo/proto/tanvo/subscription/v1/contract_pb";
import { SubscriptionStatus } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card } from "@tanvo/ui/card";
import { Switch } from "@tanvo/ui/checkbox";
import { Combobox } from "@tanvo/ui/combobox";
import { Confirm, Sheet } from "@tanvo/ui/dialog";
import { Callout, EmptyState } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Menu, type MenuEntry } from "@tanvo/ui/menu";
import { DateTime } from "@tanvo/ui/money";
import { Select } from "@tanvo/ui/select";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { FieldRow } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { dateOf, dayOf, protoDay } from "~/lib/proto.ts";
import { errorMessage } from "~/lib/query.ts";
import { DECIMAL, INTEGER, str } from "../../plans/-kit.tsx";
import {
  type ChargeModelKey,
  chargeModelEnum,
  chargeModelKey,
  chargeModelKeys,
  type PropertiesValues,
  propertiesErrors,
  propertiesOf,
  propertiesValues,
} from "../../plans/-lib.ts";
import { PropertiesEditor, usePropertiesMessages } from "../../plans/-properties.tsx";
import { usePriceSummary } from "../../plans/-summary.tsx";
import { alreadyPriced, NothingToApply } from "../../products/-rate-card-list.tsx";
import { useContract } from "../-lib.tsx";

export const Route = createFileRoute("/o/$org/contracts/$externalId/rate-cards")({
  component: ContractRateCards,
});

// The rate cards applied to the contract, each with its phases; they
// change only while the contract is pending.
function ContractRateCards() {
  const t = useT();
  const org = useOrg();
  const c = useContract();
  const cards = useQuery(RateCardService.method.listRateCards, { pageSize: 1000 });
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<ContractRateCard | null>(null);
  const [phases, setPhases] = useState<ContractRateCard | null>(null);
  const [removing, setRemoving] = useState<ContractRateCard | null>(null);
  const queryClient = useQueryClient();
  const del = useMutation(ContractService.method.deleteContractRateCard);
  const pending = c.status === SubscriptionStatus.PENDING;
  const canEdit = pending && org.can("contracts:update");
  const cardOf = (code: string) => cards.data?.rateCards.find((r) => r.code === code);
  const open = phases && c.rateCards.find((a) => a.id === phases.id);

  return (
    <div className="flex flex-col gap-4 px-6 py-6">
      <div className="flex items-start justify-between gap-4">
        <p className="max-w-2xl text-callout text-fg-muted">
          {pending ? t("contracts.rateCardsHint") : t("contracts.rateCardsLocked")}
        </p>
        {canEdit && (
          <Button icon="add" onClick={() => setAdding(true)}>
            {t("contracts.applyRateCard")}
          </Button>
        )}
      </div>
      {c.rateCards.length === 0 ? (
        <EmptyState
          compact
          icon="rateCards"
          title={t("contracts.rateCardsEmptyTitle")}
          description={t("contracts.rateCardsEmptyHint")}
        />
      ) : (
        <Card padded={false}>
          <ul className="divide-y divide-divider">
            {c.rateCards.map((a) => {
              const card = cardOf(a.rateCardCode);
              const items: MenuEntry[] = [
                { label: t("contracts.phases"), icon: "list", onClick: () => setPhases(a) },
                ...(canEdit
                  ? ([
                      { label: t("contracts.editRateCard"), icon: "edit", onClick: () => setEditing(a) },
                      "separator",
                      { label: t("common.remove"), icon: "delete", danger: true, onClick: () => setRemoving(a) },
                    ] as MenuEntry[])
                  : []),
              ];
              return (
                <li key={a.id} className="flex flex-wrap items-center gap-4 px-4 py-3">
                  <div className="flex min-w-0 flex-1 flex-col">
                    {card ? (
                      <Link
                        to="/o/$org/products/rate-cards/$rateCardId"
                        params={{ org: org.id, rateCardId: card.id }}
                        className="truncate font-medium text-fg hover:underline"
                      >
                        {card.name}
                      </Link>
                    ) : (
                      <span className="truncate font-medium text-fg">{a.rateCardCode}</span>
                    )}
                    <span className="truncate text-caption text-fg-muted">
                      <span className="font-mono">{a.rateCardCode}</span>
                      {card?.currency && ` · ${card.currency}`}
                      {" · "}
                      {t("contracts.effectiveOn")} <DateTime value={dayOf(a.effectiveDate)} />
                      {a.nextBillingAt && (
                        <>
                          {" · "}
                          {t("contracts.nextBilling")} <DateTime value={dateOf(a.nextBillingAt)} />
                        </>
                      )}
                    </span>
                  </div>
                  {a.units && <Badge>{t("contracts.unitsValue", { units: a.units })}</Badge>}
                  <Badge tone="info">{t("contracts.phasesCount", { count: a.ratePhasesCount })}</Badge>
                  <Menu
                    trigger={<Button variant="ghost" size="sm" icon="more" aria-label={t("common.more")} />}
                    items={items}
                  />
                </li>
              );
            })}
          </ul>
        </Card>
      )}
      {adding && <ApplySheet contract={c} onClose={() => setAdding(false)} />}
      {editing && <EditSheet contract={c} applied={editing} onClose={() => setEditing(null)} />}
      {open && (
        <PhasesSheet
          contract={c}
          applied={open}
          currency={cardOf(open.rateCardCode)?.currency ?? c.currency}
          canEdit={canEdit}
          onClose={() => setPhases(null)}
        />
      )}
      <Confirm
        open={!!removing}
        onOpenChange={(o) => !o && setRemoving(null)}
        danger
        title={t("contracts.removeRateCardTitle", { code: removing?.rateCardCode ?? "" })}
        description={t("contracts.removeRateCardHint")}
        confirmLabel={t("common.remove")}
        onConfirm={async () => {
          if (!removing) return;
          await del.mutateAsync({ externalId: c.externalId, rateCardCode: removing.rateCardCode });
          await queryClient.invalidateQueries();
          toast(t("contracts.rateCardRemoved"), { type: "success" });
        }}
      />
    </div>
  );
}

function ApplySheet({ contract, onClose }: { contract: Contract; onClose: () => void }) {
  const t = useT();
  const org = useOrg();
  // The rate cards in the contract's currency whose product and filter the
  // contract does not price yet.
  const cards = useQuery(RateCardService.method.listRateCards, {
    pageSize: 1000,
    filter: [
      `exclude_priced_on_contract_id = "${contract.id}"`,
      contract.currency && `currency = "${contract.currency}"`,
    ]
      .filter(Boolean)
      .join(" AND "),
  });
  const [priced, setPriced] = useState(false);
  const queryClient = useQueryClient();
  const [code, setCode] = useState("");
  const [units, setUnits] = useState("");
  const [anchor, setAnchor] = useState("");
  const [tried, setTried] = useState(false);
  const apply = useMutation(ContractService.method.createContractRateCard, { meta: { silent: true } });
  const unitsInvalid = !!units.trim() && !DECIMAL.test(units.trim());
  const items = (cards.data?.rateCards ?? []).map((r) => ({
    value: r.code,
    label: r.name,
    hint: `${r.code} · ${r.currency}`,
  }));
  const submit = async () => {
    setTried(true);
    if (!code || unitsInvalid) return;
    try {
      await apply.mutateAsync({
        externalId: contract.externalId,
        rateCard: { rateCardCode: code, units: str(units), billingAnchorDate: protoDay(anchor || undefined) },
      });
    } catch (err) {
      if (alreadyPriced(err)) setPriced(true);
      else toast(errorMessage(err), { type: "error" });
      return;
    }
    await queryClient.invalidateQueries();
    toast(t("contracts.rateCardApplied"), { type: "success" });
    onClose();
  };
  return (
    <Sheet
      open
      onOpenChange={(o) => !o && onClose()}
      title={t("contracts.applyRateCard")}
      description={t("contracts.applyRateCardHint")}
      footer={
        <Button variant="primary" onClick={submit} loading={apply.isPending}>
          {t("contracts.applyRateCard")}
        </Button>
      }
    >
      <div className="flex flex-col gap-4">
        <Field
          label={t("contracts.rateCard")}
          error={priced ? t("plans.rateCards.alreadyPriced") : tried && !code ? t("common.required") : undefined}
        >
          <Combobox
            aria-label={t("contracts.rateCard")}
            items={items}
            value={items.find((i) => i.value === code) ?? null}
            onValueChange={(i) => {
              setCode(i?.value ?? "");
              setPriced(false);
            }}
            placeholder={t("common.select")}
          />
        </Field>
        {cards.isSuccess && items.length === 0 && <NothingToApply org={org.id} />}
        <Field
          label={t("contracts.units")}
          description={t("contracts.unitsHint")}
          optional
          error={tried && unitsInvalid ? t("plans.props.invalidNumber") : undefined}
        >
          <Input mono inputMode="decimal" value={units} onChange={(e) => setUnits(e.target.value)} />
        </Field>
        <Field label={t("contracts.anchorDate")} description={t("contracts.cardAnchorHint")} optional>
          <Input type="date" value={anchor} onChange={(e) => setAnchor(e.target.value)} />
        </Field>
      </div>
    </Sheet>
  );
}

function EditSheet({
  contract,
  applied,
  onClose,
}: {
  contract: Contract;
  applied: ContractRateCard;
  onClose: () => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const [units, setUnits] = useState(applied.units);
  const [anchor, setAnchor] = useState(dayOf(applied.billingAnchorDate) ?? "");
  const update = useMutation(ContractService.method.updateContractRateCard);
  const invalid = !!units.trim() && !DECIMAL.test(units.trim());
  return (
    <Sheet
      open
      onOpenChange={(o) => !o && onClose()}
      title={t("contracts.editRateCard")}
      description={applied.rateCardCode}
      footer={
        <Button
          variant="primary"
          loading={update.isPending}
          onClick={async () => {
            if (invalid) return;
            try {
              await update.mutateAsync({
                externalId: contract.externalId,
                rateCard: {
                  rateCardCode: applied.rateCardCode,
                  units: str(units),
                  billingAnchorDate: protoDay(anchor || undefined),
                },
                updateMask: { paths: ["units", "billing_anchor_date"] },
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
      <div className="flex flex-col gap-4">
        <Field
          label={t("contracts.units")}
          description={t("contracts.unitsHint")}
          optional
          error={invalid ? t("plans.props.invalidNumber") : undefined}
        >
          <Input mono inputMode="decimal" value={units} onChange={(e) => setUnits(e.target.value)} />
        </Field>
        <Field label={t("contracts.anchorDate")} description={t("contracts.cardAnchorHint")} optional>
          <Input type="date" value={anchor} onChange={(e) => setAnchor(e.target.value)} />
        </Field>
      </div>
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
  contract,
  applied,
  currency,
  canEdit,
  onClose,
}: {
  contract: Contract;
  applied: ContractRateCard;
  currency: string;
  canEdit: boolean;
  onClose: () => void;
}) {
  const t = useT();
  const summary = usePriceSummary();
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState<RatePhase | "new" | null>(null);
  const [failed, setFailed] = useState(false);
  const del = useMutation(ContractService.method.deleteContractRatePhase);
  return (
    <Sheet
      open
      onOpenChange={(o) => !o && onClose()}
      title={t("contracts.phases")}
      description={applied.rateCardCode}
      width="lg"
    >
      {editing ? (
        <PhaseForm
          contract={contract}
          applied={applied}
          phase={editing === "new" ? undefined : editing}
          currency={currency}
          onDone={() => setEditing(null)}
        />
      ) : (
        <div className="flex flex-col gap-3">
          <p className="text-callout text-fg-muted">{t("contracts.phasesHint")}</p>
          {failed && <Callout tone="danger">{t("contracts.phaseDeleteFailed")}</Callout>}
          {applied.ratePhases.map((p) => (
            <Card key={p.id} className="flex items-center gap-3">
              <span className="flex size-7 shrink-0 items-center justify-center rounded-full bg-fill font-mono text-caption text-fg-muted">
                {p.position}
              </span>
              <div className="flex min-w-0 flex-1 flex-col">
                <span className="truncate font-medium text-fg">{p.name || p.code}</span>
                <span className="text-caption text-fg-muted">
                  {p.billingIntervalCycleCount
                    ? t("contracts.cycles", { count: p.billingIntervalCycleCount })
                    : t("contracts.openEndedPhase")}
                  {" · "}
                  {p.rateOverride ? summary(p.rateOverride.properties, currency) : t("contracts.cardPrices")}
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
                    disabled={applied.ratePhases.length <= 1}
                    onClick={async () => {
                      setFailed(false);
                      try {
                        await del.mutateAsync({
                          externalId: contract.externalId,
                          rateCardCode: applied.rateCardCode,
                          ratePhaseId: p.id,
                        });
                      } catch {
                        setFailed(true);
                        return;
                      }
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
                {t("contracts.addPhase")}
              </Button>
            </div>
          )}
        </div>
      )}
    </Sheet>
  );
}

function PhaseForm({
  contract,
  applied,
  phase,
  currency,
  onDone,
}: {
  contract: Contract;
  applied: ContractRateCard;
  phase?: RatePhase;
  currency: string;
  onDone: () => void;
}) {
  const t = useT();
  const messages = usePropertiesMessages();
  const queryClient = useQueryClient();
  const [v, setV] = useState(() => phaseValues(phase));
  const [tried, setTried] = useState(false);
  const createPhase = useMutation(ContractService.method.createContractRatePhase);
  const updatePhase = useMutation(ContractService.method.updateContractRatePhase);
  const errors = v.override ? propertiesErrors(v.model, v.properties, messages) : {};
  const codeError = !v.code.trim() ? t("common.required") : undefined;
  const cyclesError =
    v.cycles.trim() && (!INTEGER.test(v.cycles.trim()) || Number(v.cycles) < 1)
      ? t("plans.props.invalidNumber")
      : undefined;
  const minError = v.minAmount.trim() && !DECIMAL.test(v.minAmount.trim()) ? t("plans.props.invalidNumber") : undefined;
  const set = (patch: Partial<PhaseValues>) => setV((x) => ({ ...x, ...patch }));
  const submit = async () => {
    setTried(true);
    if (codeError || cyclesError || minError || Object.keys(errors).length) return;
    const kept = phase?.rateOverride;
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
            // Kept from the phase: the form does not edit them.
            billingInterval: kept?.billingInterval,
            pricingUnitConversionRate: str(kept?.pricingUnitConversionRate ?? ""),
          }
        : undefined,
    });
    const key = { externalId: contract.externalId, rateCardCode: applied.rateCardCode };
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
        label={t("contracts.cycleCount")}
        description={t("contracts.cycleCountHint")}
        optional
        error={tried ? cyclesError : undefined}
      >
        <Input mono inputMode="numeric" value={v.cycles} onChange={(e) => set({ cycles: e.target.value })} />
      </Field>
      <Switch
        label={t("contracts.overridePrices")}
        description={t("contracts.overridePricesHint")}
        checked={v.override}
        onCheckedChange={(override) => set({ override })}
      />
      {v.override && (
        <Card className="flex flex-col gap-4 bg-fill/40">
          <Field label={t("plans.charges.model")}>
            <Select
              aria-label={t("plans.charges.model")}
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
