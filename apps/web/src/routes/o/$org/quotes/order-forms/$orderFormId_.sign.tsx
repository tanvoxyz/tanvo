import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { ExecutionMode, OrderFormService, OrderFormStatus } from "@tanvo/proto/tanvo/quote/v1/quote_pb";
import { Button } from "@tanvo/ui/button";
import { RadioGroup } from "@tanvo/ui/checkbox";
import { Callout } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useRef, useState } from "react";
import { FormPage, FormSection } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf, enumValues } from "~/lib/proto.ts";
import { CustomerName } from "../../invoices/-lib.tsx";
import { executionModeKey } from "../-lib.tsx";

export const Route = createFileRoute("/o/$org/quotes/order-forms/$orderFormId_/sign")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, OrderFormService.method.getOrderForm, {
      orderFormId: params.orderFormId,
    }),
  component: SignOrderForm,
});

const PDF_MAX = 24 * 1024 * 1024;

function SignOrderForm() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { orderFormId } = Route.useParams();
  const form = useSuspenseQuery(OrderFormService.method.getOrderForm, { orderFormId }).data.orderForm!;
  const [mode, setMode] = useState(ExecutionMode.EXECUTE);
  const [executeAt, setExecuteAt] = useState("");
  const [file, setFile] = useState<File>();
  const [tried, setTried] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const sign = useMutation(OrderFormService.method.signOrderForm);
  const when = executeAt ? new Date(executeAt) : undefined;
  const expires = dateOf(form.expiresAt);
  const errors = {
    executeAt:
      when && when.getTime() <= Date.now()
        ? t("quotes.executeAtPast")
        : when && expires && when > expires
          ? t("quotes.executeAtAfterExpiry")
          : undefined,
    file:
      file && file.type !== "application/pdf"
        ? t("quotes.signedDocumentType")
        : file && file.size > PDF_MAX
          ? t("quotes.signedDocumentTooLarge")
          : undefined,
  };
  const back = () => navigate({ to: "/o/$org/quotes/order-forms/$orderFormId", params: { org: org.id, orderFormId } });
  const submit = async () => {
    setTried(true);
    if (Object.values(errors).some(Boolean)) return;
    const signedDocument = file
      ? await new Promise<string>((resolve, reject) => {
          const r = new FileReader();
          r.onload = () => resolve(String(r.result));
          r.onerror = () => reject(r.error);
          r.readAsDataURL(file);
        })
      : undefined;
    const res = await sign.mutateAsync({
      orderFormId,
      signedDocument,
      executionMode: mode,
      executeAt: when ? timestampFromDate(when) : undefined,
    });
    await queryClient.invalidateQueries();
    toast(t("quotes.signed"), { type: "success" });
    const order = res.order;
    if (order && org.can("orders:read"))
      await navigate({ to: "/o/$org/quotes/orders/$orderId", params: { org: org.id, orderId: order.id } });
    else await back();
  };

  return (
    <FormPage
      title={t("quotes.signTitle", { number: form.number })}
      description={<CustomerName id={form.customerId} />}
      breadcrumbs={
        <Breadcrumbs
          items={[
            <Link key="list" to="/o/$org/quotes/order-forms" params={{ org: org.id }}>
              {t("quotes.tabOrderForms")}
            </Link>,
            <Link key="form" to="/o/$org/quotes/order-forms/$orderFormId" params={{ org: org.id, orderFormId }}>
              {form.number}
            </Link>,
            t("quotes.markSigned"),
          ]}
        />
      }
      onSubmit={submit}
      actions={
        <>
          <Button variant="ghost" onClick={back}>
            {t("common.cancel")}
          </Button>
          <Button
            type="submit"
            variant="primary"
            loading={sign.isPending}
            disabled={form.status !== OrderFormStatus.GENERATED}
          >
            {t("quotes.markSigned")}
          </Button>
        </>
      }
    >
      {form.status !== OrderFormStatus.GENERATED && <Callout tone="warning">{t("quotes.notSignable")}</Callout>}
      <FormSection title={t("quotes.execution")} description={t("quotes.executionHint")}>
        <RadioGroup
          cards
          aria-label={t("quotes.executionModeLabel")}
          value={String(mode)}
          onValueChange={(v) => setMode(Number(v) as ExecutionMode)}
          options={enumValues(ExecutionMode).map((m) => ({
            value: String(m),
            label: t(executionModeKey(m)),
            description: t(m === ExecutionMode.EXECUTE ? "quotes.executeHint" : "quotes.orderOnlyHint"),
          }))}
        />
        <Field
          label={t("quotes.executeAt")}
          optional
          description={t("quotes.executeAtHint")}
          error={tried ? errors.executeAt : undefined}
        >
          <Input type="datetime-local" value={executeAt} onChange={(e) => setExecuteAt(e.target.value)} />
        </Field>
      </FormSection>
      <FormSection title={t("quotes.signedDocument")} description={t("quotes.signedDocumentHint")}>
        <Field label={t("quotes.signedPdf")} optional error={tried ? errors.file : undefined}>
          <div className="flex flex-wrap items-center gap-3">
            <Button variant="secondary" icon="upload" onClick={() => input.current?.click()}>
              {file ? t("quotes.replaceFile") : t("quotes.chooseFile")}
            </Button>
            {file && (
              <>
                <span className="truncate text-callout text-fg">{file.name}</span>
                <Button
                  variant="ghost"
                  size="sm"
                  icon="close"
                  aria-label={t("common.remove")}
                  onClick={() => setFile(undefined)}
                />
              </>
            )}
            <input
              ref={input}
              type="file"
              accept="application/pdf"
              className="hidden"
              onChange={(e) => {
                setFile(e.target.files?.[0]);
                e.target.value = "";
              }}
            />
          </div>
        </Field>
      </FormSection>
    </FormPage>
  );
}
