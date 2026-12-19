import type { Runtime } from "../lib/types";
import { Card } from "./ui/Card";

/** mib is bytes as "123.4 MiB". */
export function mib(bytes: number): string {
  return `${(bytes / (1024 * 1024)).toFixed(1)} MiB`;
}

/** ms is nanoseconds as "1.50 ms". */
export function ms(ns: number): string {
  return `${(ns / 1e6).toFixed(2)} ms`;
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className="grid grid-cols-2 gap-2 py-1 text-sm">
      <dt className="text-slate-500">{label}</dt>
      <dd className="text-right tabular-nums">{value}</dd>
    </div>
  );
}

/**
 * RuntimeCard is the Go process's memory, garbage collector and goroutines as
 * of the last collection: what tells a late wakeup caused by memory pressure
 * from one caused by the process not running (docs/home.md, "Late wakeups").
 * Dashes before the first sample (a live process has at least one goroutine).
 */
export function RuntimeCard({ runtime }: { runtime: Runtime | undefined }) {
  const sampled = !!runtime && runtime.goroutines > 0;
  const v = (f: (r: Runtime) => string) => (sampled ? f(runtime) : "—");
  return (
    <Card title="Runtime">
      <dl>
        <Row label="Heap in use" value={v((r) => mib(r.heap_inuse_bytes))} />
        <Row label="Heap objects" value={v((r) => r.heap_objects.toLocaleString())} />
        <Row label="GC count" value={v((r) => r.num_gc.toLocaleString())} />
        <Row label="Last GC pause" value={v((r) => ms(r.last_gc_pause_ns))} />
        <Row label="Total GC pause" value={v((r) => ms(r.gc_pause_total_ns))} />
        <Row label="GC CPU share" value={v((r) => `${(r.gc_cpu_fraction * 100).toFixed(2)} %`)} />
        <Row label="Goroutines" value={v((r) => r.goroutines.toLocaleString())} />
        <Row label="Working set" value={v((r) => (r.working_set_bytes ? mib(r.working_set_bytes) : "—"))} />
      </dl>
    </Card>
  );
}
