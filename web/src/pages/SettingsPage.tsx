import { useState } from "react";
import { Badge, type Tone } from "../components/ui/Badge";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Input } from "../components/ui/Field";
import { Failed, Loading } from "../components/ui/States";
import { useToast } from "../components/Toaster";
import { api } from "../lib/api";
import { useSettings } from "../lib/queries";
import type { Applies, FoundPlayer, Setting, Settings } from "../lib/types";
import { useRun } from "../lib/useRun";

/** What each setting is, for the page; the panel gives the values and bounds. */
const about: Record<string, { label: string; help: string }> = {
  commanders: {
    label: "Commanders",
    help: "object ids of the GMs who command the bots by whisper with no database check, comma-separated; empty for none. Find puts in the id of a character an online bot has in sight; Save saves it",
  },
  gm_min_level: {
    label: "GM minimum level",
    help: "access level from which a character commands the bots, 0 for the server's GM levels; with -gm-dsn-file only",
  },
  max_online: {
    label: "Max online",
    help: "most bots online at once; the server's MaximumOnlineUsers must cover it. Lowering logs no bot out, it refuses new spawns",
  },
  servitor_lines: { label: "Servitor lines", help: "every bot's servitor class lines (the persona switch ServitorLines)" },
  preset_brains: {
    label: "Preset brains",
    help: "the brain of single presets, preset=present or preset=new entries (for example hunter=new); empty for none, a preset left out plays the new brain and preset=present takes one back to the present brain; in a run split by -brain-new-share every preset not named new is split. A bot takes it when it next starts: despawn and spawn it, or restart the panel (a reconnect keeps its brain). -brain overrides it for a run, and -brain-new-share moves a share of the bots still on the present brain",
  },
  store_budget: { label: "Store budget", help: "adena each merchant's private store may sell for per session" },
  valuables_budget: {
    label: "Valuables budget",
    help: "adena each merchant's valuables may sell for per session, apart from the store budget",
  },
  workshop_budget: { label: "Workshop budget", help: "adena each workshop's stores of its products may sell for per session" },
  stores_per_town: {
    label: "Stores per town",
    help: "most bot stores open in one town at a time; lowering closes no store; under 2 keeps no place for a workshop",
  },
  store_spacing: { label: "Store spacing", help: "least distance between two bot stores, in game units; raising it closes no store" },
  ads_per_hour: {
    label: "Ads per hour",
    help: "most Trade ad lines the merchants say in an hour: the bots' own chat pacing, never under the flag's bounds",
  },
  ad_region_gap_ms: {
    label: "Ad region gap (ms)",
    help: "least time between two Trade ad lines of the merchants in one region: the bots' own chat pacing",
  },
  party_band: {
    label: "Party band",
    help: "most levels apart the bot members of a forming bot party may be, at most the max spread; the next party pass forms with it, and no party breaks for it",
  },
  party_max_spread: {
    label: "Party max spread",
    help: "most levels apart the bot members of a bot party may be, and how far below them a party carries a stranded bot; at least the band, at most 80. Lowering it breaks every auto party over it on the next party pass, as level spread; a party formed on the panel is kept",
  },
  party_xp_cutoff: {
    label: "Party xp cutoff",
    help: "the game server's party exp cutoff (players.properties PartyXpCutoffMethod): none, auto, level N (0 to 80) or percentage P (0 to 100). No auto party is formed or kept with a bot member it leaves out of a kill's share; a stricter one breaks such a party on the next party pass, as xp cutoff",
  },
  party_weights: {
    label: "Party weights",
    help: "preset=weight entries (crafter, farmer, hunter, hunter-market, hunter-party, hunter-supplies, hunter-town, merchant, pvp, support, town, workshop; 0 to 100, a preset left out weighs 0) and optional role:damage, role:healer or role:support factors (0 to 100, 1 when left out). A bot weighs its preset's weight times its role's factor: 0 is never in a bot party (a stranded bot is carried whatever it weighs), and the heavier Damage bot leads first and the heavier bot is taken first. The next party pass drops a member weighted to 0 and breaks an auto party whose leader is, as leader ineligible",
  },
  kill_falloff_gap: {
    label: "Kill falloff gap",
    help: "the game server's kill exp falloff gap (server.properties KillLevelPenaltyLevelGap): a kill's exp falls once its killer, for a party its top member, is more than this many levels above the monster. A wide bot party's leader ranks its spots by the exp the server pays from its next spot pick",
  },
  kill_falloff_factor: {
    label: "Kill falloff factor",
    help: "the game server's kill exp falloff factor (server.properties KillLevelPenaltyFactor), more than 0 and at most 1: each level past the gap keeps this share of a kill's exp, and 1 is no falloff. A wide bot party's leader ranks its spots by the exp the server pays from its next spot pick",
  },
  demand_weight: {
    label: "Demand weight",
    help: "0 to 100: a bot with a scroll sale route values a recipe scroll a workshop wants on the market board at the workshop's price times this, from its next spot pick; 0 turns the demand hunt off",
  },
  drop_rate_items: {
    label: "Drop rate: items",
    help: "the game server's item drop rate (server.properties RateDropItems), 0 to 1000000: the new brain counts a DROP item as many times a kill as the server rolls its category (the rate rounded up), so a recipe scroll, a spot's items, the kills a scroll takes and a valuable's rarity follow the server; 1 is the stock rate. A run's -drop-rate-* flags are the start values, and the present brain stays at rate 1",
  },
  drop_rate_spoil: {
    label: "Drop rate: spoil",
    help: "the game server's spoil drop rate (server.properties RateDropSpoil), 0 to 1000000: as the item rate for the items a spoiled kill gives",
  },
  drop_rate_currency: {
    label: "Drop rate: adena",
    help: "the game server's adena drop rate (server.properties RateDropCurrency), 0 to 1000000: as the item rate for the adena a kill gives, which the new brain ranks its spots by",
  },
  demand_hold: {
    label: "Demand hold (minutes)",
    help: "how many minutes a want claim holds a solo bot at a spot under its level for a wanted item, 1 or more",
  },
  demand_cooldown: {
    label: "Demand cooldown (minutes)",
    help: "how many minutes a want is worth nothing to a bot after its demand hold ran out on it, 0 or more",
  },
  demand_keep: {
    label: "Demand keep (minutes)",
    help: "how many minutes a bot keeps a looted item a buyer posts more for than a merchant pays from the junk sale, while its load stays under the half-speed band, 0 or more; 0 keeps none",
  },
};

