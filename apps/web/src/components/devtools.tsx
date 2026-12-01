// The developers panel at the bottom of the console (lib/devtools.tsx): a
// handle dragging its height, the sections as tabs, and the section at
// the panel's place. On phones it fills the screen.
import { Button } from "@tanvo/ui/button";
import { cx } from "@tanvo/ui/cx";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Spinner } from "@tanvo/ui/spinner";
import { toast } from "@tanvo/ui/toast";
import { Tooltip } from "@tanvo/ui/tooltip";
import { Component, type CSSProperties, type ReactNode, Suspense, useRef } from "react";
import { ActivityLogs } from "~/devtools/activity-logs.tsx";
import { ApiKeys } from "~/devtools/api-keys.tsx";
import { ApiLogs } from "~/devtools/api-logs.tsx";
import { Events } from "~/devtools/events.tsx";
import { McpTokens } from "~/devtools/mcp-tokens.tsx";
import { type DevSection, useDeveloperSections } from "~/devtools/sections.ts";
import { Endpoint } from "~/devtools/webhook.tsx";
import { Webhooks } from "~/devtools/webhooks.tsx";
import { panelSize, useDevtools } from "~/lib/devtools.tsx";
import { useOrg } from "~/lib/org.tsx";
import { errorMessage } from "~/lib/query.ts";
import { ListSearchContext } from "./search.tsx";

/** The developers panel, when open. */
export function DevtoolsPanel() {
  const t = useT();
  const dev = useDevtools();
  const org = useOrg();
  const sections = useDeveloperSections().filter((s) => !s.permission || org.can(s.permission));
  if (!dev.open) return null;
  const path = dev.place.path;
  const current = sections.find((s) => path === s.path || path.startsWith(`${s.path}/`));
  // The panel's home is its first section the member may open.
  const section = path === "/" ? sections[0] : current;
  return (
    <section
      aria-label={t("developers.panel")}
      style={{ "--devtools-size": `${dev.full ? 100 : dev.size}dvh` } as CSSProperties}
      className={cx(
        "flex flex-col bg-background",
        // Phones: the whole screen, over the page.
        "fixed inset-0 z-40",
        // Wider: a band under the console, its height the panel's size.
        "md:relative md:inset-auto md:z-20 md:h-(--devtools-size) md:shrink-0 md:border-t md:border-border md:shadow-[0_-12px_32px_-16px_rgb(0_0_0/0.22)]",
      )}
    >
      {!dev.full && <ResizeHandle />}
      <div className="flex h-11 shrink-0 items-center gap-1 border-b border-divider pr-2 pl-3">
        <nav
          aria-label={t("nav.developers")}
          className="flex min-w-0 flex-1 gap-1 overflow-x-auto [scrollbar-width:none]"
        >
          {sections.map((s) => (
            <SectionTab key={s.path} section={s} active={s === section} onClick={() => dev.go(s.path)} />
          ))}
        </nav>
        <Tooltip content={t("developers.panelCopyLink")}>
          <Button
            size="sm"
            variant="ghost"
            icon="link"
            aria-label={t("developers.panelCopyLink")}
            onClick={async () => {
              await navigator.clipboard.writeText(dev.link());
              toast(t("developers.panelLinkCopied"), { type: "success" });
            }}
          />
        </Tooltip>
        <Tooltip content={dev.full ? t("developers.panelRestore") : t("developers.panelMaximize")}>
          <Button
            size="sm"
            variant="ghost"
            icon={dev.full ? "restore" : "maximize"}
            aria-label={dev.full ? t("developers.panelRestore") : t("developers.panelMaximize")}
            aria-pressed={dev.full}
            className="max-md:hidden"
            onClick={() => dev.setFull(!dev.full)}
          />
        </Tooltip>
        <Tooltip content={t("developers.panelClose")}>
          <Button size="sm" variant="ghost" icon="close" aria-label={t("developers.panelClose")} onClick={dev.close} />
        </Tooltip>
      </div>
      <ListSearchContext.Provider
        value={{ q: dev.place.search.q ?? "", setQ: (q) => dev.setSearch({ q: q || undefined }) }}
      >
        <PanelBoundary key={path}>
          <Suspense
            fallback={
              <div className="flex flex-1 items-center justify-center text-fg-subtle">
                <Spinner size={20} label={t("common.loading")} />
              </div>
            }
          >
            {section ? (
              <SectionView path={path === "/" ? section.path : path} />
            ) : (
              <EmptyState icon="lock" title={t("common.forbidden")} description={t("common.forbiddenHint")} />
            )}
          </Suspense>
        </PanelBoundary>
      </ListSearchContext.Provider>
    </section>
  );
}

