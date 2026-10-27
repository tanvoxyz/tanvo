// The search field of a list, kept in the page's URL as ?q=.
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { useEffect, useState } from "react";

/** Validates the search params of a list page: q, the search. */
export function listSearch(search: Record<string, unknown>): { q?: string } {
  return typeof search.q === "string" && search.q ? { q: search.q } : {};
}

/** The search of the page's URL. */
export function useListSearch(): string {
  const { q } = useSearch({ strict: false }) as { q?: string };
  return q ?? "";
}

/** A search field writing ?q= after typing pauses. */
export function SearchField({ placeholder, className }: { placeholder?: string; className?: string }) {
  const t = useT();
  const q = useListSearch();
  const navigate = useNavigate();
  const [value, setValue] = useState(q);
  useEffect(() => setValue(q), [q]);
  useEffect(() => {
    if (value === q) return;
    const timer = setTimeout(() => {
      void navigate({
        to: ".",
        search: ((s: Record<string, unknown>) => ({ ...s, q: value || undefined })) as never,
        replace: true,
      });
    }, 250);
    return () => clearTimeout(timer);
  }, [value, q, navigate]);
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
