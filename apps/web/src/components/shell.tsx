// The console's frame: the sidebar with the organization switcher and the
// navigation, the top bar with search, and the user menu. While a settings
// page is open the sidebar shows the settings' sections instead, under a
// button back to the page open before them. A page in focus mode (a form)
// replaces the sidebar and the top bar with its own bar.
import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { Link, useLocation, useMatches, useNavigate, useRouter } from "@tanstack/react-router";
import { AuthService } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { LifecycleState } from "@tanvo/proto/tanvo/cloud/v1/cloud_pb";
import { Avatar } from "@tanvo/ui/avatar";
import { Button } from "@tanvo/ui/button";
import { type Command, CommandPalette, useHotkey } from "@tanvo/ui/command";
import { cx } from "@tanvo/ui/cx";
import { useI18n, useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Menu } from "@tanvo/ui/menu";
import { Kbd } from "@tanvo/ui/page";
import { NavGroup, NavItem, Shell, SidebarToggle } from "@tanvo/ui/shell";
import { createContext, type ReactNode, useContext, useEffect, useMemo, useRef, useState } from "react";
import { AssistantPanel } from "~/components/assistant-panel.tsx";
import { DevtoolsPanel } from "~/components/devtools.tsx";
import { type Destination, footerNavigation, navigation } from "~/components/nav.ts";
import { useSettingsSections } from "~/components/settings-nav.ts";
import { useDeveloperSections } from "~/devtools/sections.ts";
import { AssistantProvider, useAssistantPanel } from "~/lib/assistant.tsx";
import { DevtoolsProvider, useDevtools } from "~/lib/devtools.tsx";
import { useOrg } from "~/lib/org.tsx";
import {
  type Density,
  densityCookie,
  localeCookie,
  readPrefs,
  savePref,
  type Theme,
  themeCookie,
} from "~/lib/prefs.ts";
import { announceSession } from "~/lib/session-sync.ts";

const languages = [
  { value: "en", label: "English" },
  { value: "zh-Hans", label: "简体中文" },
  { value: "zh-Hant", label: "繁體中文" },
] as const;

/** Commands that pages add to the palette while they are shown. */
const PaletteContext = createContext<{ open: () => void; setExtra: (commands: Command[]) => void }>({
  open: () => {},
  setExtra: () => {},
});

/** Opens the command palette. */
export function usePalette() {
  return useContext(PaletteContext);
}

function visible(items: Destination[], can: (p: string) => boolean) {
  return items.filter((d) => !d.permission || can(d.permission));
}

/** The path of the developers area: a nav item opening the developers panel. */
const developersPath = "/o/$org/developers";

const backKey = "tanvo.settings.back";

/**
 * Whether a settings page is open, and the URL the settings' back button
 * returns to: the last console page open before them, kept for the
 * browser tab so that reloading a settings page keeps it; else home.
 */
function useSettingsMode(org: string): { inSettings: boolean; back: string } {
  const location = useLocation();
  const base = `/o/${org}/settings`;
  const inSettings = location.pathname === base || location.pathname.startsWith(`${base}/`);
  const home = `/o/${org}`;
  const back = useRef(home);
  const [backHref, setBackHref] = useState(home);
  useEffect(() => {
    if (!inSettings) {
      back.current = location.href;
      try {
        sessionStorage.setItem(backKey, JSON.stringify({ org, href: location.href }));
      } catch {}
      return;
    }
    if (back.current === home) {
      try {
        const saved = JSON.parse(sessionStorage.getItem(backKey) ?? "null") as { org: string; href: string } | null;
        if (saved?.org === org) back.current = saved.href;
      } catch {}
    }
    setBackHref(back.current);
  }, [inSettings, location.href, org, home]);
  return { inSettings, back: inSettings ? backHref : home };
}

/** Whether the window is at least the md breakpoint (the sidebar a column, not a drawer). */
function useWide(): boolean {
  const [wide, setWide] = useState(true);
  useEffect(() => {
    const mq = window.matchMedia("(min-width: 48rem)");
    setWide(mq.matches);
    const on = () => setWide(mq.matches);
    mq.addEventListener("change", on);
    return () => mq.removeEventListener("change", on);
  }, []);
  return wide;
}

/** The console frame around the page. */
export function ConsoleShell({ children }: { children: ReactNode }) {
  const org = useOrg();
  return (
    <DevtoolsProvider org={org.id}>
      <AssistantProvider org={org.id}>
        <Frame>{children}</Frame>
      </AssistantProvider>
    </DevtoolsProvider>
  );
}

