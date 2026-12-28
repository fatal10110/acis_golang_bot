# `bots` command reference

Everything this project does is one program, `bots`, with six subcommands. This page describes
each of them, every flag, and what the exit codes mean. For a step-by-step setup (server
configuration, the secret file, WSL2 and Windows), follow [`home.md`](home.md) first.

`bots <command> -h` prints the flags of the version you have.

## Contents

- [Commands](#commands)
- [Exit codes](#exit-codes)
- [Shared flags](#shared-flags): server and login, accounts and names, game data and maps, GM
  control, merchants, diagnostics
- Commands in detail: [`geopack`](#bots-geopack), [`navbuild`](#bots-navbuild),
  [`geoquery`](#bots-geoquery), [`accounts`](#bots-accounts), [`swarm`](#bots-swarm),
  [`ui`](#bots-ui)
- [Personas](#personas)
- [Files](#files)

## Commands

| Command | What it does | When you run it |
| --- | --- | --- |
| [`bots geopack`](#bots-geopack) | Packs the server's map data (geodata) into a cache file. | Once, and after each geodata update. |
| [`bots navbuild`](#bots-navbuild) | Builds the route cache that bots plan their walks on. | After each `geopack`, after a `doors.xml` change, and after an update that changes the cache format. |
| [`bots geoquery`](#bots-geoquery) | Writes a test file to check the bot's map answers against the server's. | Before changing the map code in `internal/geo`. |
| [`bots accounts`](#bots-accounts) | Creates or checks a swarm's accounts, one slow login at a time. | Optional, before the first swarm run. A bot's first login also creates its account. |
| [`bots swarm`](#bots-swarm) | Runs a fixed group of bots, all with one persona, until stopped. | To run bots from the command line or a service. |
| [`bots ui`](#bots-ui) | Runs bots under a local web control panel and remembers them. | To manage bots one by one from a browser. |

Every persona walks using the map caches
([D13a](decisions.md#d13a-no-walking-without-geodata)), so `swarm` and `ui` need both caches and
the datapack before any bot can play.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Finished, or stopped by `Ctrl+C` or `SIGTERM`, or `-h` was given. |
| 1 | Something went wrong while running: the secret file could not be read, a cache is missing or out of date, a port is taken, a login was refused during `accounts`, ... The error message says which. |
| 2 | The flags or arguments are wrong, or the subcommand is unknown. |
| 3 | `swarm` only: the swarm stopped itself because restarting would not help. Either a password was refused (the credential breaker), or every bot stopped for a reason that would happen again: a refused password, an account kept in use elsewhere, or repeated disconnects. |

> [!WARNING]
> **Never restart automatically on exit code 3.** A restart loop is a login loop, and three refused
> logins in a row get the IP banned. The sample systemd unit (`ops/acis-bots.service`) sets
> `RestartPreventExitStatus=3` for this reason.

## Shared flags

### Server and login

Used by `accounts`, `swarm` and `ui`.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-login host:port` | `127.0.0.1:2106` | Login server address. |
| `-game host:port` | advertised | Game server address to dial instead of the one the login server advertises (use when the server's `Hostname` is not public). Not on `accounts`. |
| `-server-id N` | `1` | Game server id to play on. Not on `accounts`. |
| `-timeout D` | `10s` | Longest wait for each read or write of a login or game entry. |
| `-local-addr IP` | OS picks | Source IP of every dial, when the host has several and only one is allowlisted. |
| `-allowlisted` | off | The source address is on `AcceptFilterAllowlist` of both servers, so logins are not spaced. Never pass it from an address the servers do not allowlist. |

**How logins are paced.** A server bans an IP that opens four connections to it less than a second
apart, and the login and game servers each count only their own. So, without `-allowlisted`, the
bots leave at least 1.25 seconds (plus a little random jitter) between two connections to the same
server: between login dials, and between game dials. A bot's game dial right after its login dial
does not wait, so a swarm logs in at about one bot per 1.25-1.75 seconds, or slower when a login
and game entry take longer. With `-allowlisted` there is no spacing, until the first time a server
closes a connection the moment it opens; from then on the spacing is back for the rest of the run. Either way, bots log in one at a time, and the first refused password stops all further
logins (the credential breaker).

### Accounts and names

| Flag | Commands | Meaning |
| --- | --- | --- |
| `-secret-file PATH` | all three | The secret the per-bot passwords derive from (HMAC-SHA256 over the account name). A regular file of at most 4 KiB, mode `0600` (on Windows: an owner-only ACL), or it is refused; surrounding whitespace is ignored. Never log, commit or paste it. |
| `-prefix P` | all three | Account prefix: lowercase letters and digits ending in a letter. Accounts are `P1` to `PN`. For `ui`, required when the registry is created, then stored. |
| `-bots N` | `accounts`, `swarm` | Number of accounts. |
| `-persistent` | `accounts`, `swarm` | Persistent swarm: a bot reconnects after its session in the world ends (without it, the bot stops), and the secret must be strong: at least 16 bytes, not one repeated character, no placeholder word such as `changeme`. |
| `-name-marker TEXT` | `swarm`, `ui` | Text that marks the bots' character names (default `Bot`; D7). |
| `-name-marker-at suffix\|prefix` | `swarm`, `ui` | Where the marker goes (default `suffix`). |

### Game data and maps

Used by `swarm` and `ui`; `navbuild` and `geoquery` take the map flags too.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-datapack DIR` | none | Local copy of the server's `aCis_datapack/data/xml`: farming spots, NPCs, items, skills, zones, doors. The server's `data/html` must be in an `html` directory beside it (the dialog pages that open the multisell lists): the process stops at start without it. |
| `-geodata DIR` | none | Geodata region files the caches were built from. Only stat'ed (size and mtime key the cache). |
| `-geoengine FILE` | none | Local copy of the server's `geoengine.properties` (region list, `GeoDataType`). |
| `-geodata-cache FILE` | none | Cache written by `bots geopack`. |
| `-nav-cache FILE` | none | Cache written by `bots navbuild`. |
| `-nav-lru-bytes N` | 64 MiB | Bound of the process-wide cluster result cache of the nav hierarchy. |
| `-spawn-multiplier F` | `1` | The server's `SpawnMultiplier` (`npcs.properties`); scales how many bots a spot takes. |
| `-spawn-events LIST` | `extra_mob;18age;start_weapon` | The server's `SpawnEvents`, semicolon-separated: which event spawns run. |
| `-spot-dry-share F` | `0.36` | With the navigation loaded, the share (0 to 1] of a wet-centred farming spot's territory that must be dry walkable ground for the spot to be kept as a shore spot (#1306). The `farming spots` start line logs it with `wet_dropped` and `shore_kept`. Spots whose nearest dry ground is past 400 units of the centre (the sea floor) are dropped whatever the share, and only ground on the territory's height band counts, as it is where the server spawns a monster. The start lines `shore spot` give each candidate's verdict. |
| `-spot-table` | off | Gathers what the bots met at a spot, in memory only (FE3b, #1111): each solo stay feeds its hours every five minutes of the stay and at its end, and its deaths to monsters (not to players, not in a party, not on an earning spot), by spot, level band (5 levels) and role, with a half-life of six hours. A spot's value an hour (the hunt value, the party exp rate, the earning mode's rate) is then scaled by 1 / (1 + deaths an hour x `-spot-table-death-hours`), the deaths an hour of its cell shrunk toward the fleet's pooled rate of the band and role. The order of the claim's keys does not change. It keeps the stay bookkeeping on without `-outcome-log`. Off, nothing changes. |
| `-spot-table-death-hours F` | `0.25` | With `-spot-table`, the hours a death is priced at when it scales a spot's value; at least 0, and 0 gathers without scaling. |
| `-servitor-lines` | off | Draw the bots' branches with the servitor lines (Dark Avenger, Necromancer, Warlock, Elemental Summoner, Phantom Summoner; `docs/servitors.md`). Off keeps the branch tables without them (D51). |
| `-brain present\|new` | each preset's own | The brain every bot plays for this run, over the preset's own (`docs/new-brain.md`). `new` is the new brain (`internal/brain`), which plays a preset only when it has every feature the preset names: today every preset of the catalog (the recipe project was the last feature it lacked). `-workshops` with `-brain new` is accepted: the workshop preset is one of them. A preset it lacks a feature of is refused at start (`bots swarm` stops; `bots ui` refuses the run and the preset check), so that no bot logs in only to be refused. A bot refused after it logged in stops for good (`ErrBrainRefused`). `bots ui` also refuses to start when a bot marked online plays a preset the flag refuses, so one run with the flag never marks the fleet offline in the registry. Every preset of the catalog names the new brain (#1165), so without this flag, `-preset-brains` (a saved `preset_brains` setting) and `-brain-new-share` every bot plays it. `-brain present` is the way back for a whole run, with no build and no file change. `-brain` sets the brain of every bot (`new` all, `present` none): it does not combine with `-brain-new-share`, which is refused at start. |
| `-preset-brains L` | none | `bots ui` only: the brain of single presets, `preset=present` or `preset=new` entries separated by spaces or commas (`hunter=new town=present`; every preset of the catalog may be named). A preset left out plays its own brain, the new one, so `preset=present` is the way back for one preset. `-brain` overrides it for one run; under `-brain-new-share` every preset not named `new` is split, those named `present` too. An unknown or repeated preset, another brain name, or `new` for a preset the new brain lacks a feature of is refused. The `preset_brains` panel setting, so a saved value (an empty one too) wins over the flag. A bot takes a changed value when it next starts (despawn and spawn it, or restart the panel); a reconnect within a run keeps its brain, and the bot list shows the brain the running bot plays. The party organizer keeps bots of the two brains out of each other's parties, so with `support=present` and the farmers on the new brain it does not group them. |
| `-brain-new-share S` | not given | Splits the fleet: the share of the bots, 0 to 1, that play the new brain; the others play the present brain, whatever their preset's own, so `0` puts every bot on the present brain. A preset named `new` by `-preset-brains` (or `preset_brains`) stays wholly on the new brain. Not given, there is no split and each preset plays its own, the new brain. A share that could move no bot, every preset named `new`, or in `bots ui` the preset of every bot of the registry, is refused at start. A bot's brain is drawn by its account (SHA-256 of a salt of its own and the account name, apart from the rest-switch draws), so the same account plays the same brain on every start, restart and restore, in every process, and a swarm's and a panel's bots of one account name agree. The draw is not changed by the preset. With a share above 0 every preset of the run must be one the new brain plays (see `-brain`), whatever its accounts draw: `bots swarm` refuses the persona and `-workshops` at start, `bots ui` refuses a start with a bot marked online on another preset, the panel's preset check and a run; so no bot logs in only to be refused. Not with `-brain`. Flag only: the panel has no setting for the share (`preset_brains` names whole presets). The brain is named where a run is read: the `panel starts` and `swarm starts` lines log `brain` and `brain_new_share` (`none` when the flag is not given), the panel's `bot starts` line, bot list and bot page show each bot's brain, the session meter line and the CPU profile label carry `brain=`, and each outcome record has a `brain` field. The split run's runbook is `docs/home.md`, section 4. With a share strictly between 0 and 1 the bot party organizer keeps the two halves out of each other's parties (`docs/parties/composition.md`, "Halves of a split run"); a share of 0 or 1 leaves its plans as they are. What still mixes the halves is named there. |

The bots read both caches without changing them, and never rebuild them. If a cache is missing or
out of date, the error message names the command that rebuilds it.

### GM control

Used by `swarm` and `ui`. See [`gm-control.md`](gm-control.md).

| Flag | Meaning |
| --- | --- |
| `-commanders IDS` | Comma-separated object ids of the GMs who may command the bots by whisper, with no database check. Excludes `-gm-dsn-file`. |
| `-gm-dsn-file PATH` | File (mode `0600`) holding the game database DSN the bots check a whispering GM's access level in. Excludes `-commanders`. |
| `-gm-min-level N` | Access level (1-8) from which a character commands the bots, in place of the server's `isGM` levels. Needs `-gm-dsn-file`. |

With neither flag, bots ignore command whispers. Who may command a bot, and why, is explained in
[D3](decisions.md#d3-only-gms-command-bots). Under `bots ui` the Settings page can change
`-commanders` and `-gm-min-level` while the bots run; commanders saved there are obeyed with no
database check even beside `-gm-dsn-file`, which still checks every other sender (see
[`bots ui`](#bots-ui), Settings).

### Merchants

Used by `swarm` and `ui`; they bound the `merchant` persona.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-store-budget N` | `50000` | Adena each merchant's private store may sell for per session. |
| `-valuables-budget N` | `2000000` | Adena each merchant's valuables may sell for per session, by trade and store, apart from `-store-budget` ([valuables](valuables/README.md)). |
| `-workshop-budget N` | `5000000` | Adena each workshop's sell stores of its products may sell for per session, apart from `-store-budget` (`-persona workshop` or `-workshops`, [crafter market](crafter-market.md) D57 Q4). |
| `-stores-per-town N` | `5` | Most bot stores open in one town at a time. With 2 or more, one place per town is kept for a workshop: other stores take it only while a workshop holds a place there ([crafter market](crafter-market.md), Q10). |
| `-store-spacing N` | `150` | Least distance between two bot stores, in game units. |
| `-ad-region-gap D` | `1m` | Least time between two Trade ad lines of the process's merchants in one region. |
| `-ads-per-hour N` | `30` | Most Trade ad lines the process's merchants say in an hour. |

Under `bots ui` the Settings page can change each of these while the bots run, inside the same
bounds (see [`bots ui`](#bots-ui), Settings).

### Rest switches

Used by `swarm` and `ui`. A flag gives each FE2 rest rule ([`composition.md`](composition.md),
FE2) a share of the bots, from `0` (off) to `1` (every bot). `rest-with-party` is on for every bot
by default; the other rules are off:

| Flag | Default | Turns on | Changes the rest of |
| --- | --- | --- | --- |
| `-rest-on-need-share S` | `0` | `rest-on-need`: a rest stands at the MP the next kills take. | Damage bots |
| `-rest-plain-hit-share S` | `0` | `rest-plain-hit`: no MP rest for a bot that wins with the plain hit. | Damage bots |
| `-rest-with-party-share S` | `1` | `rest-with-party`: a healthy party's leader takes no MP rest, and a member stands when its leader stands. | Damage bots in a bot party |
| `-rest-for-rebuff-share S` | `0` | `rest-for-rebuff`: a rest stands at the MP the next rebuff takes. | Support bots that buff others |
| `-demand-worn-grade-share S` | `0` | `demand-worn-grade`: a demand publishes the pieces of the best grade the bot can wear now (#1500). | Bots on the new brain only |
| `-demand-near-level-share S` | `0` | `demand-near-level`: a demand hunt takes the spots nearest the bot's own level first (#1501). | Bots on the new brain only |
| `-attack-order-share S` | `0` | `attack-order`: against a monster where the model says one of the row's attack steps kills more than 10 % sooner when it goes first, that step goes first (#1605, [`strategy.md`](strategy.md), "Combat behavior per kit"). | Rogue, Elven Scout, Assassin and Tyrant rows on the new brain only |

- A bot's group is drawn from its account name, so it keeps it across sessions and restarts, under
  `swarm` and `ui` alike, whatever `-bots` or its preset is. A share is what each account's chance
  is, so a small fleet's split is only close to it: `0.5` of 40 bots can be 15 or 25.
- The switches are drawn independently: a bot can have several on, and `1` for each turns them all
  on for the whole fleet.
- Each bot's `session meter` line names the switches it has on (`switches=rest-on-need,...`; no key
  with none, as under `-rest-with-party-share 0` and no other share), so a run's deaths, exp, adena and bot-hours can be grouped by switch
  ([`home.md`](home.md), section 4). A switch is given to a bot of any preset; compare on and off
  within the bots it changes.
- The two `demand-*` switches and `attack-order` are for the new brain: the present brain does not read them, so a
  bot on the present brain never has them on. The share is drawn for the bots that play the new
  brain, which is every bot by default: `-demand-worn-grade-share 0.5` gives it to about half the
  fleet, and with `-brain-new-share 0.5` to about a quarter. The bots of a preset named `present`
  by `-preset-brains` or `preset_brains` (`bots ui`) do not get it outside a split run. A share
  above `0` is refused at start when no bot can play the new brain: `-brain present`,
  `-brain-new-share 0` with no preset named `new`, or every preset named `present`. Their draw has a salt of
  its own, apart from the other four (each switch still draws its own group, by its name).
- None of them changes a bot that hunts players, force-attacks or fights in arenas or sieges. They
  are not panel settings: `bots ui` takes them from its command line at every start.

### Bot parties

Used by `swarm` and `ui`; they tune the bot party organizer
([composition](parties/composition.md#size-band-location)).

| Flag | Default | Meaning |
| --- | --- | --- |
| `-party-band N` | `3` | Most levels apart the bot members of a forming bot party may be; 0 to `-party-max-spread`. |
| `-party-max-spread N` | `5` | Most levels apart the bot members of a bot party may be before it breaks as `level spread`, and how far below its members a party carries a stranded bot; `-party-band` to 80. Past 5 the leader takes the spots safe for its lowest member, ranked by the exp an hour the server's falloff leaves the party (#1007). |
| `-party-xp-cutoff C` | `level 20` | The game server's party exp cutoff (`players.properties` `PartyXpCutoffMethod` with `PartyXpCutoffLevel` or `PartyXpCutoffPercent`): `none`, `auto`, `level N` (0 to 80) or `percentage P` (0 to 100). No auto party is formed or kept with a bot member it leaves out of a kill's share; such a party breaks as `xp cutoff` (#1007). Set it to the server's: the default is the server's default. |
| `-party-weights W` | `farmer=1 merchant=1 pvp=1 support=1 workshop=1` | The bot party weights (#1008): space- or comma-separated `preset=weight` entries (`crafter`, `farmer`, `hunter`, `hunter-market`, `hunter-party`, `hunter-supplies`, `hunter-town`, `merchant`, `pvp`, `support`, `town`, `workshop`; 0 to 100, a preset left out weighs 0) and optional `role:damage`, `role:healer`, `role:support` factors (0 to 100, 1 when left out). A bot weighs its preset's weight times its role's factor: 0 is never in a bot party, except that a stranded bot is carried whatever it weighs (a `town` bot weighs 0 by default; #1045), though it leads none; the heavier Damage bot leads first and the heavier bot is taken first, after a stranded bot a party carries. The `party_weights` panel setting. |
| `-kill-falloff-gap N` | `5` | The game server's kill exp falloff gap (`server.properties` `KillLevelPenaltyLevelGap`), 0 or more: a kill's exp falls once its killer, for a party its top member, is more than N levels above the monster. A leader of a band wider than `Below + Above` ranks its spots by the exp the server pays the party ([spots](parties/spots.md#fit-by-level), #1039). The `kill_falloff_gap` panel setting. |
| `-demand-weight W` | `1` | The demand hunt's weight, 0 to 100 ([demand hunts](demand-hunts.md#dh1-workshop-wants), #1054): a bot with a scroll sale route values a recipe scroll a workshop wants on the market board at the workshop's price times W; 0 turns the demand hunt off. The `demand_weight` panel setting. |
| `-demand-hold D` | `1h` | How long a want claim holds a solo bot at a spot under its level window for a wanted scroll, whole minutes, a minute to a week; then the want is worth nothing to it for `-demand-cooldown`. The `demand_hold` panel setting, in whole minutes. |
| `-demand-cooldown D` | `1h` | How long a want is worth nothing to a bot after `-demand-hold` ran out on it, whole minutes, 0 to a week. The `demand_cooldown` panel setting, in whole minutes. |
| `-demand-keep D` | `2h` | How long a bot keeps a looted item a buyer posts more for than a merchant pays from the junk sale ([demand hunts](demand-hunts.md#dh6-routing-and-fulfillment), #1059), while its load stays under the half-speed band, whole minutes, 0 to a week; 0 keeps none. Then it sells as before. The `demand_keep` panel setting, in whole minutes. |
| `-kill-falloff-factor F` | `0.8333333333333334` (5/6) | The game server's kill exp falloff factor (`server.properties` `KillLevelPenaltyFactor`), more than 0 and at most 1: each level past the gap keeps F of a kill's exp; 1 is no falloff and the rank is plain exp an hour. Set both to the server's: the defaults are the server's stock. The `kill_falloff_factor` panel setting. |
| `-drop-rate-items R` | `1` | The game server's item drop rate (`server.properties` `RateDropItems`), 0 to 1,000,000 ([the hunt](crafter-market.md#3-the-hunt), #1549). The server rolls a DROP category once per unit of the rate, a fraction counting one more roll, so the **new brain** counts a DROP item `ceil(R)` times as many a kill: a spot's items, a wanted scroll's worth and the kills a scroll takes (the inspect's sources). The present brain prices at rate 1 whatever R is. Set it to the server's (the live server runs 100); the default 1 is today's numbers. The new brain's valuables score reads it too: an item's rarity follows the supply the rate makes (`TravelMap.RatedSupply`, #1556). A flag of `bots swarm` and `bots ui`, and for `bots ui` the `drop_rate_items` panel setting (#1556): the flag is the setting's start value, a rate the panel saved wins at the next start (with a Warn naming it) and a rate never saved leaves the flag's in effect. |
| `-drop-rate-spoil R` | `1` | The game server's spoil rate (`RateDropSpoil`), 0 to 1,000,000: as `-drop-rate-items` for the items a spoiled kill gives. The `drop_rate_spoil` panel setting. |
| `-drop-rate-currency R` | `1` | The game server's adena rate (`RateDropCurrency`), 0 to 1,000,000: as `-drop-rate-items` for the adena a kill gives, the largest part of a spot's worth an hour to the new brain at the live server's 1000. The `drop_rate_currency` panel setting. |
| `-recipe-drive N` | `0` | The recipe drive ([recipe-drive](recipe-drive.md), #1552, the epic #1548): at most N bots at once, 0 to 1000 (a cap: one party of `-party-size` bots a scroll still short, two for a recipe short of two), hunt the Create Item 4 armor recipe scrolls fewer than two workshops know. The organizer forms bot parties of **new-brain** bots for the monster that drops a scroll most often an hour at the server's rates (`-drop-rate-items`), below the members' band if need be, and the workshops each ask for a different one; a party ends when two workshops know the recipe, after `-demand-hold` or when no spot passes the fight model. A bot of the present brain is never drawn; 0 hunts none. The `recipe_drive` panel setting. |

A band over the spread, a negative band, a spread over 80, a cutoff the server does not name, a
negative falloff gap, a falloff factor outside (0, 1], a demand weight outside [0, 100], a demand hold
under a minute or a negative demand cooldown or keep, or a drop rate below 0 or over 1,000,000, is refused at start, the flag named. Under `bots ui`
the Settings page can change both while the bots run (see [`bots ui`](#bots-ui), Settings).

### Diagnostics

Used by `swarm` and `ui`. All endpoints accept loopback addresses only.

| Flag | Meaning |
| --- | --- |
| `-metrics ADDR` | Serves live counters as JSON at `/debug/vars` (for example `127.0.0.1:6060`). The panel's dashboard shows them without it. |
| `-pprof ADDR` | Serves Go profiles at `/debug/pprof/`. Heap profiles can hold strings: an owner diagnostic. |
| `-outcome-log FILE` | One JSON line per farming bot's spot stay (spot, class, level, minutes, experience, adena, deaths, kills, the model's estimate). No names, no chat. Rotated past 64 MiB, one older file kept. |
| `-max-procs N` | The CPU cap: how many OS threads run Go code at once (about N cores). The `GOMAXPROCS` environment variable wins when it is a positive number. Default: half the logical CPUs rounded down, at least 1. The start line logs the value and its source. |
| `-crash-file FILE` | `swarm` only: where the Go runtime's crash output is kept besides stderr. Default `crash.log` in `acis-bots` under the user's config directory; `ui` writes it to `-data-dir`. |

To bound memory, cap the number of bots (`-bots`, `-max-online`) and set the `GOMEMLIMIT`
environment variable, for example `GOMEMLIMIT=1GiB`. CPU is bounded by `-max-procs`.

## `bots geopack`

```bash
bots geopack -geodata DIR -geoengine FILE [-out geodata.cache]
```

Packs the map regions listed in `geoengine.properties` into one cache file, and prints a hash of
the region list. The bots map this file into memory read-only instead of loading the geodata.

Copy the geodata with `rsync -a`, which keeps each file's size and modification time. The cache
records them, and the bots refuse the cache as soon as any region file changes, until you pack it
again.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-geodata DIR` | | The datapack's `data/geodata`. |
| `-geoengine FILE` | | Local copy of the server's `geoengine.properties`. |
| `-out FILE` | `geodata.cache` | Cache to write. |

## `bots navbuild`

```bash
bots navbuild -geodata DIR -geoengine FILE -geodata-cache FILE -datapack DIR [-out nav.cache]
```

Builds the route hierarchy that bots plan their walks on ([`navigation.md`](navigation.md),
section 2). It reads the geodata cache, `doors.xml` and the `zones/` files (it uses the water zones), and takes about ten
minutes on half the CPU cores. Build it again after every `geopack`, every `doors.xml` change, and
every bots update that changes the cache format (the bots will tell you).

| Flag | Default | Meaning |
| --- | --- | --- |
| `-geodata`, `-geoengine`, `-geodata-cache` | | As above; the cache defaults to `geodata.cache`. |
| `-datapack DIR` | | The datapack's `data/xml`. |
| `-out FILE` | `nav.cache` | Cache to write. |
| `-workers N` | half the cores | Clusters built at once. |
| `-covered N` | `100` | Extra cost, in tenths of a cell, of a step out of covered ground (under a roof or an upper floor), at most 100; 0 weighs none. |

## `bots geoquery`

```bash
bots geoquery -geodata DIR -geoengine FILE -geodata-cache FILE [-out geoquery.dump] [-seed 1] [-n 1000]
```

Picks sample points (walls, ledges, places with several floors, random spots), records what the
bot's map code answers for each, and writes them to a file. Then run the server's
`geoprobe -expected-dump FILE` from a server checkout: it must report `agreement=100.00%`. Do this
before any change to `internal/geo`. The same seed always gives the same file.

## `bots accounts`

```bash
bots accounts -secret-file PATH -prefix P -bots N [-persistent] [-login host:port] [-interval 1.5s] [-allowlisted]
```

Logs each account in once, just far enough to see the server list. If the login server has
`AutoCreateAccounts` on, this creates the account with its derived password; for an existing
account it checks the password. The first failure stops the run, because refused passwords count
toward an IP ban. Run it before a swarm, never at the same time as one from the same IP.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-interval D` | `1.5s` | Pause between the end of one login and the next dial: at least `1.25s`, or any value from 0 with `-allowlisted` (0 when unset). |

## `bots swarm`

```bash
GOMEMLIMIT=1GiB bots swarm -secret-file PATH -prefix P -bots N -persistent \
  -login host:port -datapack DIR \
  -geodata DIR -geoengine FILE -geodata-cache FILE -nav-cache FILE \
  [-persona farmer] [-support K] [-metrics 127.0.0.1:6060] [-gm-dsn-file PATH]
```

Plays accounts `P1` to `PN` until you stop it with `Ctrl+C` or `SIGTERM`. The bots log in one at
a time. With `-persistent`, a bot reconnects whenever its session ends ([`home.md`](home.md),
section 5); without it, a bot stops once its session ends.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-persona NAME` | `farmer` | What every bot plays; see [Personas](#personas). |
| `-support K` | `0` | With `-persona farmer`, the last K accounts play `support` instead: the healers the party organizer groups with the farmers. |
| `-no-parties` | off | Run no bot party organizer; bots only join parties players invite them to ([parties](parties/README.md)). |
| `-clan-inviters NAMES` | any player | Characters whose clan invitation a `crafter` accepts while clanless. |
| `-sevensigns-members NAMES` | none | `pvp` bots that play Seven Signs member mode ([CP potions](pvp/cp-potions.md)). |
| `-sevensigns-max-members N` | `1` | The most names `-sevensigns-members` may list. |
| `-signs-seal avarice\|gnosis` | `gnosis` | The seal a Seven Signs member votes when Dusk holds none. |
| `-record DIR` | none | Writes the first frame of every game opcode read: test fixtures for the decoders. |

## `bots ui`

```bash
bots ui -secret-file PATH -prefix P -login host:port -max-online 10 \
  -datapack DIR -geodata DIR -geoengine FILE -geodata-cache FILE -nav-cache FILE \
  [-import-prefix hz -import 20]
```

Runs bots under a web control panel instead of a fixed swarm
([D10](decisions.md#d10-a-local-control-panel)). Every bot you create is saved in a local registry,
and when the panel restarts, the bots that were online log back in as the same characters. Open
<http://127.0.0.1:8090/> in a browser. The panel's pages are described in [`home.md`](home.md),
section 8.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-listen ADDR` | `127.0.0.1:8090` | Loopback address the panel serves on; any other address is refused. |
| `-data-dir DIR` | `acis-bots` under the user's config directory | Registry directory (`bots.json`), locked while the panel runs. |
| `-max-online N` | `10` | Most bots online at once. Raise the server's `MaximumOnlineUsers` by as many. |
| `-import-prefix P`, `-import N` | | Import accounts `P1` to `PN` of an earlier swarm as never-create bots of the `farmer` preset. |
| `-import-marker`, `-import-marker-at` | `Bot`, `suffix` | The name marker the imported swarm ran with. |

A binary built from source embeds the panel's page only after `make ui`; without it the panel
serves a page that says so, and the API still works.

**Settings.** The panel's Settings page (`GET` and `POST /api/settings`) changes these flags while
the bots run, each inside its flag's bounds: `-commanders`, `-gm-min-level`, `-max-online`,
`-servitor-lines`, `-preset-brains`, `-store-budget`, `-valuables-budget`, `-workshop-budget`, `-stores-per-town`,
`-store-spacing`, `-ads-per-hour`, `-ad-region-gap` (in milliseconds there, 1000 or more),
`-party-band` and `-party-max-spread` (a band over the spread in effect is refused).

- A value saved on the page is kept in `bots.json` and wins over its flag at every later start,
  whether the flag is given or left at its default; the flag only seeds a setting never saved. A
  start whose command line gives a flag that differs from the saved value logs a warning naming the
  value used. The page marks each value "saved in panel" or "from flag".
- When a change applies: the commanders, the GM level and the ad limits at once; `-max-online` to
  new spawns (lowering it logs no bot out); the store limits to new stores (lowering them closes no
  store); the budgets, `-servitor-lines` and `-preset-brains` on each bot's next session, which is
  its next start, not a reconnect; the party band and spread
  on the next party pass (every 30 s), which breaks every auto party over a lowered spread as
  `level spread` and forms with the new band (a band change breaks no party); the party xp cutoff
  on the next party pass too, which breaks every auto party with a bot member a stricter one leaves
  out as `xp cutoff`. As with the flag,
  `-stores-per-town` under 2 keeps no place for a workshop: other stores may then fill a town.
- Every change is logged at Info with the old and new value. No path, address or secret is a
  setting.
- Beside the commanders, a find box (`GET /api/players/find?name=`) resolves a character name,
  trimmed and in any case, to the object id of a player an online bot has in sight, and Add puts
  the id in the field for Save. It reads the bots' snapshots only: it sends no packet and logs
  nothing. A name no bot sees is said so; a name with two ids is shown as a conflict, and neither
  is offered.

## Personas

`-persona` (for `swarm`) and the panel's preset picker choose from the same list
(`cmd/bots/persona.go`). Every preset farms at the datapack's spots and walks using the route
cache. Each preset's role is set by [D21](decisions.md#d21-each-preset-plays-a-role-and-farmer-is-the-default).

| Preset | What the bot does | Design |
| --- | --- | --- |
| `farmer` | Deals damage. Hunts monsters alone or leads a party of bots. | [strategy](strategy.md), [parties](parties/README.md) |
| `support` | Heals and buffs its party while farming with it. | [plan](plan.md) (M2), [parties](parties/README.md) |
| `town` | Spends 10-20 minutes in town running errands (shops, trainer, Newbie Helper, gatekeepers), then farms for 30-60 minutes. | [plan](plan.md) (M4), [D44](decisions.md#d44-town-bots-also-farm) |
| `merchant` | Farms for loot and sells it in a private store. Sells rare finds by advertising on Trade and haggling by whisper. | [plan](plan.md) (M4), [valuables](valuables/README.md) |
| `crafter` | A Dwarven Fighter that joins a player's clan, crafts from the clan warehouse and puts the products back. | [crafting](crafting.md) |
| `workshop` | A Dwarven Fighter outside any clan: hunts, and in town crafts and sells from its workshop store. | [crafting](crafting.md) |
| `pvp` | Farms between fights. Takes duels, fights flagged and karma players, visits arenas, joins clan wars and sieges. Never attacks innocent players unless enabled. | [pvp](pvp/README.md) |
| `hunter` | The hunting core alone: claims a spot, fights, rests, loots, drinks potions, dies and restarts. No town errand, party or market. Not for a night at home (below). | [composition](composition.md) (FM4, NB10) |
| `hunter-supplies` | The hunter and the supplies: hunts as the hunter does, and in town buys its shots, potions and Scrolls of Escape before it sets off, sells its loot, restocks, and goes home by a Scroll of Escape when its supplies run low. No trainer, gear, party or market. Needs `-datapack`. | [composition](composition.md) (NB10), [new-brain](new-brain.md) |
| `hunter-town` | The hunter with the supplies and the town errands: in town it also learns from the trainers, wears and buys better gear, changes class and draws its dyes, enchants, rents a shadow weapon or exchanges for a dual one, asks the Newbie Guide and stores at a warehouse. Its gatekeeper hops need a town policy and its Seven Signs sign-up named members, which no flag gives it, so neither fires; no clan, party or market. Needs `-datapack`. | [composition](composition.md) (NB10), [new-brain](new-brain.md) |
| `hunter-market` | The hunter in a party (`hunter-party`), and the market and the trade: it buys its gear, shots and materials at other players' stores and workshops, sells its finds to a buy store, orders at a workshop, takes part in the demand hunts, trades with a player or a party member and hands over a party's fares. Its weight in `-party-weights` is 0, so a run puts it in bot parties only when it names it (`-party-weights hunter-market=1`); it opens no store of its own and has no workshop, crafting, project or clan, so it sells no recipe scroll. The market board exists only with `-workshops`. Needs `-datapack`. | [composition](composition.md) (NB10), [new-brain](new-brain.md), [market](new-brain/market.md), [parties](parties/composition.md) |
| `hunter-party` | The hunter with the supplies and the town errands, and the party: it leads a bot party, joins one, follows its leader, takes a player's or a GM's invitation, lists and joins in the party rooms and casts the party's buffs. Its weight in `-party-weights` is 0, so a run puts it in bot parties only when it names it (`-party-weights hunter-party=1`); no clan or market. Needs `-datapack`. | [composition](composition.md) (NB10), [new-brain](new-brain.md), [parties](parties/composition.md) |

Whatever its preset, every bot levels up, rests, dies and comes back, obeys GM whispers, and fights
back when attacked. Every preset but `hunter` and `hunter-supplies` also equips better gear (`hunter-town`, `hunter-party` and `hunter-market` do), and every
preset but `hunter` buys supplies.

`hunter` is not meant for a night at home. It runs no town errand, so it never buys, sells, stores or
trains: its shots and potions run out, an archer out of arrows cannot attack, a load too heavy to
move is dropped on the ground, and it levels without learning a skill. It is never in a bot party,
whatever its weight in `-party-weights` (as `hunter-supplies` and `hunter-town` are not; `hunter-party` and `hunter-market` are in one by their weight, which is 0 by default). What bots do in the game is a matter of
persona defaults, which can be changed
([D6](decisions.md#d6-bots-may-do-anything-a-player-may)). The safety limits are not.

## Files

| Path | Written by | Notes |
| --- | --- | --- |
| secret file | the owner | `0600`, never in the repository. Every password derives from it: losing it loses the accounts. |
| `geodata.cache`, `nav.cache` | `geopack`, `navbuild` | Rebuild after geodata, `doors.xml` or format changes. |
| `<data-dir>/bots.json` | `ui` | The registry: bots, presets, online flags, login spacing, the Settings page's saved values (file version 2; a version 1 file still loads). |
| `crash.log`, `crash.log.1` | `swarm`, `ui` | `0600`; rotated past 1 MiB. |
| outcome log | `-outcome-log` | JSON lines, rotated past 64 MiB. |
