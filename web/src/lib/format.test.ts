import { describe, expect, it } from "vitest";
import { bot, live } from "../test/fixtures";
import { sendStops, whereOf } from "./format";

const giran = { x: 83400, y: 147900, z: -3400 };

describe("whereOf", () => {
  it("names the town in or near it, else gives the position", () => {
    const at = { x: 1, y: 2, z: 3 };
    expect(whereOf(bot("hz1", { live: live({ position: at, town: giran, town_name: "Giran", in_town: true }) }))).toBe(
      "in Giran (83400, 147900)",
    );
    expect(whereOf(bot("hz1", { live: live({ position: at, town: giran, town_name: "Giran" }) }))).toBe(
      "near Giran (83400, 147900)",
    );
    expect(whereOf(bot("hz1", { live: live({ position: at, town: giran }) }))).toBe("1, 2, 3");
  });
});

describe("sendStops", () => {
  it("sums the guard's stops and names the limits that stopped bots", () => {
    expect(sendStops({ frames: 2, emote: 0, chat: 1 })).toEqual({ total: 3, hint: "frames 2, chat 1" });
  });
  it("is zero without a count", () => {
    expect(sendStops({ frames: 0, chat: 0 })).toEqual({ total: 0, hint: "" });
    expect(sendStops(null)).toEqual({ total: 0, hint: "" });
    expect(sendStops(undefined)).toEqual({ total: 0, hint: "" });
  });
});