function Frame({ children }: { children: ReactNode }) {
  const t = useT();
  const org = useOrg();
  const dev = useDevtools();
  const devSections = useDeveloperSections();
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const { inSettings, back } = useSettingsMode(org.id);
  const focus = useMatches({ select: (ms) => ms.some((m) => m.staticData?.focus) });
  const settingsSections = useSettingsSections();
  const wide = useWide();
  const [collapsedPref, setCollapsed] = useState(false);
  // The rail of icons is the wide sidebar's; the phones' drawer is always full.
  const collapsed = collapsedPref && wide;
  const [drawer, setDrawer] = useState(false);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [extra, setExtra] = useState<Command[]>([]);

  useEffect(() => {
    try {
      setCollapsed(localStorage.getItem("tanvo.sidebar") === "collapsed");
    } catch {}
  }, []);
  // The drawer closes on navigation, on Escape and when the window widens.
  // biome-ignore lint/correctness/useExhaustiveDependencies: pathname is the trigger
  useEffect(() => setDrawer(false), [pathname, wide]);
  useEffect(() => {
    if (!drawer) return;
    const on = (e: KeyboardEvent) => e.key === "Escape" && setDrawer(false);
    window.addEventListener("keydown", on);
    return () => window.removeEventListener("keydown", on);
  }, [drawer]);
  const toggle = () => {
    if (!wide) return setDrawer((d) => !d);
    setCollapsed((c) => {
      try {
        localStorage.setItem("tanvo.sidebar", c ? "expanded" : "collapsed");
      } catch {}
      return !c;
    });
  };
  useHotkey("k", () => setPaletteOpen((o) => !o));

  const commands = useMemo<Command[]>(() => {
    const pages = [...navigation.flatMap((g) => g.items), ...footerNavigation];
    return [
      ...visible(pages, org.can).map((d) => ({
        id: d.to,
        label: t(d.label),
        group: t("nav.commandPages"),
        icon: d.icon,
        // The path segment matches English input in every locale.
        keywords: [d.to.split("/").pop()?.replaceAll("-", " ") ?? "", ...(d.keywords ?? [])],
        run: () => (d.to === developersPath ? dev.show() : navigate({ to: d.to, params: { org: org.id } })),
      })),
      // Each section of the developers panel, opened in the panel.
      ...devSections
        .filter((s) => !s.permission || org.can(s.permission))
        .map((s) => ({
          id: `devtools:${s.path}`,
          label: s.label,
          group: t("nav.developers"),
          icon: s.icon,
          keywords: [s.path.slice(1).replaceAll("-", " ")],
          run: () => dev.show(s.path),
        })),
      ...extra,
    ];
  }, [org.can, org.id, navigate, t, extra, dev.show, devSections]);

  const settingsSidebar = (
    <>
      <div className="flex h-header shrink-0 items-center px-3">
        <div className="flex min-w-0 flex-1 flex-col">
          <NavItem
            icon="arrowLeft"
            label={t("nav.exitSettings")}
            collapsed={collapsed}
            link={<button type="button" onClick={() => void navigate({ href: back })} />}
          />
        </div>
      </div>
      <nav
        aria-label={t("nav.settingsNavigation")}
        className="flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto px-3 pb-3"
      >
        {!collapsed && <div className="px-2.5 pt-1 text-title-3 text-fg">{t("nav.settings")}</div>}
        {settingsSections.map((group) => (
          <NavGroup key={group.label} label={group.label}>
            {group.items.map((item) => (
              <NavItem
                key={item.to}
                icon={item.icon}
                label={item.label}
                collapsed={collapsed}
                link={<Link to={item.to} params={{ org: org.id }} activeOptions={{ exact: false }} />}
              />
            ))}
          </NavGroup>
        ))}
      </nav>
    </>
  );

  const sidebar = inSettings ? (
    settingsSidebar
  ) : (
    <>
      <div className="flex h-header shrink-0 items-center gap-1 px-3">
        <OrgSwitcher collapsed={collapsed} />
      </div>
      <nav aria-label={t("nav.navigation")} className="flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto px-3 pb-3">
        {navigation.map((group) => {
          const items = visible(group.items, org.can);
          if (items.length === 0) return null;
          return (
            <NavGroup key={group.label ?? "main"} label={group.label && t(group.label)}>
              {items.map((d) => (
                <NavItem
                  key={d.to}
                  icon={d.icon}
                  label={t(d.label)}
                  collapsed={collapsed}
                  link={<Link to={d.to} params={{ org: org.id }} activeOptions={{ exact: d.to === "/o/$org" }} />}
                />
              ))}
            </NavGroup>
          );
        })}
        <div className="mt-auto flex flex-col gap-px pt-4">
          {footerNavigation.map((d) =>
            d.to === developersPath ? (
              <NavItem
                key={d.to}
                icon={d.icon}
                label={t(d.label)}
                collapsed={collapsed}
                link={
                  <button
                    type="button"
                    aria-pressed={dev.open}
                    data-status={dev.open ? "active" : undefined}
                    onClick={() => {
                      dev.toggle();
                      setDrawer(false);
                    }}
                  />
                }
              />
            ) : (
              <NavItem
                key={d.to}
                icon={d.icon}
                label={t(d.label)}
                collapsed={collapsed}
                link={<Link to={d.to} params={{ org: org.id }} />}
              />
            ),
          )}
          <NavItem
            icon="docs"
            label={t("nav.docs")}
            collapsed={collapsed}
            link={<a href="/docs" target="_blank" rel="noreferrer" />}
          />
        </div>
      </nav>
    </>
  );

  const readOnly = org.cloud?.state === LifecycleState.READ_ONLY && (
    <div
      role="status"
      className="flex shrink-0 items-center gap-2 border-b border-border bg-warning-subtle px-4 py-2 text-callout text-warning-fg"
    >
      <Icon name="warning" size={16} className="shrink-0" />
      <span>{t("cloud.maintenance")}</span>
    </div>
  );

  if (focus)
    return (
      <PaletteContext.Provider value={{ open: () => setPaletteOpen(true), setExtra }}>
        <div className="flex h-dvh flex-col overflow-hidden bg-background">
          {readOnly}
          {children}
          <DevtoolsPanel />
        </div>
        <CommandPalette open={paletteOpen} onOpenChange={setPaletteOpen} commands={commands} />
      </PaletteContext.Provider>
    );

  return (
    <PaletteContext.Provider value={{ open: () => setPaletteOpen(true), setExtra }}>
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:rounded-md focus:bg-surface-raised focus:px-3 focus:py-2"
      >
        Skip to content
      </a>
      <Shell
        sidebar={sidebar}
        collapsed={collapsed}
        panel={<DevtoolsPanel />}
        aside={<AssistantPanel />}
        drawerOpen={drawer}
        onDrawerClose={() => setDrawer(false)}
        drawerLabel={t("nav.closeNavigation")}
      >
        <div className="flex h-header shrink-0 items-center gap-2 border-b border-border bg-background px-4">
          <SidebarToggle
            onClick={toggle}
            expanded={wide ? undefined : drawer}
            label={
              !wide
                ? t(drawer ? "nav.closeNavigation" : "nav.openNavigation")
                : collapsed
                  ? t("nav.expandSidebar")
                  : t("nav.collapseSidebar")
            }
          />
          <button
            type="button"
            onClick={() => setPaletteOpen(true)}
            className="flex h-8 w-full max-w-sm items-center gap-2 rounded-md border border-border bg-surface-raised px-2.5 text-callout text-fg-subtle shadow-sm transition-colors hover:border-border-strong"
          >
            <Icon name="search" size={14} />
            <span className="flex-1 text-left">{t("nav.command")}</span>
            <Kbd>⌘K</Kbd>
          </button>
          <div className="flex-1" />
          <AssistantToggle />
          <UserMenu />
        </div>
        {readOnly}
        {children}
      </Shell>
      <CommandPalette open={paletteOpen} onOpenChange={setPaletteOpen} commands={commands} />
    </PaletteContext.Provider>
  );
}

