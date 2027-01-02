# Running the bots from home

The bots run on the owner's machine and play over the internet, through the servers' public
addresses, like real players (`docs/plan.md`, D9 and "Home run"). The ban risks of this run are
accepted (D11). The servers stay on their own host; this guide replaces the same-host run in
[`docs/hetzner.md`](hetzner.md), which is kept as an archive. Server keys are from the acis_golang
`docs/run-servers.md`.

## 1. Retire the Hetzner run first

Both runs log in the same accounts, so running both makes them kick each other. Before the first
home run, on the server host:

```bash
sudo systemctl disable --now acis-bots      # stop it and keep it from starting at boot
```

Then replace its `127.0.0.2` allowlist entry with the provider range (section 2). Keep
`/etc/acis-bots/secret` until it is copied to the owner's machine (section 3).

## 2. Server configuration

In `loginserver.properties` and in `server.properties` (both files take the key), allowlist the
owner's provider range instead of `127.0.0.2`:

```properties
AcceptFilterAllowlist = 203.0.113.0/24
```

- The value is a list of IPs and CIDR prefixes (comma, semicolon or space separated). A malformed
  entry fails the boot.
- The servers read it at boot only: restart **both** servers after a change.
- The range is the provider's, so a home IP change inside it stays allowlisted. Every other
  customer of that range skips the accept filter too: that is the accepted risk (D11).

In `loginserver.properties`:

```properties
AutoCreateAccounts = True
```

The bot accounts are created by their first login (`bots accounts` checks them).

In `server.properties`:

```properties
# The address the login server advertises in the ServerList: public, as for real players.
Hostname = game.example.org
# The bot cap plus the real players you expect.
MaximumOnlineUsers = 150
```

- If `Hostname` cannot be public, give the swarm the game address with `-game <public host:port>`:
  it replaces the advertised address on every game dial.
For a clan crafter (`docs/crafting.md`, D17), in `clans.properties`:

```properties
MembersCanWithdrawFromClanWH = True
```

Then, as the clan leader in game, give grade 6 (where new members join) the clan warehouse
privilege once. Without both, only the leader withdraws and the crafter cannot see the warehouse.

- Raise `MaximumOnlineUsers` by the bot cap: `-bots N` today, the control panel's `-max-online`
  once it lands (`docs/plan.md`, section 8). Bots cannot see the live player count, so a full
  server refuses their logins instead of the cap adapting.

## 3. The owner's machine

Copy the Hetzner host's secret file, so the swarm derives the same passwords and re-uses the `hz`
bots (their accounts and characters):

```bash
install -d -m 0700 ~/.config/acis-bots
scp HOST:/etc/acis-bots/secret ~/.config/acis-bots/secret    # read it with sudo on the host
chmod 0600 ~/.config/acis-bots/secret                        # never commit or log it
```

The account prefix stays `hz` (`-prefix hz`). Delete the file from the host once the home run
works, or keep it there only with the unit disabled.

A bot build expects one server version: release v0.2.15 of `fatal10110/acis_golang`, which
`internal/serverpin` names and `go.mod` pins the server's shared module at. Run that release on the
server and copy its datapack. Nothing checks the server's release at start: a build connects to a
server of another release all the same.

