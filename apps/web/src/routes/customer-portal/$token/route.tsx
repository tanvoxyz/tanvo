// The customer portal: the pages a customer opens from the link its
// provider generated, authenticated by the link's token rather than a
// member's session, outside the console's frame. Its queries go through a
// transport of the token, whose key keeps them apart from a member's.
import { TransportProvider, useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link, Outlet, useRouter } from "@tanstack/react-router";
import { loadMessages } from "@tanvo/design/strings";
import { CustomerPortalService } from "@tanvo/proto/tanvo/portal/v1/portal_pb";
import { Avatar } from "@tanvo/ui/avatar";
import { Button } from "@tanvo/ui/button";
import { EmptyState } from "@tanvo/ui/empty";
import { formatMessage, I18nProvider, useI18n, useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Menu } from "@tanvo/ui/menu";
import { type ReactNode, useMemo } from "react";
import { Mark } from "~/components/brand.tsx";
import { readPrefs, savePref } from "~/lib/prefs.ts";
import { errorMessage } from "~/lib/query.ts";
import { createPortalTransport } from "~/lib/transport.ts";
import {
  ensurePortal,
  isExpired,
  PortalNotFound,
  portalLanguages,
  portalLocale,
  portalLocaleCookie,
  readPortalLocale,
  usePortalToken,
} from "../-lib.tsx";

export const Route = createFileRoute("/customer-portal/$token")({
  // The locale changes only through router.invalidate().
  staleTime: Number.POSITIVE_INFINITY,
  loader: async ({ context, params }) => {
    const [org, customer] = await Promise.all([
      ensurePortal(context.queryClient, params.token, CustomerPortalService.method.getPortalOrganization, {}),
      ensurePortal(context.queryClient, params.token, CustomerPortalService.method.getPortalCustomer, {}),
    ]);
    const locale = portalLocale(readPortalLocale(), customer.customer, readPrefs().locale);
    const messages = await loadMessages[locale]();
    const name = org.organization?.name ?? "";
    return {
      locale,
      messages,
      title: name ? formatMessage(locale, messages["portal.pageTitle"], { name }) : messages["portal.title"],
    };
  },
  head: ({ loaderData }) => ({
    meta: [
      { title: loaderData?.title ?? "Tanvo" },
      // The token in the address must not leak to search engines or to the
      // sites of the documents the portal opens.
      { name: "robots", content: "noindex, nofollow" },
      { name: "referrer", content: "no-referrer" },
    ],
  }),
  component: PortalLayout,
  errorComponent: ({ error, reset }) => <PortalError error={error} reset={reset} />,
  notFoundComponent: PortalNotFound,
});

function PortalLayout() {
  const { token } = Route.useParams();
  const { locale, messages } = Route.useLoaderData();
  const transport = useMemo(() => createPortalTransport(token), [token]);
  return (
    <TransportProvider transport={transport}>
      <PortalI18n locale={locale} messages={messages}>
        <PortalFrame>
          <Outlet />
        </PortalFrame>
      </PortalI18n>
    </TransportProvider>
  );
}

// The portal's locale, and dates in the customer's time zone.
function PortalI18n({
  locale,
  messages,
  children,
}: {
  locale: ReturnType<typeof Route.useLoaderData>["locale"];
  messages: ReturnType<typeof Route.useLoaderData>["messages"];
  children: ReactNode;
}) {
  const customer = useSuspenseQuery(CustomerPortalService.method.getPortalCustomer, {}).data.customer;
  const org = useSuspenseQuery(CustomerPortalService.method.getPortalOrganization, {}).data.organization;
  const timeZone = customer?.applicableTimezone || org?.timezone || undefined;
  const value = useMemo(() => ({ locale, messages, timeZone }), [locale, messages, timeZone]);
  return <I18nProvider value={value}>{children}</I18nProvider>;
}

function PortalFrame({ children }: { children: ReactNode }) {
  const t = useT();
  const token = usePortalToken();
  const org = useSuspenseQuery(CustomerPortalService.method.getPortalOrganization, {}).data.organization;
  const name = org?.name ?? "";
  return (
    <div className="flex min-h-dvh flex-col bg-background">
      <header className="border-b border-divider bg-surface">
        <div className="mx-auto flex w-full max-w-3xl items-center justify-between gap-4 px-4 py-4 sm:px-6">
          <Link
            to="/customer-portal/$token"
            params={{ token }}
            className="flex min-w-0 items-center gap-3 outline-none"
          >
            {(name || org?.logoUrl) && <Avatar name={name || "·"} src={org?.logoUrl || undefined} size={36} square />}
            <span className="flex min-w-0 flex-col">
              <span className="truncate text-headline text-fg">{name || t("portal.title")}</span>
              {name && <span className="truncate text-caption text-fg-muted">{t("portal.title")}</span>}
            </span>
          </Link>
          <LanguageMenu />
        </div>
      </header>
      <main className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-10 px-4 py-8 sm:px-6">{children}</main>
      <PoweredBy />
    </div>
  );
}

function PoweredBy() {
  const t = useT();
  return (
    <footer className="flex items-center justify-center gap-2 px-4 py-8 text-caption text-fg-subtle">
      <Mark size={16} />
      {t("portal.poweredBy", { brand: "Tanvo" })}
    </footer>
  );
}

function LanguageMenu() {
  const t = useT();
  const { locale } = useI18n();
  const router = useRouter();
  const current = portalLanguages.find((l) => l.value === locale);
  return (
    <Menu
      className="w-44"
      trigger={
        <Button variant="ghost" size="sm" icon="language" aria-label={t("common.language")}>
          <span className="hidden sm:inline">{current?.label}</span>
        </Button>
      }
      items={portalLanguages.map((l) => ({
        label: (
          <span className="flex items-center gap-2">
            {l.label}
            {l.value === locale && <Icon name="check" size={14} className="ml-auto text-accent-fg" />}
          </span>
        ),
        onClick: () => {
          savePref(portalLocaleCookie, l.value);
          void router.invalidate();
        },
      }))}
    />
  );
}

// The frame of the portal's error pages, before its data is known.
function Bare({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-dvh flex-col bg-background">
      <div className="flex flex-1 items-center justify-center px-4">{children}</div>
      <PoweredBy />
    </div>
  );
}

function PortalError({ error, reset }: { error: unknown; reset?: () => void }) {
  const t = useT();
  if (isExpired(error)) {
    return (
      <Bare>
        <EmptyState icon="lock" title={t("portal.expired")} description={t("portal.expiredHint")} />
      </Bare>
    );
  }
  return (
    <Bare>
      <EmptyState
        icon="warning"
        title={t("common.errorTitle")}
        description={
          <>
            {t("common.errorHint")}
            <span className="mt-2 block font-mono text-caption text-fg-subtle">{errorMessage(error)}</span>
          </>
        }
        actions={
          reset && (
            <Button variant="secondary" icon="refresh" onClick={reset}>
              {t("common.retry")}
            </Button>
          )
        }
      />
    </Bare>
  );
}
