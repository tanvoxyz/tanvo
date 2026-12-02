// The financial summary at the top of a customer's overview: what the
// customer was invoiced and what they owe past due, by currency.
import { useQuery } from "@connectrpc/connect-query";
import type { Money as MoneyMsg } from "@tanvo/proto/tanvo/common/v1/types_pb";
import type { Customer } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { DataApiService, TimeGranularity } from "@tanvo/proto/tanvo/dataapi/v1/data_api_pb";
import { InvoiceService } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { Stat } from "@tanvo/ui/card";
import { useT } from "@tanvo/ui/i18n";
import { Money } from "@tanvo/ui/money";
import { ButtonLink } from "~/components/link.tsx";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { isServiceMissing, useDataQuery } from "../../analytics/-lib.ts";
import { add, cmp } from "../../invoices/-decimal.ts";

/** The filter of the request-payment page's invoices: finalized and past due. */
export const overdueFilter = 'status = "finalized" AND payment_overdue = true';

/** Sums amounts by currency, the customer's currency first, then the largest. */
function byCurrency(ms: readonly (MoneyMsg | undefined)[], first: string): [string, string][] {
  const sums = new Map<string, string>();
  for (const m of ms) if (m?.currency) sums.set(m.currency, add(sums.get(m.currency), m.amount));
  return [...sums].sort(([a, x], [b, y]) => (a === first ? -1 : b === first ? 1 : cmp(y, x)));
}

/** Amounts in several currencies: the first large, the rest below it. */
function Amounts({ sums, currency }: { sums: [string, string][]; currency: string }) {
  if (sums.length === 0) return <Money amount="0" currency={currency} />;
  const [[c0, a0], ...rest] = sums;
  return (
    <span className="flex flex-col">
      <Money amount={a0} currency={c0} />
      {rest.map(([c, a]) => (
        <Money key={c} amount={a} currency={c} className="text-body text-fg-muted" />
      ))}
    </span>
  );
}

/** The gross revenue and the overdue balance of a customer, with the request for payment. */
export function CustomerSummary({ customer: c }: { customer: Customer }) {
  const t = useT();
  const org = useOrg();
  const currency = c.currency || "USD";
  const created = dateOf(c.createdAt) ?? new Date();
  const revenue = useDataQuery(
    DataApiService.method.getRevenueStreams,
    {
      filter: {
        externalCustomerId: c.externalId,
        timeGranularity: TimeGranularity.MONTHLY,
        fromDate: { year: created.getUTCFullYear(), month: created.getUTCMonth() + 1, day: 1 },
      },
    },
    { enabled: org.can("data_api:read") },
  );
  const overdue = useQuery(InvoiceService.method.listInvoices, {
    customerId: c.id,
    filter: overdueFilter,
    pageSize: 100,
  });
  const invoices = overdue.data?.invoices ?? [];
  const due = byCurrency(
    invoices.map((i) => i.totalDueAmount),
    currency,
  );
  const gross = byCurrency(revenue.data?.points.map((p) => p.grossRevenue) ?? [], currency);
  const more = !!overdue.data?.nextPageToken;
  // Without a configured Data API there are no revenue reports to show.
  const showRevenue = org.can("data_api:read") && !isServiceMissing(revenue.error);

  return (
    <div className="grid gap-4 sm:grid-cols-2">
      {showRevenue && (
        <Stat
          label={t("customers.grossRevenue")}
          loading={revenue.isPending}
          value={revenue.isError ? "—" : <Amounts sums={gross} currency={currency} />}
          hint={revenue.isError ? t("customers.grossRevenueUnavailable") : t("customers.grossRevenueHint")}
        />
      )}
      <Stat
        label={t("customers.overdueBalance")}
        loading={overdue.isPending}
        value={
          <span className={invoices.length > 0 ? "text-danger-fg" : undefined}>
            <Amounts sums={due} currency={currency} />
          </span>
        }
        hint={
          <span className="flex w-full flex-wrap items-center justify-between gap-2">
            <span>
              {invoices.length > 0
                ? t(more ? "customers.overdueCountMore" : "customers.overdueCount", { count: invoices.length })
                : t("customers.noOverdue")}
            </span>
            {invoices.length > 0 && org.can("payments:create") && (
              <ButtonLink
                size="sm"
                icon="send"
                to="/o/$org/customers/$customerId/request-payment"
                params={{ org: org.id, customerId: c.id }}
              >
                {t("customers.requestPayment")}
              </ButtonLink>
            )}
          </span>
        }
      />
    </div>
  );
}