The datapack is checked at start as far as its names go. The process stops when a table the bot uses
holds an element or attribute that the server's loaders of the pinned release do not read, and the
message names the file and the name: copy the datapack of the pinned release, or move the bot to the
server's release. `doors.xml` is checked with the geodata flags, which are what read it (`bots
navbuild` stops the same way, on it and on `WaterZone.xml`). Three things are logged as warnings and do
not stop the start: a row a loader leaves out, a value that names a table entry that is not there (a
spawnlist maker's unknown territory, say), and a name in one of the zone files the bot takes no zones
from. It is no check of contents: a datapack of another release that uses the same names loads,
whatever it says with them.

Keep a local copy of the server's datapack XML, which the bots pick farming spots from:

```bash
rsync -a HOST:PATH/aCis_datapack/data/xml/ ~/acis-datapack/xml/
rsync -a HOST:PATH/aCis_datapack/data/html/ ~/acis-datapack/html/
```

The `html` directory (the server's dialog pages) goes beside the `xml` directory, not inside it: the
bots read the pages from `<datapack>/../html`, so a home-run folder holding `datapack-xml` holds
`html` next to it. The pages say which multisell lists an NPC's dialog opens: without them no list is
reachable and the shadow rental and the exchange errands have no source. `bots swarm` and `bots ui`
stop at start when `-datapack` is given and that directory is missing, and the message names the
directory it looked for. The start logs `multisell index` with the rows indexed and the gear items
they make (`rows`, `items`, `gear_items`, `dual_gear`, `luxury_gear`): the shipped datapack makes 366
items, 60 of them duals; a start that logs zero has no errand to run.

Keep a local copy of the server's geodata and of its `geoengine.properties`, then pack the listed
regions once into the cache the bots map read-only (docs/navigation.md, section 1). `rsync -a`
keeps each region file's size and mtime, which the cache is keyed on: a cache built by the
server's `geopack` stays valid, and any changed region file makes the bots refuse the cache until
it is packed again. The bots never load geodata onto their heap.

```bash
rsync -a HOST:PATH/aCis_datapack/data/geodata/ ~/acis-datapack/geodata/
rsync -a HOST:PATH/config/geoengine.properties ~/acis-datapack/geoengine.properties
bots geopack -geodata ~/acis-datapack/geodata -geoengine ~/acis-datapack/geoengine.properties \
  -out ~/acis-datapack/geodata.cache
```

`geopack` prints the region-list hash; it matches the server's region list when both
`geoengine.properties` copies list the same regions. Pack again after every geodata update.

Then build the nav cache, the hierarchy walking personas plan on (docs/navigation.md, section 2).
It reads the geodata cache and `doors.xml`, never the region files, and takes about ten minutes on
half the cores of an idle machine (39 minutes for #1397's format 10 beside a live run). The nav cache is keyed by the geodata cache, `doors.xml` and the build parameters:
build it again after every `geopack` or `doors.xml` update, and after a bots update that changes
the cache's format version (#231, #504, #514, #315 and #1397 did), since walking personas refuse a stale or missing
one at start and the bots never rebuild it themselves.

```bash
bots navbuild -geodata ~/acis-datapack/geodata -geoengine ~/acis-datapack/geoengine.properties \
  -geodata-cache ~/acis-datapack/geodata.cache -datapack ~/acis-datapack/xml \
  -out ~/acis-datapack/nav.cache
```

Every preset walks (D13a), so the bots run only on both caches: `bots swarm` refuses to start, and
`bots ui` does not offer a preset, without the run-time flags below. Both commands
map the caches read-only, log the region-list hash at start, and never rebuild a cache: a missing
or stale one is an error naming `bots geopack` or `bots navbuild`. `-nav-lru-bytes` bounds the
process-wide cluster cache of the hierarchy (default 64 MB); each walking bot pins up to two more
results, 251 KB each on average (docs/navigation.md, "Cache"), and the dashboard's "Nav cache"
card shows how often a cluster is computed. The flags are `-geodata`,
`-geoengine`, `-geodata-cache` and `-nav-cache` (all four, with `-datapack` for `doors.xml`), as in
the swarm example of section 4.

To check the bot's geodata answers against the server's engine (before a change to
`internal/geo`), write the parity query file and run the server's `geoprobe` on it from the
server checkout. `geoprobe` decodes every region onto its heap (several GB), so run it only for
this check; it must report `agreement=100.00%`.

```bash
bots geoquery -geodata ~/acis-datapack/geodata -geoengine ~/acis-datapack/geoengine.properties \
  -geodata-cache ~/acis-datapack/geodata.cache -out /tmp/geoquery.dump
go run ./cmd/geoprobe -expected-dump /tmp/geoquery.dump \
  -config ~/acis-datapack/geoengine.properties -geodata ~/acis-datapack/geodata
```

## 4. Swarm

```bash
GOMEMLIMIT=1GiB bots swarm \
  -secret-file ~/.config/acis-bots/secret -prefix hz -bots 50 -persistent \
  -login game.example.org:2106 -allowlisted \
  -datapack ~/acis-datapack/xml \
  -geodata ~/acis-datapack/geodata -geoengine ~/acis-datapack/geoengine.properties \
  -geodata-cache ~/acis-datapack/geodata.cache -nav-cache ~/acis-datapack/nav.cache \
  -metrics 127.0.0.1:6060 \
  -gm-dsn-file ~/.config/acis-bots/gm-dsn
