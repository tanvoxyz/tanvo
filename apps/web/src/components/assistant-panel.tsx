// The assistant beside the page (lib/assistant.tsx): a conversation in a
// panel at the end of the console, which knows the page the member is on
// so that "this customer" or "these invoices" mean what is in view. It
// slides in from the end; on phones it fills the screen.
import { useQuery } from "@connectrpc/connect-query";
import { useLocation } from "@tanstack/react-router";
import { AssistantService } from "@tanvo/proto/tanvo/assistant/v1/assistant_pb";
import { Button } from "@tanvo/ui/button";
import { cx } from "@tanvo/ui/cx";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Menu } from "@tanvo/ui/menu";
import { ButtonLink } from "~/components/link.tsx";
import { useAssistantPanel } from "~/lib/assistant.tsx";
import { useOrg } from "~/lib/org.tsx";
import { isUnavailable, Thread } from "~/routes/o/$org/assistant/-thread.tsx";
import { usePresence } from "./devtools.tsx";

/**
 * The page the member is on, as the assistant's context: its path in the
 * organization with its search, and the title of the page.
 */
function pageContext(pathname: string, search: string): string {
  const path = pathname.replace(/^\/o\/[^/]+/, "") || "/";
  const title = document.querySelector("#main h1")?.textContent?.trim();
  return [`${path}${search}`, title].filter(Boolean).join(": ").slice(0, 1000);
}

/** The assistant panel, while open or closing; none on the assistant's own page. */
export function AssistantPanel() {
  const panel = useAssistantPanel();
  const org = useOrg();
  const { pathname } = useLocation();
  const own = pathname.startsWith(`/o/${org.id}/assistant`);
  const presence = usePresence(panel.open && !own);
  if (!presence.mounted || !org.can("ai_conversations:create")) return null;
  return <Panel shown={presence.shown} />;
}

function Panel({ shown }: { shown: boolean }) {
  const t = useT();
  const org = useOrg();
  const panel = useAssistantPanel();
  const location = useLocation();
  const list = useQuery(AssistantService.method.listConversations, { pageSize: 20 });
  const conversations = list.data?.conversations ?? [];
  const unavailable = list.error && isUnavailable(list.error);
  const page = () => pageContext(location.pathname, location.searchStr);
  return (
    <aside
      aria-label={t("assistant.title")}
      className={cx(
        "flex shrink-0 flex-col overflow-hidden bg-background transition-[width,translate] duration-200 ease-standard motion-reduce:transition-none",
        "max-md:fixed max-md:inset-0 max-md:z-50",
        "md:border-l md:border-border",
        shown ? "md:w-[26rem] max-md:translate-x-0" : "md:w-0 max-md:translate-x-full",
      )}
    >
      <div className="flex min-h-0 w-full flex-1 flex-col md:w-[26rem]">
        <div className="flex h-header shrink-0 items-center gap-1 border-b border-border px-3">
          <Icon name="sparkle" className="text-accent" />
          <h2 className="ml-1 flex-1 truncate font-medium text-fg">{t("assistant.title")}</h2>
          {conversations.length > 0 && (
            <Menu
              trigger={<Button size="sm" variant="ghost" icon="list" aria-label={t("assistant.conversations")} />}
              items={[
                { group: t("assistant.conversations") },
                ...conversations.map((c) => ({
                  label: <span className="block max-w-64 truncate">{c.name}</span>,
                  icon: c.id === panel.conversation ? ("check" as const) : undefined,
                  onClick: () => panel.setConversation(c.id),
                })),
              ]}
            />
          )}
          <Button
            size="sm"
            variant="ghost"
            icon="add"
            aria-label={t("assistant.newConversation")}
            onClick={() => panel.setConversation(undefined)}
          />
          <ButtonLink
            size="sm"
            variant="ghost"
            icon="maximize"
            aria-label={t("assistant.openPage")}
            to="/o/$org/assistant"
            params={{ org: org.id }}
            search={panel.conversation ? { c: panel.conversation } : {}}
          />
          <Button size="sm" variant="ghost" icon="close" aria-label={t("assistant.closePanel")} onClick={panel.close} />
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto px-4">
          {unavailable ? (
            <EmptyState
              compact
              icon="sparkle"
              title={t("assistant.unavailable")}
              description={t("assistant.unavailableHint")}
            />
          ) : (
            <Thread
              key={panel.conversation ?? "new"}
              id={panel.conversation}
              page={page}
              compact
              onCreated={panel.setConversation}
              onDeleted={() => panel.setConversation(undefined)}
            />
          )}
        </div>
      </div>
    </aside>
  );
}
