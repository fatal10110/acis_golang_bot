import type { ReactNode } from "react";
import { time, type ClassNames } from "../lib/format";
import type { HeldValuable, InspectEffect, Inspection, ShadowRental, WorkshopState, WorkshopTarget } from "../lib/types";
import { named, Paperdoll } from "./Paperdoll";

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-3 gap-2 py-1 text-sm">
      <dt className="text-slate-500">{label}</dt>
      <dd className="col-span-2 break-words">{children}</dd>
    </div>
  );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="space-y-1">
      <h3 className="text-sm font-semibold">{title}</h3>
      {children}
    </section>
  );
}

/** leftOf is an effect's remaining time: "1h 5m", "2m 30s", "45s", or "no end". */
export function leftOf(e: InspectEffect): string {
  if (e.no_end) return "no end";
  const s = Math.max(0, e.left_s);
  if (s >= 3600) return `${Math.floor(s / 3600)}h ${Math.floor((s % 3600) / 60)}m`;
  if (s >= 60) return `${Math.floor(s / 60)}m ${s % 60}s`;
  return `${s}s`;
}

/** valuableOf is a held valuable's place, units, unsold rounds and ask, and whether the cap released it to the store. */
export function valuableOf(h: HeldValuable): string {
  const units = h.place === "carried, stored" ? `${h.carried} carried, ${h.stored} stored` : `${h.carried + h.stored} ${h.place}`;
  const rounds = `${h.rounds} unsold ${h.rounds === 1 ? "round" : "rounds"}`;
  return `${units}, ${rounds}, ask ${h.ask}${h.released ? ", released to the store" : ""}`;
}

/** shadowOf is a worn shadow weapon's mana left, the weapon kept for its expiry, and whether the next visit renews it. */
export function shadowOf(r: ShadowRental): string {
  const kept = r.kept ? `, ${r.kept_name || `item #${r.kept}`} kept for its expiry` : "";
  return `${r.mana_left} min of mana left${kept}${r.renews ? ", renewed at the next visit" : ""}`;
}

/** bookOf is a workshop's recipe book: its pages' recipes and places, "empty" with none, and the farm path. */
export function bookOf(w: WorkshopState): string {
  const b = w.book;
  const pages = b.dwarven + b.common === 0 ? "empty" : `${b.dwarven}/${b.dwarven_room} dwarven, ${b.common}/${b.common_room} common`;
  return `${pages}${w.farms ? ", farming to level up" : ""}`;
}

/** scrollOf is a target's missing scroll and the monsters it comes from, the likeliest first. */
export function scrollOf(t: WorkshopTarget): string {
  const scroll = t.scroll_name || `item #${t.scroll}`;
  const sources = (t.sources ?? []).map((s) => `${s.name} (level ${s.level}, ${Number(s.chance.toPrecision(3))}% ${s.spoil ? "spoil" : "drop"})`);
  return `${scroll} missing; ${sources.length > 0 ? sources.join(", ") : "no monster drops it"}`;
}

/**
 * InspectView is a bot's inventory, worn gear as a paperdoll with its vitals and penalties, effects, held valuables and
 * shadow weapon rental, and a workshop's recipe book with its targets' missing scrolls, as its inspect answered them; classNames name its class.
 */
export function InspectView({ inspection: v, classNames }: { inspection: Inspection; classNames?: ClassNames }) {
  if (v.state === "offline") return <p className="text-sm text-slate-500">The bot is offline: no live data to show.</p>;
  if (v.state === "unresponsive") return <p className="text-sm text-amber-700">The bot did not answer the inspect.</p>;
  const inv = v.inventory;
  const p = v.penalties;
  return (
    <div className="space-y-4">
      <p className="text-xs text-slate-500">
        {v.state === "stale" ? "The server sent no inventory in time: shown as the bot last knew it, " : "Taken "}
        {time(v.at)}
      </p>
      {inv && (
        <Section title="Inventory">
          <p className="text-sm">
            Weight {inv.load} / {inv.max_load} ({inv.percent}%)
          </p>
          {inv.items.length === 0 ? (
            <p className="text-sm text-slate-500">Nothing carried.</p>
          ) : (
            <table className="w-full text-sm">
              <thead>
                <tr className="text-left text-slate-500">
                  <th className="font-normal">Item</th>
                  <th className="text-right font-normal">Count</th>
                  <th className="text-right font-normal">Weight</th>
                </tr>
              </thead>
              <tbody>
                {inv.items.map((it, i) => (
                  <tr key={i}>
                    <td>{named(it.name, it.enchant)}</td>
                    <td className="text-right tabular-nums">{it.count}</td>
                    <td className="text-right tabular-nums">{it.weight ?? "?"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Section>
      )}
      {(v.equipment || p) && (
        <Section title="Gear and vitals">
          <Paperdoll inspection={v} classNames={classNames} />
        </Section>
      )}
      {v.effects && (
        <Section title="Buffs and debuffs">
          <dl>
            {v.effects.length === 0 ? (
              <p className="text-sm text-slate-500">No effects.</p>
            ) : (
              v.effects.map((e) => (
                <Row key={e.skill_id} label={`${e.name} ${e.level}`}>
                  {leftOf(e)}
                </Row>
              ))
            )}
          </dl>
        </Section>
      )}
      {v.shadow && (
        <Section title="Shadow weapon">
          <dl>
            <Row label={v.shadow.name}>{shadowOf(v.shadow)}</Row>
          </dl>
        </Section>
      )}
      {v.workshop && (
        <Section title="Workshop">
          <dl>
            <Row label="Recipe book">{bookOf(v.workshop)}</Row>
            {v.workshop.targets
              .filter((t) => !t.learned && t.scroll)
              .map((t) => (
                <Row key={t.product} label={t.name}>
                  {scrollOf(t)}
                </Row>
              ))}
          </dl>
        </Section>
      )}
      {v.valuables && v.valuables.length > 0 && (
        <Section title="Valuables">
          <dl>
            {v.valuables.map((h, i) => (
              <Row key={i} label={named(h.name, h.enchant)}>
                {valuableOf(h)}
              </Row>
            ))}
          </dl>
        </Section>
      )}
    </div>
  );
}