```

- `-allowlisted`: the address the bots dial from is in `AcceptFilterAllowlist` of both servers
  (section 2), so logins are not spaced. It no longer needs `-local-addr`: leave the source address
  to the OS. Never pass it from an address the servers do not allowlist.
- Bots still log in one at a time, and without `-allowlisted` the login dials, and the game dials,
  are each spaced 1.25-1.75 s apart; a game dial does not wait on the login dial before it, so a
  swarm enters at about one bot per 1.25-1.75 s, or per login and game entry when those take longer.
  The credential breaker stops every later login at the first
  refused credential (three in a row ban the IP for 10 minutes), and the swarm then exits with
  code 3: do not restart it in a loop.
- A connection the server closes before its first byte (a ban at accept, a credential or admin
  ban, or a server that failed) logs "closed at accept: the address is banned or filtered, or the
  server failed" with the port and counts in `login_accept_closed_total`. No bot dials for the
  next 330 s (the servers' `BanTime` 300 s plus a margin; a longer `BanTime` needs `banQuiet`
  raised in the code), then one probes. With `-allowlisted` the first such close also turns the
  login spacing on for the rest of the run.
- While the servers are not ready (`PlayFail`, a system `LoginFail` from two different bots in a
  row, or a refused dial) every bot's next login waits one shared backoff, 2 s doubling to 2 min,
  reset when a bot enters the world. Two accounts whose logins always fail keep it stepping, so a
  healthy bot that reconnects then may wait up to 2 min.
- `-game <public host:port>` when `Hostname` is not public (section 2).
- The bot cap (`-bots`), `GOMEMLIMIT` and the CPU cap (`-max-procs`) bound the process on the owner's
  machine. `-max-procs N` (on `bots swarm` and `bots ui`) sets how many OS threads run Go code at
  once, so the process uses about N cores; the GC's workers count inside it. The `GOMAXPROCS`
  environment variable wins over the flag when it is a positive number. With neither, the default is
  half the logical CPUs rounded down, at least 1 (8 of 16): one constant, `cpuShareDivisor` in
  `cmd/bots/maxprocs.go`, the owner's to change. The start line (`swarm starts`, `panel starts`)
  logs `max_procs`, `max_procs_source` (`flag`, `env` or `default`) and `cpus`. Setting the limit
  from the flag or the default turns off Go's own cgroup-limit default. Home run 86b7ec3 held 14.9
  of 16 cores for 23 h without the cap (#1385).
- **Late wakeups (#1287).** `wake_lag_us` is how late a brain's timer ran after it was due, summed
  since the start. In the home runs of 2026-12-13 and 12-14 it showed seconds to minutes of
  lateness for hours in some runs and not in others (`docs/navigation.md`, "More desyncs in the
  home runs"). What is the PC's and what is the bot's, with the evidence:
  - *The PC's, consistent with it and not proven.* 09dcc86 ran one process with one build and one
    server: through 22:35 it had 6.55 M wakeups with a mean of 28 ms, a maximum of 168.6 s and
    about 44,500 over 1 s; from 22:35 to 04:31, 18.6 M more with a mean of 0.78 ms and about 250
    over 1 s. Over 44,000 late wakeups are dozens of stalls that hit the 1,000 brains together,
    for tens of seconds to about three minutes, and then they stopped with no change in the
    process. A bot's own code does not switch off at one hour in the same process, so the process
    was probably not scheduled (CPU or memory pressure, background throttling, power plan,
    sleep). The bot cannot see what held the process; its own CPU term is the `-max-procs` cap, which leaves the PC the other cores.
  - *The bot's, found and fixed.* After a stall the brain's timer and its event queue are both
    ready, and Go's `select` picks one at random: half the time the wake ran before the events
    queued meanwhile were applied, so it decided on a world as old as the stall, and could give
    up a Logout, a walk segment or an inspect whose answer was queued unread. `Brain.Run` now
    applies the queued events before a timed wake (`takeQueued`). Only the events are applied first: the verdict and mail
    arms (the panel's commands) keep their order.
  - *The bot's, not a cause.* About 3 goroutines and 1 timer per bot (about 3,000 and 1,000 for
    1,000 bots), none growing with the run; every timer is reset once per pass; the pacer's
    bucket caps at one burst after a stall, so a stall never makes a flood. A route plan
    averages 24 to 49 ms and a big drain batch takes longer, which makes one brain late for a
    moment, not every brain for minutes. GC could not be judged for those runs: no saved
    dashboard had the runtime's numbers. The panel keeps them now (*Next run*).
  - *Next run.* The dashboard's Runtime card and `runtime` in `/debug/vars` `bots` carry, every
    10 s (the collection period; `ReadMemStats` stops the world, so a wake never samples): heap in
    use, heap objects, GC count, last and total GC pause, the collector's CPU share
    (`gc_cpu_fraction`), goroutines and the process's working set (Linux and Windows; absent
    elsewhere). A wake more than 5 s late also logs one WARN `late wakeup` (at most one a minute,
    up to 10 s after the wake) with `late` and those numbers; the panel's Logs page shows it.
    How to read it, next to `wake_stalls`:
    - an entry whose `late` is near the bot count is the process not running; if `gc_pause_total`
      and `num_gc` did not move in that minute and `gc_cpu_fraction` is small, it was not the
      collector, and the PC's own CPU and memory counters for the same minutes (outside this
      repository) say what held the process;
    - a `last_gc_pause` of seconds, or `num_gc` rising fast with `heap_inuse_bytes` near the
      `GOMEMLIMIT` cap, is memory pressure: the cap (`-bots`, `GOMEMLIMIT`) is too tight for the
      load (a process that sits at its `-max-procs` cores for long is CPU-bound: raise the cap or lower `-bots`);
    - `working_set_bytes` far above `heap_inuse_bytes` plus the stacks (about 8 KiB per goroutine
      at least) is memory the runtime holds but the heap does not use; a working set that keeps
      growing across the run while the heap does not is the thing to profile (`-pprof`);
    - the WARN lines with `goroutines` or `heap_objects` growing from one to the next are a leak.
  - *One bot late while the process runs on (#1717, new brain).* A wakeup more than 5 s late
    also logs a WARN `bot woke late` (at most one a minute over every bot) with the `account`,
    `late`, the `deadline` that stood due (the first one another arm of the loop ran past, else
    the one the timer was set for: `tick`, `react`, `landing`, `walk`, `follow`, `defend`,
    `strand`, `buffer`, `chat`, `whisper`, `keepalive`, `inspect` or a `logout-` one), and the
    longest arm of the brain's loop since its last timer arm: `arm` (`start`, `timer`, `events`,
    `verdict`, `mail`, `logout`), `arm_took`, the `rule` a timer arm decided, the `step` that
    took longest in that arm and for how long (`step_took`), and how long its swim searches
    waited for the process's one swim-out gate (`swim_wait`) and ran under it (`swim_search`).
    - `rule` is the rule that won the decision, not what held it: `step` says that. An arm other
      than the timer's is one step under its own name. A timer arm's steps, in their order (a
      clock reading at every call and rule would cost most of a decision again, so a step is a
      group of them, `first..last` of `beforeFirstRule` and of the rule table in
      `internal/brain/rules.go`):
      - `events`: the events queued meanwhile, applied before the wake;
      - `wake..chainTick`, `demandTick`, `summonGate..keeperTick`,
        `headBackTick..tripToBotLeader`: the calls before the first rule;
      - `rows dead..corpse`, `rows party fight..rebuff`, `rows buff reach..loot`,
        `rows valuables..idle`, or `rows store` in store mode: the rules, matched or not;
      - `entrySettled..publishStatus`: the calls after the rules, the status published among them;
      - `send`: a frame's write;
      - `rest`: whatever no other step covers (what runs on a frame sent, the walk's edge, the
        keepalive's check).
    - `arm_took` near `late` is the bot's own goroutine at work or waiting: a large
      `swim_wait` is the queue at the gate, a large `swim_search` the search itself (about 3 s
      one that finds no landing); with neither, look in the calls or rules that `step` names
      (the loot rule's skip through a ground pile also logs `loot: a long decision`);
    - `arm_took` far under `late` is a brain that was not scheduled: the process or the PC.
  - The new brain's `wake_lag_us` counts a wakeup from when the loop was free to make it: a
    deadline the landing wait hid (a reaction armed during it) is not late from before the
    `UserInfo` that ends the wait, and the time a timer stood due while an event, a verdict or a
    mail was handled first is counted though that moved the deadline. Do not compare its counts
    with the runs up to 2026-12-31.
- Farmer and support bots form bot parties (`docs/parties/`): `-support N` makes the last N bots
  play `support`, the healers the farmers lead; `-no-parties` keeps the bots in player parties
  only.
- `-metrics` serves live counters on loopback only (`docs/hetzner.md`, section 8, still applies).
- `-pprof 127.0.0.1:6061` serves Go profiles on loopback, off by default; recipes and the
  server's `-debug-addr` are in `docs/hetzner.md`, "Profiling". `bots ui` takes it too. A CPU
  profile is split by brain: each bot's goroutine, and its reader, carry the pprof label
  `brain=present` or `brain=new`. `go tool pprof -tags FILE` lists the labels and their samples;
  `go tool pprof -tagfocus=brain=new FILE` keeps one brain's samples. Heap profiles cannot be
  split that way.
- A Go runtime crash is also written to `crash.log` in `acis-bots` under the user's config
  directory (`-crash-file` names another file), as `bots ui` does (section 8). A swarm and a panel
  on one host share the default file: each start appends its own header line.
- `-outcome-log <file>` writes one JSON line per farming bot's spot stay (`docs/structure.md`,
  Design section 6), off by default; past 64 MiB the file becomes `<file>.1` and a new one
  starts, so it stays under 128 MiB. It holds no account or character name and no chat text; each
  record names the brain (`brain`) of the bot that wrote it. `bots ui` takes it too.
- Each session that ends logs one `session meter` line (stderr, so keep it: section 7), with the
  account, `played_s` (bot-seconds in the world), `deaths`, `entry_deaths` (entered dead), `exp`
  (net) and `adena` earned, then `brain=present` or `brain=new`, the brain the bot's session
  played (the constructor the session used, as `-brain` names it). The figures come from the server's packets and no brain
  (`internal/botclient/meter.go`, which states adena's known error). A session still running, or a
  process that was killed, has no line: stop the bots before reading a run's numbers.
- A bot with more than 500 items on the ground in sight logs one `ground pile in sight` line
  (stderr, with the `account`), at most one every 10 minutes per bot (across its sessions), from the bot's first
  decision that sees the pile (`internal/botclient/ground_log.go`; a bot cut off before its first
  decision logs nothing). `items` counts ground items, not stack sizes: a pile of 100000 adena is
  one. `adena` is template 57; `equippable` the templates in the bot's gear table (weapons and
  armor it may wear: monster weapons priced 0 are in `other`); `other` is the rest. `top` is the
  five templates with the most items, `template:count`. `at` is the bot's position. Read it for
  what a pile is made of (#1391): the server destroys no adena 57, Ancient Adena 5575, Festival
  Adena 6673 or equipment on the ground (`AutoDestroy...Time` 0), so a `top` made of those is the
  pile that does not expire. The line changes nothing the bot picks up. A bot that reconnects
  into the pile keeps the 10 minutes of its last line.
- The FE2 rest rule `rest-with-party` is on for every bot by default (`-rest-with-party-share 0`
  turns it off). To try another on part of the fleet, give it a share of the bots, for example
  `-rest-plain-hit-share 0.5` ([`cli.md`](cli.md), Rest switches; `bots ui` takes these flags
  too). An account stays in its group across restarts. The bot's `session meter` line ends with
  `switches=` and the names it has on (after `brain=`), none without the key:
  group the lines by it, among the bots of one preset, and keep the same shares through the runs
  you compare.

### The split run: two brains in one fleet

A split run plays the present brain and the new one side by side on one fleet, so that the two are
read against each other on the same server and hours (`docs/brain-margin.md` says how large a
difference a run of this size can tell from chance, `docs/brain-baseline.md` what the present
brain costs). Judge one change per run: before a split run, every other switch is at its default.

- **Flags.** Every preset plays the new brain by default (#1165), so a split run is asked for:
  start `bots swarm` or `bots ui` as for any home run (section 4) and add `-brain-new-share S`,
  `0 < S < 1`, the share of the bots on the new brain (`0.5` for halves); the others play the
  present brain. An account's half is drawn from its name, so it keeps it across restarts, and a
  launch file written before the new brain was the default splits as it did. Do not give `-brain`: it
  sets the brain of every bot and is refused beside the share. Every preset of the run must be one
  the new brain plays, or the start is refused. Add `-outcome-log FILE` so the spot stays are
  recorded, `-metrics 127.0.0.1:6060` and `-pprof 127.0.0.1:6061` for the process figures, and keep
  `-max-procs` as in the runs you compare it to.
- **Every other new switch at 0.** Leave each of these at its default, so that the only difference
  between the two halves is the brain: `-rest-on-need-share 0`, `-rest-plain-hit-share 0` and
  `-rest-for-rebuff-share 0` (give none of them, or give them as `0`); no `-spot-table` (its
  `-spot-table-death-hours` stays `0.25`, unused). `-rest-with-party-share` stays at its default
  of 1, on for every bot of both halves, and any share you give stays the same through the runs you
  compare. A switch a run changes beside the brain cannot be told from it afterwards.
  The two `demand-*` switches and `attack-order` ([`cli.md`](cli.md), Rest switches) are the
  exception: they are given only to bots on the new brain, so with `-demand-worn-grade-share`,
  `-demand-near-level-share` or `-attack-order-share` above 0 the halves differ by more than the brain. Judge such a change among the new half, bots with
  `switches=` naming it against bots without (the `session meter` line); the present half never has
  them.
- **Brain by preset.** Every preset names the new brain. The panel may put single presets back on
  the present brain, by `-preset-brains` or the Settings page's `preset_brains` (`hunter=present`;
  [`cli.md`](cli.md)); a change takes effect for a bot when it next starts (despawn and spawn it,
  or restart the panel). For a split run leave it empty, or the halves differ by preset too: a
  preset named `new` is not split (one named `present` is split like the rest).
- **What names the brain.** `panel starts` and `swarm starts` log `brain` (`preset's own` when
  `-brain` is not given) and `brain_new_share` (`none` in a run that is not split); `panel starts` adds `preset_brains` when a preset is
  named. `bot starts` (the panel) names each bot's brain, the
  panel's bot list and a bot's page show it, each `session meter` line carries `brain=present` or
  `brain=new`, and each outcome record of `-outcome-log` has a `brain` field, so the stays can be
  split afterwards. All of them come from the constructor the bot's sessions use, never from a
  brain. A record or a bot written before the field has none.
