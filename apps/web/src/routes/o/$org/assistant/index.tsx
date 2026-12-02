import { useQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { AssistantService } from "@tanvo/proto/tanvo/assistant/v1/assistant_pb";
import { Button } from "@tanvo/ui/button";
import { cx } from "@tanvo/ui/cx";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Menu } from "@tanvo/ui/menu";
import { DateTime } from "@tanvo/ui/money";
import { PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { QueryError } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { isUnavailable, Thread } from "./-thread.tsx";

/** The search of the page: the open conversation. */
type AssistantSearch = { c?: string };

export const Route = createFileRoute("/o/$org/assistant/")({
  validateSearch: (s: Record<string, unknown>): AssistantSearch => ({
    c: typeof s.c === "string" && s.c ? s.c : undefined,
  }),
  component: AssistantPage,
});

function AssistantPage() {
  const t = useT();
  const { can } = useOrg();
  if (!can("ai_conversations:create")) {
    return (
      <Main>
        <PageHeader title={t("assistant.title")} />
        <EmptyState icon="lock" title={t("common.forbidden")} description={t("common.forbiddenHint")} />
      </Main>
    );
  }
  return <Assistant />;
}

function Assistant() {
  const t = useT();
  const { c } = Route.useSearch();
  const navigate = useNavigate({ from: Route.fullPath });
  const list = useQuery(AssistantService.method.listConversations, { pageSize: 50 });
  const open = (id: string | undefined) => navigate({ search: id ? { c: id } : {}, replace: !!id && !c });

  if (list.error && isUnavailable(list.error)) {
    return (
      <Main>
        <PageHeader title={t("assistant.title")} />
        <EmptyState icon="sparkle" title={t("assistant.unavailable")} description={t("assistant.unavailableHint")} />
      </Main>
    );
  }
  const conversations = list.data?.conversations ?? [];
  return (
    <Main wide>
      <PageHeader
        title={t("assistant.title")}
        description={t("assistant.hint")}
        actions={
          <div className="flex items-center gap-2">
            {conversations.length > 0 && (
              <span className="md:hidden">
                <Menu
                  trigger={<Button icon="list">{t("assistant.conversations")}</Button>}
                  items={conversations.map((conv) => ({
                    label: conv.name,
                    icon: conv.id === c ? "check" : undefined,
                    onClick: () => open(conv.id),
                  }))}
                />
              </span>
            )}
            <Button variant="primary" icon="add" onClick={() => open(undefined)}>
              {t("assistant.newConversation")}
            </Button>
          </div>
        }
      />
      <div className="grid gap-6 px-6 md:grid-cols-[16rem_minmax(0,1fr)]">
        <nav aria-label={t("assistant.conversations")} className="hidden md:block">
          <div className="sticky top-4 flex flex-col gap-1">
            <h2 className="px-2 pb-1 text-xs font-medium text-fg-subtle uppercase">{t("assistant.conversations")}</h2>
            {list.error && <QueryError error={list.error} retry={() => list.refetch()} className="mx-0" />}
            {list.isSuccess && conversations.length === 0 && (
              <p className="px-2 text-sm text-fg-muted">{t("assistant.noConversations")}</p>
            )}
            {conversations.map((conv) => (
              <Link
                key={conv.id}
                from={Route.fullPath}
                to="."
                search={{ c: conv.id }}
                aria-current={conv.id === c ? "page" : undefined}
                className={cx(
                  "flex flex-col rounded-md px-2 py-1.5 text-sm hover:bg-fill",
                  conv.id === c && "bg-fill font-medium",
                )}
              >
                <span className="truncate">{conv.name}</span>
                <span className="text-xs text-fg-subtle">
                  <DateTime value={dateOf(conv.updatedAt)} relative />
                </span>
              </Link>
            ))}
          </div>
        </nav>
        <Thread key={c ?? "new"} id={c} onCreated={(id) => open(id)} onDeleted={() => open(undefined)} />
      </div>
    </Main>
  );
}
