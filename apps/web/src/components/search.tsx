// The search field of a list, kept in the page's URL as ?q=, or in the
// place of the panel the list is in (ListSearchContext).
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { createContext, useContext, useEffect, useState } from "react";

/** Where the lists inside it keep their search instead of the page's URL. */
export const ListSearchContext = createContext<{ q: string; setQ: (q: string) => void } | null>(null);

/** Validates the search params of a list page: q, the search. */
export function listSearch(search: Record<string, unknown>): { q?: string } {
  return typeof search.q === "string" && search.q ? { q: search.q } : {};
}

/** The search of the page's URL. */
export function useListSearch(): string {
  const ctx = useContext(ListSearchContext);
  const { q } = useSearch({ strict: false }) as { q?: string };
  return ctx ? ctx.q : (q ?? "");
}

/** A search field writing ?q= after typing pauses. */
export function SearchField({ placeholder, className }: { placeholder?: string; className?: string }) {
  const t = useT();
  const ctx = useContext(ListSearchContext);
  const q = useListSearch();
  const navigate = useNavigate();
  const [value, setValue] = useState(q);
  useEffect(() => setValue(q), [q]);
  useEffect(() => {
    if (value === q) return;
    const timer = setTimeout(() => {
      if (ctx) return ctx.setQ(value);
      void navigate({
        to: ".",
        search: ((s: Record<string, unknown>) => ({ ...s, q: value || undefined })) as never,
        replace: true,
      });
    }, 250);
    return () => clearTimeout(timer);
  }, [value, q, navigate, ctx]);
  return (
    <div className={className ?? "w-full sm:w-80"}>
      <Input
        icon="search"
        size="sm"
        value={value}
        onChange={(e) => setValue(e.target.value)}
        placeholder={placeholder ?? t("common.search")}
        aria-label={t("common.search")}
      />
    </div>
  );
}