- **Stop with Ctrl+C.** Stop `bots swarm` or `bots ui` with Ctrl+C (SIGINT or SIGTERM) and wait for
  it to return: every session then ends and logs its `session meter` line, and the outcome log is
  closed after the last bot. A killed process (SIGKILL, a closed terminal, a power loss) leaves no
  figures: a session still running has no line, and the run is lost. Keep stderr (section 7).
- **Read it by brain.** The tables are the `session meter` lines grouped by `brain=` (deaths,
  exp and adena, summed over bot-hours, `played_s`), the same split of the outcome records, the CPU by
  brain with `go tool pprof -tagfocus=brain=new FILE` (and `=present`), and the memory and the
  stalls as the process total against `docs/brain-baseline.md` and the cap of this section: the
  heap cannot be split by brain. Compare a difference against the margin of the run's own
  present half, which `scripts/brain-margin` computes (by bot and by party group; `docs/brain-margin.md`,
  "Run 54a3822"), not against an older run's figure and not by eye: the margin of a day of 1,000
  bots was 11.5 % of deaths in one run and 8.6 % in another, so a figure is an example of the size
  to expect. The halves are not independent: they share spots, parties, the market and the ground,
  and the organizer keeps them out of each other's parties only with `0 < S < 1`
  (`docs/parties/composition.md`, "Halves of a split run"). `go run ./scripts/brain-margin
  [-profile cpu.pprof] LOG` reads the stderr log of the run and prints the halves against the
  margin it computes (`docs/brain-margin.md`, "The verdict of a split run").
