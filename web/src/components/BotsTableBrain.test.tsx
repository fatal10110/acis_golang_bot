import { render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { bot } from "../test/fixtures";
import { BotsTable } from "./BotsTable";

describe("BotsTable brain", () => {
  it("names the brain a bot plays beside its preset, and nothing for a bot with none named", () => {
    const bots = [bot("hz1", { brain: "new" }), bot("hz2", { brain: "present" }), bot("hz3")];
    render(<BotsTable bots={bots} names={new Map()} onBulk={vi.fn()} />);
    const [first, second, third] = screen.getAllByRole("row").slice(1);
    expect(within(first as HTMLElement).getByTitle("the brain the bot plays")).toHaveTextContent("new");
    expect(within(second as HTMLElement).getByTitle("the brain the bot plays")).toHaveTextContent("present");
    expect(within(third as HTMLElement).queryByTitle("the brain the bot plays")).toBeNull();
  });
});
