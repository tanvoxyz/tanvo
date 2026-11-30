// The sections of the portal's overview: the prepaid credits, the usage of
// the active subscriptions, the invoices with their totals, and the billing
// information.
import { useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import type { Address } from "@tanvo/proto/tanvo/common/v1/types_pb";
import { CustomerType } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import type { Invoice } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import {
  CustomerPortalService,
  type ListPortalInvoicesResponse,
  type PortalPlan,
  type PortalWallet,
} from "@tanvo/proto/tanvo/portal/v1/portal_pb";
import type { Subscription } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Button } from "@tanvo/ui/button";
import { Card, Section, Stat } from "@tanvo/ui/card";
import { Callout, EmptyState } from "@tanvo/ui/empty";
import { useFormat, useI18n, useT } from "@tanvo/ui/i18n";
import { DateTime, Money } from "@tanvo/ui/money";
import { DescriptionList } from "@tanvo/ui/page";
import { Skeleton } from "@tanvo/ui/skeleton";
import { Tooltip } from "@tanvo/ui/tooltip";
import { ButtonLink } from "~/components/link.tsx";
import { QueryError } from "~/components/page.tsx";
import { SearchField, useListSearch } from "~/components/search.tsx";
import { useList } from "~/lib/list.ts";
import { countryName } from "~/lib/options.ts";
import { dateOf, dayOf } from "~/lib/proto.ts";
import {
  add,
  cmp,
  invoiceTypeKey,
  PaymentBadge,
  PlanPrice,
  subscriptionName,
  useCredits,
  useInvoiceDownload,
  useInvoicePayment,
  usePortalToken,
} from "./-lib.tsx";

/** The inputs of the overview's queries, which its loader prefetches. */
export const overviewQueries = {
  wallets: { pageSize: 100 },
  subscriptions: { filter: 'status = "active"', pageSize: 100 },
} as const;

function SectionError({ error, retry }: { error: unknown; retry: () => void }) {
  return <QueryError error={error} retry={retry} className="mx-0" />;
}

// Prepaid credits.

/** The customer's active wallets; nothing without any. */
export function WalletsSection() {
  const t = useT();
  const q = useQuery(CustomerPortalService.method.listPortalWallets, overviewQueries.wallets);
  const wallets = q.data?.wallets ?? [];
  if (q.isSuccess && wallets.length === 0) return null;
  return (
    <Section title={t("portal.wallets")}>
      {q.isError ? (
        <SectionError error={q.error} retry={() => q.refetch()} />
      ) : q.isPending ? (
        <Skeleton className="h-36 w-full" />
      ) : (
        wallets.map((w) => <WalletCard key={w.id} wallet={w} />)
      )}
    </Section>
  );
}

function WalletCard({ wallet: w }: { wallet: PortalWallet }) {
  const t = useT();
  const f = useFormat();
  const credits = useCredits();
  const token = usePortalToken();
  const expires = dateOf(w.expiresAt);
  const synced = dateOf(w.lastBalanceSyncAt);
  return (
    <Card className="flex flex-col gap-5">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="flex min-w-0 flex-col gap-1">
          <span className="text-callout text-fg-muted">
            {w.name ? `${w.name} · ${t("portal.balance")}` : t("portal.balance")}
          </span>
          <span className="text-title-1 text-fg tabular">{credits(w.creditsBalance)}</span>
          <span className="text-callout text-fg-muted">
            <Money amount={w.balanceAmount?.amount} currency={w.currency} />
            {" · "}
            {t("portal.rate", { amount: f.money(w.rateAmount || "0", w.currency) })}
          </span>
        </div>
        <ButtonLink
          to="/customer-portal/$token/wallets/$walletId"
          params={{ token, walletId: w.id }}
          variant="primary"
          icon="add"
        >
          {t("portal.topUp")}
        </ButtonLink>
      </div>
      <DescriptionList
        columns={3}
        className="border-t border-divider pt-4"
        items={[
          {
            label: t("portal.ongoingBalance"),
            value: (
              <span className="flex flex-col">
                <span className="tabular">{credits(w.creditsOngoingBalance)}</span>
                <Money
                  amount={w.ongoingBalanceAmount?.amount}
                  currency={w.currency}
                  className="text-caption text-fg-muted"
                />
              </span>
            ),
          },
          {
            label: t("portal.consumed"),
            value: (
              <span className="flex flex-col">
                <span className="tabular">{credits(w.consumedCredits)}</span>
                <Money amount={w.consumedAmount?.amount} currency={w.currency} className="text-caption text-fg-muted" />
              </span>
            ),
          },
          expires && { label: t("portal.expiresAt"), value: <DateTime value={expires} /> },
        ]}
      />
      {synced && (
        <span className="text-caption text-fg-subtle">{t("portal.updated", { time: f.relative(synced) })}</span>
      )}
    </Card>
  );
}