function SectionTab({ section, active, onClick }: { section: DevSection; active: boolean; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-current={active ? "page" : undefined}
      className={cx(
        "flex h-8 shrink-0 items-center gap-1.5 rounded-md px-2.5 text-callout font-medium transition-colors outline-none",
        "focus-visible:ring-2 focus-visible:ring-focus",
        active ? "bg-fill text-fg [&>svg]:text-accent" : "text-fg-muted hover:bg-fill hover:text-fg",
      )}
    >
      <Icon name={section.icon} size={15} />
      {section.label}
    </button>
  );
}

/** The view at a path of the panel. */
function SectionView({ path }: { path: string }) {
  const t = useT();
  const [, first, id] = path.split("/");
  switch (first) {
    case "api-keys":
      return <ApiKeys />;
    case "mcp-tokens":
      return <McpTokens />;
    case "webhooks":
      return id ? <Endpoint endpointId={id} /> : <Webhooks />;
    case "events":
      return <Events />;
    case "activity-logs":
      return <ActivityLogs />;
    case "api-logs":
      return <ApiLogs />;
    default:
      return <EmptyState icon="developers" title={t("common.notFound")} />;
  }
}

/** The top edge of the panel, dragged or moved with the arrow keys to resize it. */
function ResizeHandle() {
  const t = useT();
  const dev = useDevtools();
  const dragging = useRef(false);
  const sizeAt = (y: number) => ((window.innerHeight - y) / window.innerHeight) * 100;
  return (
    // biome-ignore lint/a11y/useSemanticElements: a window splitter is a focusable separator (WAI-ARIA).
    <div
      role="separator"
      aria-orientation="horizontal"
      aria-label={t("developers.panelResize")}
      aria-valuemin={panelSize.min}
      aria-valuemax={panelSize.max}
      aria-valuenow={dev.size}
      tabIndex={0}
      className="group absolute inset-x-0 -top-1.5 z-10 hidden h-3 cursor-row-resize touch-none outline-none md:block"
      onPointerDown={(e) => {
        dragging.current = true;
        e.currentTarget.setPointerCapture(e.pointerId);
      }}
      onPointerMove={(e) => {
        if (dragging.current) dev.setSize(sizeAt(e.clientY));
      }}
      onPointerUp={() => {
        dragging.current = false;
      }}
      onKeyDown={(e) => {
        if (e.key === "ArrowUp") dev.setSize(dev.size + 5);
        else if (e.key === "ArrowDown") dev.setSize(dev.size - 5);
        else return;
        e.preventDefault();
      }}
    >
      <div className="absolute inset-x-0 top-1.5 h-0.5 bg-accent opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100 group-active:opacity-100" />
      <div className="mx-auto mt-0.5 h-1 w-10 rounded-full bg-border-strong" />
    </div>
  );
}

/** Shows a view of the panel that failed, instead of taking the console down with it. */
class PanelBoundary extends Component<{ children: ReactNode }, { error?: unknown }> {
  state: { error?: unknown } = {};
  static getDerivedStateFromError(error: unknown) {
    return { error };
  }
  render() {
    if (this.state.error === undefined) return this.props.children;
    return <PanelError error={this.state.error} />;
  }
}

function PanelError({ error }: { error: unknown }) {
  const t = useT();
  return <EmptyState icon="warning" title={t("developers.panelError")} description={errorMessage(error)} />;
}
