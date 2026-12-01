// Checkboxes, switches and radio groups.
import { Checkbox as BaseCheckbox } from "@base-ui/react/checkbox";
import { Radio } from "@base-ui/react/radio";
import { RadioGroup as BaseRadioGroup } from "@base-ui/react/radio-group";
import { Switch as BaseSwitch } from "@base-ui/react/switch";
import { type ReactNode, useId } from "react";
import { cx } from "./cx.tsx";
import { Icon } from "./icon.tsx";

type Toggle = {
  checked?: boolean;
  defaultChecked?: boolean;
  onCheckedChange?: (checked: boolean) => void;
  disabled?: boolean;
  name?: string;
  label?: ReactNode;
  description?: ReactNode;
  className?: string;
  "aria-label"?: string;
};

// Base UI renders the control as a span with a role, which a wrapping label
// does not name: the control points at its label and description by id.
function Labelled({
  label,
  description,
  disabled,
  className,
  ids,
  children,
}: Toggle & { ids: Ids; children: ReactNode }) {
  if (!label) return <>{children}</>;
  return (
    // biome-ignore lint/a11y/noLabelWithoutControl: the control is the Base UI element inside.
    <label
      className={cx("flex cursor-pointer items-start gap-2.5", disabled && "cursor-not-allowed opacity-60", className)}
    >
      <span className="flex h-5 items-center">{children}</span>
      <span className="flex flex-col">
        <span id={ids.label} className="text-body text-fg">
          {label}
        </span>
        {description && (
          <span id={ids.description} className="text-caption text-fg-muted">
            {description}
          </span>
        )}
      </span>
    </label>
  );
}

type Ids = { label: string; description: string };

// The ids of a control's label and description, and the attributes that point at them.
function useLabelIds({ label, description }: { label?: ReactNode; description?: ReactNode }) {
  const id = useId();
  const ids = { label: `${id}-label`, description: `${id}-description` };
  return {
    ids,
    aria: {
      "aria-labelledby": label ? ids.label : undefined,
      "aria-describedby": description ? ids.description : undefined,
    },
  };
}

/** A checkbox, with an optional label. */
export function Checkbox(props: Toggle & { indeterminate?: boolean }) {
  const { checked, defaultChecked, onCheckedChange, disabled, name, indeterminate } = props;
  const { ids, aria } = useLabelIds(props);
  return (
    <Labelled {...props} ids={ids}>
      <BaseCheckbox.Root
        checked={checked}
        defaultChecked={defaultChecked}
        onCheckedChange={(c) => onCheckedChange?.(c)}
        disabled={disabled}
        name={name}
        indeterminate={indeterminate}
        aria-label={props["aria-label"]}
        {...aria}
        className={cx(
          "flex size-4 shrink-0 items-center justify-center rounded-xs border border-border-strong bg-surface-raised transition-colors",
          "data-checked:border-accent data-checked:bg-accent data-indeterminate:border-accent data-indeterminate:bg-accent",
          !props.label && props.className,
        )}
      >
        <BaseCheckbox.Indicator className="text-on-accent data-unchecked:hidden">
          <Icon name={indeterminate ? "minus" : "check"} size={12} weight="fill" />
        </BaseCheckbox.Indicator>
      </BaseCheckbox.Root>
    </Labelled>
  );
}

/** A switch, with an optional label. */
export function Switch(props: Toggle) {
  const { checked, defaultChecked, onCheckedChange, disabled, name } = props;
  const { ids, aria } = useLabelIds(props);
  return (
    <Labelled {...props} ids={ids}>
      <BaseSwitch.Root
        checked={checked}
        defaultChecked={defaultChecked}
        onCheckedChange={(c) => onCheckedChange?.(c)}
        disabled={disabled}
        name={name}
        aria-label={props["aria-label"]}
        {...aria}
        className={cx(
          "relative flex h-5 w-9 shrink-0 rounded-full bg-fill-strong p-0.5 transition-colors duration-150 data-checked:bg-accent",
          !props.label && props.className,
        )}
      >
        <BaseSwitch.Thumb className="size-4 rounded-full bg-white shadow-sm transition-transform duration-150 data-checked:translate-x-4" />
      </BaseSwitch.Root>
    </Labelled>
  );
}

/** An option of a radio group. */
export type RadioOption<V extends string> = { value: V; label: ReactNode; description?: ReactNode; disabled?: boolean };

/** A group of radio buttons; as cards, each option is a bordered box. */
export function RadioGroup<V extends string>({
  options,
  value,
  defaultValue,
  onValueChange,
  name,
  disabled,
  cards,
  className,
  "aria-label": ariaLabel,
}: {
  options: readonly RadioOption<V>[];
  value?: V;
  defaultValue?: V;
  onValueChange?: (value: V) => void;
  name?: string;
  disabled?: boolean;
  cards?: boolean;
  className?: string;
  "aria-label"?: string;
}) {
  const id = useId();
  return (
    <BaseRadioGroup
      value={value}
      defaultValue={defaultValue}
      onValueChange={(v) => onValueChange?.(v as V)}
      name={name}
      disabled={disabled}
      aria-label={ariaLabel}
      className={cx(cards ? "grid gap-2 sm:grid-cols-2" : "flex flex-col gap-2.5", className)}
    >
      {options.map((o) => (
        // biome-ignore lint/a11y/noLabelWithoutControl: the control is the Base UI element inside.
        <label
          key={o.value}
          className={cx(
            "flex cursor-pointer items-start gap-2.5",
            cards &&
              "rounded-lg border border-border bg-surface-raised p-3 transition-colors hover:border-border-strong has-data-checked:border-accent has-data-checked:ring-3 has-data-checked:ring-accent-subtle",
            o.disabled && "cursor-not-allowed opacity-60",
          )}
        >
          <span className="flex h-5 items-center">
            <Radio.Root
              value={o.value}
              disabled={o.disabled}
              aria-labelledby={`${id}-${o.value}-label`}
              aria-describedby={o.description ? `${id}-${o.value}-description` : undefined}
              className="flex size-4 items-center justify-center rounded-full border border-border-strong bg-surface-raised data-checked:border-accent data-checked:bg-accent"
            >
              <Radio.Indicator className="size-1.5 rounded-full bg-white data-unchecked:hidden" />
            </Radio.Root>
          </span>
          <span className="flex flex-col">
            <span id={`${id}-${o.value}-label`} className="text-body font-medium text-fg">
              {o.label}
            </span>
            {o.description && (
              <span id={`${id}-${o.value}-description`} className="text-caption text-fg-muted">
                {o.description}
              </span>
            )}
          </span>
        </label>
      ))}
    </BaseRadioGroup>
  );
}
