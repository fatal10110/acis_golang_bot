import type { ReactNode } from "react";
import { cn } from "../lib/cn";
import { className, type ClassNames } from "../lib/format";
import type { Inspection, Penalties, WornItem } from "../lib/types";
import { Bar } from "./ui/Bar";

/**
 * cells are the paperdoll's slots in the reading order of its three-column grid. ItemList carries a worn
 * earring's or ring's template mask, not the side it sits on, so the two of a pair are numbered, filled in order.
 */
export const cells = [
  "hair",
  "head",
  "face",
  "earring 1",
  "necklace",
  "earring 2",
  "back",
  "chest",
  "gloves",
  "weapon",
  "legs",
  "shield",
  "ring 1",
  "feet",
  "ring 2",
  "underwear",
] as const;

export type Cell = (typeof cells)[number];

/**
 * homes are the cells a slot name (botclient.BodySlotName) goes to, first free one wins, and the cells it also
 * fills while they hold nothing of their own: a two-handed weapon the shield (a bow's arrows stay there), full
 * armor the legs.
 */
const homes: Record<string, { cells: Cell[]; fills?: Cell[] }> = {
  head: { cells: ["head"] },
  necklace: { cells: ["necklace"] },
  earring: { cells: ["earring 1", "earring 2"] },
  "right earring": { cells: ["earring 1", "earring 2"] },
  "left earring": { cells: ["earring 2", "earring 1"] },
  ring: { cells: ["ring 1", "ring 2"] },
  "right ring": { cells: ["ring 1", "ring 2"] },
  "left ring": { cells: ["ring 2", "ring 1"] },
  weapon: { cells: ["weapon"] },
  "two-handed weapon": { cells: ["weapon"], fills: ["shield"] },
  shield: { cells: ["shield"] },
  chest: { cells: ["chest"] },
  "full armor": { cells: ["chest"], fills: ["legs"] },
  "full dress": { cells: ["chest"], fills: ["legs"] },
  "chest and legs": { cells: ["chest"], fills: ["legs"] },
  legs: { cells: ["legs"] },
  gloves: { cells: ["gloves"] },
  feet: { cells: ["feet"] },
  back: { cells: ["back"] },
  hair: { cells: ["hair"] },
  "hair and face": { cells: ["hair"], fills: ["face"] },
  face: { cells: ["face"] },
  underwear: { cells: ["underwear"] },
};

/** A cell's content: the item worn in it, or the one that fills it from another cell. */
interface Placed {
  item: WornItem;
  filled?: boolean;
}

/** placeWorn puts each worn item in its cell; what has no free cell of its own goes to other. */
export function placeWorn(worn: WornItem[]): { placed: Map<Cell, Placed>; other: WornItem[] } {
  const placed = new Map<Cell, Placed>();
  const other: WornItem[] = [];
  for (const it of worn) {
    const at = homes[it.slot]?.cells.find((c) => !placed.has(c));
    if (at) placed.set(at, { item: it });
    else other.push(it);
  }
  for (const it of worn) {
    for (const c of homes[it.slot]?.fills ?? []) {
      if (!placed.has(c) && [...placed.values()].some((p) => p.item === it)) placed.set(c, { item: it, filled: true });
    }
  }
  return { placed, other };
}

export function named(name: string, enchant?: number): string {
  return enchant ? `+${enchant} ${name}` : name;
}

const gradeColors: Record<string, string> = {
  none: "text-slate-500",
  D: "text-sky-700 dark:text-sky-400",
  C: "text-emerald-700 dark:text-emerald-400",
  B: "text-amber-700 dark:text-amber-400",
  A: "text-orange-700 dark:text-orange-400",
  S: "text-fuchsia-700 dark:text-fuchsia-400",
};

/** Grade is an item's colored grade, with the mark of a grade above the bot's Expertise. */
function Grade({ item }: { item: WornItem }) {
  if (!item.grade) return null;
  return (
    <span className={cn("font-semibold", gradeColors[item.grade])}>
      {item.grade === "none" ? "no grade" : `${item.grade} grade`}
      {item.over_grade && (
        <span className="ml-1 rounded bg-red-600 px-1 text-white" title="above the bot's Expertise: the grade penalty counts it">
          over Expertise
        </span>
      )}
    </span>
  );
}

