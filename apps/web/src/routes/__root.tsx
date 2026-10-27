// The document of every page: the locale, theme and density of the user,
// and the providers of the components.

import { TransportProvider } from "@connectrpc/connect-query";
import type { QueryClient } from "@tanstack/react-query";
import { createRootRouteWithContext, HeadContent, Outlet, Scripts } from "@tanstack/react-router";
import { loadMessages } from "@tanvo/design/strings";
import { I18nProvider } from "@tanvo/ui/i18n";
import { ToastProvider } from "@tanvo/ui/toast";
import { TooltipProvider } from "@tanvo/ui/tooltip";
import { type ReactNode, useMemo } from "react";
import { ErrorPage } from "~/components/errors.tsx";
import { readPrefs } from "~/lib/prefs.ts";
import { createTransport } from "~/lib/transport.ts";
import styles from "~/styles.css?url";

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()({
  // The preferences change only through router.invalidate().
  staleTime: Number.POSITIVE_INFINITY,
  loader: async () => {
    const prefs = readPrefs();
    const messages = await loadMessages[prefs.locale]();
    return { prefs, messages };
  },
  head: () => ({
    meta: [
      { charSet: "utf-8" },
      { name: "viewport", content: "width=device-width, initial-scale=1" },
      { title: "Tanvo" },
      { name: "color-scheme", content: "light dark" },
    ],
    links: [
      { rel: "stylesheet", href: styles },
      { rel: "icon", href: "/favicon.svg", type: "image/svg+xml" },
    ],
  }),
  shellComponent: Document,
  component: Root,
  errorComponent: ({ error, reset }) => <ErrorPage error={error} reset={reset} />,
});

// The user's transport, outside any organization; /o/$org provides its own.
function Root() {
  const transport = useMemo(() => createTransport(), []);
  return (
    <TransportProvider transport={transport}>
      <Outlet />
    </TransportProvider>
  );
}

function Document({ children }: { children: ReactNode }) {
  const data = Route.useLoaderData();
  const { prefs, messages } = data ?? { prefs: { locale: "en", theme: "system", density: "comfortable" } };
  return (
    <html
      lang={prefs.locale}
      data-theme={prefs.theme === "system" ? undefined : prefs.theme}
      data-density={prefs.density === "compact" ? "compact" : undefined}
      suppressHydrationWarning
    >
      <head>
        <HeadContent />
      </head>
      <body>
        {messages ? (
          <I18nProvider value={{ locale: prefs.locale, messages }}>
            <TooltipProvider delay={400}>
              <ToastProvider>{children}</ToastProvider>
            </TooltipProvider>
          </I18nProvider>
        ) : (
          children
        )}
        <Scripts />
      </body>
    </html>
  );
}