// Usage of the active subscriptions.

/** The active subscriptions, each with its usage so far; nothing without any. */
export function UsageSection() {
  const t = useT();
  const q = useQuery(CustomerPortalService.method.listPortalSubscriptions, overviewQueries.subscriptions);
  const subs = q.data?.subscriptions ?? [];
  if (q.isSuccess && subs.length === 0) return null;
  return (
    <Section title={t("portal.usage")} description={t("portal.exclTaxes")}>
      {q.isError ? (
        <SectionError error={q.error} retry={() => q.refetch()} />
      ) : q.isPending ? (
        <div className="grid gap-4 sm:grid-cols-2">
          <Skeleton className="h-32" />
          <Skeleton className="h-32" />
        </div>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2">
          {subs.map((s) => (
            <UsageCard key={s.id} subscription={s} plan={q.data?.plans.find((p) => p.id === s.planId)} />
          ))}
        </div>
      )}
    </Section>
  );
}

function UsageCard({ subscription: s, plan }: { subscription: Subscription; plan?: PortalPlan }) {
  const t = useT();
  const f = useFormat();
  const token = usePortalToken();
  const usage = useQuery(CustomerPortalService.method.getPortalCurrentUsage, { subscriptionId: s.id });
  const u = usage.data?.usage;
  const end = dateOf(s.currentPeriodEndedAt) ?? dateOf(u?.to);
  return (
    <Card className="flex flex-col gap-3">
      <div className="flex min-w-0 flex-col gap-0.5">
        <span className="truncate text-headline text-fg">{subscriptionName(s, plan)}</span>
        {plan && <PlanPrice plan={plan} className="text-callout text-fg" />}
        {end && <span className="text-caption text-fg-muted">{t("portal.renews", { date: f.date(end) })}</span>}
      </div>
      <div className="flex flex-col gap-0.5">
        <span className="text-caption text-fg-muted">{t("portal.usageAmount")}</span>
        {usage.isPending ? (
          <Skeleton className="h-7 w-28" />
        ) : u ? (
          <Money amount={u.amount?.amount} currency={u.amount?.currency ?? ""} className="text-title-3 text-fg" />
        ) : (
          <span className="text-title-3 text-fg-subtle">—</span>
        )}
      </div>
      <div>
        <ButtonLink
          to="/customer-portal/$token/usage/$subscriptionId"
          params={{ token, subscriptionId: s.id }}
          variant="secondary"
          size="sm"
        >
          {t("portal.seeUsage")}
        </ButtonLink>
      </div>
    </Card>
  );
}

// Invoices.

const invoiceRows = (r: ListPortalInvoicesResponse) => r.invoices;

