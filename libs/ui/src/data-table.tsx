// Tables of rows over TanStack Table: server-sorted, selectable, with
// loading, empty and load-more states.

import type { CellData, RowData, TableFeatures } from "@tanstack/react-table";
import {
  type ColumnDef,
  columnVisibilityFeature,
  createColumnHelper,
  type RowSelectionState,
  rowSelectionFeature,
  rowSortingFeature,
  type SortingState,
  tableFeatures,
  type Updater,
  useTable,
  type ColumnVisibilityState as VisibilityState,
} from "@tanstack/react-table";
import { type ReactNode, useMemo } from "react";
import { Button } from "./button.tsx";
import { Checkbox } from "./checkbox.tsx";
import { cx } from "./cx.tsx";
import { useT } from "./i18n.tsx";
import { Icon } from "./icon.tsx";
import { Loader } from "./loader.tsx";
import { Truncate } from "./tooltip.tsx";

declare module "@tanstack/react-table" {
  interface ColumnMeta<
    in out TFeatures extends TableFeatures,
    in out TData extends RowData,
    TValue extends CellData = CellData,
  > {
    /** The alignment of the column: end for amounts and counts. */
    align?: "start" | "end";
    /** A CSS width of the column. */
    width?: string;
    /** Keeps the column's text on one line, truncated. */
    truncate?: boolean;
  }
}

/** The features of every data table. */
export const dataTableFeatures = tableFeatures({ rowSortingFeature, rowSelectionFeature, columnVisibilityFeature });

/** The feature set of the data tables. */
export type DataTableFeatures = typeof dataTableFeatures;

/** A column of a data table of T. */
// biome-ignore lint/suspicious/noExplicitAny: columns of one table hold values of different types.
export type Column<T extends RowData> = ColumnDef<DataTableFeatures, T, any>;

/** Builds typed columns of a data table of T. */
export function columnsOf<T extends RowData>() {
  return createColumnHelper<DataTableFeatures, T>();
}

export type { RowData, RowSelectionState, SortingState, VisibilityState };

const noRows: never[] = [];

export type DataTableProps<T extends RowData> = {
  columns: readonly Column<T>[];
  data: readonly T[] | undefined;
  getRowId: (row: T) => string;
  /** The first page is loading: a Loader is shown in place of the rows. */
  loading?: boolean;
  /**
   * Other rows are loading, after a change of search, filter or sorting:
   * the rows shown stay, dimmed if it takes longer than a moment.
   */
  refreshing?: boolean;
  /** Called with a row clicked or opened with Enter. */
  onRowClick?: (row: T) => void;
  /** Sorting done by the server: the table shows and changes it. */
  sorting?: SortingState;
  onSortingChange?: (sorting: SortingState) => void;
  /** Row selection, keyed by row ID. */
  selection?: RowSelectionState;
  onSelectionChange?: (selection: RowSelectionState) => void;
  columnVisibility?: VisibilityState;
  /** What the table shows without rows. */
  empty?: ReactNode;
  /** A next page exists: a load-more row is shown. */
  hasMore?: boolean;
  loadingMore?: boolean;
  onLoadMore?: () => void;
  /** The ID of the row shown as active, as in a preview pane. */
  activeRowId?: string;
  className?: string;
  "aria-label"?: string;
};

function apply<S>(u: Updater<S>, s: S): S {
  return typeof u === "function" ? (u as (s: S) => S)(s) : u;
}

