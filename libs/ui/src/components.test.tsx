import { fireEvent } from "@testing-library/react";
import { describe, expect, test, vi } from "vitest";
import { Badge } from "./badge.tsx";
import { Button } from "./button.tsx";
import { Field } from "./field.tsx";
import { Input } from "./input.tsx";
import { DateTime, Money } from "./money.tsx";
import { renderUI } from "./test-utils.tsx";

describe("Button", () => {
  test("clicks", () => {
    const onClick = vi.fn();
    const { getByRole } = renderUI(<Button onClick={onClick}>Save</Button>);
    fireEvent.click(getByRole("button", { name: "Save" }));
    expect(onClick).toHaveBeenCalledOnce();
  });
  test("loading disables it", () => {
    const onClick = vi.fn();
    const { getByRole } = renderUI(
      <Button loading onClick={onClick}>
        Save
      </Button>,
    );
    const button = getByRole("button");
    fireEvent.click(button);
    expect(onClick).not.toHaveBeenCalled();
  });
});

describe("Field", () => {
  test("shows the first error instead of the description", () => {
    const { getByText, queryByText } = renderUI(
      <Field label="External ID" description="Your own identifier." error={["Already used.", "Too long."]}>
        <Input />
      </Field>,
    );
    expect(getByText("Already used.")).toBeTruthy();
    expect(queryByText("Too long.")).toBeNull();
    expect(queryByText("Your own identifier.")).toBeNull();
  });
  test("marks an optional label", () => {
    const { getByText } = renderUI(
      <Field label="Phone" optional>
        <Input />
      </Field>,
    );
    expect(getByText("Optional")).toBeTruthy();
  });
});

describe("Money", () => {
  const tests = [
    { name: "dollars", amount: "1234.5", currency: "USD", want: "$1,234.50" },
    { name: "yen has no minor unit", amount: "1500", currency: "JPY", want: "¥1,500" },
    { name: "unset", amount: undefined, currency: "USD", want: "—" },
  ];
  for (const tt of tests)
    test(tt.name, () => {
      const { container } = renderUI(<Money amount={tt.amount} currency={tt.currency} />);
      expect(container.textContent, `got = ${container.textContent}, want = ${tt.want}`).toBe(tt.want);
    });
});

test("DateTime of a day string", () => {
  const { container } = renderUI(<DateTime value="2026-10-27" />);
  expect(container.textContent).toBe("Oct 27, 2026");
});

test("Badge renders its label", () => {
  const { getByText } = renderUI(<Badge tone="success">Paid</Badge>);
  expect(getByText("Paid")).toBeTruthy();
});
