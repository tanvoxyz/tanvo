// Helpers of the customer portal: its loaders, its locale, exact decimal
// arithmetic for the credits a customer buys, the badges and the frame of
// its sub-pages.
import type { DescMessage, DescMethodUnary, MessageInitShape, MessageShape } from "@bufbuild/protobuf";
import { Code } from "@connectrpc/connect";
import { createQueryOptions, useMutation } from "@connectrpc/connect-query";
import type { QueryClient } from "@tanstack/react-query";
import { notFound, useParams } from "@tanstack/react-router";
import { createIsomorphicFn } from "@tanstack/react-start";
import { getRequest } from "@tanstack/react-start/server";
import { type Locale, locales } from "@tanvo/design/strings";
import { Interval, PaymentStatus } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import { type Invoice, InvoiceType } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { CustomerPortalService, type PortalCustomer, type PortalPlan } from "@tanvo/proto/tanvo/portal/v1/portal_pb";
import { SubscriptionStatus } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Badge, type Tone } from "@tanvo/ui/badge";
import { EmptyState } from "@tanvo/ui/empty";
import { type MessageKey, useFormat, useT } from "@tanvo/ui/i18n";
import { toast } from "@tanvo/ui/toast";
import type { ReactNode } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { matchLocale } from "~/lib/prefs.ts";
import { enumKey } from "~/lib/proto.ts";
import { isCode } from "~/lib/query.ts";
import { createPortalTransport } from "~/lib/transport.ts";

/** Fetches a portal query into the cache; NotFound becomes the router's not-found. */
export async function ensurePortal<I extends DescMessage, O extends DescMessage>(
  queryClient: QueryClient,
  token: string,
  method: DescMethodUnary<I, O>,
  input: MessageInitShape<I>,
): Promise<MessageShape<O>> {
  try {
    return await queryClient.ensureQueryData(portalQuery(token, method, input));
  } catch (err) {
    if (isCode(err, Code.NotFound) || isCode(err, Code.InvalidArgument)) throw notFound();
    throw err;
  }
}

/** The query options of a portal query, for loaders to prefetch. */
export function portalQuery<I extends DescMessage, O extends DescMessage>(
  token: string,
  method: DescMethodUnary<I, O>,
  input: MessageInitShape<I>,
) {
  return createQueryOptions(method, input, { transport: createPortalTransport(token) });
}

/**
 * Whether an error means the portal link is no longer valid. An error of
 * server rendering reaches the browser as a plain Error whose message keeps
 * the Connect code.
 */
export const isExpired = (err: unknown) =>
  isCode(err, Code.Unauthenticated) ||
  isCode(err, Code.PermissionDenied) ||
  (err instanceof Error && /^\[(unauthenticated|permission_denied)\]/.test(err.message));

/** The token of the portal being shown. */
export function usePortalToken(): string {
  return (useParams({ strict: false }) as { token?: string }).token ?? "";
}

/** The cookie of the language a customer picked in the portal. */
export const portalLocaleCookie = "tanvo_portal_locale";

function cookie(header: string | null | undefined, name: string): string | undefined {
  for (const part of (header ?? "").split(";")) {
    const i = part.indexOf("=");
    if (i > 0 && part.slice(0, i).trim() === name) return decodeURIComponent(part.slice(i + 1).trim());
  }
  return undefined;
}

/** The language picked in the portal, if any. */
export const readPortalLocale = createIsomorphicFn()
  .server((): Locale | undefined => matchLocale(cookie(getRequest().headers.get("cookie"), portalLocaleCookie) ?? ""))
  .client((): Locale | undefined => matchLocale(cookie(document.cookie, portalLocaleCookie) ?? ""));

/**
 * The locale of the portal: the language the customer picked, else the
 * customer's document locale (its own, else its billing entity's) when the
 * console has strings in it, else the browser's or member's preference.
 */
export function portalLocale(
  picked: Locale | undefined,
  customer: PortalCustomer | undefined,
  fallback: Locale,
): Locale {
  if (picked && locales.includes(picked)) return picked;
  const doc = customer?.documentLocale || customer?.billingEntityDocumentLocale;
  return (doc && matchLocale(doc)) || fallback;
}

/** The languages of the portal's switch, in their own names. */
export const portalLanguages: readonly { value: Locale; label: string }[] = [
  { value: "en", label: "English" },
  { value: "zh-Hans", label: "简体中文" },
  { value: "zh-Hant", label: "繁體中文" },
];

