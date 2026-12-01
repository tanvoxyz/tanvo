// The developers panel: the developers area opens in a panel at the bottom
// of the console, over whatever page is open, as an inspector beside the
// work. Its place is its own, not the page's URL: a path such as
// "/webhooks/<id>" and a search, kept for the browser tab in
// sessionStorage, so that navigating the page leaves the panel as it is. A
// link reopens it with ?devtools=<path?search> on any console URL.
import { useRouter } from "@tanstack/react-router";
import { createContext, type ReactNode, useCallback, useContext, useEffect, useMemo, useState } from "react";

/** The search parameter of a console URL that opens the panel at a place. */
export const devtoolsParam = "devtools";

/** The panel's height bounds and default, in percent of the window. */
export const panelSize = { min: 20, max: 88, initial: 40 } as const;

const stateKey = "tanvo.devtools";
const sizeKey = "tanvo.devtools.size";

/** A place in the panel: a path under the developers area and its search. */
export type DevtoolsPlace = { path: string; search: Record<string, string> };

/** Parses "/webhooks/x?status=failed" into a place; the path is normalized to start with "/" and end without one. */
export function parsePlace(to: string): DevtoolsPlace {
  const i = to.indexOf("?");
  const raw = i < 0 ? to : to.slice(0, i);
  const path = `/${raw.split("/").filter(Boolean).join("/")}`;
  const search: Record<string, string> = {};
  if (i >= 0) for (const [k, v] of new URLSearchParams(to.slice(i + 1))) if (v) search[k] = v;
  return { path, search };
}

/** Formats a place as parsePlace reads it. */
export function formatPlace(place: DevtoolsPlace): string {
  const q = new URLSearchParams(place.search).toString();
  return q ? `${place.path}?${q}` : place.path;
}

/** The developers panel of the console. */
export type Devtools = {
  /** Whether the panel is shown. */
  open: boolean;
  /** Where the panel is. */
  place: DevtoolsPlace;
  /** Opens the panel, at to ("/events?code=x") when given. */
  show: (to?: string) => void;
  /** Opens or closes the panel. */
  toggle: () => void;
  /** Closes the panel. */
  close: () => void;
  /** Moves the panel to to. */
  go: (to: string) => void;
  /** Changes the search of the panel's place; an empty value removes its key. */
  setSearch: (patch: Record<string, string | undefined>) => void;
  /** The panel's height in percent of the window. */
  size: number;
  setSize: (size: number) => void;
  /** Whether the panel fills the window. */
  full: boolean;
  setFull: (full: boolean) => void;
  /** The URL of the current page with the panel open at its place. */
  link: () => string;
};

const DevtoolsContext = createContext<Devtools | null>(null);

/** The developers panel; only inside DevtoolsProvider. */
export function useDevtools(): Devtools {
  const ctx = useContext(DevtoolsContext);
  if (!ctx) throw new Error("useDevtools outside DevtoolsProvider");
  return ctx;
}

type Saved = { org: string; open: boolean; to: string };

/** Holds the panel of organization org's console. */
export function DevtoolsProvider({ org, children }: { org: string; children: ReactNode }) {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [place, setPlace] = useState<DevtoolsPlace>({ path: "/", search: {} });
  const [size, setSizeState] = useState<number>(panelSize.initial);
  const [full, setFull] = useState(false);
  const [restored, setRestored] = useState(false);

  // Restores the panel of this browser tab, then opens a ?devtools= link,
  // removing the parameter from the address.
  useEffect(() => {
    try {
      const saved = JSON.parse(sessionStorage.getItem(stateKey) ?? "null") as Saved | null;
      if (saved && saved.org === org) {
        setOpen(saved.open);
        setPlace(parsePlace(saved.to));
      } else {
        setOpen(false);
        setPlace({ path: "/", search: {} });
      }
      const n = Number(localStorage.getItem(sizeKey));
      if (n >= panelSize.min && n <= panelSize.max) setSizeState(n);
    } catch {}
    const url = new URL(window.location.href);
    const to = url.searchParams.get(devtoolsParam);
    if (to !== null) {
      setPlace(parsePlace(to));
      setOpen(true);
      url.searchParams.delete(devtoolsParam);
      router.history.replace(`${url.pathname}${url.search}${url.hash}`);
    }
    setRestored(true);
  }, [org, router]);

  useEffect(() => {
    if (!restored) return;
    try {
      sessionStorage.setItem(stateKey, JSON.stringify({ org, open, to: formatPlace(place) } satisfies Saved));
    } catch {}
  }, [restored, org, open, place]);

  const setSize = useCallback((n: number) => {
    const v = Math.round(Math.min(panelSize.max, Math.max(panelSize.min, n)));
    setSizeState(v);
    try {
      localStorage.setItem(sizeKey, String(v));
    } catch {}
  }, []);

  const value = useMemo<Devtools>(
    () => ({
      open,
      place,
      show: (to) => {
        if (to !== undefined) setPlace(parsePlace(to));
        setOpen(true);
      },
      toggle: () => setOpen((o) => !o),
      close: () => {
        setOpen(false);
        setFull(false);
      },
      go: (to) => setPlace(parsePlace(to)),
      setSearch: (patch) =>
        setPlace((p) => {
          const search = { ...p.search };
          for (const [k, v] of Object.entries(patch)) {
            if (v) search[k] = v;
            else delete search[k];
          }
          return { path: p.path, search };
        }),
      size,
      setSize,
      full,
      setFull,
      link: () => {
        const url = new URL(window.location.href);
        url.searchParams.set(devtoolsParam, formatPlace(place));
        return url.toString();
      },
    }),
    [open, place, size, setSize, full],
  );
  return <DevtoolsContext.Provider value={value}>{children}</DevtoolsContext.Provider>;
}

/**
 * The search of the panel's place, validated by validate, and a function
 * changing it, as Route.useSearch and a search navigation give a page.
 */
export function useDevtoolsSearch<S extends Record<string, string | undefined>>(
  validate: (search: Record<string, unknown>) => S,
): [S, (patch: Partial<S>) => void] {
  const dev = useDevtools();
  const search = useMemo(() => validate(dev.place.search), [validate, dev.place.search]);
  return [search, dev.setSearch as (patch: Partial<S>) => void];
}