- **Abort the run** (Ctrl+C, then look at the log) on any of: the swarm exits with code 3 (the
  credential breaker; do not restart it in a loop); `closed at accept` (the 330 s wait, then one
  probe: stop if it repeats); a bot stopped for good with `ErrBrainRefused`; `bots ui` refusing the
  start; `last_gc_pause` of seconds or `heap_inuse_bytes` near `GOMEMLIMIT`; `wake_stalls` rising
  or the WARN lines with `goroutines` or `heap_objects` growing (section 4); the process at its
  `-max-procs` cores for long.
- **Roll back to the present brain.** Restart with `-brain present`, in place of
  `-brain-new-share` if the run had it (the two are refused together) and with no `demand-*` or
  `attack-order` share (refused when no bot plays the new brain): every bot plays the present brain
  again, whatever is saved, with no build or file change. For one preset, set `preset_brains` to
  `preset=present` on the Settings page, or start with `-preset-brains preset=present` (a saved
  value wins over the flag), and leave `-brain-new-share` out. Leaving the share out does not roll
  back: without it every bot not named otherwise plays the new brain. `-brain-new-share 0` puts
  every bot on the present brain except those of a preset named `new`.
- **End a split run.** Restart without `-brain-new-share`: every bot plays its preset's own brain,
  the new one. No bot's half is saved: an account that returns to a split run later has the half it
  had.