const appliesText: Record<Applies, string> = {
  now: "applies now",
  next_session: "each bot's next session",
  new_spawns: "new spawns only",
  new_stores: "new stores only",
};

const appliesTone: Record<Applies, Tone> = { now: "green", next_session: "sky", new_spawns: "amber", new_stores: "amber" };

/** parseIDs reads a comma- or space-separated list of object ids: null when one is not a positive int32. */
export function parseIDs(text: string): number[] | null {
  const ids: number[] = [];
  for (const f of text.split(/[\s,]+/)) {
    if (f === "") continue;
    if (!/^\d+$/.test(f)) return null;
    const n = Number(f);
    if (n < 1 || n > 2147483647) return null;
    ids.push(n);
  }
  return ids;
}

/** addID is the ids text with id appended, unchanged when it already lists id. */
export function addID(text: string, id: number): string {
  if (parseIDs(text)?.includes(id)) return text;
  const kept = text.trim().replace(/,$/, "").trim();
  return kept === "" ? String(id) : `${kept}, ${id}`;
}

/**
 * FindPlayer resolves a character name to the object id of a player an
 * online bot has in sight; add puts a found id in the commanders' field,
 * unsaved. A miss or a name with two ids adds nothing.
 */
function FindPlayer({ add }: { add: (id: number) => void }) {
  const toast = useToast();
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [found, setFound] = useState<FoundPlayer | null>(null);
  const find = async () => {
    setBusy(true);
    try {
      setFound(await api.findPlayer(name.trim()));
    } catch (e) {
      setFound(null);
      toast({ title: "Find a character", description: e instanceof Error ? e.message : String(e), tone: "error" });
    } finally {
      setBusy(false);
    }
  };
  const id = found?.state === "found" ? found.id : undefined;
  return (
    <form
      role="search"
      aria-label="Find a commander"
      className="flex flex-wrap items-center justify-end gap-2 text-sm"
      onSubmit={(e) => {
        e.preventDefault();
        void find();
      }}
    >
      {found && id !== undefined && (
        <>
          <span>
            {found.name}: <code>{id}</code>
          </span>
          <Button
            aria-label={`Add ${found.name}`}
            onClick={() => {
              add(id);
            }}
          >
            Add
          </Button>
        </>
      )}
      {found?.state === "none" && <span className="text-slate-500">{found.name} is in sight of no bot</span>}
      {found?.state === "conflict" && (
        <span className="text-amber-600">
          {found.name} has several ids in sight ({found.ids?.join(", ")}): none added
        </span>
      )}
      <Input
        type="search"
        aria-label="Character name"
        placeholder="character name"
        className="w-40"
        value={name}
        onChange={(e) => {
          setName(e.target.value);
          setFound(null);
        }}
      />
      <Button type="submit" disabled={busy || name.trim() === ""}>
        Find
      </Button>
    </form>
  );
}

