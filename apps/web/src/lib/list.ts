// Lists of the API: AIP pages read on demand into one array of rows. A
// change of the input keeps the rows shown until the new ones arrive.
import type { DescMessage, DescMethodUnary, MessageInitShape, MessageShape } from "@bufbuild/protobuf";
import { useInfiniteQuery } from "@connectrpc/connect-query";
import { keepPreviousData } from "@tanstack/react-query";
import { useMemo } from "react";

/** The page token of the page after page, if any. */
export const nextPage = (page: { nextPageToken?: string }) => page.nextPageToken || undefined;

/** The page size of a list unless its page asks for another. */
export const listPageSize = 50;

/**
 * The input of a list without its empty fields, which the API reads as
 * unset anyway: the query key of a list is its input as written, so that
 * a route loader and a page building it apart share one cache entry.
 */
export function listInput<T extends object>(input: T): T {
  return Object.fromEntries(Object.entries(input).filter(([, v]) => v !== undefined && v !== "")) as T;
}

/** The rows of a list method's pages, and the props a DataTable needs to page through them. */
export function useList<I extends DescMessage, O extends DescMessage, T>(
  method: DescMethodUnary<I, O>,
  input: Omit<MessageInitShape<I>, "pageToken" | "$typeName">,
  rows: (page: MessageShape<O>) => readonly T[],
  options: { enabled?: boolean; pageSize?: number } = {},
) {
  const query = useInfiniteQuery(
    method,
    { pageSize: options.pageSize ?? listPageSize, ...listInput(input), pageToken: "" } as never,
    {
      pageParamKey: "pageToken",
      getNextPageParam: nextPage,
      enabled: options.enabled,
      placeholderData: keepPreviousData,
    } as never,
  );
  const data = useMemo(() => query.data?.pages.flatMap((p) => rows(p as MessageShape<O>)) ?? [], [query.data, rows]);
  return {
    ...query,
    rows: data,
    table: {
      data,
      loading: query.isPending && options.enabled !== false,
      refreshing: query.isPlaceholderData,
      hasMore: query.hasNextPage,
      loadingMore: query.isFetchingNextPage,
      onLoadMore: () => void query.fetchNextPage(),
    },
  };
}
