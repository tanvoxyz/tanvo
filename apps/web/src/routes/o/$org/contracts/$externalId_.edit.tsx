import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { ContractService } from "@tanvo/proto/tanvo/subscription/v1/contract_pb";
import { SubscriptionStatus } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Button } from "@tanvo/ui/button";
import { Callout } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useEffect, useRef, useState } from "react";
import { FormPage, FormSection } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { CustomerName } from "../invoices/-lib.tsx";
import { usePlan } from "../subscriptions/-form.tsx";
import {
  type ContractFormMode,
  ContractInvoicingFields,
  type ContractValues,
  contractErrors,
  contractOf,
  contractPaths,
  contractValues,
  ScheduleFields,
} from "./-form.tsx";
import { contractName } from "./-lib.tsx";

export const Route = createFileRoute("/o/$org/contracts/$externalId_/edit")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, ContractService.method.getContract, { externalId: params.externalId }),
  component: EditContract,
});

function EditContract() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { externalId } = Route.useParams();
  const c = useSuspenseQuery(ContractService.method.getContract, { externalId }).data.contract!;
  const plan = usePlan(c.planId || undefined);
  const mode: ContractFormMode = c.status === SubscriptionStatus.PENDING ? "pending" : "active";
  const initial = useRef<ContractValues>(contractValues(c, undefined));
  const [v, setV] = useState<ContractValues>(initial.current);
  const [tried, setTried] = useState(false);
  // The plan loads after the form; it becomes part of the initial values.
  useEffect(() => {
    if (!plan || initial.current.plan) return;
    initial.current = { ...initial.current, plan };
    setV((x) => (x.plan ? x : { ...x, plan }));
  }, [plan]);
  const update = useMutation(ContractService.method.updateContract);
  const patch = (p: Partial<ContractValues>) => setV((x) => ({ ...x, ...p }));
  const errors = contractErrors(v, mode, t("common.required"), t("contracts.endBeforeStart"));
  const paths = contractPaths(initial.current, v, mode);
  const planChanged = paths.includes("plan_code");
  const params = { org: org.id, externalId };
  const back = () => navigate({ to: "/o/$org/contracts/$externalId", params });
  const live = c.status === SubscriptionStatus.PENDING || c.status === SubscriptionStatus.ACTIVE;

  const submit = async () => {
    setTried(true);
    if (Object.values(errors).some(Boolean)) return;
    if (paths.length === 0) return back();
    await update.mutateAsync({
      contract: { ...contractOf(v), externalId },
      updateMask: { paths },
    });
    await queryClient.invalidateQueries();
    toast(t("common.saved"), { type: "success" });
    await back();
  };
  const shown = (e: string | undefined) => (tried ? e : undefined);

  return (
    <FormPage
      title={t("contracts.editTitle", { name: contractName(c) })}
      description={<CustomerName id={c.customerId} />}
      breadcrumbs={
        <Breadcrumbs
          items={[
            <Link key="list" to="/o/$org/contracts" params={{ org: org.id }}>
              {t("contracts.title")}
            </Link>,
            <Link key="c" to="/o/$org/contracts/$externalId" params={params}>
              {contractName(c)}
            </Link>,
            t("common.edit"),
          ]}
        />
      }
      onSubmit={submit}
      actions={
        <>
          <Button variant="ghost" onClick={back}>
            {t("common.cancel")}
          </Button>
          <Button type="submit" variant="primary" loading={update.isPending} disabled={!live}>
            {t("common.save")}
          </Button>
        </>
      }
    >
      {!live && <Callout tone="warning">{t("contracts.notEditable")}</Callout>}
      <FormSection title={t("contracts.contract")}>
        <Field label={t("contracts.externalId")}>
          <span className="font-mono text-body text-fg">{c.externalId}</span>
        </Field>
        <Field label={t("common.name")} optional>
          <Input value={v.name} maxLength={255} onChange={(e) => patch({ name: e.target.value })} />
        </Field>
      </FormSection>
      <ScheduleFields
        value={v}
        onChange={patch}
        mode={mode}
        planChanged={planChanged}
        errors={{ startedAt: shown(errors.startedAt), endedAt: shown(errors.endedAt) }}
      />
      <ContractInvoicingFields value={v} onChange={patch} customerId={c.customerId} />
    </FormPage>
  );
}
