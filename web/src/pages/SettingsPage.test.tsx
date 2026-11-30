import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { Toaster } from "../components/Toaster";
import type { Settings } from "../lib/types";
import { parseIDs, SettingsView } from "./SettingsPage";

const data: Settings = {
  settings: [
    { name: "commanders", flag: "commanders", value: [268435001], source: "flag", applies: "now" },
    { name: "max_online", flag: "max-online", value: 10, source: "panel", applies: "new_spawns", min: 1, max: 2147483647 },
    { name: "servitor_lines", flag: "servitor-lines", value: false, source: "flag", applies: "next_session" },
    { name: "store_budget", flag: "store-budget", value: 500000, source: "flag", applies: "next_session", min: 1, max: 2 ** 63 },
    { name: "stores_per_town", flag: "stores-per-town", value: 5, source: "flag", applies: "new_stores", min: 1, max: 2147483647 },
  ],
};

function answers(...res: [number, unknown][]) {
  const calls: unknown[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string, init?: RequestInit) => {
      calls.push({ url, method: init?.method, body: init?.body ? (JSON.parse(init.body as string) as unknown) : undefined });
      const [status, body] = res.shift() ?? [500, { error: "no answer" }];
      return Promise.resolve(new Response(JSON.stringify(body), { status }));
    }),
  );
  return calls;
}

function show(changed = vi.fn()) {
  render(
    <Toaster>
      <SettingsView data={data} changed={changed} />
    </Toaster>,
  );
  return changed;
}

function row(label: string): HTMLElement {
  const li = screen.getByText(label, { selector: "span" }).closest("li");
  if (!li) throw new Error(`no row ${label}`);
  return li;
}

describe("parseIDs", () => {
  it("reads positive int32 ids and refuses the rest", () => {
    expect(parseIDs("")).toEqual([]);
    expect(parseIDs(" 5, 7  9")).toEqual([5, 7, 9]);
    expect(parseIDs("5,0")).toBeNull();
    expect(parseIDs("-5")).toBeNull();
    expect(parseIDs("2147483648")).toBeNull();
    expect(parseIDs("abc")).toBeNull();
  });
});

describe("SettingsView", () => {
  it("shows each setting's value, source and when a change applies", () => {
    show();
    const max = row("Max online");
    expect(within(max).getByText("saved in panel")).toBeInTheDocument();
    expect(within(max).getByText("new spawns only")).toBeInTheDocument();
    expect(within(max).getByText(/MaximumOnlineUsers/)).toBeInTheDocument();
    expect(within(max).getByRole("textbox")).toHaveValue("10");
    expect(within(row("Commanders")).getByText("from flag")).toBeInTheDocument();
    expect(within(row("Commanders")).getByText("applies now")).toBeInTheDocument();
    expect(within(row("Servitor lines")).getByText("each bot's next session")).toBeInTheDocument();
    expect(within(row("Stores per town")).getByText("new stores only")).toBeInTheDocument();
    expect(within(row("Store budget")).getByText(/\(1 or more\)/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save Max online" })).toBeDisabled();
  });

  it("saves a changed number and hands the answer over", async () => {
    const user = userEvent.setup();
    const next: Settings = { settings: data.settings.map((s) => (s.name === "max_online" ? { ...s, value: 4 } : s)) };
    const calls = answers([200, next]);
    const changed = show();
    const field = within(row("Max online")).getByRole("textbox");
    await user.clear(field);
    await user.type(field, "4");
    await user.click(screen.getByRole("button", { name: "Save Max online" }));
    expect(await screen.findByText("done")).toBeInTheDocument();
    expect(calls).toEqual([{ url: "/api/settings", method: "POST", body: { max_online: 4 } }]);
    expect(changed).toHaveBeenCalledWith(next);
  });

  it("refuses a value out of bounds before asking", async () => {
    const user = userEvent.setup();
    const calls = answers();
    show();
    const field = within(row("Max online")).getByRole("textbox");
    await user.clear(field);
    await user.type(field, "0");
    expect(screen.getByRole("button", { name: "Save Max online" })).toBeDisabled();
    const ids = within(row("Commanders")).getByRole("textbox");
    await user.clear(ids);
    await user.type(ids, "5, x");
    expect(screen.getByRole("button", { name: "Save Commanders" })).toBeDisabled();
    expect(calls).toEqual([]);
  });

  it("saves the commanders as a list, an empty one too", async () => {
    const user = userEvent.setup();
    const calls = answers([200, data], [200, data]);
    show();
    const ids = within(row("Commanders")).getByRole("textbox");
    await user.clear(ids);
    await user.type(ids, "7, 268435001");
    await user.click(screen.getByRole("button", { name: "Save Commanders" }));
    await user.clear(ids);
    await user.click(screen.getByRole("button", { name: "Save Commanders" }));
    expect(calls).toEqual([
      { url: "/api/settings", method: "POST", body: { commanders: [7, 268435001] } },
      { url: "/api/settings", method: "POST", body: { commanders: [] } },
    ]);
  });

  it("turns a switch on and toasts a refusal", async () => {
    const user = userEvent.setup();
    const calls = answers([400, { error: "setting refused" }]);
    show();
    await user.click(screen.getByRole("button", { name: "Turn Servitor lines on" }));
    expect(await screen.findByText(/setting refused/)).toBeInTheDocument();
    expect(calls).toEqual([{ url: "/api/settings", method: "POST", body: { servitor_lines: true } }]);
  });
});