/** The totals of the customer's invoices, an overdue notice and the list of finalized invoices. */
export function InvoicesSection() {
  const t = useT();
  const q = useListSearch();
  const list = useList(
    CustomerPortalService.method.listPortalInvoices,
    { filter: 'status = "finalized"', search: q || undefined },
    invoiceRows,
    { pageSize: 20 },
  );
  return (
    <Section title={t("portal.invoices")}>
      <InvoiceTotals />
      <SearchField placeholder={t("portal.searchInvoices")} className="w-full sm:w-80" />
      {list.isError ? (
        <SectionError error={list.error} retry={() => list.refetch()} />
      ) : list.table.loading ? (
        <Card padded={false} className="flex flex-col divide-y divide-divider">
          {[0, 1, 2].map((i) => (
            <div key={i} className="flex items-center justify-between gap-4 px-4 py-3.5">
              <Skeleton className="h-9 w-40" />
              <Skeleton className="h-6 w-24" />
            </div>
          ))}
        </Card>
      ) : list.rows.length === 0 ? (
        <Card>
          {q ? (
            <EmptyState compact icon="search" title={t("common.noResults")} description={t("common.noResultsHint")} />
          ) : (
            <EmptyState
              compact
              icon="invoices"
              title={t("portal.noInvoices")}
              description={t("portal.noInvoicesHint")}
            />
          )}
        </Card>
      ) : (
        <Card padded={false}>
          <ul className="flex flex-col divide-y divide-divider">
            {list.rows.map((i) => (
              <InvoiceRow key={i.id} invoice={i} />
            ))}
          </ul>
          {list.table.hasMore && (
            <div className="flex justify-center border-t border-divider p-2">
              <Button variant="ghost" size="sm" loading={list.table.loadingMore} onClick={list.table.onLoadMore}>
                {t("common.loadMore")}
              </Button>
            </div>
          )}
        </Card>
      )}
    </Section>
  );
}

function InvoiceTotals() {
  const t = useT();
  const customer = useSuspenseQuery(CustomerPortalService.method.getPortalCustomer, {}).data.customer;
  const overdue = useQuery(CustomerPortalService.method.getPortalOverdueBalance, {});
  const collection = useQuery(CustomerPortalService.method.getPortalInvoiceCollection, {});
  const sum = (points: readonly { amount?: { amount: string; currency: string } }[] | undefined) => ({
    amount: add(...(points ?? []).map((p) => p.amount?.amount)),
    currency: points?.find((p) => p.amount?.currency)?.amount?.currency || customer?.currency || "",
  });
  const due = sum(overdue.data?.points);
  const invoiced = sum(collection.data?.points);
  const hasOverdue = overdue.isSuccess && cmp(due.amount, "0") > 0;
  return (
    <>
      {hasOverdue && <OverdueNotice amount={due.amount} currency={due.currency} />}
      <div className="grid gap-4 sm:grid-cols-2">
        <Stat
          label={t("portal.totalInvoiced")}
          loading={collection.isPending}
          value={collection.isError ? "—" : <Money amount={invoiced.amount} currency={invoiced.currency} />}
        />
        <Stat
          label={
            <Tooltip content={t("portal.overdueHint")}>
              <span className="underline decoration-dotted underline-offset-4">{t("portal.totalOverdue")}</span>
            </Tooltip>
          }
          loading={overdue.isPending}
          value={
            overdue.isError ? (
              "—"
            ) : (
              <Money
                amount={due.amount}
                currency={due.currency}
                className={hasOverdue ? "text-danger-fg" : undefined}
              />
            )
          }
        />
      </div>
    </>
  );
}

function OverdueNotice({ amount, currency }: { amount: string; currency: string }) {
  const t = useT();
  const f = useFormat();
  return (
    <Callout tone="danger" title={t("portal.overdueNotice", { amount: f.money(amount, currency) })}>
      {t("portal.overdueNoticeHint")}
    </Callout>
  );
}

