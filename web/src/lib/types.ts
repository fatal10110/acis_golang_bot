// The panel's JSON API (internal/botpanel/api.go). No field carries a
// secret: passwords derive from the secret file, which the panel never sees.

export type RunState = "none" | "running" | "stopping" | "halted" | "cooling down";

export interface Point {
  x: number;
  y: number;
  z: number;
}

/** A bot's live snapshot (botclient.Status). */
export interface Live {
  at: string;
  state: string;
  character?: string;
  class_id: number;
  level: number;
  /** The death penalty level (EtcStatusUpdate); 0 for none. */
  death_penalty: number;
  hp: number;
  max_hp: number;
  mp: number;
  max_mp: number;
  cp: number;
  max_cp: number;
  position: Point;
  /** The nearest town's point; town_name its name, absent far from it or for a town the server names not; in_town set inside its town zone. */
  town?: Point;
  town_name?: string;
  in_town?: boolean;
  preset?: string;
  rule?: string;
  /** The npcmaker name of the farming spot the bot holds; absent for none. */
  spot?: string;
  /** "unreachable: <reason>" after the latest walk found no route; absent otherwise. */
  walk?: string;
  leader?: string;
  members?: string[];
  order?: string;
  /** The party slot the organizer gave: "lead A B", "join L A"; absent for none. */
  party?: string;
  reconnects: number;
  err?: string;
  crafter?: Crafter;
  /** The bot's PvP view; absent before its first session. */
  pvp?: PvPLive;
}

/**
 * A bot's PvP mode switches (botregistry.PvPModes, docs/pvp/modes.md): war is
 * clan war enemies (D40), olympiad the Olympiad (D42), siege its clan's
 * sieges (D41).
 */
export interface PvPModes {
  duels: boolean;
  hunt: boolean;
  arenas: boolean;
  pk: boolean;
  war: boolean;
  olympiad: boolean;
  siege: boolean;
}

/**
 * A bot's PvP view (docs/pvp/modes.md "Panel and metrics (X12)"): the modes
 * it plays, fight back and its seven switches, its PvP and PK kill counts and
 * its duels this run by result; last_duel is "won", "lost" or "tie", absent
 * for none.
 */
export interface PvPLive extends PvPModes {
  fight_back: boolean;
  pvp_kills: number;
  pk_kills: number;
  duels_won: number;
  duels_lost: number;
  duels_tied: number;
  last_duel?: string;
}

/** A crafter's status (botclient.CrafterStatus); times are RFC 3339. */
export interface Crafter {
  create_item: number;
  recipes: number;
  book_known: boolean;
  orders: number;
  claimed: number;
  phase: string;
  chains: number;
  chains_done: number;
  next_check?: string;
  last_cycle?: string;
  last_cycle_at?: string;
  breaker_until?: string;
}

/** A bot of the registry, its run and its live snapshot. */
export interface Bot {
  account: string;
  prefix: string;
  name?: string;
  class?: number;
  never_create?: boolean;
  preset: string;
  /** The brain the bot plays, "present" or "new"; absent when the panel names none. */
  brain?: string;
  /** "off" keeps the bot out of bot parties; absent takes part. */
  party_mode?: string;
  /** The pinned party the bot belongs to, and whether it leads it. */
  party_group?: string;
  party_lead?: boolean;
  /** The PvP mode switches the panel set; absent plays the preset's defaults. */
  pvp?: PvPModes;
  online: boolean;
  level?: number;
  position?: Point;
  stopped_at?: string;
  stop_reason?: string;
  run: RunState;
  restart_at?: string;
  live?: Live;
}

export interface Histogram {
  count: number;
  sum: number;
  max: number;
  /** Only the non-empty buckets, each with the largest value it holds (le) and its count (n). */
  buckets: { le: number; n: number }[];
}

/** The Go process at a collection (botmetrics.Runtime); every field 0 before the first sample. */
export interface Runtime {
  heap_inuse_bytes: number;
  heap_objects: number;
  num_gc: number;
  last_gc_pause_ns: number;
  gc_pause_total_ns: number;
  /** The share of the process's CPU time the garbage collector used since the start (0 to 1). */
  gc_cpu_fraction: number;
  goroutines: number;
  /** Resident memory as the operating system counts it; left out where the platform gives none. */
  working_set_bytes?: number;
}

