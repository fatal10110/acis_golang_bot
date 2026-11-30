import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { ClassInfo, Preset } from "../lib/types";
import { CreateDialog } from "./CreateDialog";
import { Toaster } from "./Toaster";

const presets: Preset[] = [
  { name: "support", help: "farms" },
  { name: "crafter", help: "crafts", class: 53 },
  { name: "workshop", help: "stocks", class: 53 },
];

const classes: ClassInfo[] = [
  { id: 0, name: "Human Fighter", starting: true },
  { id: 10, name: "Human Mystic", starting: true },
  { id: 53, name: "Dwarven Fighter", starting: true },
  { id: 56, name: "Artisan", starting: false },
];

function answers(...res: [number, unknown][]) {
  const bodies: unknown[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string, init?: RequestInit) => {
      bodies.push({ url, method: init?.method, body: JSON.parse(init?.body as string) as unknown });
      const [status, body] = res.shift() ?? [500, { error: "no answer" }];
      return Promise.resolve(new Response(JSON.stringify(body), { status }));
    }),
  );
  return bodies;
}

function show() {
  const onClose = vi.fn();
  render(
    <Toaster>
      <CreateDialog open onClose={onClose} presets={presets} classes={classes} />
    </Toaster>,
  );
  return onClose;
}

const classField = () => screen.getByRole("combobox", { name: /^Starting class/ });

describe("CreateDialog", () => {
  it("leaves the class free for a preset that fixes none", async () => {
    const user = userEvent.setup();
    const bodies = answers([201, { account: "hz1" }]);
    const onClose = show();
    expect(classField()).toBeEnabled();
    expect(classField()).toHaveValue("");
    await user.selectOptions(classField(), "10");
    await user.click(screen.getByRole("button", { name: "Create" }));
    expect(bodies).toEqual([{ url: "/api/bots", method: "POST", body: { preset: "support", class: 10 } }]);
    expect(onClose).toHaveBeenCalled();
  });

  it.each(["crafter", "workshop"])("locks the class the %s preset fixes and sends it", async (name) => {
    const user = userEvent.setup();
    const bodies = answers([201, { account: "hz1" }]);
    const onClose = show();
    await user.selectOptions(classField(), "0");
    await user.selectOptions(screen.getByRole("combobox", { name: /^Preset/ }), name);
    expect(classField()).toBeDisabled();
    expect(classField()).toHaveValue("53");
    expect(screen.getByText(/plays this class only/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Create" }));
    expect(bodies).toEqual([{ url: "/api/bots", method: "POST", body: { preset: name, class: 53 } }]);
    expect(onClose).toHaveBeenCalled();
  });
});