/** A table of rows. */
export function DataTable<T extends RowData>({
  columns,
  data,
  getRowId,
  loading,
  refreshing,
  onRowClick,
  sorting,
  onSortingChange,
  selection,
  onSelectionChange,
  columnVisibility,
  empty,
  hasMore,
  loadingMore,
  onLoadMore,
  activeRowId,
  className,
  "aria-label": ariaLabel,
}: DataTableProps<T>) {
  const t = useT();
  const selectable = !!onSelectionChange;
  const cols = useMemo(() => {
    if (!selectable) return columns as Column<T>[];
    const select: Column<T> = {
      id: "_select",
      meta: { width: "2.5rem" },
      enableSorting: false,
      header: ({ table }) => (
        <Checkbox
          aria-label={t("common.all")}
          checked={table.getIsAllRowsSelected()}
          indeterminate={table.getIsSomeRowsSelected()}
          onCheckedChange={(c) => table.toggleAllRowsSelected(c)}
        />
      ),
      cell: ({ row }) => (
        // biome-ignore lint/a11y/noStaticElementInteractions lint/a11y/useKeyWithClickEvents: stops the row's click.
        <span onClick={(e) => e.stopPropagation()}>
          <Checkbox checked={row.getIsSelected()} onCheckedChange={(c) => row.toggleSelected(c)} aria-label={row.id} />
        </span>
      ),
    };
    return [select, ...columns];
  }, [columns, selectable, t]);

  const table = useTable({
    features: dataTableFeatures,
    columns: cols,
    data: (data ?? noRows) as T[],
    getRowId: (row: T) => getRowId(row),
    manualSorting: true,
    enableSorting: !!onSortingChange,
    enableRowSelection: selectable,
    state: {
      sorting: sorting ?? [],
      rowSelection: selection ?? {},
      columnVisibility: columnVisibility ?? {},
    },
    onSortingChange: (u: Updater<SortingState>) => onSortingChange?.(apply(u, sorting ?? [])),
    onRowSelectionChange: (u: Updater<RowSelectionState>) => onSelectionChange?.(apply(u, selection ?? {})),
  });

  const rows = table.getRowModel().rows;
  const visible = table.getVisibleLeafColumns();
  return (
    <div className={cx("overflow-x-auto", className)}>
      <table aria-label={ariaLabel} className="w-full border-separate border-spacing-0 text-body">
        <thead>
          {table.getHeaderGroups().map((group) => (
            <tr key={group.id}>
              {group.headers.map((header) => {
                const meta = header.column.columnDef.meta;
                const sorted = header.column.getIsSorted();
                const canSort = header.column.getCanSort();
                return (
                  <th
                    key={header.id}
                    scope="col"
                    style={{ width: meta?.width }}
                    aria-sort={sorted === "asc" ? "ascending" : sorted === "desc" ? "descending" : undefined}
                    className={cx(
                      "sticky top-0 z-10 h-9 border-b border-divider bg-canvas px-3 text-caption font-medium whitespace-nowrap text-fg-muted first:pl-6 last:pr-6",
                      meta?.align === "end" ? "text-right" : "text-left",
                    )}
                  >
                    {header.isPlaceholder ? null : canSort ? (
                      <button
                        type="button"
                        onClick={header.column.getToggleSortingHandler()}
                        className={cx(
                          "inline-flex items-center gap-1 hover:text-fg",
                          meta?.align === "end" && "flex-row-reverse",
                          sorted && "text-fg",
                        )}
                      >
                        <table.FlexRender header={header} />
                        <Icon
                          name={
                            sorted === "asc" ? "sortAscending" : sorted === "desc" ? "sortDescending" : "chevronUpDown"
                          }
                          size={12}
                          className={sorted ? "" : "opacity-40"}
                        />
                      </button>
                    ) : (
                      <table.FlexRender header={header} />
                    )}
                  </th>
                );
              })}
            </tr>
          ))}
        </thead>
        <tbody
          aria-busy={refreshing || undefined}
          className={cx("transition-opacity", refreshing ? "opacity-50 delay-300 duration-200" : "duration-150")}
        >
          {loading && (
            <tr>
              <td colSpan={visible.length}>
                <Loader className="min-h-72" />
              </td>
            </tr>
          )}
          {!loading && rows.length === 0 && (
            <tr>
              <td colSpan={visible.length}>{empty}</td>
            </tr>
          )}
          {!loading &&
            rows.map((row) => (
              <tr
                key={row.id}
                tabIndex={onRowClick ? 0 : undefined}
                onClick={onRowClick ? () => onRowClick(row.original as T) : undefined}
                onKeyDown={
                  onRowClick
                    ? (e) => {
                        if (e.key === "Enter" && e.target === e.currentTarget) onRowClick(row.original as T);
                      }
                    : undefined
                }
                data-selected={row.getIsSelected() || undefined}
                data-active={row.id === activeRowId || undefined}
                className={cx(
                  "group outline-none",
                  onRowClick && "cursor-pointer hover:bg-fill/60 focus-visible:bg-fill",
                  "data-selected:bg-accent-subtle/60 data-active:bg-fill",
                )}
              >
                {row.getVisibleCells().map((cell) => {
                  const meta = cell.column.columnDef.meta;
                  return (
                    <td
                      key={cell.id}
                      className={cx(
                        "h-(--tanvo-row) border-b border-divider px-3 text-fg first:pl-6 last:pr-6",
                        meta?.align === "end" && "text-right tabular",
                        meta?.truncate && "max-w-0",
                        // Without a width, a truncated column shares the space left, but never less than this.
                        meta?.truncate && !meta.width && "min-w-32",
                      )}
                    >
                      {meta?.truncate ? (
                        <Truncate className="block">
                          <table.FlexRender cell={cell} />
                        </Truncate>
                      ) : (
                        <table.FlexRender cell={cell} />
                      )}
                    </td>
                  );
                })}
              </tr>
            ))}
        </tbody>
      </table>
      {hasMore && !loading && (
        <div className="flex justify-center py-4">
          <Button variant="secondary" size="sm" loading={loadingMore} onClick={onLoadMore}>
            {t("common.loadMore")}
          </Button>
        </div>
      )}
    </div>
  );
}
