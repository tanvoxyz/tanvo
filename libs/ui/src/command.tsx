// The command palette: search and jump to pages and actions with ⌘K.
import { Dialog } from "@base-ui/react/dialog";
import { type ReactNode, useEffect, useMemo, useRef, useState } from "react";
import { cx } from "./cx.tsx";
import { useT } from "./i18n.tsx";
import { Icon, type IconName } from "./icon.tsx";
import { Kbd } from "./page.tsx";

/** A command of the palette. */
export type Command = {
  id: string;
  label: string;
  /** The group the command is listed under. */
  group: string;
  icon?: IconName;
  /** More words the search matches. */
  keywords?: readonly string[];
  /** A second line, such as an ID or an email. */
  hint?: ReactNode;
  shortcut?: string;
  run: () => void;
};

/** Calls handler on mod+key (⌘ on Apple platforms, Ctrl elsewhere). */
export function useHotkey(key: string, handler: () => void) {
  const ref = useRef(handler);
  ref.current = handler;
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === key) {
        e.preventDefault();
        ref.current();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [key]);
}

// Scores label against the query: prefix matches first, then word
// prefixes, then substrings, then subsequences; 0 is no match.
function score(c: Command, q: string): number {
  if (!q) return 1;
  const texts = [c.label, ...(c.keywords ?? [])].map((s) => s.toLowerCase());
  let best = 0;
  for (const s of texts) {
    if (s.startsWith(q)) best = Math.max(best, 4);
    else if (s.split(/[\s/_-]+/).some((w) => w.startsWith(q))) best = Math.max(best, 3);
    else if (s.includes(q)) best = Math.max(best, 2);
    else {
      let i = 0;
      for (const ch of s) if (ch === q[i]) i++;
      if (i === q.length) best = Math.max(best, 1);
    }
  }
  return best;
}

/** The command palette over commands; onQueryChange searches more (customers, invoices) on the server. */
export function CommandPalette({
  open,
  onOpenChange,
  commands,
  onQueryChange,
  footer,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  commands: readonly Command[];
  onQueryChange?: (query: string) => void;
  footer?: ReactNode;
}) {
  const t = useT();
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const listRef = useRef<HTMLDivElement>(null);
  const q = query.trim().toLowerCase();
  const results = useMemo(
    () =>
      commands
        .map((c, i) => ({ c, s: score(c, q), i }))
        .filter((r) => r.s > 0)
        .sort((a, b) => b.s - a.s || a.i - b.i)
        .slice(0, 50)
        .map((r) => r.c),
    [commands, q],
  );
  // Grouped in the order of each group's best result.
  const groups = useMemo(() => {
    const m = new Map<string, Command[]>();
    for (const c of results) m.set(c.group, [...(m.get(c.group) ?? []), c]);
    return [...m];
  }, [results]);
  const flat = groups.flatMap(([, cs]) => cs);

  useEffect(() => {
    if (!open) {
      setQuery("");
      onQueryChange?.("");
    }
  }, [open, onQueryChange]);
  // biome-ignore lint/correctness/useExhaustiveDependencies: resets the highlight whenever the query changes
  useEffect(() => setActive(0), [q]);
  useEffect(() => {
    listRef.current?.querySelector(`[data-index="${active}"]`)?.scrollIntoView({ block: "nearest" });
  }, [active]);

  const run = (c: Command | undefined) => {
    if (!c) return;
    onOpenChange(false);
    c.run();
  };

  return (
    <Dialog.Root open={open} onOpenChange={(o) => onOpenChange(o)}>
      <Dialog.Portal>
        <Dialog.Backdrop className="fixed inset-0 z-40 bg-scrim transition-opacity duration-150 data-ending-style:opacity-0 data-starting-style:opacity-0" />
        <Dialog.Popup
          aria-label={t("common.commandPalette")}
          className="fixed top-[12vh] left-1/2 z-50 flex max-h-[min(36rem,76vh)] w-[38rem] max-w-[calc(100vw-2rem)] -translate-x-1/2 flex-col overflow-hidden rounded-lg border border-border bg-surface-raised shadow-lg outline-none transition-[transform,opacity] duration-150 data-ending-style:scale-[0.98] data-ending-style:opacity-0 data-starting-style:scale-[0.98] data-starting-style:opacity-0"
        >
          <div className="flex items-center gap-2.5 border-b border-divider px-4">
            <Icon name="search" size={18} className="text-fg-subtle" />
            <input
              // biome-ignore lint/a11y/noAutofocus: the palette exists to be typed into.
              autoFocus
              value={query}
              onChange={(e) => {
                setQuery(e.target.value);
                onQueryChange?.(e.target.value);
              }}
              onKeyDown={(e) => {
                if (e.key === "ArrowDown") {
                  e.preventDefault();
                  setActive((a) => Math.min(a + 1, flat.length - 1));
                } else if (e.key === "ArrowUp") {
                  e.preventDefault();
                  setActive((a) => Math.max(a - 1, 0));
                } else if (e.key === "Enter") {
                  e.preventDefault();
                  run(flat[active]);
                }
              }}
              placeholder={t("common.commandPlaceholder")}
              role="combobox"
              aria-expanded
              aria-controls="tanvo-command-list"
              aria-activedescendant={flat[active] ? `tanvo-command-${flat[active].id}` : undefined}
              className="h-13 min-w-0 flex-1 bg-transparent text-body text-fg outline-none placeholder:text-fg-subtle"
            />
            <Kbd>esc</Kbd>
          </div>
          <div ref={listRef} id="tanvo-command-list" role="listbox" className="min-h-0 flex-1 overflow-y-auto p-2">
            {flat.length === 0 && (
              <div className="px-3 py-8 text-center text-callout text-fg-muted">{t("common.noResults")}</div>
            )}
            {(() => {
              let index = 0;
              return groups.map(([group, cs]) => (
                // biome-ignore lint/a11y/useSemanticElements: a listbox group, not a form fieldset.
                <div key={group} role="group" aria-label={group} className="pb-1">
                  <div className="px-2.5 pt-2 pb-1 text-overline text-fg-subtle uppercase">{group}</div>
                  {cs.map((c) => {
                    const i = index++;
                    return (
                      <div
                        key={c.id}
                        id={`tanvo-command-${c.id}`}
                        role="option"
                        tabIndex={-1}
                        aria-selected={i === active}
                        data-index={i}
                        onMouseMove={() => setActive(i)}
                        onClick={() => run(c)}
                        onKeyDown={() => {}}
                        className={cx(
                          "flex h-10 cursor-default items-center gap-3 rounded-md px-2.5 text-body text-fg",
                          i === active && "bg-fill",
                        )}
                      >
                        <Icon name={c.icon ?? "arrowRight"} className="text-fg-muted" />
                        <span className="truncate">{c.label}</span>
                        {c.hint && <span className="truncate text-caption text-fg-subtle">{c.hint}</span>}
                        <span className="flex-1" />
                        {c.shortcut && <Kbd>{c.shortcut}</Kbd>}
                      </div>
                    );
                  })}
                </div>
              ));
            })()}
          </div>
          <div className="flex items-center justify-between border-t border-divider px-4 py-2 text-caption text-fg-subtle">
            <span>{t("common.commandHint")}</span>
            {footer}
          </div>
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