/** draftOf is a setting's value as its field shows it. */
function draftOf(s: Setting): string {
  return Array.isArray(s.value) ? s.value.join(", ") : String(s.value);
}

/** parseCutoff is a party xp cutoff's text in one form ("Level  20" is "level 20"), or null when it names no cutoff the server knows. */
export function parseCutoff(text: string): string | null {
  const t = text.trim().toLowerCase().split(/\s+/).join(" ");
  const m = /^(none|auto|level (\d+)|percentage (\d+(?:\.\d+)?))$/.exec(t);
  if (m === null) return null;
  if (m[2] !== undefined && Number(m[2]) > 80) return null;
  if (m[3] !== undefined && Number(m[3]) > 100) return null;
  return t;
}

// weightPresets are the presets a weight names, in botparty's order (weightPresets in weights.go): the text form's order.
const weightPresets = [
  "crafter",
  "farmer",
  "hunter",
  "hunter-market",
  "hunter-party",
  "hunter-supplies",
  "hunter-town",
  "merchant",
  "pvp",
  "support",
  "town",
  "workshop",
];
const weightRoles = ["damage", "healer", "support"];

/** parseWeights is party weights' text in one form (presets, then roles, each in name order), or null when it names a preset or role twice or none known, or a value out of 0 to 100. */
export function parseWeights(text: string): string | null {
  const fields = text
    .toLowerCase()
    .split(/[\s,]+/)
    .filter((f) => f !== "");
  if (fields.length === 0) return null;
  const presets = new Map<string, number>();
  const roles = new Map<string, number>();
  for (const f of fields) {
    const m = /^(role:)?([a-z-]+)=(\d+(?:\.\d+)?)$/.exec(f);
    if (m === null) return null;
    const role = m[1] !== undefined;
    const name = m[2] ?? "";
    const n = Number(m[3]);
    const into = role ? roles : presets;
    if (n > 100 || into.has(name) || !(role ? weightRoles : weightPresets).includes(name)) return null;
    into.set(name, n);
  }
  const out = weightPresets.filter((p) => presets.has(p)).map((p) => `${p}=${presets.get(p)}`);
  return [...out, ...weightRoles.filter((r) => roles.has(r)).map((r) => `role:${r}=${roles.get(r)}`)].join(" ");
}

/** parsePresetBrains is the preset brains' text in one form (preset name order), "" naming none, or null when it names a preset twice or one unknown, or a brain other than present or new. */
export function parsePresetBrains(text: string): string | null {
  const brains = new Map<string, string>();
  for (const f of text.toLowerCase().split(/[\s,]+/)) {
    if (f === "") continue;
    const m = /^([a-z-]+)=(present|new)$/.exec(f);
    const name = m?.[1] ?? "";
    if (m === null || brains.has(name) || !weightPresets.includes(name)) return null;
    brains.set(name, m[2] ?? "");
  }
  return weightPresets
    .filter((p) => brains.has(p))
    .map((p) => `${p}=${brains.get(p)}`)
    .join(" ");
}

/** parseFactor is a kill falloff factor's text as a number, or null when it is not a decimal number in (0, 1]. */
export function parseFactor(text: string): number | null {
  const t = text.trim();
  if (!/^(\d+(\.\d*)?|\.\d+)$/.test(t)) return null;
  const n = Number(t);
  return n > 0 && n <= 1 ? n : null;
}

/** parseDemandWeight is a demand weight's text as a number, or null when it is not a decimal number in [0, 100]. */
export function parseDemandWeight(text: string): number | null {
  const t = text.trim();
  if (!/^(\d+(\.\d*)?|\.\d+)$/.test(t)) return null;
  const n = Number(t);
  return n <= 100 ? n : null;
}

/** parseRate is a drop rate's text as a number, or null when it is not a decimal number in [0, 1000000]. */
export function parseRate(text: string): number | null {
  const t = text.trim();
  if (!/^(\d+(\.\d*)?|\.\d+)$/.test(t)) return null;
  const n = Number(t);
  return n <= 1000000 ? n : null;
}

