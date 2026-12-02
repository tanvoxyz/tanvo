// The objects a billing entity applies to its customers by default, such as
// its taxes and invoice sections: a list with an add dialog and remove buttons.
import { Button } from "@tanvo/ui/button";
import { Section } from "@tanvo/ui/card";
import { Combobox, type ComboboxItem } from "@tanvo/ui/combobox";
import { Dialog, DialogClose } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import type { IconName } from "@tanvo/ui/icon";
import { Loader } from "@tanvo/ui/loader";
import { type ReactNode, useState } from "react";
import { Row, RowList } from "../../-layout.tsx";

/** An object that may be applied. */
export type Applicable = { id: string; label: string; subtitle?: ReactNode; trailing?: ReactNode };

/** The applied objects among the available ones, an add dialog and remove buttons. */
export function AppliedList({
  title,
  description,
  icon,
  available,
  loading,
  applied,
  canUpdate,
  pending,
  onChange,
  emptyTitle,
  emptyHint,
  addLabel,
  pickLabel,
  emptyAction,
}: {
  title: string;
  description: string;
  icon: IconName;
  available: Applicable[];
  loading: boolean;
  applied: string[];
  canUpdate: boolean;
  pending: boolean;
  onChange: (ids: string[]) => Promise<void>;
  emptyTitle: string;
  emptyHint: string;
  addLabel: string;
  pickLabel: string;
  /** Shown when nothing is available to add, such as a link to create one. */
  emptyAction?: ReactNode;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [picked, setPicked] = useState<ComboboxItem | null>(null);
  const byId = new Map(available.map((a) => [a.id, a]));
  const rest = available.filter((a) => !applied.includes(a.id));
  const add = canUpdate && (
    <Button
      size="sm"
      icon="add"
      disabled={rest.length === 0}
      disabledReason={t("common.allAdded")}
      onClick={() => setOpen(true)}
    >
      {addLabel}
    </Button>
  );
  return (
    <Section title={title} description={description} actions={applied.length > 0 && add}>
      {loading ? (
        <Loader compact className="min-h-24" />
      ) : applied.length === 0 ? (
        <EmptyState
          compact
          icon={icon}
          title={emptyTitle}
          description={emptyHint}
          actions={rest.length > 0 ? add : canUpdate && emptyAction}
        />
      ) : (
        <RowList>
          {applied.map((id) => {
            const a = byId.get(id);
            return (
              <Row
                key={id}
                title={a?.label ?? id}
                subtitle={a?.subtitle}
                trailing={
                  <>
                    {a?.trailing}
                    {canUpdate && (
                      <Button
                        size="sm"
                        variant="ghost"
                        icon="close"
                        aria-label={t("common.remove")}
                        disabled={pending}
                        onClick={() => void onChange(applied.filter((x) => x !== id))}
                      />
                    )}
                  </>
                }
              />
            );
          })}
        </RowList>
      )}
      <Dialog
        open={open}
        onOpenChange={(o) => {
          setOpen(o);
          if (!o) setPicked(null);
        }}
        title={addLabel}
        size="sm"
        footer={
          <>
            <DialogClose />
            <Button
              variant="primary"
              disabled={!picked}
              loading={pending}
              onClick={async () => {
                if (!picked) return;
                await onChange([...applied, picked.value]);
                setOpen(false);
                setPicked(null);
              }}
            >
              {t("common.add")}
            </Button>
          </>
        }
      >
        <Field label={pickLabel}>
          <Combobox
            items={rest.map((a) => ({ value: a.id, label: a.label }))}
            value={picked}
            onValueChange={setPicked}
            aria-label={pickLabel}
          />
        </Field>
      </Dialog>
    </Section>
  );
}