function Slot({ cell, at }: { cell: Cell; at: Placed | undefined }) {
  return (
    <div
      role="group"
      aria-label={cell}
      className={cn(
        "min-h-16 rounded border p-1.5 text-xs",
        at ? "border-slate-300 dark:border-slate-700" : "border-dashed border-slate-200 dark:border-slate-800",
        cell === "underwear" && "col-start-2",
      )}
    >
      <div className="text-[10px] tracking-wide text-slate-500 uppercase">{cell}</div>
      {!at ? (
        <div className="text-slate-400">empty</div>
      ) : at.filled ? (
        <div className="text-slate-500 italic">
          {named(at.item.name, at.item.enchant)} ({at.item.slot})
        </div>
      ) : (
        <>
          <div className="font-medium break-words">{named(at.item.name, at.item.enchant)}</div>
          <Grade item={at.item} />
        </>
      )}
    </div>
  );
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-3 gap-2 py-1 text-sm">
      <dt className="text-slate-500">{label}</dt>
      <dd className="col-span-2 break-words">{children}</dd>
    </div>
  );
}

function Gauge({ kind, value, max }: { kind: "hp" | "mp" | "cp"; value: number; max: number }) {
  return (
    <div className="flex items-center gap-2">
      <Bar kind={kind} value={value} max={max} className="w-28" />
      <span className="tabular-nums">
        {value} / {max}
      </span>
    </div>
  );
}

/** gradePenaltyOf is the grade penalty: what is over the Expertise grade, or "none". */
export function gradePenaltyOf(p: Penalties): string {
  if (!p.grade) return "none";
  const parts = [];
  if (p.grade_weapon) parts.push("weapon");
  if (p.grade_armor > 0) parts.push(`${p.grade_armor} armor ${p.grade_armor === 1 ? "piece" : "pieces"}`);
  return parts.length > 0 ? `on: ${parts.join(", ")}` : "on";
}

/** runSpeedOf is the run speed against the class's base one, when known. */
export function runSpeedOf(p: Penalties): string {
  return p.base_run_speed ? `${p.run_speed} of base ${p.base_run_speed}` : String(p.run_speed);
}

const expertiseGrades = ["none", "D", "C", "B", "A", "S"];

/** expertiseOf is the highest grade the bot wears without the grade penalty. */
export function expertiseOf(p: Penalties): string {
  return p.expertise > 0 ? `up to ${expertiseGrades[p.expertise] ?? p.expertise} grade` : "none: no-grade gear only";
}

/**
 * Paperdoll is a bot's worn gear in one cell per slot, text and CSS only, with its level, class, vitals, weight and
 * penalties beside it.
 */
export function Paperdoll({ inspection: v, classNames }: { inspection: Inspection; classNames?: ClassNames }) {
  const { placed, other } = placeWorn(v.equipment ?? []);
  const vt = v.vitals;
  const inv = v.inventory;
  const p = v.penalties;
  return (
    <div className="flex flex-wrap items-start gap-4">
      <div className="w-full max-w-md space-y-2">
        {v.equipment?.length === 0 && <p className="text-sm text-slate-500">Nothing worn.</p>}
        <div className="grid grid-cols-3 gap-1">
          {cells.map((c) => (
            <Slot key={c} cell={c} at={placed.get(c)} />
          ))}
        </div>
        {other.length > 0 && (
          <dl>
            {other.map((it, i) => (
              <Row key={i} label={it.slot}>
                {named(it.name, it.enchant)} <Grade item={it} />
              </Row>
            ))}
          </dl>
        )}
      </div>
      <dl className="min-w-64 flex-1">
        {vt && (
          <>
            <Row label="Level">{vt.level}</Row>
            <Row label="Class">{className(classNames ?? new Map(), vt.class_id)}</Row>
            <Row label="HP">
              <Gauge kind="hp" value={vt.hp} max={vt.max_hp} />
            </Row>
            <Row label="MP">
              <Gauge kind="mp" value={vt.mp} max={vt.max_mp} />
            </Row>
            <Row label="CP">
              <Gauge kind="cp" value={vt.cp} max={vt.max_cp} />
            </Row>
          </>
        )}
        {inv && (
          <Row label="Weight">
            {inv.load} / {inv.max_load} ({inv.percent}%)
          </Row>
        )}
        {p && (
          <>
            <Row label="Weight penalty">{p.weight_level > 0 ? `level ${p.weight_level}` : "none"}</Row>
            <Row label="Grade penalty">{gradePenaltyOf(p)}</Row>
            <Row label="Expertise">{expertiseOf(p)}</Row>
            <Row label="Death penalty">{p.death > 0 ? `level ${p.death}` : "none"}</Row>
            <Row label="Run speed">{runSpeedOf(p)}</Row>
          </>
        )}
      </dl>
    </div>
  );
}
