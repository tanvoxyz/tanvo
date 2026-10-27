import { useMutation } from "@connectrpc/connect-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { CustomerService } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { CustomerFields, customerFieldName, customerOf, customerValues, useCustomerForm } from "./-form.tsx";

export const Route = createFileRoute("/o/$org/customers/new")({
  component: NewCustomer,
});

function NewCustomer() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const server = useServerErrors(customerFieldName);
  const createCustomer = useMutation(CustomerService.method.createCustomer, { meta: { silent: true } });
  const [initial] = useState(customerValues);
  const form = useCustomerForm(initial, async (values) => {
    try {
      const res = await createCustomer.mutateAsync({ customer: customerOf(values) });
      toast(t("customers.created"), { type: "success" });
      await navigate({
        to: "/o/$org/customers/$customerId",
        params: { org: org.id, customerId: res.customer?.id ?? "" },
      });
    } catch (err) {
      server.capture(err);
    }
  });
  const back = () => navigate({ to: "/o/$org/customers", params: { org: org.id } });
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={t("customers.new")}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/customers" params={{ org: org.id }}>
                {t("customers.title")}
              </Link>,
              t("customers.new"),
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
              <form.SubmitButton>{t("common.create")}</form.SubmitButton>
            </form.AppForm>
          </>
        }
      >
        <CustomerFields form={form} editing={false} currencyLocked={false} />
      </FormPage>
    </ServerErrors>
  );
}
