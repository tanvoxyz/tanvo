import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { CustomerService } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useMemo } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import {
  CustomerFields,
  changedFields,
  customerFieldName,
  customerOf,
  customerValues,
  useCustomerForm,
} from "./-form.tsx";
import { customerName } from "./-lib.ts";

export const Route = createFileRoute("/o/$org/customers/$customerId_/edit")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, CustomerService.method.getCustomer, { customerId: params.customerId }),
  component: EditCustomer,
});

function EditCustomer() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { customerId } = Route.useParams();
  const { data } = useSuspenseQuery(CustomerService.method.getCustomer, { customerId });
  const c = data.customer!;
  const initial = useMemo(() => customerValues(c), [c]);
  const server = useServerErrors(customerFieldName);
  const update = useMutation(CustomerService.method.updateCustomer, { meta: { silent: true } });
  const params = { org: org.id, customerId };
  const back = () => navigate({ to: "/o/$org/customers/$customerId", params });
  const form = useCustomerForm(initial, async (values) => {
    const paths = changedFields(initial, values);
    if (paths.length === 0) return void back();
    try {
      await update.mutateAsync({ customer: customerOf(values, c.id), updateMask: { paths } });
      await queryClient.invalidateQueries();
      toast(t("customers.updated"), { type: "success" });
      await back();
    } catch (err) {
      server.capture(err);
    }
  });
  const name = customerName(c);
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={t("customers.edit")}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/customers" params={{ org: org.id }}>
                {t("customers.title")}
              </Link>,
              <Link key="customer" to="/o/$org/customers/$customerId" params={params}>
                {name}
              </Link>,
              t("common.edit"),
            ]}
          />
        }
        onSubmit={() => form.handleSubmit()}
        actions={
          <>
            <Button variant="ghost" onClick={back}>
              {t("common.cancel")}
            </Button>
            <form.AppForm>
              <form.SubmitButton>{t("common.save")}</form.SubmitButton>
            </form.AppForm>
          </>
        }
      >
        <CustomerFields form={form} editing currencyLocked={false} />
      </FormPage>
    </ServerErrors>
  );
}