function InvoiceRow({ invoice: i }: { invoice: Invoice }) {
  const t = useT();
  const f = useFormat();
  const download = useInvoiceDownload();
  const payment = useInvoicePayment();
  const issued = dayOf(i.issuingDate);
  const due = dayOf(i.paymentDueDate);
  const unpaid = cmp(i.totalDueAmount?.amount, "0") > 0;
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3.5">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="truncate font-mono text-body text-fg">{i.number || i.id.slice(0, 8)}</span>
        <span className="text-caption text-fg-muted">
          {[
            t(invoiceTypeKey(i.invoiceType)),
            issued && t("portal.issued", { date: f.date(issued) }),
            unpaid && due && t("portal.dueOn", { date: f.date(due) }),
          ]
            .filter(Boolean)
            .join(" · ")}
        </span>
      </div>
      <div className="flex items-center gap-3">
        <PaymentBadge invoice={i} />
        <Money amount={i.totalAmount?.amount} currency={i.currency} className="w-28 text-right text-body text-fg" />
        <span className="flex items-center">
          {unpaid && (
            <Button
              variant="ghost"
              size="sm"
              icon="payments"
              aria-label={t("portal.pay")}
              title={t("portal.pay")}
              disabled={payment.pending}
              onClick={() => payment.run(i.id)}
            />
          )}
          <Button
            variant="ghost"
            size="sm"
            icon="download"
            aria-label={t("portal.download")}
            title={t("portal.download")}
            disabled={download.pending}
            onClick={() => download.run(i.id, "pdf")}
          />
          {i.xmlFileAvailable && (
            <Button
              variant="ghost"
              size="sm"
              icon="file"
              aria-label={t("portal.downloadXml")}
              title={t("portal.downloadXml")}
              disabled={download.pending}
              onClick={() => download.run(i.id, "xml")}
            />
          )}
        </span>
      </div>
    </li>
  );
}

// Billing information.

function AddressValue({ address }: { address: Address | undefined }) {
  const t = useT();
  const { locale } = useI18n();
  const lines = [
    address?.line1,
    address?.line2,
    [address?.zipcode, address?.city].filter(Boolean).join(" "),
    address?.state,
    countryName(locale, address?.country),
  ].filter(Boolean);
  if (lines.length === 0) return <span className="text-fg-subtle">{t("portal.noAddress")}</span>;
  return (
    <span className="flex flex-col">
      {lines.map((l) => (
        <span key={l}>{l}</span>
      ))}
    </span>
  );
}

const sameAddress = (a: Address | undefined, b: Address | undefined) =>
  (["line1", "line2", "city", "state", "zipcode", "country"] as const).every((k) => (a?.[k] ?? "") === (b?.[k] ?? ""));

/** The customer's billing details, with the way to edit them. */
export function InfoSection() {
  const t = useT();
  const token = usePortalToken();
  const c = useSuspenseQuery(CustomerPortalService.method.getPortalCustomer, {}).data.customer;
  const type =
    c?.customerType === CustomerType.INDIVIDUAL
      ? t("portal.type.individual")
      : c?.customerType === CustomerType.COMPANY
        ? t("portal.type.company")
        : undefined;
  const person = [c?.firstname, c?.lastname].filter(Boolean).join(" ");
  return (
    <Section
      title={t("portal.info")}
      description={t("portal.infoHint")}
      actions={
        <ButtonLink to="/customer-portal/$token/information" params={{ token }} size="sm" icon="edit">
          {t("common.edit")}
        </ButtonLink>
      }
    >
      <Card>
        <DescriptionList
          columns={2}
          items={[
            { label: t("common.name"), value: c?.name || c?.displayName || "—" },
            !!person && { label: `${t("portal.firstname")} · ${t("portal.lastname")}`, value: person },
            !!type && { label: t("portal.customerType"), value: type },
            !!c?.legalName && { label: t("portal.legalName"), value: c.legalName },
            !!c?.legalNumber && { label: t("portal.legalNumber"), value: c.legalNumber },
            !!c?.taxIdentificationNumber && { label: t("portal.taxId"), value: c.taxIdentificationNumber },
            {
              label: t("common.email"),
              value: c?.email ? (
                <span className="flex flex-col">
                  {c.email.split(",").map((e) => (
                    <span key={e} className="break-all">
                      {e.trim()}
                    </span>
                  ))}
                </span>
              ) : (
                "—"
              ),
            },
            { label: t("portal.billingAddress"), value: <AddressValue address={c?.billingAddress} /> },
            !sameAddress(c?.billingAddress, c?.shippingAddress) &&
              !!c?.shippingAddress && {
                label: t("portal.shippingAddress"),
                value: <AddressValue address={c.shippingAddress} />,
              },
          ]}
        />
      </Card>
    </Section>
  );
}
