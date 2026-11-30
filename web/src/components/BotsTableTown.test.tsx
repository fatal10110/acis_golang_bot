import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { bot, live } from "../test/fixtures";
import { BotsTable } from "./BotsTable";

const names = new Map([[0, "Human Fighter"]]);
const giran = { x: 83400, y: 147900, z: -3400 };

describe("BotsTable where", () => {
  it("shows the town each bot is in or near by name", () => {
    const bots = [
      bot("hz1", { online: true, run: "running", live: live({ town: giran, town_name: "Giran", in_town: true }) }),
      bot("hz2", { online: true, run: "running", live: live({ town: giran, town_name: "Giran" }) }),
    ];
    render(<BotsTable bots={bots} names={names} onBulk={vi.fn()} />);
    expect(screen.getByText("in Giran (83400, 147900)")).toBeInTheDocument();
    expect(screen.getByText("near Giran (83400, 147900)")).toBeInTheDocument();
  });
});
