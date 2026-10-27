// The billing entity of the detail page's tabs, and its updates.
import type { MessageInitShape } from "@bufbuild/protobuf";
import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { getRouteApi } from "@tanstack/react-router";
import {
  type BillingEntity,
  type BillingEntitySchema,
  BillingEntityService,
} from "@tanvo/proto/tanvo/organization/v1/billing_entity_pb";

const route = getRouteApi("/o/$org/settings/billing-entities/$entityId");

/** The billing entity of the page. */
export function useEntity(): BillingEntity {
  const { entityId } = route.useParams();
  const { data } = useSuspenseQuery(BillingEntityService.method.getBillingEntity, { billingEntityId: entityId });
  return data.billingEntity!;
}

/** Updates fields of the page's billing entity: the values and the mask paths. */
export function useUpdateEntity(silent = false) {
  const queryClient = useQueryClient();
  const update = useMutation(BillingEntityService.method.updateBillingEntity, { meta: { silent } });
  return {
    pending: update.isPending,
    run: async (
      id: string,
      values: Omit<MessageInitShape<typeof BillingEntitySchema>, "$typeName">,
      paths: string[],
    ) => {
      await update.mutateAsync({ billingEntity: { ...values, id }, updateMask: { paths } });
      await queryClient.invalidateQueries();
    },
  };
}
