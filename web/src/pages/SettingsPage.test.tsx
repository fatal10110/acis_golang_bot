import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { Toaster } from "../components/Toaster";
import type { Settings } from "../lib/types";
import { addID, parseCutoff, parseDemandWeight, parseFactor, parseIDs, parsePresetBrains, parseRate, parseWeights, SettingsView } from "./SettingsPage";

const data: Settings = {
  settings: [
    { name: "commanders", flag: "commanders", value: [268435001], source: "flag", applies: "now" },
    { name: "max_online", flag: "max-online", value: 10, source: "panel", applies: "new_spawns", min: 1, max: 2147483647 },
    { name: "servitor_lines", flag: "servitor-lines", value: false, source: "flag", applies: "next_session" },
    { name: "store_budget", flag: "store-budget", value: 500000, source: "flag", applies: "next_session", min: 1, max: 2 ** 63 },
    { name: "stores_per_town", flag: "stores-per-town", value: 5, source: "flag", applies: "new_stores", min: 1, max: 2147483647 },
    { name: "party_max_spread", flag: "party-max-spread", value: 5, source: "flag", applies: "now", min: 0, max: 80 },
    { name: "party_xp_cutoff", flag: "party-xp-cutoff", value: "level 20", source: "flag", applies: "now" },
    { name: "party_weights", flag: "party-weights", value: "farmer=1 merchant=1 pvp=1 support=1 workshop=1", source: "flag", applies: "now" },
    { name: "kill_falloff_gap", flag: "kill-falloff-gap", value: 5, source: "flag", applies: "now", min: 0, max: 2 ** 63 },
    { name: "kill_falloff_factor", flag: "kill-falloff-factor", value: 0.8333333333333334, source: "flag", applies: "now" },
    { name: "drop_rate_items", flag: "drop-rate-items", value: 100, source: "flag", applies: "now" },
    { name: "preset_brains", flag: "preset-brains", value: "hunter=new", source: "panel", applies: "next_session" },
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

describe("parsePresetBrains", () => {
  it("reads the entries in one form, empty naming none", () => {
    expect(parsePresetBrains("Town=Present, hunter=new")).toBe("hunter=new town=present");
    expect(parsePresetBrains("  ")).toBe("");
  });
  it("refuses an unknown preset or brain and a preset named twice", () => {
    for (const text of ["wizard=new", "hunter=old", "hunter", "hunter=new hunter=present"]) {
      expect(parsePresetBrains(text)).toBeNull();
    }
  });
});

describe("parseCutoff", () => {
  it("reads the server's cutoffs in one form", () => {
    expect(parseCutoff(" Level  20 ")).toBe("level 20");
    expect(parseCutoff("percentage 2.5")).toBe("percentage 2.5");
    expect(parseCutoff("auto")).toBe("auto");
    expect(parseCutoff("none")).toBe("none");
  });
  it("refuses a method the server does not name and a number out of bounds", () => {
    for (const t of ["", "bogus", "level", "level 81", "level -1", "percentage 101", "none 3"]) expect(parseCutoff(t)).toBeNull();
  });
});

describe("parseWeights", () => {
  it("reads weights in one form, presets then roles", () => {
    expect(parseWeights(" Workshop=2, farmer=1.5 role:Healer=3 town=0")).toBe("farmer=1.5 town=0 workshop=2 role:healer=3");
    expect(parseWeights("farmer=100")).toBe("farmer=100");
  });
  it("reads the hunter presets, hyphen and all, in botparty's order", () => {
    expect(parseWeights("town=1 hunter-party=2 hunter=3 farmer=1 hunter-town=0 hunter-market=4 hunter-supplies=5")).toBe(
      "farmer=1 hunter=3 hunter-market=4 hunter-party=2 hunter-supplies=5 hunter-town=0 town=1",
    );
  });
  it("refuses an unknown name, a name twice and a value out of bounds", () => {
    for (const t of ["", "farmer", "farmer=-1", "farmer=101", "wizard=1", "role:tank=1", "farmer=1 farmer=2", "role:damage=1,role:damage=2"])
      expect(parseWeights(t)).toBeNull();
  });
});

describe("addID", () => {
  it("appends an id the text does not list yet", () => {
    expect(addID("", 7)).toBe("7");
    expect(addID("5, ", 7)).toBe("5, 7");
    expect(addID("5,", 7)).toBe("5, 7");
    expect(addID("5 9", 7)).toBe("5 9, 7");
    expect(addID("5, 7", 7)).toBe("5, 7");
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

  it("says a lowered party max spread breaks the parties over it on the next pass", () => {
    show();
    const spread = row("Party max spread");
    expect(within(spread).getByText("applies now")).toBeInTheDocument();
    expect(within(spread).getByText(/breaks every auto party over it on the next party pass, as level spread; a party formed on the panel is kept/)).toBeInTheDocument();
    expect(within(spread).getByRole("textbox")).toHaveValue("5");
  });

  it("saves the party xp cutoff as its text, refusing one the server does not name", async () => {
    const user = userEvent.setup();
    const next: Settings = { settings: data.settings.map((s) => (s.name === "party_xp_cutoff" ? { ...s, value: "none" } : s)) };
    const calls = answers([200, next]);
    show();
    const cutoff = row("Party xp cutoff");
    expect(within(cutoff).getByText(/no auto party is formed or kept with a bot member it leaves out of a kill's share/i)).toBeInTheDocument();
    const field = within(cutoff).getByRole("textbox");
    expect(field).toHaveValue("level 20");
    await user.clear(field);
    await user.type(field, "level 81");
    expect(screen.getByRole("button", { name: "Save Party xp cutoff" })).toBeDisabled();
    await user.clear(field);
    await user.type(field, " None ");
    await user.click(screen.getByRole("button", { name: "Save Party xp cutoff" }));
    expect(await screen.findByText("done")).toBeInTheDocument();
    expect(calls).toEqual([{ url: "/api/settings", method: "POST", body: { party_xp_cutoff: "none" } }]);
  });

  it("saves an emptied preset brains field, which undoes a naming", async () => {
    const user = userEvent.setup();
    const next: Settings = { settings: data.settings.map((s) => (s.name === "preset_brains" ? { ...s, value: "" } : s)) };
    const calls = answers([200, next]);
    show();
    const brains = row("Preset brains");
    const field = within(brains).getByRole("textbox");
    expect(field).toHaveValue("hunter=new");
    await user.clear(field);
    await user.type(field, "wizard=new");
    expect(screen.getByRole("button", { name: "Save Preset brains" })).toBeDisabled();
    await user.clear(field);
    await user.click(screen.getByRole("button", { name: "Save Preset brains" }));
    expect(await screen.findByText("done")).toBeInTheDocument();
    expect(calls).toEqual([{ url: "/api/settings", method: "POST", body: { preset_brains: "" } }]);
  });

  it("saves the party weights in one form, refusing an unknown preset or a weight past 100", async () => {
    const user = userEvent.setup();
    const next: Settings = { settings: data.settings.map((s) => (s.name === "party_weights" ? { ...s, value: "farmer=1 workshop=2" } : s)) };
    const calls = answers([200, next]);
    show();
    const weights = row("Party weights");
    expect(within(weights).getByText(/0 is never in a bot party/)).toBeInTheDocument();
    const field = within(weights).getByRole("textbox");
    expect(field).toHaveValue("farmer=1 merchant=1 pvp=1 support=1 workshop=1");
    await user.clear(field);
    await user.type(field, "wizard=1");
    expect(screen.getByRole("button", { name: "Save Party weights" })).toBeDisabled();
    await user.clear(field);
    await user.type(field, "Workshop=2, farmer=1");
    await user.click(screen.getByRole("button", { name: "Save Party weights" }));
    expect(await screen.findByText("done")).toBeInTheDocument();
    expect(calls).toEqual([{ url: "/api/settings", method: "POST", body: { party_weights: "farmer=1 workshop=2" } }]);
  });

  it("saves a hunter preset's hyphenated name in botparty's order", async () => {
    const user = userEvent.setup();
    const next: Settings = { settings: data.settings.map((s) => (s.name === "party_weights" ? { ...s, value: "farmer=2 hunter-party=1" } : s)) };
    const calls = answers([200, next]);
    show();
    const weights = row("Party weights");
    expect(within(weights).getByText(/hunter-market, hunter-party, hunter-supplies, hunter-town/)).toBeInTheDocument();
    const field = within(weights).getByRole("textbox");
    await user.clear(field);
    await user.type(field, "hunter-party=1 farmer=2");
    await user.click(screen.getByRole("button", { name: "Save Party weights" }));
    expect(await screen.findByText("done")).toBeInTheDocument();
    expect(calls).toEqual([{ url: "/api/settings", method: "POST", body: { party_weights: "farmer=2 hunter-party=1" } }]);
  });

  it("saves the kill falloff factor as a number in (0, 1], refusing 0, past 1 or a fraction", async () => {
    const user = userEvent.setup();
    const next: Settings = { settings: data.settings.map((s) => (s.name === "kill_falloff_factor" ? { ...s, value: 1 } : s)) };
    const calls = answers([200, next]);
    show();
    const factor = row("Kill falloff factor");
    expect(within(factor).getByText(/1 is no falloff/)).toBeInTheDocument();
    expect(within(row("Kill falloff gap")).getByText(/\(0 or more\)/)).toBeInTheDocument();
    const field = within(factor).getByRole("textbox");
    expect(field).toHaveValue("0.8333333333333334");
    for (const bad of ["0", "1.5", "5/6", "-0.5"]) {
      await user.clear(field);
      await user.type(field, bad);
      expect(screen.getByRole("button", { name: "Save Kill falloff factor" })).toBeDisabled();
    }
    await user.clear(field);
    await user.type(field, "1");
    await user.click(screen.getByRole("button", { name: "Save Kill falloff factor" }));
    expect(await screen.findByText("done")).toBeInTheDocument();
    expect(calls).toEqual([{ url: "/api/settings", method: "POST", body: { kill_falloff_factor: 1 } }]);
  });

  it("saves a drop rate as a decimal number in [0, 1000000], refusing a negative or a huge one", async () => {
    const user = userEvent.setup();
    const next: Settings = { settings: data.settings.map((s) => (s.name === "drop_rate_items" ? { ...s, value: 2.5 } : s)) };
    const calls = answers([200, next]);
    show();
    const rate = row("Drop rate: items");
    const field = within(rate).getByRole("textbox");
    expect(field).toHaveValue("100");
    for (const bad of ["-1", "1000001", "1e3", "ten"]) {
      await user.clear(field);
      await user.type(field, bad);
      expect(screen.getByRole("button", { name: "Save Drop rate: items" })).toBeDisabled();
    }
    await user.clear(field);
    await user.type(field, "2.5");
    await user.click(screen.getByRole("button", { name: "Save Drop rate: items" }));
    expect(await screen.findByText("done")).toBeInTheDocument();
    expect(calls).toEqual([{ url: "/api/settings", method: "POST", body: { drop_rate_items: 2.5 } }]);
  });

  it("parses a drop rate", () => {
    expect(parseRate(" 1.5 ")).toBe(1.5);
    expect(parseRate("0")).toBe(0);
    expect(parseRate("1000000")).toBe(1000000);
    expect(parseRate("1000000.5")).toBeNull();
    expect(parseRate("-1")).toBeNull();
    expect(parseRate("NaN")).toBeNull();
    expect(parseRate("")).toBeNull();
  });

  it("parses a kill falloff factor", () => {
    expect(parseFactor(" 0.5 ")).toBe(0.5);
    expect(parseFactor("1")).toBe(1);
    expect(parseFactor(".25")).toBe(0.25);
    expect(parseFactor("0")).toBeNull();
    expect(parseFactor("1.01")).toBeNull();
    expect(parseFactor("NaN")).toBeNull();
    expect(parseFactor("1e-3")).toBeNull();
    expect(parseFactor("")).toBeNull();
  });

  it("parses a demand weight", () => {
    expect(parseDemandWeight(" 1.5 ")).toBe(1.5);
    expect(parseDemandWeight("0")).toBe(0);
    expect(parseDemandWeight("100")).toBe(100);
    expect(parseDemandWeight("100.5")).toBeNull();
    expect(parseDemandWeight("-1")).toBeNull();
    expect(parseDemandWeight("NaN")).toBeNull();
    expect(parseDemandWeight("")).toBeNull();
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

  it("finds a character's id and adds it to the commanders unsaved", async () => {
    const user = userEvent.setup();
    const calls = answers([200, { name: "Ann", state: "found", id: 268435007 }], [200, data]);
    show();
    const commanders = row("Commanders");
    await user.type(within(commanders).getByRole("searchbox", { name: "Character name" }), " ann ");
    await user.click(within(commanders).getByRole("button", { name: "Find" }));
    expect(await within(commanders).findByText("268435007")).toBeInTheDocument();
    expect(calls).toEqual([{ url: "/api/players/find?name=ann", method: "GET", body: undefined }]);
    await user.click(within(commanders).getByRole("button", { name: "Add Ann" }));
    expect(within(commanders).getByRole("textbox")).toHaveValue("268435001, 268435007");
    expect(calls).toHaveLength(1);
    await user.click(screen.getByRole("button", { name: "Save Commanders" }));
    expect(calls[1]).toEqual({ url: "/api/settings", method: "POST", body: { commanders: [268435001, 268435007] } });
  });

  it("says a name is in sight of no bot and adds nothing", async () => {
    const user = userEvent.setup();
    answers([200, { name: "Nobody", state: "none" }]);
    show();
    const commanders = row("Commanders");
    await user.type(within(commanders).getByRole("searchbox"), "Nobody");
    await user.click(within(commanders).getByRole("button", { name: "Find" }));
    expect(await within(commanders).findByText("Nobody is in sight of no bot")).toBeInTheDocument();
    expect(within(commanders).queryByRole("button", { name: /^Add/ })).toBeNull();
    expect(within(commanders).getByRole("textbox")).toHaveValue("268435001");
  });

  it("shows a name with two ids as a conflict and offers neither", async () => {
    const user = userEvent.setup();
    answers([200, { name: "ann", state: "conflict", ids: [268435007, 268435009] }]);
    show();
    const commanders = row("Commanders");
    await user.type(within(commanders).getByRole("searchbox"), "ann");
    await user.click(within(commanders).getByRole("button", { name: "Find" }));
    expect(await within(commanders).findByText(/ann has several ids in sight \(268435007, 268435009\)/)).toBeInTheDocument();
    expect(within(commanders).queryByRole("button", { name: /^Add/ })).toBeNull();
    expect(within(commanders).getByRole("textbox")).toHaveValue("268435001");
  });

  it("toasts a refused find", async () => {
    const user = userEvent.setup();
    answers([400, { error: "no name" }]);
    show();
    const commanders = row("Commanders");
    await user.type(within(commanders).getByRole("searchbox"), "x");
    await user.click(within(commanders).getByRole("button", { name: "Find" }));
    expect(await screen.findByText(/no name/)).toBeInTheDocument();
  });
});
