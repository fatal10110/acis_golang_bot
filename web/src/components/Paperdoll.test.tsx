import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { Inspection } from "../lib/types";
import { cells, Paperdoll } from "./Paperdoll";

function cell(name: string): HTMLElement {
  return screen.getByRole("group", { name });
}

function row(label: string): string | null | undefined {
  return screen.getByText(label).nextElementSibling?.textContent;
}

const geared: Inspection = {
  state: "fresh",
  at: "2026-11-25T10:00:00Z",
  inventory: { items: [], load: 13000, max_load: 20000, percent: 65 },
  equipment: [
    { slot: "two-handed weapon", id: 78, name: "Great Sword", enchant: 4, grade: "B", over_grade: true },
    { slot: "full armor", id: 356, name: "Full Plate Armor", grade: "C" },
    { slot: "ring", id: 880, name: "Ring of Knowledge", grade: "none" },
    { slot: "ring", id: 881, name: "Ring of Anguish", grade: "D" },
    { slot: "earring", id: 849, name: "Earring of Wisdom", grade: "" },
  ],
  vitals: { level: 40, class_id: 1, hp: 900, max_hp: 1200, mp: 100, max_mp: 400, cp: 0, max_cp: 600 },
  penalties: {
    weight_level: 1,
    grade: true,
    grade_weapon: true,
    grade_armor: 0,
    expertise: 2,
    death: 0,
    run_speed: 97,
    base_run_speed: 115,
  },
};

describe("Paperdoll", () => {
  it("puts each worn item in its cell and shows the empty ones", () => {
    render(<Paperdoll inspection={geared} classNames={new Map([[1, "Warrior"]])} />);
    expect(screen.getAllByRole("group")).toHaveLength(cells.length);
    expect(within(cell("weapon")).getByText("+4 Great Sword")).toBeInTheDocument();
    expect(cell("weapon").textContent).toContain("B grade");
    expect(cell("weapon").textContent).toContain("over Expertise");
    expect(cell("shield").textContent).toBe("shield+4 Great Sword (two-handed weapon)");
    expect(within(cell("chest")).getByText("Full Plate Armor")).toBeInTheDocument();
    expect(cell("chest").textContent).not.toContain("over Expertise");
    expect(cell("legs").textContent).toBe("legsFull Plate Armor (full armor)");
    expect(cell("ring 1").textContent).toBe("ring 1Ring of Knowledgeno grade");
    expect(cell("ring 2").textContent).toBe("ring 2Ring of AnguishD grade");
    expect(cell("earring 1").textContent).toBe("earring 1Earring of Wisdom");
    expect(cell("earring 2").textContent).toBe("earring 2empty");
    expect(cell("head").textContent).toBe("headempty");
    expect(cell("hair").textContent).toBe("hairempty");
  });

  it("shows the vitals, weight and penalties beside it", () => {
    render(<Paperdoll inspection={geared} classNames={new Map([[1, "Warrior"]])} />);
    expect(row("Level")).toBe("40");
    expect(row("Class")).toBe("Warrior");
    expect(screen.getByRole("meter", { name: "HP" })).toHaveAttribute("aria-valuetext", "900 / 1200");
    expect(screen.getByRole("meter", { name: "MP" })).toHaveAttribute("aria-valuetext", "100 / 400");
    expect(screen.getByRole("meter", { name: "CP" })).toHaveAttribute("aria-valuetext", "0 / 600");
    expect(row("Weight")).toBe("13000 / 20000 (65%)");
    expect(row("Weight penalty")).toBe("level 1");
    expect(row("Grade penalty")).toBe("on: weapon");
    expect(row("Expertise")).toBe("up to C grade");
    expect(row("Death penalty")).toBe("none");
  });

  it("keeps a bow's arrows in the shield cell and lists what has no cell", () => {
    render(
      <Paperdoll
        inspection={{
          ...geared,
          equipment: [
            { slot: "two-handed weapon", id: 275, name: "Long Bow", grade: "none" },
            { slot: "shield", id: 17, name: "Wooden Arrow", grade: "none" },
            { slot: "wolf", id: 2375, name: "Wolf Collar", grade: "" },
          ],
        }}
      />,
    );
    expect(cell("shield").textContent).toBe("shieldWooden Arrowno grade");
    expect(row("wolf")).toBe("Wolf Collar ");
    expect(row("Class")).toBe("class 1");
  });
});