## 5. Dead lines and reconnects

A PC that sleeps or a home IP change leaves the bots' sessions on a dead line.

- Every connection has TCP keepalive (30 s idle, then 3 probes 10 s apart) and, on Linux, a
  60 s `TCP_USER_TIMEOUT`, so a dead session ends within about a minute and the bot reconnects.
  Such an end does not count toward the 3 aborts that stop a bot; a reset or an EOF does.
- The server holds the old session until a login evicts it: each AccountInUse answer kicks it.
  The bot retries AccountInUse with backoff, at most 30 s apart, for 3 minutes from the first one,
  then stops as "account in use". After the server's ServerClose kick (another login took the
  account), the first AccountInUse stops it.
- An outage of any length (connections refused, reset or timing out, a name that does not
  resolve) stops no bot: each keeps trying on its own backoff, at most 5 minutes apart, through
  the login gate. What keeps a bot out for good is the credential breaker: once it tripped, even
  hours earlier while every bot played, each bot that drops ends at its next login and stays
  halted until "resume logins". In `bots ui` every run end is logged with its reason and what
  follows, the dashboard counts the bots marked online but not running with their reasons, and
  after 10 minutes with no bot in the world one Error names how many are out and why.

## 6. GM control over the SSH tunnel

The game database stays bound to loopback on the server host. The swarm reaches it through an SSH
tunnel whose key can only forward to MariaDB: set it up as in
[`docs/gm-control.md`](gm-control.md), "Running the bots from a laptop", and pass the DSN file
with `-gm-dsn-file`. If the tunnel is down, GM commands are refused and the bots play on.

