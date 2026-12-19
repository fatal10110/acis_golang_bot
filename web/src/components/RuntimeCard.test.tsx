import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { Runtime } from "../lib/types";
import { RuntimeCard } from "./RuntimeCard";

const sampled: Runtime = {
  heap_inuse_bytes: 3 * 1024 * 1024,
  heap_objects: 12345,
  num_gc: 77,
  last_gc_pause_ns: 1_500_000,
  gc_pause_total_ns: 90_000_000,
  gc_cpu_fraction: 0.0153,
  goroutines: 3017,
  working_set_bytes: 512 * 1024 * 1024,
};

describe("RuntimeCard", () => {
  it("shows the sampled numbers", () => {
    render(<RuntimeCard runtime={sampled} />);
    expect(screen.getByText("3.0 MiB")).toBeTruthy();
    expect(screen.getByText("1.50 ms")).toBeTruthy();
    expect(screen.getByText("90.00 ms")).toBeTruthy();
    expect(screen.getByText("1.53 %")).toBeTruthy();
    expect(screen.getByText("512.0 MiB")).toBeTruthy();
  });

  it("shows dashes before the first sample and without a working set", () => {
    const { rerender } = render(<RuntimeCard runtime={undefined} />);
    expect(screen.getAllByText("—")).toHaveLength(8);
    rerender(<RuntimeCard runtime={{ ...sampled, working_set_bytes: undefined }} />);
    expect(screen.getAllByText("—")).toHaveLength(1);
  });
});