export interface Metrics {
  /** The zero time ("0001-01-01T00:00:00Z") until the first collection. */
  at: string;
  bots: number;
  events: number;
  sent: number;
  paced: number;
  reconnects: number;
  aborts: number;
  breaker_open: boolean;
  /** Frames the bots wrote past a limit of the send guard, by limit (frames, emote, chat, bypass, drop, craft, multisell). */
  send_limit_breaches_total: Record<string, number> | null;
  /** Bots the send guard stopped, by the limit that stopped each; a stopped bot is offline with the limit as its reason. */
  send_limit_stops_total: Record<string, number> | null;
  rules: Record<string, number> | null;
  queue_depth: Histogram;
  wake_lag_us: Histogram;
  /** The minutes in which a timed wakeup ran 1 s or more late, oldest first (at most 360). */
  wake_stalls: { minute: string; late: number; max_us: number }[];
  runtime: Runtime;
  /** The walker's route plans by outcome (ok, budget, door, blocked, no_route, isolated, no_nav). */
  nav_plans_total: Record<string, number> | null;
  /** The new brain's route plans by cause (other, new_goal, new_slot, after_click, watchdog, refused_again). */
  nav_plan_causes_total: Record<string, number> | null;
  /** How long each route plan took, in microseconds. */
  nav_plan_us: Histogram;
  /** The nav hierarchy's Locates by how they were answered (pinned, cached, computed, place). */
  nav_locate_total: Record<string, number> | null;
  /** Bytes the cluster result LRU holds. */
  nav_lru_bytes: number;
  /** Cells the place table holds. */
  nav_places: number;
}

export interface Dashboard {
  halted: boolean;
  halt_err?: string;
  /** The login gate's least time between two dial starts, and its bounds. */
  login_spacing_ms: number;
  login_spacing_min_ms: number;
  login_spacing_max_ms: number;
  bots: number;
  running: number;
  max_online: number;
  metrics: Metrics | null;
  /** Bots marked online whose run does not play, and why, grouped (botregistry.OutReason). */
  out_bots: number;
  out?: OutReason[];
}

/** When a changed setting takes effect (botregistry.Applies). */
export type Applies = "now" | "next_session" | "new_spawns" | "new_stores";

/** A `bots ui` flag the panel changes while the bots run (GET /api/settings). */
export interface Setting {
  name: string;
  flag: string;
  /** A number, a switch, the commanders' object ids, or a text such as the party xp cutoff. */
  value: number | boolean | number[] | string;
  /** "panel" once saved here, which wins over the flag; "flag" until then. */
  source: "panel" | "flag";
  applies: Applies;
  /** A number setting's bounds: its flag's. */
  min?: number;
  max?: number;
}

export interface Settings {
  settings: Setting[];
}

/**
 * A character name resolved over the players the online bots have in sight
 * (GET /api/players/find): found with its object id, none, or a conflict
 * listing every id the name has.
 */
export interface FoundPlayer {
  name: string;
  state: "found" | "none" | "conflict";
  id?: number;
  ids?: number[];
}

/** Bots marked online with no run playing: their run state and the reason their last run ended. */
export interface OutReason {
  run: RunState;
  reason: string;
  bots: number;
}

/** A bot of a party or of the free pool (botregistry.PartyBot). */
export interface PartyBot {
  account: string;
  character?: string;
  class_id?: number;
  level: number;
  preset: string;
  role?: string;
  online: boolean;
  slot?: string;
  town?: Point;
  /** The town's name, absent far from a town or for an unnamed one. */
  town_name?: string;
}

/** A bot party of the organizer (botregistry.PartyInfo); times are RFC 3339. */
export interface Party {
  id: number;
  leader: PartyBot;
  members: PartyBot[];
  /** The leader's party members that are players: names only. */
  players: string[];
  spot?: string;
  state: "forming" | "active" | "broken";
  why?: string;
  since: string;
  formed_at: string;
  pinned: boolean;
  group?: string;
}

/** GET /api/parties: the auto switch, every party and the bots free to group. */
export interface Parties {
  auto: boolean;
  parties: Party[];
  free: PartyBot[];
}

