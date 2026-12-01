// The frame of the pages before sign-in: a card beside the brand panel.

import { createFileRoute, Outlet } from "@tanstack/react-router";
import { useT } from "@tanvo/ui/i18n";
import { Logo } from "~/components/brand.tsx";

export const Route = createFileRoute("/_auth")({ component: AuthFrame });

function AuthFrame() {
  const t = useT();
  return (
    <div className="grid min-h-dvh bg-background lg:grid-cols-[1fr_minmax(0,40rem)]">
      <div className="flex flex-col px-6 py-8 sm:px-12">
        <Logo />
        <div className="flex flex-1 items-center justify-center py-12">
          <div className="w-full max-w-sm">
            <Outlet />
          </div>
        </div>
      </div>
      <aside className="relative hidden overflow-hidden border-l border-border bg-sidebar lg:block">
        <BrandPanel tagline={t("auth.tagline")} />
      </aside>
    </div>
  );
}

// A quiet illustration of metered usage turning into an invoice.
function BrandPanel({ tagline }: { tagline: string }) {
  const bars = [32, 48, 40, 64, 56, 80, 72, 96, 88, 112, 104, 128];
  return (
    <div className="flex h-full flex-col justify-between p-12">
      <div className="mt-auto flex flex-col gap-8">
        <div className="rounded-xl border border-border bg-surface-raised p-6 shadow-md">
          <div className="flex items-center justify-between text-caption text-fg-muted">
            <span>api_calls</span>
            <span className="tabular">1,284,302</span>
          </div>
          <svg viewBox="0 0 288 136" className="mt-4 w-full" aria-hidden>
            {bars.map((h, i) => (
              <rect
                // biome-ignore lint/suspicious/noArrayIndexKey: static illustration.
                key={i}
                x={i * 24 + 2}
                y={136 - h}
                width="16"
                height={h}
                rx="4"
                className={i === bars.length - 1 ? "fill-accent" : "fill-fill-strong"}
              />
            ))}
          </svg>
          <div className="mt-4 flex items-center justify-between border-t border-divider pt-4">
            <span className="text-callout text-fg-muted">INV-2026-0042</span>
            <span className="text-headline text-fg tabular">$12,480.00</span>
          </div>
        </div>
        <p className="max-w-sm text-title-3 text-fg">{tagline}</p>
      </div>
    </div>
  );
}
