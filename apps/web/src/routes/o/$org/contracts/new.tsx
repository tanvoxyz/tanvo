import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { type Customer, CustomerService } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { ContractService } from "@tanvo/proto/tanvo/subscription/v1/contract_pb";
import { Button } from "@tanvo/ui/button";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useEffect, useState } from "react";
import { FieldRow, FormPage, FormSection } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { customerName } from "../customers/-lib.ts";
import { CustomerPicker } from "../invoices/-pickers.tsx";
import {
  ContractInvoicingFields,
  type ContractValues,
  contractErrors,
  contractOf,
  newContractValues,
  ScheduleFields,
} from "./-form.tsx";

type NewContractSearch = { customerId?: string };

export const Route = createFileRoute("/o/$org/contracts/new")({
  validateSearch: (s: Record<string, unknown>): NewContractSearch => ({
    customerId: typeof s.customerId === "string" && s.customerId ? s.customerId : undefined,
  }),
  component: NewContract,
});

const newExternalId = () => `ctr_${crypto.randomUUID().replace(/-/g, "").slice(0, 16)}`;

function NewContract() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { customerId } = Route.useSearch();
  const preset = useQuery(
    CustomerService.method.getCustomer,
    { customerId: customerId ?? "" },
    { enabled: !!customerId },
  ).data?.customer;
  const [customer, setCustomer] = useState<Customer>();
  useEffect(() => {
    if (preset) setCustomer(preset);
  }, [preset]);
  const [externalId, setExternalId] = useState(newExternalId);
  const [v, setV] = useState<ContractValues>(newContractValues);
  const [tried, setTried] = useState(false);
  const create = useMutation(ContractService.method.createContract);
  const patch = (p: Partial<ContractValues>) => setV((x) => ({ ...x, ...p }));
  const errors = {
    customer: !customer ? t("common.required") : undefined,
    externalId: !externalId.trim() ? t("common.required") : undefined,
    ...contractErrors(v, "create", t("common.required"), t("contracts.endBeforeStart")),
  };

  const back = () =>
    customerId
      ? navigate({ to: "/o/$org/customers/$customerId/contracts", params: { org: org.id, customerId } })
      : navigate({ to: "/o/$org/contracts", params: { org: org.id } });
  const submit = async () => {
    setTried(true);
    if (Object.values(errors).some(Boolean) || !customer) return;
    const res = await create.mutateAsync({
      contract: { ...contractOf(v), externalId: externalId.trim(), externalCustomerId: customer.externalId },
    });
    await queryClient.invalidateQueries();
    toast(t("contracts.created"), { type: "success" });
    await navigate({
      to: "/o/$org/contracts/$externalId",
      params: { org: org.id, externalId: res.contract?.externalId ?? externalId.trim() },
    });
  };
  const shown = (e: string | undefined) => (tried ? e : undefined);

  return (
    <FormPage
      title={t("contracts.new")}
      description={t("contracts.newHint")}
      breadcrumbs={
        <Breadcrumbs
          items={[
            customer && customerId ? (
              <Link key="c" to="/o/$org/customers/$customerId" params={{ org: org.id, customerId }}>
                {customerName(customer)}
              </Link>
            ) : (
              <Link key="list" to="/o/$org/contracts" params={{ org: org.id }}>
                {t("contracts.title")}
              </Link>
            ),
            t("contracts.new"),
          ]}
        />
      }
      onSubmit={submit}
      actions={
        <>
          <Button variant="ghost" onClick={back}>
            {t("common.cancel")}
          </Button>
          <Button type="submit" variant="primary" loading={create.isPending}>
            {t("contracts.create")}
          </Button>
        </>
      }
    >
      <FormSection title={t("contracts.contract")} description={t("contracts.contractHint")}>
        <Field label={t("contracts.customer")} error={shown(errors.customer)}>
          <CustomerPicker value={customer} onChange={setCustomer} />
        </Field>
        <FieldRow>
          <Field
            label={t("contracts.externalId")}
            description={t("contracts.externalIdHint")}
            error={shown(errors.externalId)}
          >
            <Input mono value={externalId} maxLength={255} onChange={(e) => setExternalId(e.target.value)} />
          </Field>
          <Field label={t("common.name")} optional>
            <Input value={v.name} maxLength={255} onChange={(e) => patch({ name: e.target.value })} />
          </Field>
        </FieldRow>
      </FormSection>
      <ScheduleFields
        value={v}
        onChange={patch}
        mode="create"
        errors={{ startedAt: shown(errors.startedAt), endedAt: shown(errors.endedAt) }}
      />
      <ContractInvoicingFields value={v} onChange={patch} customerId={customer?.id} />
    </FormPage>
  );
}
