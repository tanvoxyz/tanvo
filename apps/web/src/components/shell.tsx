// The console's frame: the sidebar with the organization switcher and the
// navigation, the top bar with search, and the user menu.
import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate, useRouter } from "@tanstack/react-router";
import { AuthService } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { LifecycleState } from "@tanvo/proto/tanvo/cloud/v1/cloud_pb";
import { Avatar } from "@tanvo/ui/avatar";
import { type Command, CommandPalette, useHotkey } from "@tanvo/ui/command";
import { cx } from "@tanvo/ui/cx";
import { useI18n, useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Menu } from "@tanvo/ui/menu";
import { Kbd } from "@tanvo/ui/page";
import { NavGroup, NavItem, Shell, SidebarToggle } from "@tanvo/ui/shell";
import { createContext, type ReactNode, useContext, useEffect, useMemo, useState } from "react";
import { type Destination, footerNavigation, navigation } from "~/components/nav.ts";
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

/** The console frame around the page. */
export function ConsoleShell({ children }: { children: ReactNode }) {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const [collapsed, setCollapsed] = useState(false);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [extra, setExtra] = useState<Command[]>([]);

  useEffect(() => {
    try {
      setCollapsed(localStorage.getItem("tanvo.sidebar") === "collapsed");
    } catch {}
  }, []);
  const toggle = () => {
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
        run: () => navigate({ to: d.to, params: { org: org.id } }),
      })),
      ...extra,
    ];
  }, [org.can, org.id, navigate, t, extra]);

  const sidebar = (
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
          {footerNavigation.map((d) => (
            <NavItem
              key={d.to}
              icon={d.icon}
              label={t(d.label)}
              collapsed={collapsed}
              link={<Link to={d.to} params={{ org: org.id }} />}
            />
          ))}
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

  return (
    <PaletteContext.Provider value={{ open: () => setPaletteOpen(true), setExtra }}>
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:rounded-md focus:bg-surface-raised focus:px-3 focus:py-2"
      >
        Skip to content
      </a>
      <Shell sidebar={sidebar} collapsed={collapsed}>
        <div className="flex h-header shrink-0 items-center gap-2 border-b border-border bg-background px-4">
          <SidebarToggle onClick={toggle} label={collapsed ? t("nav.expandSidebar") : t("nav.collapseSidebar")} />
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
          <UserMenu />
        </div>
        {org.cloud?.state === LifecycleState.READ_ONLY && (
          <div
            role="status"
            className="flex shrink-0 items-center gap-2 border-b border-border bg-warning-subtle px-4 py-2 text-callout text-warning-fg"
          >
            <Icon name="warning" size={16} className="shrink-0" />
            <span>{t("cloud.maintenance")}</span>
          </div>
        )}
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