## 7. WSL2

- The bots are a Linux build and run inside the WSL2 distribution; its kernel applies the
  keepalive and the user timeout above.
- Outbound connections leave through Windows, so the servers see the home public IP: the provider
  range in section 2 is what matters, not the WSL2 address.
- Localhost forwarding (`localhostForwarding=true` in `%UserProfile%\.wslconfig`, the default)
  makes the metrics endpoint (`127.0.0.1:6060`) and the control panel (`http://127.0.0.1:8090/`,
  section 8) reachable from a Windows browser too. Run the SSH tunnel
  inside the distribution, next to the swarm, so `127.0.0.1:13306` in the DSN is the tunnel's port.
- Keep the WSL2 window (or a `tmux` session in it) open while the swarm runs: WSL may shut an idle
  distribution down, which ends the swarm like a crash.
- A Windows sleep suspends the WSL2 VM: the bots wake on dead lines, and section 5 applies.

### Native Windows

Without WSL2, run `bots-windows-amd64.exe` from a GitHub release: every published release carries
it, `bots-linux-amd64` and `SHA256SUMS` (compare with `certutil -hashfile bots-windows-amd64.exe
SHA256`). Flags and commands are the same as on Linux.

- Windows has no mode bits, so the secret file (and a `-gm-dsn-file`) is checked by its ACL
  instead of `0600`: it is refused when anyone but its owner, the user running the bots, SYSTEM and
  Administrators may access it. Keep it under the profile and drop the inherited entries:

  ```
  mkdir %AppData%\acis-bots
  rem copy the secret to %AppData%\acis-bots\secret, then:
  icacls %AppData%\acis-bots\secret /inheritance:r /grant:r "%USERNAME%:F"
  ```

  A file under `C:\` or a shared folder inherits Users or Authenticated Users entries and is
  refused until `icacls` drops them.
- `bots ui` keeps its registry in `%AppData%\acis-bots` unless `-data-dir` names another
  directory. A second `bots ui` on the same directory is refused while the first runs; a killed
  panel leaves no lock behind.
- A runtime crash of `bots ui` or `bots swarm` is also written to `%AppData%\acis-bots\crash.log`
  (section 8): the file keeps the panic or goroutine dump, but a runtime throw's `fatal error:`
  line (and the `runtime: ...` lines before it) reach stderr only (#704), so keep a `2> ui.log`
  redirect to catch them. When another bots
  process holds the file, a start that finds it past 1 MiB cannot move it to `crash.log.1` and
  empties it instead, with a warning.
- The panel (`127.0.0.1:8090`) and the metrics and pprof endpoints listen on loopback only, so they need no
  firewall rule; if Windows Defender Firewall asks anyway, allow nothing. The bots' outbound
  connections need no rule either.
- The 60 s `TCP_USER_TIMEOUT` of section 5 is Linux's: on Windows the keepalive alone ends an idle
  dead line, and a line that dies with data in flight ends on Windows' own retransmission timeout.

## 8. Control panel

`bots ui` runs the bots in-process under a web panel (plan section 8) instead of a fixed swarm:

```
bots ui -secret-file ~/.config/acis-bots/secret -prefix home -login <server>:2106 -max-online 10 \
  -datapack <aCis_datapack/data/xml, with data/html beside it> [-import-prefix hz -import 20]