/** parseDraft is the value a field's text sets, or null when it is out of the setting's bounds. */
function parseDraft(s: Setting, text: string): number | number[] | string | null {
  if (Array.isArray(s.value)) return parseIDs(text);
  if (s.name === "party_weights") return parseWeights(text);
  if (s.name === "preset_brains") return parsePresetBrains(text);
  if (s.name === "kill_falloff_factor") return parseFactor(text);
  if (s.name === "demand_weight") return parseDemandWeight(text);
  if (s.name.startsWith("drop_rate_")) return parseRate(text);
  if (typeof s.value === "string") return parseCutoff(text);
  if (!/^-?\d+$/.test(text.trim())) return null;
  const n = Number(text.trim());
  if ((s.min !== undefined && n < s.min) || (s.max !== undefined && n > s.max)) return null;
  return n;
}

function SettingRow({ s, changed }: { s: Setting; changed: (next: Settings) => void }) {
  const { run, busy } = useRun();
  const [draft, setDraft] = useState(draftOf(s));
  const info = about[s.name] ?? { label: s.name, help: "" };
  const save = (value: number | boolean | number[] | string) => {
    void run(info.label, async () => {
      changed(await api.setSettings({ [s.name]: value }));
    });
  };
  const parsed = typeof s.value === "boolean" ? null : parseDraft(s, draft);
  let bounds = "";
  if (s.min !== undefined && s.max !== undefined) bounds = s.max > 2147483647 ? ` (${s.min} or more)` : ` (${s.min} to ${s.max})`;
  return (
    <li className="flex flex-wrap items-end gap-3 border-b border-slate-200 py-3 last:border-0 dark:border-slate-800">
      <div className="min-w-64 flex-1 space-y-1 text-sm">
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-medium" id={`setting-${s.name}`}>
            {info.label}
          </span>
          <code className="text-xs text-slate-500">-{s.flag}</code>
          <Badge tone={s.source === "panel" ? "sky" : "slate"}>{s.source === "panel" ? "saved in panel" : "from flag"}</Badge>
          <Badge tone={appliesTone[s.applies]}>{appliesText[s.applies]}</Badge>
        </div>
        <p className="text-xs text-slate-500">
          {info.help}
          {bounds}
        </p>
      </div>
      {typeof s.value === "boolean" ? (
        <div className="flex items-center gap-2 text-sm">
          <span>{s.value ? "on" : "off"}</span>
          <Button
            aria-label={`Turn ${info.label} ${s.value ? "off" : "on"}`}
            disabled={busy}
            onClick={() => {
              save(!s.value);
            }}
          >
            Turn {s.value ? "off" : "on"}
          </Button>
        </div>
      ) : (
        <div className="flex flex-col items-end gap-2">
          <form
            className="flex items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              if (parsed !== null) save(parsed);
            }}
          >
            <Input
              aria-labelledby={`setting-${s.name}`}
              className="w-56"
              inputMode={s.name === "kill_falloff_factor" || s.name === "demand_weight" || s.name.startsWith("drop_rate_") ? "decimal" : typeof s.value === "number" ? "numeric" : "text"}
              value={draft}
              onChange={(e) => {
                setDraft(e.target.value);
              }}
            />
            <Button type="submit" aria-label={`Save ${info.label}`} disabled={busy || parsed === null || draft === draftOf(s)}>
              Save
            </Button>
          </form>
          {s.name === "commanders" && (
            <FindPlayer
              add={(id) => {
                setDraft((d) => addID(d, id));
              }}
            />
          )}
        </div>
      )}
    </li>
  );
}

/** SettingsView lists the settings and saves a change; changed gets the panel's answer. */
export function SettingsView({ data, changed }: { data: Settings; changed: (next: Settings) => void }) {
  return (
    <Card title="Settings">
      <p className="text-sm text-slate-500">
        A value saved here wins over its flag, given or default, and is kept in bots.json for the next start. Nothing secret
        is a setting.
      </p>
      <ul>
        {data.settings.map((s) => (
          // A new value from the panel resets the row's field.
          <SettingRow key={`${s.name}:${draftOf(s)}`} s={s} changed={changed} />
        ))}
      </ul>
    </Card>
  );
}

export function SettingsPage() {
  const q = useSettings();
  if (q.isPending) return <Loading what="settings" />;
  if (q.isError) return <Failed error={q.error} retry={() => void q.refetch()} />;
  return <SettingsView data={q.data} changed={() => void q.refetch()} />;
}
