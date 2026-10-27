// Lists of the API: AIP pages read on demand into one array of rows.
import type { DescMessage, DescMethodUnary, MessageInitShape, MessageShape } from "@bufbuild/protobuf";
import { useInfiniteQuery } from "@connectrpc/connect-query";
import { useMemo } from "react";

/** The rows of a list method's pages, and the props a DataTable needs to page through them. */
export function useList<I extends DescMessage, O extends DescMessage, T>(
  method: DescMethodUnary<I, O>,
  input: Omit<MessageInitShape<I>, "pageToken" | "$typeName">,
  rows: (page: MessageShape<O>) => readonly T[],
  options: { enabled?: boolean; pageSize?: number } = {},
) {
  const query = useInfiniteQuery(
    method,
    { pageSize: options.pageSize ?? 50, ...input, pageToken: "" } as never,
    {
      pageParamKey: "pageToken",
      getNextPageParam: (page: { nextPageToken?: string }) => page.nextPageToken || undefined,
      enabled: options.enabled,
    } as never,
  );
  const data = useMemo(() => query.data?.pages.flatMap((p) => rows(p as MessageShape<O>)) ?? [], [query.data, rows]);
  return {
    ...query,
    rows: data,
    table: {
      data,
      loading: query.isPending && options.enabled !== false,
      hasMore: query.hasNextPage,
      loadingMore: query.isFetchingNextPage,
      onLoadMore: () => void query.fetchNextPage(),
    },
  };
}
