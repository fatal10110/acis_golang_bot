import { useState } from "react";
import { Badge, type Tone } from "../components/ui/Badge";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Input } from "../components/ui/Field";
import { Failed, Loading } from "../components/ui/States";
import { api } from "../lib/api";
import { useSettings } from "../lib/queries";
import type { Applies, Setting, Settings } from "../lib/types";
import { useRun } from "../lib/useRun";

/** What each setting is, for the page; the panel gives the values and bounds. */
const about: Record<string, { label: string; help: string }> = {
  commanders: {
    label: "Commanders",
    help: "object ids of the GMs who command the bots by whisper with no database check, comma-separated; empty for none",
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

/** draftOf is a setting's value as its field shows it. */
function draftOf(s: Setting): string {
  return Array.isArray(s.value) ? s.value.join(", ") : String(s.value);
}

/** parseDraft is the value a field's text sets, or null when it is out of the setting's bounds. */
function parseDraft(s: Setting, text: string): number | number[] | null {
  if (Array.isArray(s.value)) return parseIDs(text);
  if (!/^-?\d+$/.test(text.trim())) return null;
  const n = Number(text.trim());
  if ((s.min !== undefined && n < s.min) || (s.max !== undefined && n > s.max)) return null;
  return n;
}

function SettingRow({ s, changed }: { s: Setting; changed: (next: Settings) => void }) {
  const { run, busy } = useRun();
  const [draft, setDraft] = useState(draftOf(s));
  const info = about[s.name] ?? { label: s.name, help: "" };
  const save = (value: number | boolean | number[]) => {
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
            inputMode={Array.isArray(s.value) ? "text" : "numeric"}
            value={draft}
            onChange={(e) => {
              setDraft(e.target.value);
            }}
          />
          <Button type="submit" aria-label={`Save ${info.label}`} disabled={busy || parsed === null || draft === draftOf(s)}>
            Save
          </Button>
        </form>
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
