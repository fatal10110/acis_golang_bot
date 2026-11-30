import { describe, expect, it } from "vitest";
import type { PartyBot } from "../lib/types";
import { freeByTown, townOf } from "./PartiesPage";

const bot = (account: string, extra: Partial<PartyBot> = {}): PartyBot => ({
  account,
  level: 20,
  preset: "farmer",
  online: true,
  ...extra,
});

describe("townOf", () => {
  it.each([
    ["named", bot("a", { town: { x: 83400, y: 147900, z: 0 }, town_name: "Giran" }), "Giran (83400, 147900)"],
    ["unnamed", bot("a", { town: { x: 100, y: 200, z: 0 } }), "town (100, 200)"],
    ["none", bot("a"), "no town"],
    ["name without a point", bot("a", { town_name: "Giran" }), "no town"],
  ])("%s", (_, b, want) => {
    expect(townOf(b)).toBe(want);
  });
});

describe("freeByTown with names", () => {
  it("heads a group with the town's name and groups by the point", () => {
    const giran = { x: 83400, y: 147900, z: 0 };
    const free = [
      bot("a", { town: giran, town_name: "Giran" }),
      bot("b", { town: giran, town_name: "Giran" }),
      bot("c", { town: { x: 100, y: 200, z: 0 } }),
    ];
    expect(freeByTown(free).map(([t, bs]) => [t, bs.map((b) => b.account)])).toEqual([
      ["Giran (83400, 147900)", ["a", "b"]],
      ["town (100, 200)", ["c"]],
    ]);
  });

  it("keeps one group per point when only some of its bots carry the name", () => {
    const giran = { x: 83400, y: 147900, z: 0 };
    const free = [bot("a", { town: giran }), bot("b", { town: giran, town_name: "Giran" })];
    expect(freeByTown(free).map(([t, bs]) => [t, bs.map((b) => b.account)])).toEqual([
      ["Giran (83400, 147900)", ["a", "b"]],
    ]);
  });
});