function OrgSwitcher({ collapsed }: { collapsed: boolean }) {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const name = org.access.organizationName;
  return (
    <Menu
      align="start"
      className="w-64"
      trigger={
        <button
          type="button"
          aria-label={t("nav.switchOrganization")}
          className={cx(
            "flex h-9 min-w-0 flex-1 items-center gap-2 rounded-md px-1.5 text-left hover:bg-fill",
            collapsed && "justify-center",
          )}
        >
          <Avatar name={name} size={24} square brand />
          {!collapsed && (
            <>
              <span className="min-w-0 flex-1 truncate text-body font-semibold text-fg">{name}</span>
              <Icon name="chevronUpDown" size={14} className="text-fg-subtle" />
            </>
          )}
        </button>
      }
      items={[
        { group: t("nav.organizations") },
        ...org.organizations.map((o) => {
          const region = org.regionOf(o.organizationId);
          return {
            label: (
              <span className="flex min-w-0 flex-1 items-center gap-2">
                <Avatar name={o.organizationName} size={20} square />
                <span className="truncate">{o.organizationName}</span>
                {region && (
                  <span className="ml-auto shrink-0 font-mono text-caption text-fg-subtle uppercase">{region}</span>
                )}
                {o.organizationId === org.id && (
                  <Icon name="check" size={14} className={cx("shrink-0 text-accent-fg", !region && "ml-auto")} />
                )}
              </span>
            ),
            onClick: () => navigate({ to: "/o/$org", params: { org: o.organizationId } }),
          };
        }),
        ...(org.cloud
          ? [
              "separator" as const,
              {
                label: t("cloud.newOrganization"),
                icon: "add" as const,
                onClick: () => navigate({ to: "/organizations/new" }),
              },
            ]
          : []),
      ]}
    />
  );
}