/** What /api/events sends as "update" every few seconds. */
export interface Update {
  bots: Bot[];
  dashboard: Dashboard;
}

export interface Preset {
  name: string;
  help: string;
  /** Why the panel does not offer it; absent when it does. */
  disabled?: string;
  /** The starting class the preset fixes; absent when it fixes none. */
  class?: number;
}

export interface Presets {
  presets: Preset[];
  classes: number[];
}

export interface ClassInfo {
  id: number;
  name: string;
  starting: boolean;
}

export interface Spot {
  name: string;
  min_level: number;
  max_level: number;
  aggro_level: number;
  cap: number;
  held: number;
}

export interface LogLine {
  at: string;
  level: string;
  account?: string;
  text: string;
}

/** A carried item of an inspect; weight is the stack's, absent when unknown. */
export interface InspectItem {
  id: number;
  name: string;
  count: number;
  enchant?: number;
  weight?: number;
}

/** A worn item of an inspect; grade is "" when unknown, over_grade set when the grade penalty counts it. */
export interface WornItem {
  slot: string;
  id: number;
  name: string;
  enchant?: number;
  grade: string;
  over_grade?: boolean;
}

/** A bot's level, class and vitals as its inspect held them. */
export interface Vitals {
  level: number;
  class_id: number;
  hp: number;
  max_hp: number;
  mp: number;
  max_mp: number;
  cp: number;
  max_cp: number;
}

export interface Penalties {
  weight_level: number;
  grade: boolean;
  grade_weapon: boolean;
  grade_armor: number;
  expertise: number;
  death: number;
  run_speed: number;
  base_run_speed?: number;
}

export interface InspectEffect {
  skill_id: number;
  name: string;
  level: number;
  left_s: number;
  no_end?: boolean;
}

/** A merchant's held valuable: where its units are, its unsold rounds and the ask of one unit. */
export interface HeldValuable {
  id: number;
  name: string;
  enchant?: number;
  place: "carried" | "stored" | "carried, stored";
  carried: number;
  stored: number;
  rounds: number;
  ask: number;
  released?: boolean;
}

export type InspectState = "fresh" | "stale" | "offline" | "unresponsive";

/** An inspect of a bot (GET /api/bots/{account}/inspect): the state alone for an offline or unresponsive bot. */
export interface Inspection {
  state: InspectState;
  at?: string;
  inventory?: { items: InspectItem[]; load: number; max_load: number; percent: number };
  equipment?: WornItem[];
  vitals?: Vitals;
  penalties?: Penalties;
  effects?: InspectEffect[];
  valuables?: HeldValuable[];
  shadow?: ShadowRental;
  workshop?: WorkshopState;
}

/** A monster a missing recipe scroll comes from: its level and the scroll's chance in percent a kill, of a spoiled kill for a spoil. */
export interface ScrollSource {
  npc: number;
  name: string;
  level: number;
  chance: number;
  spoil?: boolean;
}

/** A product a workshop aims at; one not learned names its missing scroll and that scroll's sources. */
export interface WorkshopTarget {
  product: number;
  name: string;
  recipe: number;
  learned: boolean;
  value: number;
  scroll?: number;
  scroll_name?: string;
  sources?: ScrollSource[];
}

/** A workshop's recipe book and targets as its inspect answered them; farms while it levels like a farmer (an empty book). */
export interface WorkshopState {
  targets: WorkshopTarget[];
  book: { dwarven: number; common: number; dwarven_room: number; common_room: number };
  farms?: boolean;
}

/** A worn shadow weapon: its mana left in minutes, the permanent weapon kept for its expiry, and whether the next visit renews it. */
export interface ShadowRental {
  id: number;
  name: string;
  mana_left: number;
  kept?: number;
  kept_name?: string;
  renews?: boolean;
}

export interface Answer {
  answer: string;
}

/** asUpdate checks an event stream message has an update's shape. */
export function asUpdate(raw: unknown): Update | null {
  if (typeof raw !== "object" || raw === null) return null;
  const u = raw as Partial<Record<keyof Update, unknown>>;
  if (!Array.isArray(u.bots) || typeof u.dashboard !== "object" || u.dashboard === null) return null;
  return raw as Update;
}
