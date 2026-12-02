import { useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link, Outlet, useNavigate } from "@tanstack/react-router";
import { InvoiceService, InvoiceType } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { CopyValue } from "@tanvo/ui/copy";
import { useT } from "@tanvo/ui/i18n";
import { Menu } from "@tanvo/ui/menu";
import { Breadcrumbs, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { ButtonLink } from "~/components/link.tsx";
import { LinkTabs } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { invoiceState, useInvoiceActions } from "../-actions.tsx";
import { CustomerName, InvoiceStatusBadge, invoiceNumber, invoiceTypeKey, useInvoiceDownload } from "../-lib.tsx";

export const Route = createFileRoute("/o/$org/invoices/$invoiceId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, InvoiceService.method.getInvoice, { invoiceId: params.invoiceId }),
  component: InvoiceLayout,
});

function InvoiceLayout() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const { invoiceId } = Route.useParams();
  const { data } = useSuspenseQuery(InvoiceService.method.getInvoice, { invoiceId });
  const inv = data.invoice!;
  const download = useInvoiceDownload();
  const params = { org: org.id, invoiceId };
  const { draft, finalized, unpaid } = invoiceState(inv);
  const can = (p: string) => org.can(p);
  const actions = useInvoiceActions(inv, {
    onDeleted: () => navigate({ to: "/o/$org/invoices", params: { org: org.id } }),
  });

  const number = invoiceNumber(inv);
  return (
    <Main>
      <PageHeader
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/invoices" params={{ org: org.id }}>
                {t("invoices.title")}
              </Link>,
              number,
            ]}
          />
        }
        title={<span className="font-mono">{inv.number || t("invoices.draftTitle")}</span>}
        badges={
          <>
            <InvoiceStatusBadge invoice={inv} />
            <Badge>{t(invoiceTypeKey(inv.invoiceType))}</Badge>
            {inv.selfBilled && <Badge tone="violet">{t("invoices.selfBilled")}</Badge>}
          </>
        }
        description={
          <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <Link
              to="/o/$org/customers/$customerId"
              params={{ org: org.id, customerId: inv.customerId }}
              className="text-accent-fg hover:underline"
            >
              <CustomerName id={inv.customerId} />
            </Link>
            <CopyValue value={invoiceId} />
          </span>
        }
        actions={
          <>
            {draft && can("invoices:update") && (
              <Button variant="primary" icon="check" loading={actions.finalizing} onClick={actions.finalize}>
                {t("invoices.finalize")}
              </Button>
            )}
            {unpaid && can("payments:create") && (
              <ButtonLink to="/o/$org/payments/new" params={{ org: org.id }} search={{ invoiceId }} icon="payments">
                {t("invoices.recordPayment")}
              </ButtonLink>
            )}
            {finalized && can("credit_notes:create") && inv.invoiceType !== InvoiceType.CREDIT && (
              <ButtonLink
                to="/o/$org/credit-notes/new"
                params={{ org: org.id }}
                search={{ invoiceId }}
                icon="creditNotes"
              >
                {t("invoices.issueCreditNote")}
              </ButtonLink>
            )}
            {finalized && inv.fileAvailable && (
              <Button
                icon="download"
                loading={download.pending}
                aria-label={t("invoices.downloadPdf")}
                onClick={() => download.run(invoiceId)}
              />
            )}
            <Menu trigger={<Button icon="more" aria-label={t("common.more")} />} items={actions.items} />
          </>
        }
      />
      <LinkTabs
        tabs={[
          { to: "/o/$org/invoices/$invoiceId", params, label: t("common.overview"), exact: true },
          {
            to: "/o/$org/invoices/$invoiceId/payments",
            params,
            label: t("invoices.tabPayments"),
            hidden: draft || !can("payments:read"),
          },
          {
            to: "/o/$org/invoices/$invoiceId/credit-notes",
            params,
            label: t("invoices.tabCreditNotes"),
            hidden: draft || !can("credit_notes:read"),
          },
          {
            to: "/o/$org/invoices/$invoiceId/activity",
            params,
            label: t("invoices.tabActivity"),
            hidden: !can("audit_logs:read"),
          },
        ]}
      />
      <Outlet />
      {actions.dialogs}
    </Main>
  );
}
