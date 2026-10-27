import { useQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import { WalletService, WalletStatus } from "@tanvo/proto/tanvo/wallet/v1/wallet_pb";
import { Card, Section } from "@tanvo/ui/card";
import { EmptyState } from "@tanvo/ui/empty";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { Skeleton } from "@tanvo/ui/skeleton";
import { ButtonLink } from "~/components/link.tsx";
import { QueryError } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { MoneyOf } from "../../../invoices/-lib.tsx";
import { WalletStatusBadge } from "../-wallet.tsx";

export const Route = createFileRoute("/o/$org/customers/$customerId/wallets/")({
  component: CustomerWallets,
});

function CustomerWallets() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const { customerId } = Route.useParams();
  const q = useQuery(WalletService.method.listWallets, { customerId, pageSize: 100 });
  const wallets = [...(q.data?.wallets ?? [])].sort(
    (a, b) =>
      Number(a.status === WalletStatus.TERMINATED) - Number(b.status === WalletStatus.TERMINATED) ||
      a.priority - b.priority,
  );
  const params = { org: org.id, customerId };
  return (
    <div className="px-6 py-6">
      <Section
        title={t("wallets.title")}
        description={t("wallets.description")}
        actions={
          org.can("wallets:create") && (
            <ButtonLink size="sm" icon="add" to="/o/$org/customers/$customerId/wallets/new" params={params}>
              {t("wallets.new")}
            </ButtonLink>
          )
        }
      >
        {q.isError ? (
          <QueryError error={q.error} retry={() => q.refetch()} />
        ) : q.isPending ? (
          <Skeleton className="h-32 w-full" />
        ) : wallets.length === 0 ? (
          <EmptyState icon="wallets" title={t("wallets.emptyTitle")} description={t("wallets.emptyHint")} />
        ) : (
          <div className="grid gap-4 md:grid-cols-2">
            {wallets.map((w) => (
              <Link
                key={w.id}
                to="/o/$org/customers/$customerId/wallets/$walletId"
                params={{ ...params, walletId: w.id }}
                className="block rounded-lg focus-visible:outline-2 focus-visible:outline-accent"
              >
                <Card className="h-full transition-colors hover:border-border-strong">
                  <div className="flex items-start justify-between gap-3">
                    <div className="flex min-w-0 flex-col">
                      <span className="truncate font-medium text-fg">{w.name || w.code || t("wallets.wallet")}</span>
                      {w.code && <span className="truncate font-mono text-caption text-fg-subtle">{w.code}</span>}
                    </div>
                    <WalletStatusBadge w={w} />
                  </div>
                  <div className="mt-4 grid grid-cols-2 gap-4">
                    <div className="flex flex-col gap-0.5">
                      <span className="text-caption text-fg-muted">{t("wallets.balance")}</span>
                      <span className="text-title text-fg">
                        <MoneyOf m={w.balanceAmount} currency={w.currency} />
                      </span>
                      <span className="text-caption text-fg-subtle">
                        {t("wallets.creditsCount", { credits: f.number(w.creditsBalance || "0") })}
                      </span>
                    </div>
                    <div className="flex flex-col gap-0.5">
                      <span className="text-caption text-fg-muted">{t("wallets.ongoingBalance")}</span>
                      <span className="text-title text-fg">
                        <MoneyOf m={w.ongoingBalanceAmount} currency={w.currency} />
                      </span>
                      <span className="text-caption text-fg-subtle">
                        {t("wallets.creditsCount", { credits: f.number(w.creditsOngoingBalance || "0") })}
                      </span>
                    </div>
                  </div>
                  {(w.expiresAt || w.terminatedAt) && (
                    <p className="mt-3 text-caption text-fg-muted">
                      {w.terminatedAt ? t("wallets.terminatedOn") : t("wallets.expiresOn")}{" "}
                      <DateTime value={dateOf(w.terminatedAt ?? w.expiresAt)} />
                    </p>
                  )}
                </Card>
              </Link>
            ))}
          </div>
        )}
      </Section>
    </div>
  );
}