```

- The panel serves on `-listen` (default `127.0.0.1:8090`; a loopback IP only, any other address
  is refused) and answers only requests whose `Host` is loopback and that come from its own page.
  Open `http://127.0.0.1:8090/`.
- Pages: Bots (sort, filter, bulk spawn and despawn, create, import), a bot's detail (its
  snapshot with HP, MP and CP, persona change, spawn, despawn, delete, commands `stay`,
  `go <spot>` from a spot picker, `follow <player>`, `assist <player>`, `leave`, `logout`, each
  answered in a toast, and its log), Dashboard (login gate and breaker with "resume logins",
  login spacing, online count against `-max-online`, the metrics and their charts, the Go
  runtime's heap, GC, goroutines and working set), Settings, Logs (filter, search,
  pause). Live state comes over server-sent events; the header shows when the stream reconnects.
  Light and dark themes follow the system until toggled.
- Login spacing (Dashboard) is the least time between two login dials of the panel, and between two
  game dials: each server runs its own accept filter and counts only its own connections, so a
  game dial right after a login dial does not wait. It only goes up from the gate's floor: 1250 ms
  (plus up to 500 ms jitter) without `-allowlisted`, which keeps every dial out of its server's
  accept filter burst window, and 0 with it until a connection
  is closed at accept, which raises the floor to 1250 ms for the rest of the run; at most one
  minute. The panel keeps it in `bots.json` and applies it on the next start; a kept value under
  the floor of that start's gate leaves the floor.
- Settings changes the panel's flags that may change while the bots run (`docs/cli.md`, `bots ui`,
  Settings): the commanders and GM level, `-max-online`, `-servitor-lines`, the merchant budgets,
  the store limits and the ad limits. Each stays inside its flag's bounds; the ad limits are the
  bots' own chat pacing and never go looser than the flags allow. The page shows whether a change
  applies now, on each bot's next session, or only to new spawns or stores, and whether the value
  was saved in the panel or comes from the flag. A saved value wins over the flag at every later
  start (a given flag that differs logs a warning). Raising `-max-online` here also needs the
  server's `MaximumOnlineUsers` to cover it.
- The page is a React application (`web/`). Release binaries embed it. A binary built from source
  embeds it only after `make ui` (Node.js 22 and npm), run before `go build ./cmd/bots`; without
  it the panel serves a page that says so, and the API still works. `npm run dev` in `web/`
  serves the page with hot reload against a `bots ui` on the default `-listen`.
- The registry lives in `-data-dir` (default `acis-bots` under the user's config directory); a
  restart on the same directory logs back in every bot marked online, as the same characters.
- A Go runtime crash (a fatal error such as out of memory, or an unrecovered panic) is written to
  `crash.log` in `-data-dir` as well as to stderr, so the first lines of a dump of thousands of
  goroutines survive a console that keeps only the last few thousand. Each start appends a line
  with its time, command, process id and build; a start that finds the file past 1 MiB moves it to
  `crash.log.1` (the one older generation kept). The file is `0600`: a goroutine dump can hold
  strings. One line stays on stderr only: the `fatal error: <message>` line the runtime prints
  before it starts dying (a runtime throw such as out of memory or a stack overflow); the file
  still holds the faulting goroutine, whose top frames name the throw site. A panic, a `SIGQUIT`
  dump and every goroutine trace reach the file whole (#704 tracks the missing line).
- `town` and `merchant` are offered only with `-datapack`; without it they are listed disabled.
  The spot picker lists the datapack's spots, so it is empty without `-datapack`.
- No password, secret or GM DSN reaches the API, the page or the logs.