function UserMenu() {
  const t = useT();
  const { locale } = useI18n();
  const org = useOrg();
  const router = useRouter();
  const signOut = useMutation(AuthService.method.signOut);
  const queryClient = useQueryClient();
  const prefs = readPrefs();
  const name = org.user?.name || org.user?.email || "";
  const set = (cookie: string, value: string) => {
    savePref(cookie, value);
    router.invalidate();
  };
  const themes: [Theme, string][] = [
    ["system", t("nav.themeSystem")],
    ["light", t("nav.themeLight")],
    ["dark", t("nav.themeDark")],
  ];
  const densities: [Density, string][] = [
    ["comfortable", t("nav.densityComfortable")],
    ["compact", t("nav.densityCompact")],
  ];
  const check = (on: boolean) => (on ? <Icon name="check" size={14} className="ml-auto text-accent-fg" /> : null);
  return (
    <Menu
      className="w-60"
      trigger={
        <button type="button" aria-label={t("nav.userMenu", { name })} className="rounded-full outline-offset-2">
          <Avatar name={name} size={30} />
        </button>
      }
      items={[
        {
          group: (
            <span className="flex flex-col normal-case">
              <span className="text-body font-medium text-fg">{org.user?.name || org.user?.email}</span>
              {org.user?.name && <span className="text-caption text-fg-muted">{org.user.email}</span>}
            </span>
          ),
        },
        "separator",
        { group: t("nav.theme") },
        ...themes.map(([v, label]) => ({
          label: (
            <span className="flex w-full items-center">
              {label}
              {check(prefs.theme === v)}
            </span>
          ),
          icon: v === "system" ? ("system" as const) : v === "light" ? ("light" as const) : ("dark" as const),
          onClick: () => set(themeCookie, v),
        })),
        { group: t("nav.density") },
        ...densities.map(([v, label]) => ({
          label: (
            <span className="flex w-full items-center">
              {label}
              {check(prefs.density === v)}
            </span>
          ),
          icon: v === "compact" ? ("list" as const) : ("columns" as const),
          onClick: () => set(densityCookie, v),
        })),
        { group: t("nav.language") },
        ...languages.map((l) => ({
          label: (
            <span className="flex w-full items-center">
              {l.label}
              {check(locale === l.value)}
            </span>
          ),
          icon: "language" as const,
          onClick: () => set(localeCookie, l.value),
        })),
        "separator",
        {
          label: t("nav.signOut"),
          icon: "signOut",
          onClick: async () => {
            await signOut.mutateAsync({});
            announceSession("signed-out");
            queryClient.clear();
            location.assign("/sign-in");
          },
        },
      ]}
    />
  );
}

/** The top bar's button opening and closing the assistant beside the page. */
function AssistantToggle() {
  const t = useT();
  const org = useOrg();
  const panel = useAssistantPanel();
  const { pathname } = useLocation();
  if (!org.can("ai_conversations:create") || pathname.startsWith(`/o/${org.id}/assistant`)) return null;
  return (
    <Button
      size="sm"
      variant={panel.open ? "secondary" : "ghost"}
      icon="sparkle"
      aria-pressed={panel.open}
      tooltip={`${t("assistant.askAssistant")} (⌘J)`}
      onClick={panel.toggle}
    >
      {t("assistant.title")}
    </Button>
  );
}