// Exact arithmetic on the API's decimal strings: credits are sent back.
const SCALE = 12;
const FACTOR = 10n ** BigInt(SCALE);
const pattern = /^(-)?(\d*)(?:\.(\d*))?$/;

/** Whether a string is a non-negative decimal. */
export const isDecimal = (s: string) => /^\d+(\.\d+)?$/.test(s.trim());

function units(s: string | undefined): bigint {
  const m = (s ?? "").trim().match(pattern);
  if (!m) return 0n;
  const v = BigInt(m[2] || "0") * FACTOR + BigInt((m[3] ?? "").slice(0, SCALE).padEnd(SCALE, "0") || "0");
  return m[1] ? -v : v;
}

function text(v: bigint): string {
  const neg = v < 0n;
  const a = neg ? -v : v;
  const frac = (a % FACTOR).toString().padStart(SCALE, "0").replace(/0+$/, "");
  return `${neg ? "-" : ""}${a / FACTOR}${frac ? `.${frac}` : ""}`;
}

/** The sum of decimals. */
export const add = (...xs: (string | undefined)[]) => text(xs.reduce((s, x) => s + units(x), 0n));

/** Compares two decimals: −1, 0 or 1. */
export const cmp = (a: string | undefined, b: string | undefined) => {
  const d = units(a) - units(b);
  return d < 0n ? -1 : d > 0n ? 1 : 0;
};

/** a × b, rounded down to the scale. */
export const mul = (a: string | undefined, b: string | undefined) => text((units(a) * units(b)) / FACTOR);

/** A number of credits: "1,250.5 credits". */
export function useCredits(): (credits: string | undefined) => string {
  const t = useT();
  const f = useFormat();
  return (credits) => {
    const v = credits || "0";
    return t("portal.credits", { count: Number(v), credits: f.number(v) });
  };
}

/** The label and tone of a finalized invoice's payment. */
function paymentState(i: Invoice): [MessageKey, Tone] {
  if (i.paymentStatus === PaymentStatus.SUCCEEDED) return ["portal.payment.succeeded", "success"];
  if (i.paymentOverdue) return ["portal.payment.overdue", "danger"];
  if (i.paymentStatus === PaymentStatus.FAILED) return ["portal.payment.failed", "danger"];
  if (i.paymentStatus === PaymentStatus.PROCESSING) return ["portal.payment.processing", "info"];
  return ["portal.payment.pending", "warning"];
}

/** The badges of an invoice's payment. */
export function PaymentBadge({ invoice }: { invoice: Invoice }) {
  const t = useT();
  const [key, tone] = paymentState(invoice);
  return (
    <span className="inline-flex flex-wrap items-center gap-1.5">
      <Badge tone={tone} dot>
        {t(key)}
      </Badge>
      {invoice.paymentDisputeLostAt && <Badge tone="danger">{t("portal.disputeLost")}</Badge>}
    </span>
  );
}

const invoiceTypes: Record<InvoiceType, MessageKey> = {
  [InvoiceType.UNSPECIFIED]: "portal.invoiceType.unspecified",
  [InvoiceType.SUBSCRIPTION]: "portal.invoiceType.subscription",
  [InvoiceType.CREDIT]: "portal.invoiceType.credit",
  [InvoiceType.ONE_OFF]: "portal.invoiceType.oneOff",
  [InvoiceType.ADVANCE_CHARGES]: "portal.invoiceType.advanceCharges",
  [InvoiceType.PROGRESSIVE_BILLING]: "portal.invoiceType.progressiveBilling",
  [InvoiceType.CONTRACT]: "portal.invoiceType.contract",
};

/** The label of an invoice type. */
export const invoiceTypeKey = (v: InvoiceType): MessageKey => invoiceTypes[v] ?? "portal.invoiceType.unspecified";

const subscriptionStates: Record<SubscriptionStatus, [MessageKey, Tone] | undefined> = {
  [SubscriptionStatus.UNSPECIFIED]: undefined,
  [SubscriptionStatus.PENDING]: ["portal.subscriptionStatus.pending", "info"],
  [SubscriptionStatus.INCOMPLETE]: ["portal.subscriptionStatus.incomplete", "warning"],
  [SubscriptionStatus.ACTIVE]: ["portal.subscriptionStatus.active", "success"],
  [SubscriptionStatus.TERMINATED]: ["portal.subscriptionStatus.terminated", "neutral"],
  [SubscriptionStatus.CANCELED]: ["portal.subscriptionStatus.canceled", "neutral"],
};

