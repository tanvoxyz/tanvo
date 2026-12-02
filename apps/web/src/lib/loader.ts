// Route loaders: queries fetched before a page renders, so that server
// rendering includes them and the page reads them from the cache.
import type { DescMessage, DescMethodUnary, MessageInitShape, MessageShape } from "@bufbuild/protobuf";
import { Code } from "@connectrpc/connect";
import { createInfiniteQueryOptions, createQueryOptions } from "@connectrpc/connect-query";
import type { QueryClient } from "@tanstack/react-query";
import { notFound } from "@tanstack/react-router";
import { listInput, listPageSize, nextPage } from "./list.ts";
import { isCode } from "./query.ts";
import { createTransport } from "./transport.ts";

/** Fetches a query of organization org into the cache; NotFound becomes the router's not-found. */
export async function ensure<I extends DescMessage, O extends DescMessage>(
  queryClient: QueryClient,
  org: string,
  method: DescMethodUnary<I, O>,
  input: MessageInitShape<I>,
): Promise<MessageShape<O>> {
  try {
    return await queryClient.ensureQueryData(createQueryOptions(method, input, { transport: createTransport(org) }));
  } catch (err) {
    if (isCode(err, Code.NotFound) || isCode(err, Code.InvalidArgument)) throw notFound();
    throw err;
  }
}

/**
 * Fetches the first page of a list of organization org into the cache, as
 * useList reads it with the same input, so that a page opened, or a link
 * hovered, has its rows before it renders. A failure is left to the page.
 */
export async function prefetchList<I extends DescMessage, O extends DescMessage>(
  queryClient: QueryClient,
  org: string,
  method: DescMethodUnary<I, O>,
  input: Omit<MessageInitShape<I>, "pageToken" | "$typeName">,
  pageSize = listPageSize,
): Promise<void> {
  await queryClient.prefetchInfiniteQuery(
    createInfiniteQueryOptions(method, { pageSize, ...listInput(input), pageToken: "" } as never, {
      transport: createTransport(org),
      pageParamKey: "pageToken" as never,
      getNextPageParam: nextPage as never,
    }) as never,
  );
}
