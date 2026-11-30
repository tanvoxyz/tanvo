import { useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import { OrderType, QuoteService, QuoteVersionStatus } from "@tanvo/proto/tanvo/quote/v1/quote_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card, Section } from "@tanvo/ui/card";
import { useT } from "@tanvo/ui/i18n";
import { Menu } from "@tanvo/ui/menu";
import { DateTime } from "@tanvo/ui/money";
import { Breadcrumbs, DescriptionList, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { ButtonLink } from "~/components/link.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { CustomerName } from "../invoices/-lib.tsx";
import { ItemsView } from "./-billing.tsx";
import { Markdown } from "./-content.tsx";
import { useVersionActions } from "./-dialogs.tsx";
import { itemsOf } from "./-items.ts";
import { orderTypeKey, SubscriptionRef, useVersionPdf, VersionStatusBadge, versionVoidReasonKey } from "./-lib.tsx";

export const Route = createFileRoute("/o/$org/quotes/$quoteId_/versions/$versionId")({
  loader: ({ context, params }) =>
    Promise.all([
      ensure(context.queryClient, params.org, QuoteService.method.getQuote, { quoteId: params.quoteId }),
      ensure(context.queryClient, params.org, QuoteService.method.getQuoteVersion, {
        quoteId: params.quoteId,
        versionId: params.versionId,
      }),
    ]),
  component: VersionPreview,
});

function VersionPreview() {
  const t = useT();
  const org = useOrg();
  const { quoteId, versionId } = Route.useParams();
  const quote = useSuspenseQuery(QuoteService.method.getQuote, { quoteId }).data.quote!;
  const version = useSuspenseQuery(QuoteService.method.getQuoteVersion, { quoteId, versionId }).data.version!;
  const latest = quote.currentVersion?.id === version.id;
  const actions = useVersionActions(quote, version, { latest, withEdit: false });
  const pdf = useVersionPdf(quoteId, versionId);
  const draft = version.status === QuoteVersionStatus.DRAFT;
  const params = { org: org.id, quoteId };
  const currency = version.currency;
  return (
    <Main>
      <PageHeader
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/quotes" params={{ org: org.id }}>
                {t("quotes.title")}
              </Link>,
              <Link key="quote" to="/o/$org/quotes/$quoteId" params={params}>
                {quote.number}
              </Link>,
              `v${version.version}`,
            ]}
          />
        }
        title={t("quotes.versionTitle", { number: quote.number, version: version.version })}
        badges={
          <>
            <VersionStatusBadge status={version.status} />
            {!latest && <Badge>{t("quotes.olderVersion")}</Badge>}
          </>
        }
        description={<CustomerName id={quote.customerId} />}
        actions={
          <>
            <Button icon="download" loading={pdf.pending} onClick={pdf.run}>
              {t("quotes.downloadPdf")}
            </Button>
            {draft && org.can("quotes:update") && (
              <ButtonLink
                to="/o/$org/quotes/$quoteId/versions/$versionId/edit"
                params={{ ...params, versionId }}
                icon="edit"
              >
                {t("common.edit")}
              </ButtonLink>
            )}
            {draft && org.can("quotes:approve") && (
              <Button variant="primary" icon="check" onClick={actions.approve}>
                {t("quotes.approve")}
              </Button>
            )}
            {actions.items.length > 0 && (
              <Menu trigger={<Button icon="more" aria-label={t("common.more")} />} items={actions.items} />
            )}
          </>
        }
      />
      <div className="grid gap-6 px-6 pb-10 lg:grid-cols-[1fr_20rem]">
        <div className="flex min-w-0 flex-col gap-6">
          <Card padded={false} className="p-6 sm:p-8">
            <Markdown text={version.content} variables={version.mentionVariables} images={quote.images} />
          </Card>
          <Section title={t("quotes.billingItems")}>
            <ItemsView orderType={quote.orderType} items={itemsOf(version.billingItems)} currency={currency} />
          </Section>
        </div>
        <aside className="flex flex-col gap-4">
          <Card>
            <DescriptionList
              columns={1}
              items={[
                { label: t("quotes.number"), value: <span className="font-mono">{quote.number}</span> },
                {
                  label: t("quotes.customer"),
                  value: (
                    <Link
                      to="/o/$org/customers/$customerId"
                      params={{ org: org.id, customerId: quote.customerId }}
                      className="hover:underline"
                    >
                      <CustomerName id={quote.customerId} />
                    </Link>
                  ),
                },
                { label: t("quotes.orderType"), value: t(orderTypeKey(quote.orderType)) },
                quote.orderType === OrderType.SUBSCRIPTION_AMENDMENT && {
                  label: t("quotes.subscription"),
                  value: <SubscriptionRef id={quote.subscriptionId} />,
                },
                { label: t("common.currency"), value: currency || "—" },
                {
                  label: t("quotes.billingEntity"),
                  value: version.billingEntityCode || t("quotes.customerDefault"),
                },
                !!version.voidReason && {
                  label: t("quotes.voidReason"),
                  value: t(versionVoidReasonKey(version.voidReason)),
                },
                version.approvedAt && {
                  label: t("quotes.approvedAt"),
                  value: <DateTime value={dateOf(version.approvedAt)} time />,
                },
                version.voidedAt && {
                  label: t("quotes.voidedAt"),
                  value: <DateTime value={dateOf(version.voidedAt)} time />,
                },
                { label: t("common.updatedAt"), value: <DateTime value={dateOf(version.updatedAt)} time /> },
              ]}
            />
          </Card>
        </aside>
      </div>
      {actions.dialogs}
    </Main>
  );
}