/** The badge of a subscription's status. */
export function SubscriptionBadge({ status }: { status: SubscriptionStatus }) {
  const t = useT();
  const s = subscriptionStates[status];
  if (!s) return null;
  return (
    <Badge tone={s[1]} dot>
      {t(s[0])}
    </Badge>
  );
}

/**
 * The name of a subscription: its own, else its plan's invoice line name or
 * name, else its external ID (lago UsageSubscriptionItem).
 */
export const subscriptionName = (s: { name: string; externalId: string }, plan?: PortalPlan) =>
  s.name || plan?.invoiceDisplayName || plan?.name || s.externalId;

/** A plan's subscription fee per interval, without taxes. */
export function PlanPrice({ plan, className }: { plan: PortalPlan; className?: string }) {
  const t = useT();
  const f = useFormat();
  if (!plan.amount) return null;
  const key = `portal.price.${enumKey(Interval, plan.interval)}` as MessageKey;
  return <span className={className}>{t(key, { amount: f.money(plan.amount.amount, plan.amount.currency) })}</span>;
}

/**
 * Downloads an invoice's PDF or XML in a new tab. The tab opens before the
 * request, so that browsers allow it; it closes when there is no document.
 */
export function useInvoiceDownload() {
  const t = useT();
  const download = useMutation(CustomerPortalService.method.downloadPortalInvoice);
  return {
    pending: download.isPending,
    run: async (invoiceId: string, kind: "pdf" | "xml") => {
      const win = window.open("", "_blank");
      if (win) win.opener = null;
      try {
        const res = await download.mutateAsync({ invoiceId });
        const url = (kind === "pdf" ? res.pdf : res.xml)?.url;
        if (url && win) win.location.href = url;
        else if (url) location.assign(url);
        else {
          win?.close();
          toast(t("portal.fileNotReady"), { type: "info" });
        }
      } catch {
        // The mutation's error is shown in a toast.
        win?.close();
      }
    },
  };
}

/**
 * Opens the checkout of an unpaid invoice in a new tab. The tab opens
 * before the request, so that browsers allow it; it closes on an error.
 */
export function useInvoicePayment() {
  const pay = useMutation(CustomerPortalService.method.generatePortalInvoicePaymentUrl);
  return {
    pending: pay.isPending,
    run: async (invoiceId: string) => {
      const win = window.open("", "_blank");
      if (win) win.opener = null;
      try {
        const { paymentUrl } = await pay.mutateAsync({ invoiceId });
        if (win) win.location.href = paymentUrl;
        else location.assign(paymentUrl);
      } catch {
        // The mutation's error is shown in a toast.
        win?.close();
      }
    },
  };
}

/** The title of a portal sub-page, with the way back to the overview. */
export function PortalPageTitle({
  title,
  description,
  badges,
}: {
  title: ReactNode;
  description?: ReactNode;
  badges?: ReactNode;
}) {
  const t = useT();
  const token = usePortalToken();
  return (
    <div className="flex flex-col gap-3">
      <div>
        <ButtonLink
          to="/customer-portal/$token"
          params={{ token }}
          variant="ghost"
          size="sm"
          icon="arrowLeft"
          className="-ml-2"
        >
          {t("portal.home")}
        </ButtonLink>
      </div>
      <div className="flex flex-col gap-1">
        <div className="flex flex-wrap items-center gap-2.5">
          <h1 className="text-title-2 text-fg">{title}</h1>
          {badges}
        </div>
        {description && <p className="text-callout text-fg-muted">{description}</p>}
      </div>
    </div>
  );
}

/** The page of something the portal does not have, with the way back. */
export function PortalNotFound() {
  const t = useT();
  const token = usePortalToken();
  return (
    <EmptyState
      icon="search"
      title={t("portal.notFound")}
      description={t("portal.notFoundHint")}
      actions={
        token && (
          <ButtonLink to="/customer-portal/$token" params={{ token }} variant="secondary">
            {t("portal.home")}
          </ButtonLink>
        )
      }
    />
  );
}
