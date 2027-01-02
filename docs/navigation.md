# Bot navigation redesign

Status: approved by the owner on 2026-11-21:

- D13 option A: the bot plans its own routes. Condition: geodata is never loaded whole into
  memory, and it is used the way the game server uses it.
- D13a option 1: walking personas require geodata.

Revised after four rounds of independent review; the fourth found it sound to file. The rounds
found, in order:

1. a mid-walk step check the first draft missed, one-way ledges, doors left out of the hierarchy,
   and Action approaches described wrongly;
2. a step-chain check that depended on the order of steps, cluster-level component membership,
   door-edge tagging, and how door events are ordered;
3. the cost and the first step of the step-chain check, entrance granularity, door-dependent
   cluster labels, and cache size;
4. one-way-out ground being mistaken for a pit.

Server paths below (`internal/gameserver/...`, `cmd/...`) refer to
[fatal10110/acis_golang](https://github.com/fatal10110/acis_golang); bot paths name this repository.

## Problem

The bot is blind: it knows only a straight line to wherever it wants to go. Every walk is a
`MoveBackwardToLocation` to a point up to 9000 units away (`spotDirect`) or 3000 along the straight
line (`legToward`). Finding the route is left to the game server's pathfinder.

The server does not offer that as a service. For a ground click,
`CreatureMove.resolvePathLocked` (`model/actor/move/creature.go:917`) does this:

1. if `geo.CanMove(origin, target)` holds, it walks straight (`pathDirect`);
2. else it runs a bounded A* search (`findPathLocked`, `geo/pathfind`), sized for a click on screen
   and for NPC AI, not for crossing a map;
3. else it walks to `geo.ValidLocation`, the first wall on the straight line (`pathFailed`).

The bot never learns which branch ran. It guesses from progress, and each failure has added
another heuristic:

| Heuristic | Where | Patches over |
| --- | --- | --- |
| Count legs, give up after 3 that gain less than 100 units | `spots.go` (`spotStalls`, `spotProgress`), `visit.go`, `follow.go` | the bot cannot tell a wall from a slow route |
| Hop from one spot centre to the next (`spotWaypoint`) | `spots.go` | a leg ending on ground no route reaches (#133, #137) |
| Avoid a spot for an hour after it stalls (`spotUnreachable`) | `spots.go` | no reachability test (#144) |
| Seven sidesteps, then `/unstuck` | `unstick.go` | a click into a pocket the server cannot route out of (#122) |
| Wall detours: about 13 state fields, 8 detours per wall | `follow.go` | follow legs stalling at walls and ledges (#128, #141, #147) |
| Back NPC errands off after a walk that got nowhere (`walkStuck`) | `visit.go` | the same (#134, #135, acis_golang#5412) |
| Melee, cast and talk by `Action`, with no line check | `combat*.go`, `visit.go` | the server's tracking walk to the target is straight and never routed (see below), so a wall between the two blocks it, and the attack think sends the same walk again |
| Pick-up by `Action` | `loot.go` | the server walks to the item with full route resolution, its pathfinder included |

Open issues #144, #147 and #148 are more of the same. Another heuristic will not end this. The
redesign removes the cause.

## Goal

**Every move a bot sends is a segment the bot has checked with the server's own code, run on the
server's own geodata. Each segment is checked twice:**

1. **`CanMove(from, end)`**, so `resolvePathLocked` takes `pathDirect`, and the server's
   pathfinder and its `ValidLocation` fallback are never reached;
2. **the step chain the server walks the segment with**, so the walk does not stop partway. The
   server checks `CanMove` again from each 100 ms step point to the next (see "Server behavior").

Routing, reachability and recovery all happen in the bot, which knows the terrain. The same rule
covers every server-side walk the bot starts: clicks, tracking walks to a target (melee, cast,
talk) and pick-up walks.

Non-goals:

- server changes (none are needed);
- flying and boats; the hierarchy keeps out of water, and only the cell planner swims, where a walk
  has no dry route (see "Water" and "Swimming");
- a navigation mesh in another format: the bot uses the server's geodata cells as they are, so its
  answers match the server's exactly.

## Server behavior this rests on

Read from the server checkout. N0 confirms each point with tests, and anything new it finds is
written back into this list.

**The click** (`network/movement.go`):

- the target's Z is raised by the collision height (floor to head);
- the target must be less than 9900 units (3D) from the packet's origin;
- the walk runs from the server's own position, never from the packet's origin;
- a click while out of control, rooted, at zero speed, or mid-swing or mid-cast is answered
  `ActionFailed`. A mid-swing or mid-cast click is still carried out once the swing or cast ends
  (`movement.go:23-33, 74-91`).

**Route resolution** (`creature.go:917`) runs for clicks and pick-ups only. A tracking pawn walk
(melee, cast, talk, friendly follow) and a straight walk skip it: they head straight for the
target and never route (`creature.go:853-860`; callers in `controller.go:546-552`,
`model/actor/player/character_attack.go:708`, `network/targeting.go:579`, `network/magic_skill.go:487`).

**`CanMove`** (`geo/engine/engine_query.go:19-83`):

- walks the cells along the line;
- each border crossed must be allowed by the NSWE flags of the cell left;
- the next cell must have a layer at or below `z + CellIgnoreHeight` (48);
- the walk holds when the final layer is `Height(target)`.

So **a walker steps down any height but up at most 48 units**, which makes ledges and pits
one-way. `CanMove` is a pure function of geodata and the door overlay.

**The walk itself** (`creature.go:1290-1330, 1380-1400`):

- every `PositionUpdateInterval` (100 ms), a player's step length is speed × the measured
  elapsed milliseconds (`playerPassed`, `:408`). So the length varies with each tick's real
  timing;
- the first 5 updates of a move use the start speed, which for a player is the walk speed
  (`walkStartUpdates`, `:34`, `:443-447`). The end of a walk is run out in fixed 100 ms steps
  (`runOutLegLocked`, `:1084-1095`). The server keeps one destination. A click while already
  moving first runs a catch-up step along the current destination, speed × the time since the
  last update, bounded like every step and checked with `CanMove` (`catchUpLocked`, `:1482`),
  then starts a fresh click from that point with route resolution (`moveToLocationLocked`,
  `:876`). A retarget in flight keeps the start-speed update count (`:880-889`) (#308);
- the step point is rounded half up, and its Z is `Height(next, origin.Z + 2*CellHeight)`;
- the server checks `CanMove(stepFrom, stepTo)`. If that fails, the walk stops there, and the
  server broadcasts a `MoveToLocation` whose origin and destination are both the stop point
  (`BroadcastBlockedCorrection`, `controller.go:748`). A blocked approach to talk to an NPC
  answers differently: `ActionFailed`, then a `StopMove`, and the talk goes ahead anyway
  (`network/targeting.go:690-704`);
- on a normal arrival the mover receives nothing.

**Pick-up** (`network/targeting.go:265-275`): a `MoveToLocation` to the item's raw position (Z not
raised), with full route resolution. The server answers `ActionFailed` even when the pick-up
succeeds. So does talking (`:565`).

**Unlisted regions** (`geo/block/null.go:22-61`): a region with no geodata is open in every
direction. A query that resolves a layer reads height 0, while `HeightNearest` echoes the queried
Z. `CanMove` ends by comparing the two (`engine_query.go:84`), so a walk into an unlisted region
holds only for a target Z of 0. The planner treats unlisted regions as no-go. **The bot must load
exactly the regions the server lists in `geoengine.properties`** (139 in the shipped config, all
present as `*_conv.dat`), in the same `GeoDataType`.

**Doors** (`geo/dynamic`, `geo/engine/engine_dynamic.go`): doors from `doors.xml` are overlaid on
the static cells while closed. The client learns door state from `DoorInfo` and
`DoorStatusUpdate`. Both carry the object id and the door id; the update also carries the
open/closed state (`network/serverpackets/worldobjects.go:60-70`).

**Dynamic objects outside `doors.xml`** (#162). The engine's `AddObject` and `RemoveObject` have
two callers, doors and fences:

- **Doors: all come from `doors.xml`.** `newDoor` (`data/manager/worldobjects.go:616-646`) is the
  only place a door is built. Its callers are `newDoors` at startup and `ReloadDoors`, and both
  read a `door.Table` loaded from `doors.xml`: at startup by `cmd/gameserver/data.go:176`, passed
  to `NewWorldObjects` at `cmd/gameserver/world.go:42`, and on `//reload` by
  `cmd/gameserver/reload.go:57` through `network/admin_reload.go:283` (the `cmd/` paths are
  relative to the repository root). Sieges, clan halls and scripts never build doors. They change
  the state or HP of a door that is already there, by its door id (`SetDoorSiege`, `UpgradeDoor`,
  `SetClanCall`, `worldobjects.go:199-244`). The door table and the hierarchy's door sets
  therefore already cover every door.
- **Fences: GM-only, not modeled.** The only other dynamic object is a fence
  (`fence/manager.go:90-98` adds it, `:116` removes it). Only the admin commands
  `//spawnfence` and `//deletefence` create and remove fences (`network/admin_fence.go:37, 65`).
  No script, siege or event places one, so fences do not reach the places bots go. A fence would
  also be hard to model:
  - The client learns of it from `ExColosseumFenceInfo` (`0xFE`/`0x0009`, object id, type, x, y,
    z, size x, size y; `network/serverpackets/fence.go`). The packet does not carry the height.
  - A fence that leaves view and a fence that is deleted reach the client as the same
    `DeleteObject`. A bot could not tell a fence still standing out of its view from a removed
    one, so a modeled fence would go stale.
  - It has no door id, so it cannot be in the offline door sets.

  If a GM puts a fence across a route, the server either stops the walker's segment at the fence
  (a blocked stop, `nav_blocked_total`) or answers with a route around it (a desync,
  `nav_desync_total`). The walker replans each time. After `walkMaxBlocked` or `walkMaxDesync`
  of them it gives up with that reason (`internal/botclient/walker.go`).

**Other characters** never block movement. Geodata, doors and GM fences are the only obstacles.

**`cmd/geoprobe`**: evaluates geodata queries (height, canmove, los, path, validlocation) against
the server engine:

- with `-expected-dump` it reads a dump written by anyone (`datadiff.ReadDump`), turns each record
  id such as `canmove:x,y,z->x,y,z` back into a query (`probe.ParseQuery`), and reports how far
  its answers agree (`cmd/geoprobe/main.go:186-212`, `geo/probe/query.go:41-82`);
- it has no walk (step-chain) category (asked in fatal10110/acis_golang#5435);
- it loads every region file in the directory onto the heap, ignoring the region list, and loads
  no doors (`geo/geodata/load.go:87-105`);
- without `-geodata`, it takes the directory from the config's `GeoDataPath`, which is relative
  to the server checkout (`main.go:80-87`).

**Settled by N0** (#152), from the server code and two checks: the live scenario
`TestLiveNavFacts` (`internal/e2e/navfacts_live_test.go`) and the `bots geoquery` parity file.

- **Head-level Z on multilayer, and the Z the bot sends.**
  - The click's target Z is the packet's Z plus the collision height (`network/movement.go:42`).
    The packet's origin is used only for the 9900 check (`:51-56`).
  - A direct walk keeps that head-level Z as its destination and broadcasts it
    (`creature.go:917-938`). Each update first lands the destination on
    `Height(dest.X, dest.Y, dest.Z)` (`creature.go:1368-1370`), and the finish does the same
    (`:1180-1182`). Steps on the way land on the layer nearest `origin.Z + 2*CellHeight`, that is
    16 above the current Z (`:1397`).
  - `Height` is the nearest layer. Of two equally near layers the lower one wins
    (`geo/engine/engine.go:133-135`, `geo/block/multilayer.go:46-75`; the bot runs the same
    engine).
  - So the bot sends the floor Z of the layer it wants. With collision height `c`, the server lands
    on layer `L` whenever the next layer above is at least `2c` higher: `L + c` is then no farther
    from `L` than from the upper layer, and ties go down. Layers below never compete. A layer with
    another layer less than `2c` above it cannot be clicked to, because the server takes the upper
    one. The planner must not put a click target on such a cell.
  - Pinned in CI by `TestEvaluate` (`internal/geo/geoquery`) on the synthetic bridge: the deck is at
    160 and the ground at 0. At head level 24 each layer picks itself, 80 ties to the ground and 81
    picks the deck. Pinned against the server by the parity file's multilayer heights: at head
    offsets 0 to 48 above every layer, and at each layer pair's midpoint and one either side.
- **`Emax`, measured live.**
  - Method: the server sends no per-update position, but it answers a `ValidatePosition` that
    drifts more than the move speed from its own position with `ValidateLocation`. That reply
    carries the position as of the last update (`network/movement.go:185-198`,
    `creature.go` `Position`).
  - On a straight direct run, that position is the origin plus speed × (last update − move start).
    So a reply's age (the time since the last update) is the time since the click less
    distance / speed, plus a constant per leg. The speed is fitted per leg.
  - Polls at random phases see ages from about 0 up to the longest gap between updates, so
    `Emax ≈ max − min` age per leg. The scenario polls at most 5 times a second through the client
    pacer; the reported position sits two run speeds off the leg, so it is corrected and never
    adopted.
  - Value (2026-11-22, live server, two runs of 551 polls over 6 legs of 2000 at run speed 104,
    about 110 s each): max 115 and 141 ms; age p50 54 and 65, p90 93 and 106, p99 106 and 122 ms.
    Network jitter between polls is included, so these are upper estimates at that load.
  - The elapsed time is not capped (`playerPassed`, `creature.go:408-415`). The ticker owes its
    runs at a fixed interval and runs missed ones at once (`task/positionupdates.go:12, 35-37`). So
    a server stall gives one long step followed by near-zero ones, and `Emax` grows with load.
  - The walker (N5) takes `Lmax` = run speed × `Emax`, with a margin over the measured 141 ms. The
    residual is measured by `nav_blocked_total` (Risks).
- **`pathDirect` echo: confirmed.**
  - A direct walk's `MoveToLocation` carries the clicked X and Y exactly, and Z = clicked Z +
    collision height. There is no rounding, clamping or `ValidLocation` trimming on the direct
    path, and the frame writes the destination verbatim
    (`network/serverpackets/movetolocation.go:13-22`).
  - Its origin is the server's position, caught up to the request (`catchUpLocked`).
  - Live: 6 of 6 direct legs echoed X and Y exactly, with Z +23 (the GM's collision height).
  - The desync signal stands: a destination X, Y other than the click, on a segment the bot's own
    `CanMove` passes.

## Design

```
shared/geo         the server's shared module: stored form, Height/CanMove/CanSee, step chain
                   (walk), doors overlay (dynamic), region readers, region cache (geodata)
internal/geo       geoengine.properties and doors.xml readers (geodata), the parity query file,
                   test scenes
internal/nav       pure planning on geo: snap, directed reachability, routes, stand points
internal/botclient door table (process-wide), walker (one per bot, brain-owned)
                   consumers: spots, trips, follow, visits, combat approach, pick-up, idle, flee
cmd/bots           geopack (geodata cache), navbuild (nav cache)
```

### 1. Geodata: the server's engine over the server's cache loader

Since SH5 (#1143) the engine, the doors overlay, the door template and the step chain are the
server's own packages, imported from its shared module (D62; fatal10110/acis_golang#5656):
`geo/engine`, `geo/dynamic`, `geo/walk`, `model/door`, with `geo/block`, `geo/reader`,
`model/location` and `model/geometry` since SH1 (#1139). The region cache below is the shared
`geo/geodata` too (fatal10110/acis_golang#5726). One implementation answers both sides.
What stays in `internal/geo` is the `geoengine.properties` reader (the server kept its own), a
wrapper over the shared `doors.xml` loader (SH4, #1142) that logs a door left out and fails on a
name the loader does not read, and `geodata.Open`, which adds "run `bots geopack`" to the
shared loader's refusal. The bot does not import `geo/pathfind`: it never relies on the server's
pathfinder (D13).

**How the server holds geodata, and the bot loads it** (owner condition: never load it whole
into memory):

1. **Offline pack.** The server's `cmd/geopack` decodes the listed region files once
   (`geodata.WriteCache`) into one packed cache file, format `ACISGEO` version 2. This is a
   bit-packed stored form with per-block palettes and height residuals (`geo/block/region.go`),
   protected by a CRC-32C and keyed by each source file's size and mtime (`shared/geo/geodata`,
   `cache.go`). The bot's `bots geopack -geodata DIR -geoengine FILE -out geodata.cache` calls the
   same `WriteCache`. A cache built by the server's `geopack` is accepted only when the bot's
   region files carry the same sizes and mtimes; `rsync -a` keeps both.
2. **Map at run time.** The bot opens the cache with the shared `geodata.OpenCache`, which maps
   the file read-only (`cache_mmap.go`, `cache_mmap_windows.go`). `block.ParseRegion` builds each
   region as a view over the mapped bytes (`viewRegion`), with no copy and no decode. After the
   open-time checks it advises random access (`MADV_RANDOM`, where the platform has it), so later
   queries fault in only the pages they touch. As on the server, the region directory is needed at
   run time only to stat the source files the cache is keyed on; none of them is read.
3. **What is in memory.** The Go heap holds the engine and one small region header per region.
   Cell data stays in file-backed page-cache pages, which the kernel drops under memory pressure
   and reloads on the next touch. They are not anonymous memory, and `GOMEMLIMIT` never counts
   them. Like the server, the bot checks the CRC and validates each region when it opens the
   cache, which reads the file through once. Those pages are reclaimable and are not pinned.
4. **No load-onto-heap mode.** The server's boot (`geodata.LoadRegionsCached`) rebuilds a stale
   cache and falls back to decoding region files onto its heap (`LoadRegions`). The bot calls only
   `OpenCache`, which never writes or decodes: a missing or stale cache stops the walking personas
   at start with "run `bots geopack`". `OpenCache` maps the file on Linux, macOS, FreeBSD and
   Windows (release builds, #110, through `CreateFileMapping` and `MapViewOfFile`); on any other
   platform it reads the cache's bytes into memory (`cache_read.go`), still without decoding them.
   The bot ships for Linux and Windows only.
5. **One engine per process.** Its static regions are written only during load, before the engine
   is shared (the server's `SetRegion` rule). After that every bot reads them without locks.

**What the bot uses from the module.**

- readers for L2OFF (`*_conv.dat`, the shipped type) and L2J, used only by `bots geopack`;
- the region cache: `WriteCache` (`bots geopack`) and `OpenCache`;
- the stored form, `ParseRegion` and its validation;
- the queries `Height`, `HeightNearest`, `NSWE`, `CanMove`, `CanMoveAround`, and
  `CanSee` / `CanSeeActor`, which archers and casters need to choose where to stand. The 32-bit
  overflow quirks are the server's, because they are observable behavior;
- **the player step chain**, `walk.Steps` (`WalkSteps` in this document): the step-point arithmetic
  of the server's mover (`PlayerPassed`, rounding half up, ground Z from
  `Height(next, prevZ + 2*CellHeight)`) together with the per-step `CanMove`, for one given
  sequence of steps. The walker's exact stretch check is checked against it (section 3).

Configuration:

- `-geodata DIR`, `-geoengine FILE` and `-geodata-cache FILE`;
- `-geoengine` is a local copy of the server's `geoengine.properties`. It supplies the region
  list, `GeoDataType`, `MaxObstacleHeight` and `PartOfCharacterHeight`, the last two used by
  `CanSee`;
- the region list goes through the server's `ListedRegions` rule: a key present counts, whatever
  its value; a commented-out line does not;
- at start the bot logs a hash of the region list, to compare with the server's;
- collision heights for `CanSee` come from the bot's own `UserInfo` and from NPC templates
  (datapack).

**Doors, the server's way.** The server keeps doors as an overlay inside the shared engine
(`engine_dynamic.go`):

- readers take one atomic load and a plain map read. On a block a door overlays, they also take
  that `dynamic.Block`'s own mutex (`geo/dynamic/block.go:36, 222-243`);
- writers build a new copy and swap it in, serialized by `dynamicBlocksMu`;
- a per-region bitmap means a cell with no door pays no map lookup.

The bot runs that engine. Door objects are built from `doors.xml` with
`dynamic.NewDoorObject`, and each door starts in its template's default state. Runtime state comes
from the door table (section 3).

### 2. `internal/nav`: planning

Nodes are geodata cells, `(geoX, geoY, layer)`. **Edges are directed.** A step from one cell to
its neighbour is allowed exactly when the server's `CanMove` allows that border crossing: down any
height, up at most 48. A diagonal step is allowed when both L-shaped detours are open, as in the
server's pathfinder.

- **Snap** (`Locate`, `NearestWalkable(p, r, scc)`): a world point goes to its cell and layer by
  Z. A target point (spot centre, follow slot, NPC spawn) goes to the nearest walkable cell inside
  the required strongly connected component.
- **Wall clearance cost**: cells next to a blocked NSWE edge, or next to a drop, cost more. Routes
  then keep off walls and ledges. This looks more natural, and it leaves a margin for the step
  chain's jitter and for dead-reckoning error.
- **Drops** (#504): a step landing more than 96 below the cell it leaves (`dropBound`, twice the
  climb limit) is a fall off a wall or a cliff. `CanMove` takes it, and the server limits a descent
  only by fall damage past the race's safe fall height (`ValidatePosition`, `character_fall.go`),
  but a bot walking off a wall's top looks like nothing a player does: the Orc village's place
  routes went up a ramp onto the wall's walkway and dropped 312 off its outer edge. Each drop costs
  `costDrop` (100 cells) more for each whole 96 it falls (#514): a cliff weighs more than a ledge,
  as its fall damage does (the whole height × max HP / 1000 once the fall passes the safe fall
  height of 180 to 380, `formulas/fall.go`). The weight is added in the cell search, in the build's intra-cluster edge
  costs and in the crossing edge costs (since #575 the cell path between the crossing's two nodes'
  representatives, below; a crossing whose search runs out still adds its own step's drop, its
  multiple kept in `buildCross.side`, at most 63).
  So a route goes down a ramp or through a gate whenever that way is less than about 1600 units
  longer per 96 of the fall. The cost is a weight, not a ban, so a one-way drop toward a leader
  below (`RouteOneWay`), a drop off one-way-out ground and a drop no ramp near it replaces still
  route. The unit and the bound are kept small for the cell search's sake: A\* expands every cell
  whose straight-line estimate is cheaper than the route, so a leg that must drop floods the cells
  within about its cost/20 cells of it first, and at a bound of 48 every step of a slope steeper
  than about 72° cost the same, which on the owner's data made routes 1.6 times slower at the median
  and twice at p99 (`BenchmarkOwnerNav`, cold p50 87 to 142 ms, p99 451 to 1057 ms). A steep slope's
  steps of 49 to 96 stay one-way, as before, and cost nothing extra. A swimming planner's step
  between two wet cells is no drop, however deep (`Planner.fall`, #1318): the server skips its fall
  check for a swimmer (`CheckFall` with `!liveSwimming`). The step still costs `swimCost` and its
  depth counts in the swim's 3D length (`breathOK`); a step out of the water's floor onto dry
  ground below still falls. Only the cell search and its string pull change: the nav build's edge
  costs call `dropCost` themselves and never swim, so the cache needs no new version.
  - **Measured on the owner's data** (`TestOwnerTownDrops`, local only): the place routes from
    every town point of the home run (`TravelMap.Towns`: the gatekeepers' fixed spawns merged
    within 3000, 22 points, the Orc village's being #504's) to every spot within 20,000 of each.
    The Orc village's 24 routable spots: 12 dropped 312 to 376 off the north wall before #504; now
    none descends more than 72 in one cell (the 5 routes down the south slope keep its steps of 56
    to 72). Before #514's height weight, 4 towns had drops past 96:

    | Town point | Routed | Before #514 | After |
    | --- | --- | --- | --- |
    | rune_town Arisha {38208 -48048 899} | 38 | 38 drop 2824 off the upper town's cliff | 38 keep the 296 below; none since #575 |
    | aden_town Elisa {146737 25807 -2013} | 17 | 1 drops 1032 (a fall of about 2900) | none past 56 |
    | rune_town Ilyana {43824 -47664 -800} | 47 | 47 drop 296 on the south road | same; none since #575 |
    | giran_castle_town Minerva {105888 109808 -3200} | 64 | 46 drop 392 | 46 drop 264 to 280; none since #575 |

    Every other town's routes descend 96 at most. The height weight left `BenchmarkOwnerNav` within
    its noise (cold p50 100 to 120 ms, p99 1030 to 672 ms; warm p50 78 to 65 ms, p99 639 to 441 ms).
  - **Crossing legs** (#575): the two ledges #514 left (`acceptedDrops`, now empty) lay in a
    crossing leg. The build costed a crossing as the straight line between its two nodes'
    representatives, blind to a drop along the border between them: on the Rune south road 934
    for a way whose cell path costs 2200 and drops 168 (160 to 296 on the covered-cost 0 build),
    so the abstract search took it over a drop-free way of about the same length. A drop-free
    first try per crossing leg exhausted the budget of 8 Rune routes. Since nav cache format 8 the
    build costs every crossing edge by the cell path between the representatives inside the two
    clusters, the path `middleLeg` refines it to (`crossCosts`, a phase of its own after `link`).
    A search past `crossBudget` (32,768 cells) costs the least f it left open, which no path
    undercuts: 7,507 of the owner's 396,607 crossings (7,429 at covered cost 0). The string pull
    also takes a segment only when its line drops no higher than the largest drop of the cell path
    it stands for (`dropsAsPath`): on the covered-cost 0 build the Rune line fell 296 where its
    path fell 160. `TestOwnerTownDrops` now finds no place route past 96 on either build, every
    town routing as many spots as before (17 failures, all ErrBudget, as before). `navbuild`
    went from 7 min 48 s to 11 min 14 s with 2 workers (the crossings phase 4.5 min), max RSS
    0.97 GB. `BenchmarkOwnerNav` (main abfb74a's format 7 cache before, format 8 after, back to
    back): route cold p50 92.6 to 84.2 ms, p99 453 to 468 ms; warm p50 69.1 to 64.5 ms, p99 437
    to 470 ms; the short routes' failures 2 to 0 of 300, the same-cluster routes' 11 to 7 of
    1000.
- **Roofed drops** (#1397): the step chain floors the next point of a step on the layer of its
  column nearest the walker's Z + 16 (`walk.Step`: `Height(x, y, Z + 2*CellHeight)`), and `CanMove`
  takes the step only where that layer is the one it lands on, the nearest at or below Z + 48
  (its last check, landing == `Height(target)`). The cell search and the nav build landed on the
  second alone, so a column with a layer over a ledge nearer to Z + 16 than the landing (a roof,
  an upper floor: the Rune guild halls' ledge near (35500,-51000) drops 400 from z 368 to -32 under
  a layer at 712) joined cells across a drop the chain refuses at every cell of its run. Every
  walk over it ended in `unreachable: route budget`: `Planner.pull` refused each edge of the cell
  path, the replan avoided one edge and took its neighbour, and each replan re-ran every leg.
  `Planner.crossDry`, the one edge relation of the cell search, the build's SCCs, crossing edges and
  edge costs, now takes a step only where `chainLands`: `HeightNearest(x, y, Z + 2*CellHeight)`
  is the landing. Not only drops differ: a layer below the landing can be nearer to Z + 16 (layers
  at Z and Z + 40: the cell search lands on Z + 40, the chain floors on Z, `CanMove` refuses), so
  a climb onto a close layer is refused as well. The first form of the rule asked for drops only;
  a probe over every crossing the build takes into a layered column of the owner's geodata
  (217,131,843) found 51,377 climbs of that kind and no drop, and with the rule on every step it
  finds none of 217,080,466 (the review of #1428). A
  swimmer's step out of water is exempt: the server moves it straight toward its target
  (`swimStates`). The halls are no longer in the town's SCC, so `walker.target` finds no cell of
  its SCC and the walk is `ErrUnreachable` at once, with no search: the errand shuns the trainer
  and the way in is the gatekeeper (`trainer_hop.go`, #1408). The restriction is the build's and
  the query-time search's together: restricting only the query-time search leaves the old cache's
  SCCs joining the halls to the town and each walk flooding to its budget, so nav cache format 10
  refuses the caches built before (rebuild with `bots navbuild`, docs/home.md). Tests:
  `TestCrossDryFollowsTheChain` (`crossDry` against `CanMove` onto the chain's floor, over roofed
  and plain ledges and stairs and over two layers 40 apart), `TestRoofedLedgeHasNoRoute`, `TestRoofedStairsSplitTheSCC`, and
  `TestOwnerReachTable`, which writes which spots, gatekeepers, shops, trainers and warehouse
  keepers each town point reaches, to compare two caches.
  - **Measured on the owner's data** (`TestOwnerReachTable`, local only; the unchanged tree on the
    format 9 cache of Dec 1 against this change on its format 10 rebuild, the 22 town points of
    `TravelMap.Towns` against every place; routes only within 20,000 of the town, with the
    walker's planner and budget):

    | Place | Places | Pairs in one SCC before / after | Routes ok before / after | Lost | Gained |
    | --- | --- | --- | --- | --- | --- |
    | spots | 6380 | 72,256 / 72,214 | 722 / 722 | 2 | 0 |
    | gatekeepers | 23 | 463 / 463 | 26 / 26 | 0 | 0 |
    | shops | 189 | 2,754 / 2,754 | 139 / 139 | 0 | 0 |
    | trainers | 215 | 3,829 / 3,703 | 192 / 192 | 6 | 0 |
    | warehouse keepers | 30 | 359 / 359 | 21 / 21 | 0 | 0 |

    Every route from a town point that was ok is ok, and nothing joins that did not. The same
    table on the build with the rule for drops only (the first form of this change) is identical
    line by line. The 8 places that left every
    town point's SCC (21 of the 22; the 16 pairs with the two Rune town points ended
    `node budget exhausted` before) are the halls' trainers 31329, 31330, 31332, 31333, 31335 and 31337 and the
    two spots `rune14_2116_01m1` and `rune14_2116_01m2` (around (35000..35600,-49750,-700)): their
    cells were joined to the town only through the drops the step chain refuses, no walk reached
    them (the a0f1252 log's 87 failed walks). The halls' shops 31338 and 31339 and the other
    trainers keep their routes. Nodes 804,640 (804,918 before), crossings 396,568 (396,607).
    The table routes one direction, town point to place. The other, from a lost place out to the
    places within 12,000 of it (494 routes, both ways): 239 were ok on the format 9 cache and are
    `ErrUnreachable` now, nearly all ways out of the halls' platforms (trainer 31329's spawn
    (36528,-49024,-1104) to the Rune town point (43824,-47664,-800) among them). Those routes
    were walkable: they passed the exact step-chain check, and `RouteOneWay` still finds them on
    the new cache (the spawn to the town point: 11 points through (36856,-49560,-1128),
    (37416,-48760,-1128) and (41048,-48168,-768)). They fail now because the platforms left the
    town's component and `Hierarchy.Route` needs one component. It costs no walk: no route from
    the town into the 8 places succeeded before either, so no bot stands on those platforms
    (the gatekeeper's landing keeps its component). Rebuild: `bots navbuild` took 39 min with 2 workers beside a live run and two
    other jobs (the format 8 build took 11 min alone).
    `TestOwnerTrainerRoutes`, `TestOwnerTrainerHop` (the gatekeeper's hop to the halls still plans),
    `TestOwnerSignsGateRoutes`, `TestOwnerTownStuck` and `TestOwnerTownStranded` pass on the new cache. `TestOwnerTownDrops` fails
    as it does on main's format 9 cache: the route from Teranu Mardui's town point to the spot
    `rune15_2216_39m1` drops 376 at (88856,-46488,-4640).
- **Covered ground** (#640): a cell with a layer of its column more than 64 over its floor
  (`coverClear`, the walker's open test of #617) lies under a roof, an upper floor or a deck. A
  step out of it costs `DefaultCoveredCost` (100, ten cells; 10 before format 9) more, in the cell
  search and in the build's intra-cluster edge costs. So a route between two outdoor points goes
  round a building whenever the way round is less than about ten times the covered stretch
  longer, and a route to a point inside still enters, paying for its own covered cells only. The
  owner's rule (2026-11-30) is that routes avoid buildings as much as possible in every town, so
  the default is the bound, `maxCoveredCost`. The string pull and the straight
  shortcut (#565) refuse a segment whose line leaves covered ground where its cell path does not
  (`coveredAsPath`), as they refuse drops: without it a pulled segment cut back through a
  building's two doorways. A border crossing pays no covered weight: it is one step, ranked by the
  straight line as before. The cost is a build parameter (`bots navbuild -covered`, 0 weighs
  none, at most 100) recorded in the nav cache header (format 7; format 9 keeps the layout and
  refuses the caches built at the old default), and a hierarchy's legs weigh
  covered ground as its cache was built; a planner without a hierarchy weighs the default. The
  walker's own planner (its swim route and its drop search, `walker.go`) takes the graph's cost
  from `Hierarchy.Planner` (#698), so its searches weigh covered ground as the legs do. The
  weight covers the whole route, not the stretches near its ends: the abstract graph's costs are
  built before any end is known, and a pass-through is often chosen there.
- **Near routes** (#640): the abstract search joins an end to its cluster's entrance nodes by
  straight lines, blind to the covered ground between them, and refines each leg inside its
  clusters' box. Between near ends it picked crossings whose legs cut through a building the free
  search goes round (Schuttgart's town point lies 40 units from a cluster border). A route whose
  ends lie in two clusters at most a cluster side apart on each axis (`Hierarchy.nearRoute`) runs
  the free cell search first, capped at `sameClusterCap` cells (65,536) as #648's same-cluster
  routes are, and only past the cap, or without a route, goes through the hierarchy. Routes
  farther apart are unchanged.
  - **Measured on the owner's data, every town** (`TestOwnerTownsCovered`, local only:
    `ownerNav`'s variables and `BOT_NAV_DATAPACK`). From open ground next to each town point of
    the home run (`gatekeeperTowns`, 20 with open ground; the Dark Elven village, a cave, and
    Oren's Verona stand on covered ground and are skipped) to open ground on a 200-unit grid
    within 2500: 5992 routes. A route runs *through a building* when 8 points in a row (128
    units) lie under a roof; shorter runs pass under eaves and arches. It is *avoidable* when a
    cell search weighing covered ground at 500 (`roundCost`) finds a way with no covered cell;
    the factor is that way's length over the route's.

    | Variant | Under a roof (eaves only) | Through a building (cell planner) | Avoidable (way round) | Length over lines | Route p50 / p99 |
    | --- | --- | --- | --- | --- | --- |
    | cost 10 (format 8) | 2060 (976) | 1084 (871) | 426 (1.44x) | 2.372x | 4.8 / 212 ms |
    | cost 100 | 1569 (724) | 845 (576) | 203 (1.38x) | 2.406x | 5.8 / 215 ms |
    | cost 100, near routes (format 9) | 1340 (584) | 756 (644) | 65 (2.46x) | 2.257x | 4.3 / 258 ms |
    | cost 200, near routes | 1277 (550) | 727 (613) | 37 (2.68x) | 2.263x | 4.4 / 262 ms |

    Most routes left through a building have no open way round: the town point's own square
    lies under an arch or a covered street (Talking Island 158, Oren 153, Gludin 141 of their
    routes). The 65 avoidable ones are the Dwarven village's (29 and more), the Orc village's and
    Aden's, each way round 2.4 to 3.5 times the route. At cost 100 the near routes take Dion's 15
    routes through a building round, 28 of Rune's 33 and 91 of Schuttgart's 125. `BenchmarkOwnerNav` (cold p50 / p99; warm p50 / p99; the short
    pairs' p99): cost 10 84 / 438, 58 / 418, 251 ms; cost 100 86 / 441, 60 / 413, 322 ms; cost
    200 105 / 900, 76 / 496, 438 ms, its cold p99 past the 750 ms ceiling, so the default stops at
    100. The near routes leave them as they were (cost 100 without them: 82 / 439, 62 / 411, 330
    ms). Every cost fails the same 6 of 400 sample routes. `BenchmarkOwnerCovered`'s sample runs
    under a roof 117 times at cost 10, 71 at 100 and 63 at 200. A build at 200 took 18 minutes
    against 12 to 15, with 8050 crossings costed by a bound against 7507.
  - **The way round out of the cluster** (#893): the Orc village's flank pair
    (`TestOwnerOrcCovered`, (-47704,-113656) and (-45400,-113656)) took the west hall at every
    cost, 200 included. Both ends lie in one cluster and the way round (8764 units against a line
    of 2304, cheaper than the hall from a cost of about 45) leaves it. At cost 100 the weighted
    free search would need about 900,000 cells to find it, since the straight-line estimate does
    not see the weight; the box search after it can only take the hall, and the abstract search
    joins an end to its cluster's nodes by straight lines, blind to the hall. A route between two
    ends at most a cluster side apart on each axis (`Hierarchy.roundRoute`), both in the open,
    whose cell path leaves covered ground now runs an **outdoor pass** after it: a cell search
    that refuses every step out of covered ground (`Planner.outdoor`), keeping only a path cheaper
    than the one found as the covered weight prices it (`Planner.costBound`, the found path's
    `pathCost`). So it takes exactly the way round the uncapped weighted search would take when
    that way has no covered cell, never a longer one, and a route under eaves keeps them when the
    way round costs more. It expands at most 8 times the square of the line in cells
    (`roundArea`) and 2^18 (`roundCap`), charged to the route's budget; finding nothing, the route
    found stands. It is query time only: the nav cache (format 9) is unchanged.

    Both options of the issue were measured on main's `nav-main-v9.cache` (cost 100), in one
    session, against main. Covered-aware seating (A) floods the cluster's box from each end with
    the weighted search, starts the abstract search from those real seat costs and keeps its
    route when cheaper; the outdoor pass (B) is the one above, first with a flat cap of 2^18.

    | Variant | Flank pair (covered points, length, time) | Towns: through a building, avoidable | Towns route p50 / p99 | Orc village p99 | `RouteCold` p50 / p99 | `RouteWarm` p50 / p99 | Short p99 |
    | --- | --- | --- | --- | --- | --- | --- | --- |
    | main | 98 and 98, 2304, 89 / 76 ms | 756, 65 | 4.6 / 333 ms | 93 ms | 89 / 442 ms | 66 / 455 ms | 421 ms |
    | A, seat costs | 0 and 0, 10265 / 9310, 237 / 230 ms | 753, 62 | 4.3 / 367 ms | 377 ms | 86 / 444 ms | 63 / 424 ms | 375 ms |
    | B, cap 2^18 | 0 and 0, 8764 / 8762, 208 / 162 ms | 753, 62 | 4.2 / 390 ms | 167 ms | 96 / 526 ms | 61 / 418 ms | 385 ms |
    | B, cap 8 x line squared (shipped) | 0 and 0, 8764 / 8762, 178 / 162 ms | 753, 62 | 4.1 / 282 ms | 155 ms | 82 / 441 ms | 64 / 405 ms | 330 ms |

    B ships: A finds the same routes round, longer (its goal seats are costed by a flood out of
    the goal, not back to it) and slower, and needs the abstract search to take seat costs. Over
    the town routes B's pass ran 1350 times: 15 found a way round, each within 4.8 times the
    square of the line (100,937 cells at most); 1197 ended at the cost bound or found none, a
    median 14,715 cells; 138 ran out of the flat cap, a median 228,578 cells, 14.5 times the square
    of the line. The line-scaled cap cuts those, which is why the shipped row's p99 sits under
    main's (the box is noisy: route times vary up to 70% between runs). The long sample
    (`RouteCold`, `RouteWarm`, 40,000 units) has no near ends, so the pass never runs there.

    The 62 routes left through a building with an open way round (the Dwarven village's 55, the
    Orc village's 5, Aden's 2) are not cluster cases: the cell planner alone, weighing covered
    ground at 100 with no cap, takes the same building (the "cell planner" column). Their ways
    round, 2.0 to 3.5 times the route, cost more than ten cells per covered step (the Dwarven
    village's routes pass 12 or 13 points under a roof). Only a higher covered cost moves them,
    and cost 200 put the cold p99 over its ceiling (above).
  - **Measured on the owner's data** (`TestOwnerOrcCovered` and `BenchmarkOwnerCovered`, local
    only; one cache per cost). Village: routes from the Orc village's town point to open ground
    on a 200-unit grid within 2500 of it (320 routes). Sample: `BenchmarkOwnerNav`'s 200 pairs
    about 40,000 apart.

    | Covered cost | Village routes under a roof (points) | Village length | Sample under a roof (points) | Sample failed | `RouteCold` p50 / p99 |
    | --- | --- | --- | --- | --- | --- |
    | 0 | 90 (2786) | 677,830 | 153 (20,170) | 3 | 90 / 463 ms |
    | 10 | 29 (1893) | 681,104 | 118 (9755) | 4 | 96 / 477 ms |
    | 20 | 21 (1133) | 697,135 | 96 (8215) | 4 | 94 / 496 ms |
    | 30 | 16 (658) | 713,737 | 89 (7867) | 4 | 93 / 496 ms |

    The default is 10: it takes the village's pass-throughs whose way round is short (the 61 routes
    south of the town point) at 0.5% more length; 20 and 30 take a few more at 3% and 5%. The 29
    left at 10 are the routes west across the village: the village's west building holds its
    east-west passage, a hall about 1500 long, and the only way round circles the whole village
    (8764 units against the line's 2304), so routes across keep the hall below a cost of about 60.
    The route to the trainers inside still enters. The sample's extra failure is a 145,712-unit
    route that runs 90,000 of them under a roof: the weight weakens the straight-line estimate on
    covered ground, and it needs a node budget of 600,000, over the walker's 400,000
    (`walkBudget`). Every cost left `BenchmarkOwnerNav` within its noise (main's format 6 cache:
    cold p50 94 ms, p99 573 ms).
  - **That pair is left failing** (#697), decided on main's format 8 cache at cost 10, where the
    sample fails 3 (pairs 51 and 82 fail at cost 0 too, the 145,712-unit route is the third):

    | Variant | Sample failed | `RouteCold` p50 / p99 / max | `RouteWarm` p50 / p99 / max |
    | --- | --- | --- | --- |
    | main, budget 400,000 | 3 | 85 / 488 / 1221 ms | 62 / 453 / 1045 ms |
    | estimate plus a covered cell's own step extra, 400,000 | 3 | 90 / 471 / 1220 ms | 66 / 460 / 1061 ms |
    | budget 500,000 | 3 | 86 / 492 / 1445 ms | 63 / 508 / 1276 ms |
    | budget 600,000 | 1 | 84 / 683 / 1711 ms | 62 / 672 / 1480 ms |

    The only admissible covered term is the extra of a covered cell's own first step (every way
    out of it pays it): it breaks ties toward open cells but bounds nothing, rescues no pair and
    costs a layer read per push. A budget of 600,000 routes that pair and pair 82, but raises both
    p99s by 40%, the warm one to within 10% of its 750 ms ceiling, and every walker's worst-case
    search, which runs on its brain goroutine, by half. One pair in 200 does not pay for that:
    `walkBudget` stays 400,000. A pair that needs more ends `budget` (docs/walking.md).
- **Hierarchy (HPA\*)**:
  - clusters of 32×32 geodata blocks: 256×256 cells, 4096 units, 64 per region, about 8900 over
    139 regions;
  - **entrances**: every pair of cells that crosses a cluster border, per layer. A run of
    neighbouring crossings is merged into one entrance node only when its cells are mutually
    reachable inside both clusters, so one-way terrain along a border keeps its own nodes. N3
    reports the node and edge counts;
  - precomputed directed intra-cluster edge costs between entrances;
  - the **one-way edges** between two abstract SCCs (a crossing, or a pair of entrances joined
    inside a cluster) are stored too, costed by their straight line, for the one-way routes
    below (#231); a pair joined inside a cluster has no doors, a crossing keeps its door set. On the owner's water-aware build that is 722,553 edges more
    (4,292,761 in all): the cache grew from 98.6 to 113.0 MB, built in 6 min 8 s on 2 workers
    with 901 MB of heap from the OS;
  - **strongly connected components (SCCs)** labelled on the directed abstract graph, and its
    condensation (the graph of components) stored.
- **Reachability**: which abstract SCC a cell belongs to, worked out inside its cluster.
  - **Local SCCs.** `Locate` runs Tarjan's algorithm on the directed cell graph, bounded to the
    cell's cluster (at most 256×256 cells per layer). It reads the **static base blocks only,
    with every door open** (`dynamic.Block.Base()`), exactly as `navbuild` does for the abstract
    SCCs. So cached labels never depend on the door state at the moment they were computed; doors
    are handled by the route search (below).
  - **Entrance sets.** For each local SCC it also records the entrances it can reach and the
    entrances that can reach it, inside the cluster.
  - **Membership rule.** A cell is in abstract SCC X exactly when X holds both an entrance the
    cell reaches and an entrance that reaches the cell. Such an X is unique: two would be joined
    through the cell, and would be one SCC. A local SCC with no such X is one of two kinds:
    - **one-way out**: it reaches some abstract SCC, but none reaches it back. This is ground the
      bot can drop off but never climb back to, such as a ledge a teleport or a restart point puts
      it on. The walker takes one checked drop into an abstract SCC it reaches, the landing
      cheapest by path cost within 32 cells (`Planner.RouteToNearest`), then goes on as normal;
    - **isolated**: it reaches no abstract SCC at all. This is a closed pocket or pit, and the only
      `/unstuck` case. The rule is exact
    because every border crossing is an entrance or merged into one only when mutually reachable
    (above): any path leaving and re-entering the cluster passes through entrance nodes.
  - **Cache.**
    - A result is immutable. A cluster with a single local SCC (the common case: open ground)
      stores only that fact and its abstract SCC, a few bytes. A cluster with several stores a
      16-bit label per cell of its ground layer (128 KB at 256 cells a side) plus a per-label
      table. An upper layer (a bridge, a building's floor) is stored the same way when at least
      half its columns have a cell, else as a sorted list of its cells' columns and labels, 4 bytes
      a cell: upper layers measured 4.4% full on the owner's geodata (#496).
    - Results live in a process-wide LRU **bounded by bytes** (default 64 MB, a flag), owned by
      one mutex. The mutex guards only the lookup and the insert; the computing bot runs Tarjan
      without holding it. Two bots can rarely compute the same cluster at the same time; the
      second insert is dropped. A result counts the capacity of its slices.
    - Each walker also holds its own references to the results for its current cluster and its
      destination's cluster, so eviction never forces a bot to recompute the ground it stands on.
      The brain's own lookups (where the bot stands, where it walks) pass the walker's pins too.
    - Static places (a gatekeeper, a teleport's landing, a town, a spot's centre) go through
      `LocatePlace`: a process-wide table keeps each one's answer for the life of the process, so
      the LRU never recomputes a cluster for them. A place in an abstract SCC keeps only its SCC,
      shared per cluster and SCC, never the labels; one off the navigation is kept as such; one in
      no abstract SCC is not kept. The spot registry keeps each spot's walkable point per SCC the
      asking bots stood in. The hierarchy also keeps which abstract SCCs have a cell near each
      spot's centre, and which SCCs reach a cell there that is in none, so the new brain answers a
      bot that no cell there can be walkable from without walking the spot's cells again
      (`SCCNear` from an SCC, `Reach.Near` from ground in none; #1717). The three are bounded by
      the datapack's places, not by the bots.
    - The new brain keeps, for a bot that asks about spots from ground in no abstract SCC, what
      that ground reaches (`ReachFrom`): a bit per abstract SCC, about 53 KB on the owner's
      geodata, gathered by one walk of the condensation when the bot first asks from that patch.
    - Memory is then at most the LRU bound plus two results and one reach per bot plus the place
      tables. Measured
      on the owner's geodata (`BenchmarkOwnerNav`, 381 results of the sampled clusters): 251 KB a
      result on average (440 KB with dense upper layers), of which 120 KB ground labels and about
      115 KB the per-label table of slopes; a busy walker's two pins hold about 0.5 MB.
    - `nav_locate_total` counts the Locates by how they were answered (`pinned`, `cached`,
      `computed`, `place`), `nav_lru_bytes` and `nav_places` are what the LRU and the place table
      hold; the dashboard shows them.
  - **Queries.** After `Locate`, `SameSCC(a, b)` (reachable each way) is O(1). `Reachable(a, b)`
    one way is a search over the condensation: a "no" walks everything `a` reaches, which from
    one-way ground beside a town is most of the map. A caller that asks it of many cells from one
    asker gathers the reach once and asks that (`ReachFrom`, `Reach.Has`, the same answer;
    #1717: a bot on one-way-out ground stalled 15.5 s asking cell by cell).
  - **Consumers ask for `SameSCC` by default**, so a bot never walks down into a pit it cannot
    climb out of. Only follow and death return accept a one-way drop. That is about the
    endpoints; inside one SCC a route also keeps off drops (above, "Drops"): a place walk takes a
    single-cell descent past `dropBound` only where no way without one is within the drop cost,
    inside an SCC or not.
  - **`RouteOneWay`** is the route for them: it also takes a destination only `Reachable` from
    the start. Its abstract search runs over the SCCs on a way from the start's to the
    destination's over the condensation, found by one depth-first walk of it, and crosses from one
    to the next along the one-way edges; the legs are refined as `Route`'s are, under the same
    door handling and budget. So a far leader past a drop costs the cell search no more than one
    in the bot's SCC, where the cell search alone across the whole distance ran out of its budget
    (#231).
- **Doors in the hierarchy**:
  - `navbuild` builds every door's footprint from `doors.xml` (the shared `NewDoorObject` over the
    static geodata).
  - For each intra-cluster edge it stores two costs: the cheapest with every door open, with the
    set of doors that path crosses, and the cheapest crossing no door (infinite when there is
    none).
  - SCCs are labelled with every door open, so they are optimistic.
  - At run time an edge whose door set holds a closed door costs its door-free cost. Door state is
    read from the door table's per-door atomic array (section 3).
  - Only after the real search fails, a second search ignores doors. If that one succeeds, the
    result is `unreachable: door`, never plain unreachable. Both searches count against the same
    node budget.
  - A goal behind a closed door (#649) never gets there: the last leg finds no entrance node
    that reaches the goal inside its cluster, and its search anywhere floods until the cell budget
    runs out. So when the last leg seats no goal, and neither the walk avoids a column nor the
    route an edge, the leg checks the static engine (every door open) before that search: first
    the same search inside the cluster's box from the last node to the goal, then the seating. If
    either finds a way, the answer is `unreachable: door`; if neither does, the search anywhere
    runs as before. For two ends of one cluster, a start that reaches no entrance node runs the
    first of these only, from the start to the goal inside the box. The check costs at most two
    passes over one box, and changes no route found; a walk to a closed room ends for the door,
    not for the route budget.
- **Routes**:
  - **a straight segment first** (#565): a goal within the segment cap whose straight segment from
    the start passes what the string-pull asks of its first candidate (no avoided column but the
    ends', the corridor test, `CanMove` over the planner's engine, where the door table toggles the
    doors, and no drop, as no cell path stands for one) is that one segment, with no search. The
    string-pull would take the same segment after the search, so the routes the search finds do
    not change; a short straight walk now routes even where the search would run out of its cell
    or node budget. On the owner's geodata 88% of pairs 160-480 units apart are one segment, and
    those cost about a tenth of the search;
  - an abstract search over the condensation-restricted graph: the edges inside the start's SCC
    (`Route`), or inside the SCCs on a way to the destination's and the one-way edges between
    them (`RouteOneWay`);
  - refinement inside each cluster the abstract path crosses, reading cells through the mapped
    geodata;
  - **middle legs inside their clusters** (#256): a leg between two entrance nodes searches the
    box of the clusters holding them, where the build found the abstract edge it stands for (a
    way inside one cluster, or one crossing between two). Only when the box does not join them
    (an edge avoided after a failed pull, a node left out in an avoided column) does it search
    anywhere;
  - **seating the ends** (#256): the abstract search joins the start to every entrance node of
    its SCC in the start's cluster by a straight line, and the goal likewise, but a node of the
    same SCC may join the endpoint only by a way out of the cluster and back. The first leg is
    therefore searched inside the start's cluster first; when it finds no way there, that search
    has flooded everything the start reaches in the cluster, and the abstract search runs again
    from the nodes it reached. The last leg does the same, walking back from the goal over the
    cluster's cardinal crossings to the nodes that reach it. Without this the leg's cell search
    flooded the world until the cell budget ran out. Both ends look for a leg without a drop
    first (#504): the straight line joining the start to a node of its cluster does not see a
    drop off the walkway the start stands on, so the start seats on the nodes it reaches
    without one, and only an end that reaches none that way seats with drops. Once an end is
    checked, its leg searches the cluster's box like a middle leg (anywhere only when the box
    does not join them), and when the other end is seated the abstract search may take a node of
    this end that was never checked, so the end is checked again on that node (#1051). Before,
    those legs searched anywhere: the weighted search, whose estimate does not see the covered
    weight, flooded every cell cheaper than the way into a building, 264,000 to 1,050,000 cells
    for the Rune trainers' halls 2,000 below the street. Home run a0f1252's replay: of 215
    distinct failed trainer walks (`TestOwnerTrainerRoutes`, local only), 125 route inside
    `walkBudget` (one of them, npc 31969, already did on the old code, so the fix gains 124), up
    to a third longer than the unbudgeted search's way for four of them (the box-bound legs are
    not the cheapest way over the whole map); of the other 90, 88 end `no route` at 8,000,000
    cells and 2 (npc 31335 and 31337 from the castle level) still end on that budget (87 of the 88
    are the Rune town's walks to the halls at z -1104, whose cell path
    drops 400 units off a ledge near (35500,-51000) where the step chain, taking the nearest layer
    of the column below, lands on the roof above and is blocked along the whole ledge: the nav
    build joined cells the way the cell search did, not the way the chain does; nav cache format
    10 closes it, #1397, "Roofed drops");
  - **two ends of one cluster** (#648): the abstract search answers no node for them, so the free
    cell search runs between them first, as before, but with at most the cluster's columns
    (`ClusterCells` squared, 65,536 cells) of the route's budget. A route it finds is the route it
    always was. Once the cap is spent, the route is planned as between two clusters: the first
    leg's search inside the cluster's box finds the goal there or seats the start on the entrance
    nodes it reaches, the abstract search runs from those seats without the same-cluster shortcut,
    and the last leg seats the goal as above. In the worst case this spends the cap and about three
    floods of the box before a leg is refined, so a budget at or under the cap is the free search
    alone. A pair whose free search ran out of the budget gets a route (or still `ErrBudget`); one
    the free search routed past the cap gets the hierarchy's route, which may be longer. `Distance`
    keeps the straight line for two ends of one cluster;
  - **the way round** (#893): a route between two outdoor ends at most a cluster side apart
    whose cell path leaves covered ground runs an outdoor pass after it, a cell search that never
    leaves covered ground and keeps only a cheaper path (`Hierarchy.roundRoute`, "Covered
    ground" above);
  - string pulling with the engine's `CanMove`, where a segment drops past `dropBound` only when
    the cell path it stands for drops: a straight line from a wall's walkway passes `CanMove`
    over its edge even when the cell path went down the ramp (#504);
  - splitting into segments of at most `navSegment` (about 2500 units, roughly a click on screen,
    far under 9900 in 3D);
  - **every segment passes both checks of the Goal**, the step chain through the open-corridor
    test and, on the stretches it fails, the exact check (section 3). The planner asserts this. A
    pull candidate is judged by `CanMove` and the corridor test only; a pull that fails is not
    taken, and the next-shorter pull is tried. Inside the clearance corridor a waypoint may get a small
    random offset, re-checked the same way.
- **Stand points** (`StandPoint(target, range, mode)`): a walkable cell in the bot's SCC within
  `range` of the target. Depending on `mode`, it has:
  - a straight walkable line to the target (melee, cast, talk), the line the tracking walk will
    take;
  - `CanMove` to the item's raw Z (pick-up);
  - `CanSee` with collision heights (bows and spells).
- **Distances for ranking**: abstract-graph distance only, with no refinement. A full route is
  refined only for the destination chosen.
- **Landmarks** (ALT, #315): the abstract search's heuristic is the larger of the octile
  distance to the goal cell and a landmark bound. The build picks up to 8 entrance nodes of the
  largest SCC (`navLandmarks`; the first is the node farthest from the SCC's first node, each next
  one the node whose nearest landmark, there and back, is farthest) and stores every node's
  distance from each and to each over the all-open edge costs, node-major so one node's 16
  distances share a cache line (nav cache format 6, 7 since #640's covered cost, 8 since #575's crossing costs, 9 since #640's default cost of 100 and 10 since #1397's chain floor; 6.4 MB per
  landmark on the owner's 804,918 nodes). The goal is reached from its cluster's goal nodes `m` at the straight-line cost `s(m)`,
  so for landmark `L` the cost from node `v` is at least `min_m(d(L,m) + s(m)) − d(L,v)` and at
  least `d(v,L) − max_m(d(m,L) − s(m))`; the second needs every goal node to reach `L`, and then a
  node that does not reach `L` reaches no goal node and the search drops it. Closed doors, the
  span and the seats only make a way dearer or absent, so the bounds hold under every door state.
  Both are consistent, so the answer is the cheapest, as before: distances are unchanged, and a
  route may only break a tie between equal-cost node paths another way.
- **Cost bounds**:
  - every search takes a node budget, and running out of budget means unreachable for now;
  - searches run synchronously on the brain goroutine, at most one full route per decision. That
    adds no goroutine and keeps tests deterministic;
  - each query takes its scratch buffers from a small free list and gives them back; the graphs
    are immutable. Unlike a `sync.Pool`, the free list survives a GC, so a query does not regrow
    its buffers after every collection. It keeps at most 2 idle query scratches of at most 32 MB
    each (a search near its node budget is dropped to the GC), and each hierarchy keeps at most 2
    idle cluster computation scratches.
- **Memory**: the same rule as geodata.
  - Nothing in `nav` is sized to the world's cell count: about 6×10^8 cells, so even one byte per
    cell would be 600 MB.
  - A refinement's open set and its closed set (a map) are sized by the node budget, not by the
    region.
- **Build** (`bots navbuild -geodata-cache FILE -geoengine FILE -datapack DIR`): reads the packed
  geodata cache, `doors.xml` and `zones/WaterZone.xml`, never the raw region files. It writes the cluster graph, the door
  tags, the SCC labels, the condensation and the landmark distances to a nav cache file with the geodata cache's
  discipline:
  - a magic and version, a CRC-32C, and keyed by the geodata cache's own CRC, a hash of
    `doors.xml`, the build parameters and a hash of the water zones (see "Water"); the covered
    cost is recorded but not keyed, so a cache built with any cost serves and its routes weigh
    covered ground as it was built ("Covered ground");
  - written to a temporary file, synced, then renamed;
  - mapped read-only at run time, with the graph read in place.

  A stale or missing nav cache stops the walking personas at start with a clear message; it is
  never rebuilt silently inside `bots ui`. The build works region by region with at most half the
  cores, so its working set stays at a few clusters' scratch per worker.

**Built by N3** (#155). Choices the design left open:

- **Entrances are cardinal crossings.** A diagonal step across a border needs both L-shaped
  detours open, so a cardinal path always joins the same two cells: leaving diagonals out changes
  no reachability, only the ranking costs a little. For the same reason the cluster-local Tarjan
  in `Locate` reads cardinal crossings only, which keeps it free of `CanMove` calls.
- **A node is a run on one side of a border**: border cells (cells a crossing leaves from or lands
  on) of one cluster-local SCC, at most 16 positions apart, its representative the run's middle
  cell. Each node's cells are mutually reachable inside its cluster, which is what keeps the
  membership rule exact; the crossing between two runs is an edge of its own.
- **Two build phases.** First, per cluster, the entrances and which nodes reach which inside it
  (one cycle per local SCC, plus the transitive reduction between local SCCs). That is enough to
  label the abstract SCCs exactly. Between the two, per cluster, each crossing out of it is costed
  by an A\* search between its two nodes' representatives inside the two clusters (#575, "Drops").
  Second, per cluster, costs by Dijkstra, and only between nodes
  of one abstract SCC: those are the only edges a route or distance search follows, and the
  condensation carries the rest. An edge whose shortest path runs through another node's
  representative is dropped, since it is the sum of two kept edges (no distance changes). Edges
  where a door lies are kept, so their door-free costs stay per pair.
- **Ranking costs** use the cardinal steps and the diagonals whose two L-shaped detours land on the
  same cell, with the clearance extra. The build skips the diagonal's own `CanMove`.
- **Doors-open reads**: `engine.Static()` is an engine over the same mapped regions with no
  dynamic object. `navbuild` and `Locate` read only it.
- **Door footprints**: a door's fully blocked cells (`NewDoorObject`), each on the one layer the
  server's overlay lifts: the layer nearest the door's floor. An edge's door set holds the doors of
  the cells its all-open path crosses; its door-free cost is the cheapest path avoiding every
  footprint cell. Crossings between the same two entrance nodes merge into one edge: the cheapest
  crossing's doors, and its door-free cost when one crossing has no door. The merged edge then
  costs the cell path between the two nodes' representatives inside their two clusters (#575,
  "Drops").
- **Cluster side** is a build parameter (default 256 cells) and part of the cache key; the CI
  tests run the same code on 32- and 64-cell clusters over windows of the synthetic region.
- **`Reachable`** misses one case only: a drop between two cells of one cluster that are in no
  abstract SCC (a ledge inside a pit). It answers false there, which is the safe side.
- The persona-start check on a missing or stale nav cache lands with the walker (N5, #157): N3
  ships `OpenNavCache` and its errors.

**Measured by N3** on the owner's 139 regions (`bots navbuild` with 2 workers on 4 cores; the
benchmarks are `BenchmarkOwnerNav`, local only):

| Measure | Target | Measured |
| --- | --- | --- |
| `navbuild` wall time | ≤ 15 min | 7 min 27 s |
| `navbuild` heap | ≤ 1 GB | 1044 MB from the OS under a 1 GiB soft limit; max RSS 1.08 GB, mapped geodata included |
| entrance nodes | — | 850,612 (largest SCC 332,109); 421,077 SCCs, mostly one-way slope cells |
| edges | — | 4,257,722: 3,814,436 intra-cluster after pruning (13.2 M before), 443,286 crossings; 648,246 condensation edges |
| doors | — | 547, 16,069 door refs |
| nav cache | — | 113.4 MB; `MaxNavCacheBytes` is set to 512 MiB from it |
| `Locate` cold | p99 ≤ 30 ms | p50 9.5 ms, p99 21-23 ms |
| `Locate` + `SameSCC` warm | p99 ≤ 1 ms | p99 0.02 ms |
| abstract distance warm | p99 ≤ 2 ms | p50 0.14 ms, p99 22.9 ms (#209 below) |
| 40000-unit route warm | p99 ≤ 10 ms | p50 182 ms, p99 1262 ms (#209 below) |
| 40000-unit route cold | p99 ≤ 150 ms | p50 194 ms, p99 1238 ms (#209 below) |
| heap per query | ≤ 4 MB | cold `Locate` up to 21.6 MB, route up to 86 MB (#209 below) |

**Re-measured by #209** on the water-aware nav cache (`nav-water.cache`: 804,918 entrance nodes,
largest SCC 254,168, 3,570,208 edges; `BOT_NAV_WATER` names `WaterZone.xml`), same 200 pairs
rule. #209 changes no answer: routes, distances and members are byte for byte those of before
(checked on these 200 pairs and on the synthetic region). Its changes:

- **Pull**: the corridor test runs on a per-scratch grid that caches what it reads of each cell
  across one pull's candidates, stops at its first failing cell, and runs before `CanMove` (both
  must pass, so the order changes nothing). The grid is toroidal and fixed at 256×256 cells
  (1 MB) for a segment of any length: the corridor fills in line order and each line cell's
  verdict is taken `2 × (⌊(Lmax + 3)/16⌋ + 3)` line cells later (eight at the measured `Lmax`;
  six before #307's layer rule), so no cell is evicted while it is still needed.
- **Indexes**: the cell search, the abstract search and the exact check index their nodes in an
  open-addressing table cleared in O(1), instead of Go maps.
- **Water**: boxes are indexed per 2048-unit bucket, not per region tile, and a crossing tests
  its own cell once, not once per direction.
- **Scratch**: query and cluster scratch survive a GC (Cost bounds above).

| Measure | Target | Before #209 | After #209 |
| --- | --- | --- | --- |
| `Locate` cold | p99 ≤ 30 ms | p50 15.5 ms, p99 40.2 ms | p50 12.4 ms, p99 25.1 ms |
| `Locate` + `SameSCC` warm | p99 ≤ 1 ms | p99 0.00 ms | p99 0.00 ms |
| abstract distance warm | p99 ≤ 2 ms | p50 6.7 ms, p99 413 ms | p50 0.15 ms, p99 11.9 ms (#256) |
| 40000-unit route warm | p99 ≤ 10 ms | p50 377 ms, p99 1912 ms | p50 108 ms, p99 564 ms (#256) |
| 40000-unit route cold | p99 ≤ 150 ms | p50 343 ms, p99 15.4 s | p50 133 ms, p99 723 ms (#256) |
| heap per route query, warm | ≤ 4 MB | up to 130 MB | p99 0.01 MB, max 0.5 MB |
| heap per route query, cold | ≤ 4 MB | up to 116 MB | p99 27 MB, max 40 MB: scratch growing on first touch (#256) |
| heap per cold `Locate` | — | up to 34.5 MB | p99 9.1 MB, max 30.4 MB, its cached cluster result excluded |

"Heap per query" is what one query allocates, the cluster results it adds to the LRU excluded:
those are held, bounded by the LRU's byte limit. The "before" heap column is the older bench's
largest allocation of one query, cluster results included. Warm (pages resident) includes one pass over the
distances before they are timed.

The `Locate` targets and the warm route heap target hold. The heap target ("heap per route
query ≤ 4 MB" under Cost bounds) is not met by a cold route, whose scratch grows on first touch;
the distance and route time targets need the searches to do less work, which changes answers.
#256 tracks all three (re-measured below). Over 200 warm routes the cell search expands about
60,000 cells per route, 27 times the cells on the path (the octile heuristic ignores the
clearance extra), and 62% of the segments fail the corridor test and take the exact check.

**Re-measured by #256** on the one-way nav cache (format 3, `nav-water-oneway.cache`: 804,918
entrance nodes, 4,292,761 edges), same 200 pairs rule. On that cache 32 of the 200 SameSCC routes
failed with `ErrBudget`: in each, a leg from the start or to the goal ran between an endpoint and
an entrance node of its SCC in its cluster that join only through other clusters, and the cell
search flooded 400,000 cells. Seating the ends (Routes, above) routes 26 of them; 6 still exhaust
the budget in a middle leg. This changes answers: distances and the synthetic region's results
are unchanged, but 55 of the 200 owner routes differ: 26 from `ErrBudget` to a route, 28 to
another route (a different first or last entrance node, or a tie broken another way), and 1
from a route to `ErrBudget` (its seated search spends the budget in a middle leg).

| Measure | Target | Before (format 3 cache) | After seating |
| --- | --- | --- | --- |
| `Locate` cold | p99 ≤ 30 ms | p50 10.7 ms, p99 22.1 ms | p50 11.1 ms, p99 29.3 ms |
| abstract distance warm | p99 ≤ 2 ms | p50 0.15 ms, p99 11.0 ms | p50 0.16 ms, p99 12.5 ms |
| 40000-unit route warm | p99 ≤ 10 ms | p50 106 ms, p99 565 ms | p50 112 ms, p99 850 ms |
| 40000-unit route cold | p99 ≤ 150 ms | p50 129 ms, p99 715 ms | p50 133 ms, p99 877 ms |
| heap per route query, warm | ≤ 4 MB | p99 0.01 MB | p99 0.01 MB |
| heap per route query, cold | ≤ 4 MB | p99 15.2 MB, max 27.1 MB | p99 19.4 MB, max 35.6 MB |
| routes failed (both passes) | — | 64 of 400 | 14 of 400 |

The p99 rose because the routes that failed now finish, and they are the long ones: over the
same 200 warm routes the CPU fell from 34.1 s to 32.4 s while 25 more of them route. The cell
search and the exact step-chain check now take about 45% of route CPU each. The remaining work
on the time and cold heap targets stays with #256.

**Narrowed corridor and boxed middle legs** (#256, second pass), same cache and 200 pairs, both
builds measured back to back on an idle machine. A profile of 200 warm routes put 49% of route
CPU in the exact check (151 million `CanMove` calls from 10,682 segments that took it, 12,400
per stretch, 99% of them distinct, so no cache helps) and 46% in the cell search (middle legs
85% of it). Three changes:

- **Corridor reach** (Step-chain check, below): the corridor test takes the cells next to the line
  only within 4 units of the segment, not the whole one-cell margin, so a wall or ledge one cell
  aside no longer fails it.
- **Stacked tops** (same section): for string-pull candidates a cell with several layers counts
  as its top when the chain cannot drop to a lower layer.
- **Middle legs inside their clusters** (Routes, above).

Over the 200 warm routes, segments taking the exact check fell from 10,682 to 4,505 and its
`CanMove` calls from 151 to 61 million; middle-leg cell expansions fell from 14.0 to 11.9
million, and no middle leg leaves its clusters (97 did). Answers change: distances are
unchanged; of the 200 owner routes 4 are identical, 189 are another route, 3 go from `ErrBudget`
to a route (a middle leg no longer floods past its clusters), none from a route to `ErrBudget`,
and 4 still fail with `ErrBudget`. The other routes are the same way pulled into longer segments:
17,186 waypoints became 10,333 (−40%) and the routes' total length fell by 1.0% (per route p50
−0.4%, at worst +6.0%). The synthetic region's route tests pass unchanged; two corridor cases
flip as intended (a bridge deck's stacked tops, a ledge one cell aside). One walker answer
changes: the drop off the synthetic bridge deck (`TestWalkerRecovery`) was one exact segment to
the ground beside it and is now two, to the deck's edge on its stacked tops, then down. The pull
takes the farthest candidate that passes the corridor test before it tries any exact one, and the
tops now pass the corridor test up to the edge.

**Longer segments** (#307). Most segments were short because the pull gave up early: when the
corridor test failed it tried exact candidates only within `exactCells` (8) cells, so a quarter of
all segments were exactly 128 units. Three changes:

- **Walking layer** (Step-chain check, below): the corridor test carries the floor the chain
  stands on from the segment's start, through cells of several layers, so a corridor may run on
  the ground under a deck and the stretches the exact check walks shrink to the cells where the
  layer is in doubt. String-pull candidates and the exact check's stretches use the same rule.
- **Farther exact candidates** (`pull`): from a waypoint whose corridor segment is shorter than
  `farShort` (600), or that has none, the pull tries the path cells past `exactCells`, farthest
  first. A candidate is taken when it passes `CanMove`, its stretches failing the corridor test
  total at most `farStretch` (16 cells) and the exact check passes over them. A candidate whose
  line passes within `farMiss` (two cells) of where an earlier candidate's exact check failed
  is skipped. The work is capped per route at `farWork` (800,000 corridor cells filled plus
  `CanMove` calls); once it is spent the rest of the route takes the `exactCells` rule. Without
  the 600 gate, the extra exact checks went to segments already long; without a cap, warm p50
  rose to 85 ms. The cap's sweep (warm p50, share under 300): 150,000 58.5 ms, 32.4%; 300,000
  59.3 ms, 29.1%; 500,000 62.5 ms, 26.3%; 800,000 58.5 ms, 24.1%; none 60.5 ms, 22.7% (cold p50
  92 ms).
- **Blocked-stop avoid width** (Server answers to its own moves, below).

Measured with `BenchmarkOwnerNav` (same cache and 200 pairs of 40,000 units, both builds back to
back on the same machine; main 3f62617 before, this change after; the segment lengths are those of
the 200 warm routes, logged by the benchmark since #307):

| | before | after |
| --- | --- | --- |
| route warm p50 / p99 | 61.9 / 663.7 ms | 59.1 / 392.1 ms |
| route cold p50 / p99 | 89.7 / 777.4 ms | 86.5 / 435.2 ms |
| cold heap per route p99 / max | 19.4 / 43.8 MB | 19.4 / 43.8 MB |
| segments | 11,047 | 6,853 (−38%) |
| segment length p25 / median / p75 | 128 / 181 / 1776 | 316 / 1371 / 2486 |
| segments under 300 units | 54.8% | 24.1% |
| routes failed | 8 of 400 | 8 of 400 |

Answers change: the routes are pulled into fewer, longer segments; as many routes fail as before.
The p99 fell with the walking layer's first build already (warm p99 377 ms with a 150,000 cap and
no gate): the exact check no longer walks every cell of several layers point by point.

| Measure | Target | Before | After |
| --- | --- | --- | --- |
| `Locate` cold | p99 ≤ 30 ms | p50 10.8 ms, p99 24.1 ms | p50 11.7 ms, p99 32.3 ms (code unchanged: noise) |
| abstract distance warm | p99 ≤ 2 ms | p50 0.17 ms, p99 12.7 ms | p50 0.18 ms, p99 12.4 ms |
| 40000-unit route warm | p99 ≤ 10 ms | p50 112 ms, p99 972 ms | p50 65 ms, p99 674 ms |
| 40000-unit route cold | p99 ≤ 150 ms | p50 141 ms, p99 892 ms | p50 89 ms, p99 715 ms |
| heap per route query, warm | ≤ 4 MB | p99 0.01 MB | p99 0.01 MB |
| heap per route query, cold | ≤ 4 MB | p99 19.4 MB, max 35.6 MB | p99 19.4 MB, max 43.8 MB |
| routes failed (both passes) | — | 14 of 400 | 8 of 400 |

This was the last pass against the N3 route time, cold route heap and distance targets. On
2026-11-23 the owner reset them from these numbers (#256; the new targets are under "`nav`
performance" in Testing). A route is planned once per destination, so walking efficiency (#304)
matters more than route latency at this length. The leads the reset defers are in #315:

- **The cell search is now the larger half** of route CPU. Its expansions are bounded by A*
  with a heuristic that cannot see the clearance extra. Weighted A* (heuristic × 1.5 on middle
  legs, cost at most 1.5 times the cheapest) halved the expansions (11.9 to 6.1 million) but
  added 15% `CanMove` calls in the exact check, as the paths keep less clear of walls, for
  about 15% less route time. The owner rejected it: it trades away the wall margin the
  clearance cost keeps. An admissible heuristic that sees the clearance is deferred (#315); #315 measured
  why it would gain little (below).
- **The cold heap** is the scratch growing on its first long search. The owner made the heap
  target warm-only. Its max is the first search that runs out of node budget and grows the idle
  scratch to the budget's size, at most 32 MB per idle query scratch (Cost bounds). Before, that
  was the first sampled route (an `ErrBudget`), and a later `ErrBudget` route grew it further.
  Now the first route completes, and the later one does the growing: measured route by route,
  45.2 + 30.1 MB became 29.7 + 46.8 MB. The total is the same, and p99 did not change.
- **The distance tail** needs landmarks (ALT) on the abstract graph, a nav cache format change.
  Deferred (#315), then built by it (Landmarks, and the measurements below).

**Re-measured by #315** on the format 6 cache (`nav-water-alt-v6.cache`, the format 5 graph of #514
plus 8 landmarks: 164.3 MB, built in 8m24s with 1153 MB from the OS, against 112.8 MB, 7m37s and
994 MB), same 200 pairs rule. The bench also runs the warm distances and routes over the same
graph with the landmark section ignored (`DistanceWarmNoLandmarks`, `RouteWarmNoLandmarks`), so
both sides share one process and one machine load; the box was shared with other runs, and the
route times moved by up to 70% between runs of the same code.

| Measure | Ceiling | Before (format 5, main) | After (landmarks) | Same run, no landmarks |
| --- | --- | --- | --- | --- |
| abstract distance warm | p99 ≤ 15 ms | p50 0.22 ms, p99 15.1 ms, max 33.3 ms | p50 0.10 ms, p99 3.65 ms, max 9.3 ms | p50 0.18 ms, p99 13.4 ms, max 30.3 ms |
| 40000-unit route warm | p50 ≤ 75 ms, p99 ≤ 750 ms | p50 61 ms, p99 436 ms | p50 62 ms, p99 431 ms | p50 73 ms, p99 564 ms |
| 40000-unit route cold | p50 ≤ 100 ms, p99 ≤ 800 ms | p50 94 ms, p99 481 ms | p50 86 ms, p99 449 ms | — |
| heap per route query, warm | ≤ 4 MB | p99 0.004 MB | p99 0.004 MB | — |

Distances are unchanged: 0 of the 200 differ from the octile search's. 9 of the 200 warm routes
differ, each a tie between two equal-cost node paths broken another way; as many fail with
landmarks as without. Routes gain little: their time is the cell search's, which the landmarks
do not touch.

The other lead, an admissible heuristic for the cell search that sees the clearance extra, was
measured first and not built. Over the 200 warm routes the leg searches inside cluster boxes
(7,077 of them, 13.8 million expansions for 667,000 path cells) find paths whose cost is on
average 100 above the octile distance of their ends, and only 17 of it is clearance extra; the
other 83 is the detour around walls and slopes. In 94% of the legs the goal has a cell with no
extra next to it. A heuristic that saw every clearance extra on the way could close at most a
sixth of the gap that makes A* flood, and a bound that sees it without reading the cells on the
way sees much less. What floods the search is the obstacles, which an admissible heuristic over
cells cannot see without per-cluster precomputed distances.

### Water

While a player's position is inside a water zone the server moves it as a swimmer, not a walker
(acis_golang `model/actor/move/creature.go`: `waterLocked`, and the swim branch of
`resolvePathLocked`, which checks `CanMove` and then `HasLayerAtOrBelow` at the target, never
pathfinds, and measures legs in 3D). Swimming also costs breath (`SwimStateChanged`, drowning
damage). A planner without a breath (`Planner.Swim` zero, the hierarchy always) does not model
any of it: **routes keep out of water** (#161). The swimming cell planner is "Swimming" below.

- **Data**: `datapack.LoadWaterZones` reads the `zones/` files with the shared `data/xml.LoadZones`
  and keeps those of `WaterZone.xml` (373 zones in the shipped datapack, every one a `Cuboid` of two
  nodes); `datapack.Load` fills `Datapack.WaterZones`. A missing `WaterZone.xml` or any other shape
  fails the load rather than leave water the planner cannot see. A zone contains a
  point when X, Y and Z all lie within its bounds, inclusive, as the server's cuboid form does.
- **Model**: `nav.Water` indexes the boxes by region tile. A cell is *wet* when any point of its
  square lies in a zone at the cell's floor height: a walker on that floor can stand anywhere in
  the cell. Water above the floor (a pool's band under a bridge deck, say) leaves the floor dry.
- **Planner**: no crossing (`cross`, so the cell search, the build and the cluster results alike)
  enters or leaves a wet cell; the open-corridor test fails a wet cell, and the exact step-chain
  check fails at any step point in water, so no segment passes water; `NearestWalkable` and
  `StandPoint` never answer a wet cell; an endpoint on a wet cell is `ErrWater`.
- **Hierarchy**: `BuildConfig.Water` keeps wet cells out of the abstract graph, the nav cache key
  carries `Water.Hash` (`NavKey.WaterHash`, nav cache format version 2), and `NewHierarchy`
  takes the same `Water` for its cluster results. A walker builds its `Water` from the datapack
  the way `bots navbuild` does.
- **Getting out**: a bot that ends up in water (a fall, a knockback, a fear) gets `ErrWater` from
  the planner; the walker steps it to the nearest dry cell (#157).

**Measured for #161** on the owner's 139 regions and the shipped datapack, with the cell planner.
The sample was every third farming spot, routed from the nearest STANDARD teleport destination
within 8000 units:

| Measure | Result |
| --- | --- |
| spot centres on a wet cell | 37 of the sample's 1555 (120 of all 4664, #275) |
| wet STANDARD teleport destinations | 0 of 429 |
| routes planned without water that pass water | 23 of 488 (4.7%) |
| of those, with water avoided | 9 detour (most under 1.15× the length), 4 have no dry cell within 300 of an endpoint, 4 no route, 6 exceed a 400000-cell budget |

The losses are spots reachable only through water, such as Schuttgart's region 23_11 and part
of region 21_24, where the sea cuboid's band (maxZ -3780) covers low ground. "Swimming" plans
them (#223).

### Swimming

The server's rules for a player in water (acis_golang `model/actor/move/creature.go`,
`network/movement.go`, `network/taskeffects.go`):

- A leg's move type is the zone flag at its origin: a player inside a water zone swims
  (`flagTypeLocked`, set by `SetSwimming` on zone enter and exit). A swimming leg is
  `CanMove(origin, target)` and then `HasLayerAtOrBelow(target)` (`resolvePathLocked`); it is
  never routed around anything, and a leg that fails ends at `ValidFlyLocation`, a desync for
  the walker.
- A swimmer moves straight in 3D toward the destination's height, measures its legs and steps in
  3D, is not capped at the surface (`waterLocked`: only a flier or a boat is), and no closed
  geodata line stops it under way (`catchUpLocked` blocks a ground move only). A walker that
  wades in mid-leg swims on; a swimmer that leaves the water mid-leg walks on by the ground
  rules (`stepLocked`).
- In water a player moves at its swim speed (`Character.MoveSpeed`): UserInfo's base swim speed
  times the same multiplier as the run speed, run or walk alike. Every shipped class has base 50,
  against 115 to 130 run.
- Breath is `breathTime`: 60 s times the race's `BreathMultiplier` (0.8 dwarf to 1.5 elf),
  changed by the Breath stat. The countdown starts when the player enters water and restarts when
  it leaves (`keepBreath`). Past it the player drowns once a second (`task/water.go`, `Drown`):
  `drownDamage` is max HP x the race's multiplier x 0.001724 (fighter) or 0.002698 (mage), so from
  full HP, regeneration ignored, a swimmer outlasts its breath by 250 to 725 s (#1276). With
  `AllowWater` off there is no countdown and no drowning, but the bot cannot tell; the deployed
  server has it on.
- The server sends a player `ChangeMoveType` only when it toggles run and walk, so the bot takes
  its swim state from its own position in the water zones, as the server's zone flag does.

The planner with a breath (`Planner.Swim`, the longest stretch of water a route may swim, in 3D
world units):

- **Search**: wet cells are graph nodes; a swimmer's leg must pass the same `CanMove`, so the
  floor graph is its graph too. A step into a wet cell costs `swimCost` (3) times as much, so a
  route swims only where the dry way round is over three times as long. A wet endpoint is
  allowed.
- **Pull**: from a waypoint in water the pull takes the farthest point the straight 3D line
  reaches without leaving water (`swimLeg`: `Water.exit`, then `CanMove` and
  `HasLayerAtOrBelow`), up to `navSegment`. Water zones are boxes, so a line between two points
  of one box stays in it. Wading in and climbing out go through the exact check.
- **Exact check**: a step-chain state in water is a swimmer (`swimStates`): nothing on its
  straight line to the segment's end is checked while it stays in water; where the line leaves
  water every band point a step past the exit becomes a state at the line's height, and the
  chain goes on by the ground rules. The open-corridor test still fails a wet cell.
- **Breath**: the in-water part of each segment (`Water.Span`, in 3D) adds up until a segment
  ends out of water; a stretch longer than `Swim` is `ErrBreath`. The walker sets `Swim` to the
  swim speed times one 24 s breath (`swimBreath`, half the dwarf's) for every walk but a follow;
  a follow's is budgeted on drowning (below). The search weighs water but
  cannot count breath, so `Route` then plans again keeping out of water.
- **Hierarchy**: unchanged. The abstract graph and the nav cache hold no wet cell, and
  `Hierarchy.Route` refines with `Swim` zero. A walk the hierarchy cannot route (no member under
  the bot, a destination outside its SCC or in water, `ErrWater`, `ErrUnreachable` or `ErrBudget`) with water
  within `walkSwimNear` (1000) of the box its two ends span tries the swimming cell planner,
  `walkBudget` cells. Only a follower swims to a destination in water: a bot left standing in
  water drowns once its breath runs out, so any other walk to a place in water stays
  unreachable, as before. A bot in water always swims out.
- **Follower across water** (#942): the hierarchy finds a dry route of any length first, so a
  follower whose leader stands across a river would take a far bridge (3.4x the straight line on
  the Gludio castle river, where the swim is 1.04x). When the hierarchy routes a follow, the
  walker weighs the swim too (`walker.swimAcross`): the follower swims when the swimming cell
  planner's route swims within the follower's swim budget (`Planner.Swim`; a swim past it falls back
  to a dry cell route, which is not taken) and the dry route is both at least `swimDetourRatio` (1.5) times and
  at least `swimDetourMin` (3000 units) longer than the swim; otherwise it walks dry. Lengths are
  horizontal (`routeLength`), as the issue's probe measured them; a swim's dives are not counted.
  A swim is never shorter than the straight line, so a dry route that does not pay against the
  straight line skips the swim search, and a search that kept the dry route is not repeated until
  the bot or its leader moves `swimReweigh` (1000) from where it ran (`walker.keptDry`): a moving
  leader's follower plans again every segment. Any other walk keeps its dry route. Each follow plan
  logs one DEBUG line `follow plan` with its kind (`dry`, `swim`, `unreachable` with the reason,
  or `unstuck`), its length, its ratio to the straight line and the dry and swim lengths it
  weighed (`Brain.logFollowPlan`). The hierarchy and the nav cache are unchanged.
  - **Swim budget** (#1276, `swimBudget`): a follower may swim as long as drowning leaves it, not
    24 s per stretch. The budget is `swimBreathMargin` (0.5) of the breath not yet spent in water
    (60 s x the race multiplier less the stay in water, `trackWet`), plus the time the HP above a
    reserve lasts under the server's drowning: `(HP/maxHP - swimHPReserve - mobs x
    swimMonsterReserve) / (multiplier x rate)`, with the reserve half of max HP and a tenth for each
    attackable monster in sight that stands in water (`swimMonsters`), the rate of a fighter or a
    mage (`mysticClasses`). HP already lost therefore shortens it, and so does a monster. A human
    fighter at full HP gets 320 s, an elf mage 168 s, a bot at half HP only its half breath, and a
    bot with no HP or max HP known yet (before its first StatusUpdate) the old 24 s. It is never under
    that 24 s: a bot in water with no budget left still swims ashore (the step checks of a swim leg
    need a limit above zero). The planner
    limits each wet stretch in units (swim speed x budget); the damage of a stretch persists past
    the breath's restart on a water exit, which the reserve covers, and the follower plans again
    every segment from its HP then. Every other walk, the straight-click check (`wetLine`) and the
    swim ashore keep one 24 s breath.
  `TestFollowerSwimsAcrossRiver` and `TestFollowerSwimReweighs` pin it on a river with a far
  bridge.
- **Out of the water** (#809): a bot in water whose walk the swimming cell planner cannot route
  within one breath swims to the nearest dry landing instead (`Brain.swimOut`:
  `RouteToNearest` with no breath limit, `swimOutBudget` cells, five times `walkBudget`), and
  plans on from there once it lands. Staying in water ends in drowning anyway, so a swim past one breath is still the way
  out: a drowning ends in the death and restart flow, and the long swim is logged once at INFO
  with its length and the breath. A walk lands in its destination's SCC; a bot picking a spot
  from the water (`Brain.ashore`) lands in an SCC that holds a spot within its travel, since the
  nearest landing may be a beach cut off from the rest of the island: on the owner's data the
  landing nearest hz509 of #809 (-79912,250104) holds none. `TestOwnerSwimAshore` (local only:
  `BOT_NAV_GEODATA`, `BOT_NAV_GEOENGINE`, `BOT_NAV_GEODATA_CACHE`, `BOT_NAV_CACHE`,
  `BOT_NAV_DATAPACK`) starts two bots of #809 where the home run left them.
  - **Budget** (#971): the open sea off Talking Island holds no landing within `walkBudget`
    (400,000) cells of hz950's point, and one within 2,000,000 (13 points, a 14,984-unit swim):
    `swimOutBudget` is 2,000,000. Such a search takes about two seconds of one core on the
    owner's box and allocates about 0.2-0.25 GB of scratch (pprof `alloc_space` on
    `TestOwnerWaterEscape`), which the planner does not keep past 32 MB: `swimOutGate` runs one
    search at a time in the process (the new brain's walker takes the same gate
    through `botclient.SwimOutGate`, #1353), so bots in water at once (a swarm restarted in open sea)
    hold one search's scratch inside the swarm's `GOMEMLIMIT` of 1 GiB (docs/home.md), each
    waiting about two seconds per search ahead of it. The last search run with no avoided columns
    is kept with its standing point and what it looked for (`walker.out`, `swimFor`): the walk to
    the spot the pick swam out to takes the pick's route again when its landing suits the walk,
    and a search that found nothing is not run again from the same point for the same caller (the
    pick, or a walk to the same destination); another caller's search still runs.
  - **No landing in reach** (#971): a pick from water with no landing in reach claims nothing
    and names the case (`no spot: in water, no landing in reach`, `spotState.adrift`). With no
    spot there is no walk, so the spot rule gets the bot out itself (`Brain.leaveWater`): it reads
    a Scroll of Escape when it carries one and nothing attacks it, once until its next teleport,
    then asks `/unstuck` under the walker's breaker and petition refusal, and holds while either
    runs. Each logs one INFO line naming the case. A bot whose swim speed is not in yet is not
    adrift: its pick looks again.
  - **Held above the water** (#972): the server swims a player only while the zone holds the
    height it holds it at. hz687 stood at -3751 over the river NE of Talking Island Village,
    between the sea floor at -3904 and a deck at -3568, above the zone's top (-3779). The server
    stepped it as on ground from there: each step's height is the layer nearest 16 above it, the
    deck, which `CanMove` refuses, so every move ended at its start (acis_golang#5637). The walker
    plans from the floor under the bot, so it swims out only while the zone also holds the
    server's height (`Self.Position`); a bot held above it on isolated ground asks `/unstuck`
    (Recovery, below). `TestOwnerWaterEscape` (local only, the same variables) starts hz687 and
    hz950 of #971 where the home run left them.
- **Clicks** (#884): the server walks an attack approach or a pick-up straight, unchecked, so the
  bot sends one only when that line ends dry and swims no longer than `Swim` on the way
  (`walker.wetLine` in `lineOpen` and `pickUpOpen`, measured as `LongestSwim` measures a route).
  Otherwise it walks to a stand point, which keeps out of wet cells, or gives the target up: a
  monster in the sea is blacklisted, an item in it is left. A pick-up within `pickupStand` sends no
  walk and is not checked. The swim-out above stays the only swim past a breath.
- **Spots**: no farmer stays in water: it cannot stand there, and it drowns once its breath and
  then its HP run out. A spot whose centre snaps to a wet cell (`Planner.WetAt`) is farmed from its
  dry ground or not at all (#275, #1276). With the navigation loaded, the spot registry keeps such a
  spot at start only as a shore spot (`Nav.DrySpots`, `measureShore`). Two conditions hold for one:
  - a dry walkable cell of its territory lies within `spotSnap` (400) of the centre, the cell the
    claim snaps to (`Brain.snapSpot`, in the bot's SCC);
  - at least the dry share of its territory, sampled on a 64-unit grid
    (`Planner.GroundShare`), is dry walkable ground.

  Both count only ground on the territory's height band (`MinZ` to `MaxZ`): the server takes a
  spawn's Z from the geodata height nearest the middle of the band and draws again when it lies
  outside it (`shared/model/spawn` `randomLocation`), so ground off the band holds no monster
  (#1306, the ten spots below). The share is
    `botclient.DefaultSpotDryShare`, 0.36, or what `-spot-dry-share` says (#1306; it was half
    until then).

  The bot walks to the dry cell and farms there like any spot. Monsters in water are fought only
  when they come ashore or, for a ranged bot, from the shore (Clicks, above). Monsters swim and
  never drown, and an archer shoots from the water, so a spot whose territory is mostly water
  would leave a melee bot fleeing; the owner accepted that for the 0.36 spots (#1306) and the
  next home run measures the shore bots' deaths and exp before more are opened. The registry
  drops every other wet-centred spot and logs `wet_dropped`, `shore_kept` and the `dry_share` it
  judged by on the `farming spots` line. Without the navigation it keeps them all. No bot fights in water:
  that would cost drowning and the monster's damage at once, and needs a surfacing rule and wet
  exceptions to clicks, blacklisting and loot. Neither the hierarchy nor the nav cache changes.

  **Measured for #1276** with `TestOwnerWetSpots` (`internal/nav/spot_water_owner_test.go`, local
  only, the variables of `TestOwnerSwimSample`) on the owner's data. 120 of 6380 spot centres are
  wet: 113 in region 21_24 (the sea around Devil's Isle, levels 43 to 54), 6 in Innadril (22_25)
  and 1 in Aden (23_19). The centres lie under the top of their water zone by:

  | Depth | Spots |
  | --- | --- |
  | up to 100 | 3 |
  | 101 to 300 | 71 |
  | 301 to 800 | 31 |
  | more than 800 | 15 |

  - **Kept at half (2):** `innadrill05_18` and `innadrill05_20`. The centre is a wet speck in a
    dry territory (dry share 0.98 and 0.99).
  - **A dry cell near the centre, a mostly-sea territory (53):** all in 21_24. Dry share is 0.47
    for the four `t21_24_096xx`, 0.36 for the six `t21_24_094xx`, 0.19 for the seven
    `t21_24_088xx`, and 0.14 or less for the other 36. Half dropped all 53. **Owner decision
    (#1306, 2026-12-15):** the default share is 0.36, which keeps the 10 spots of the first two
    groups, so 12 are kept and 108 dropped, and the 43 under 0.36 stay out. Measured on the
    owner's data with `TestOwnerWetSpots` at aeba9f5: `shore spots kept 12`, 55 spots with a dry
    cell within 400 of the centre, the six `t21_24_094xx` at 0.3605 and the four `t21_24_096xx`
    at 0.4725. **Corrected after the home run of 091417a (#1306):** none of the ten was ever
    picked, in 29 h, and the cause is the measure: their dry cells lie at height 232 to 480
    (`094xx`) and -240 to 136 (`096xx`), mountain tops about 4000 over their spawn band (-4300 to
    -3700) and their sea floor (-4216), where no monster spawns, and in SCC 432294, from which a
    bot drops to the isle's landing (SCC 429016) but cannot climb. On the band the ten have no
    dry ground at all (0 dry of 204 and 96 wet points), so the registry drops them, and 2 of the
    120 are kept as shore spots, `innadrill05_18` and `innadrill05_20` (dry share 1.0 on the band,
    reached from the Innadril teleports). No wet-centred spot of 21_24 clears 0.36 on the band
    (the best, `t21_24_01001`, is 0.138). The start line `shore spot` shows each of the 55 spots
    with dry ground near its centre: kept or not, its in-band share, where its dry ground lies and
    the reason it is dropped (`TestOwnerShorePick`, local only).
  - **Dropped, no dry cell within 400 of the centre (65):** in 17 of them, none within 3000.
    The sea floor stays out whatever the share.
- **Walker**: `Planner.Swim` is the swim speed times `swimBreath`, 24 s: half the dwarf's 48 s,
  since the bot sees neither its Breath stat nor, with `AllowWater` off, a countdown. The bot's
  own dead reckoning swims the part of a move in water (`Water.Span`) at the swim speed in 3D,
  its height on the swim line rather than the floor, and the arrival model (below, "Walker") times
  the part in water at the swim speed, with one more update per change between land and water.

**Measured for #223** with `TestOwnerSwimSample` (`internal/nav/swim_owner_test.go`, local only:
`BOT_NAV_GEODATA`, `BOT_NAV_GEOENGINE`, `BOT_NAV_GEODATA_CACHE`, `BOT_NAV_DATAPACK`) on the owner's
139 regions and the shipped datapack: #161's sample rebuilt (every third farming spot, from the
nearest STANDARD teleport destination within 8000, cell planner, 400000 cells, breath 1200 = base
swim speed 50 × 24 s). The rebuilt sample plans 558 routes when water is ignored and 14 of them
pass water (the #161 count of 23 of 488 came from a sampling script that was never committed;
this one tests each segment's straight line against the zones):

| Of the 14 | Keeping out of water | Swimming |
| --- | --- | --- |
| route | 3 (one a 21,468 detour for a 7,522 way) | 8 |
| endpoint in water | 9 | 0 |
| longer swim than the breath | - | 5 |
| over the cell budget | 2 | 1 |

The swims take 11 to 79 segments and 25 to 244 ms. Schuttgart's `schttgart08_2311_05m1` (region
23_11), over budget dry, routes in 5,345 with a swim of about 600; region 21_24's spots that lie
on the sea floor near (41000..51000, 199000..207000) route where the swim is short, and the five
deepest (`t21_24_00302` to `t21_24_00802`, floors -4093 to -4580) need a longer swim than 24 s of
breath. `oren13_1920_052sm1` is over budget either way; water is not why. The walker takes the
planner's routes to the 9 spots whose centre is in water only to follow a leader there; the spot
registry drops those spots (#275; the shore spots of #1276 aside, "Spots" above).

**Seven Signs dungeon gatekeepers (#1064, #1318).** The hierarchy has no route to any of the 14
Dungeon Gatekeepers (31095 to 31102 of the necropolises, 31114 to 31119 of the catacombs) from the
standard destination above it; the swimming cell planner has one in three legs (below).
`TestOwnerSignsGateRoutes` and `TestOwnerSignsShaft`
(`internal/botclient/signs_gate_owner_test.go`, local only) probe it on the owner's caches
(nav.cache v9) against the follower's swim budget of #1276 (swim speed 50 times `swimBudget`:
8,427 units for an elf mage, 16,001 for a human fighter, 19,326 for a dwarf fighter, all at full
HP, against the 1,200 of one breath):

- The hierarchy has no route, doors open or as spawned. Before #1318 the cell planner's search
  spent its 4,000,000 cells (`ErrBudget`) with every one of those swims, so the outcome of #1064
  did not change with the breath.
- The issue's cause was wrong for the way down. Every ziggurat has a shaft (a 640 or 752 square
  water zone about 2,300 tall) under its surface destination, then a flooded tunnel (577 tall)
  to a dry pocket with the gatekeeper. The surface runs down a ramp whose last cells are under the
  shaft zone's top (31095: floors -3448 and -3472 under -3434), and the server's own `CanMove`
  lets a swimmer there go on down to the shaft's floor 2,200 units below (-5656): a real player
  gets down, so this is not a server or geodata gap, and no nav build link is needed. Each leg
  plans on its own: destination to ramp 446 units, ramp to shaft floor, shaft to tunnel, tunnel to
  the dry end, dry end to gatekeeper 1,244 units (`TestOwnerSignsShaft` logs them).
- The planner used to fail on cost: the step down into the shaft cost as a fall. `dropCost`
  weighed 1,000 per 96 units of the 2,200 (fall damage; the server skips its fall check for a
  swimmer, `CheckFall` with `!liveSwimming`), about 22,000 tenths of a cell, so the search flooded
  the world first (the leg from the ramp took 4.4 s). Since #1318 a swimming planner's step between
  two wet cells costs no drop (`Planner.fall`; the step's depth is a swim's length, counted by
  `LongestSwim`), and the same leg takes 0.0 s. Planned in three legs (destination to the shaft's
  floor, to the tunnel's middle, to the gatekeeper, each from where the one before ended and each
  within the walker's 400,000 cells), **all 14 gatekeepers route** on the owner's caches
  (`TestOwnerSignsGateRoutes`): longest swims 2,200 to 2,400 for the shaft, about 1,100 along the
  tunnel and 500 to 570 more to the dry end, 2,840 to 4,020 units for the whole way (80 s at
  swim speed 50), under the elf mage's budget of 8,427. Each leg takes at most 0.2 s after the caches load. A
  single search from the destination is not what the test asserts: the issue's scratch run ended
  `ErrBudget` for 13 of the 14, so the way needs the waypoints.
- A member still plans no trip over it: the gatekeeper is not in the destination's SCC, so
  `navDistance` is false and the trip search never takes the leg, nor any `ssq_*` spot near it
  (the test asserts both). The dungeon spots stay reachable from the inside landing of a
  gatekeeper only.

What a walk needs, still open (#1379): a walk of the gatekeeper leg may swim about 4,000 units,
which is one breath of 24 s only for 1,200 (`swimBudget` limits it by HP, as a follower's) and
takes a drowning check of its own and the three legs' waypoints; the trip search ranks the leg
by a swim-aware distance, as `navDistance` is the dry hierarchy's; and an e2e scenario walks a
member to the necropolis with no GM teleport.

### 3. `botclient`: door table and walker

**Door table (process-wide).**

- Writes are serialized by one mutex. Reads go to a per-door atomic state array, so the route
  search never takes the mutex.
- Each bot's brain reports a door only when the state it sees differs from what that bot saw last
  for the door (door id from `DoorInfo` and `DoorStatusUpdate`). The table then sets the state
  and toggles the door in the shared engine through the engine's writer path.
- **Best effort.** Sessions lag differently, so a slow bot can report an older state after a fast
  bot reported a newer one. There is no server order to recover, and the per-bot dedupe only makes
  this rarer. A door left in the wrong state shows up as a door replan, which never counts toward
  unreachable.
- A door no bot has seen keeps its `doors.xml` default.

**Walker (one per bot, owned by the brain goroutine).** It replaces `legToward`, `spotLeg`,
`followLeg`, `walkTo`, `unstick` and the detours. Each consumer asks
`goTo(dest, arrive, purpose)` and gets back an `Action` plus a status: walking, arrived, or
unreachable (with a reason).

- **Position**: the server is the authority (`MoveToLocation` origin, `ValidateLocation`,
  `StopMove`, `TeleportToLocation`). Between those, the bot simulates its own walk with the server's
  step chain at the nominal 100 ms steps. That replaces the linear Z interpolation in `world.go`.
  Arrival is inferred from the simulation, because the server sends nothing on arrival.
- **Arrival model** (#305): the end of the bot's own move is timed like the server's arrival
  timer (`creature.go` `travelTicksLocked`, `arrivalDelayLocked`), in whole 100 ms updates. The
  first 5 updates of a move from standstill advance at the walk speed on land, even running
  (`moveStartSpeed`; in water the start speed is the full speed). Each change between land and
  water along the line adds one update, where the server re-times the rest. The anchor (the
  receipt of the answer that started the move from standstill) and so the update count survive a
  resample, a `MoveToPawn` and a retarget; a resample re-times the distance left from now, as
  `retimeLocked` does, never earlier unless the speed changed. A move received within one tick
  plus the walker's answer latency (the maximum over its last 8 segments, at least one tick) of
  the modeled end counts as a fresh start. The distance timed is the larger of the server's
  origin and the bot's estimate to the destination. The fields sit behind the motion's one
  Self-only pointer, so `Object` stays compact. `Moving`, the walk wake, `segmentDone` and the
  watchdog all read this end (`docs/walking.md`, "One arrival model").
- **Step-chain check**: it holds whatever sequence of steps the server takes. It comes in two
  parts: a cheap test that covers almost every segment, and an exact check only where that test
  fails.
  - **Facts it rests on.**
    - Every step, the first included, is at most `Lmax` = run speed × `Emax` (`Emax` from N0); the
      100 ms run-out steps fall inside that. The server sets the move's `lastUpdate` when the
      request arrives (`model/actor/move/creature.go:890-891`) and times the first position update
      from it (`:1360-1362`, `playerPassed`), so the first step spans at most the time to the next
      tick of the global ticker (#307; this section took it as any length before).
    - Each step re-aims from its rounded point toward the destination (`creature.go:1374-1376`),
      so step points stay within about one unit of the segment's line.
  - **Open-corridor test (cheap, sufficient).** Take every cell the segment's line crosses, plus
    each cell next to one of those that lies within 4 units (`corridorReach`) of the segment
    (#256; before, the whole one-cell margin). Every cell the chain can touch is in it: the rounded
    step points lie within 1.5 units of the line (`bandRadius`, below), and `CanMove`'s border walk
    between two of them strays from their own line by at most about 1.5 more (it picks each
    crossing from the line's Y at the cell's last column, truncated to an integer). The segment
    passes when, in all of those cells:
    1. the cell has geodata and a **walking layer** L, the floor the chain stands on there, carried
       from the segment's start floor (#307; #256 took a cell of several layers on its top only).
       A cell of one layer has that layer. A cell of several gets, as the segment's start cell,
       the layer nearest the start's Z (`CanMove`'s origin floor), and elsewhere the layer
       `CanMove` crosses onto from a neighbour N already on its own, `belowCell(C, L_N + 48)`: a
       neighbour the quadrant crosses from first, then any other 4-neighbour, then a diagonal one.
       A cell no neighbour reaches fails, and so does the end's cell when its walking layer is
       not the end's floor. The cells fill in line order, each line cell before the ring around
       it, so the layer spreads from the start's cell. The floor must be dry;
    2. the NSWE flags allow crossing in both directions of the segment's quadrant. No step turns
       back on either axis: a step adds (destination − rounded origin) × a fraction below 1 to a
       float position that rounds half up to the origin, so it never passes the destination's
       integer coordinate (`stepLocked`; N2 found the reversal earlier assumed here does not
       occur, and `TestStepChainAgreesWithWalkSteps` checks it against `WalkSteps`);
    3. no two neighbouring corridor cells differ in walking layer by 48 or more: `belowCell(z + 48)`
       takes a layer strictly below `z + 48`, so a step up of exactly 48 is blocked (#256 fixed
       the earlier "more than 48"). And in each direction the quadrant crosses from N into C,
       `belowCell(C, L_N + 48) = L_C`: no other layer of C lies in `(L_C, L_N + 48)`. A cell two
       neighbours would put on two walking layers fails here;
    4. **layer rule**: for each corridor cell C of several layers and each corridor cell O within
       one step of it (Chebyshev distance `⌊(Lmax + 3)/16⌋ + 1` cells: a step of at most
       `Lmax + 2 × 1.5` between rounded points), `Height(C, L_O + 16) = L_C`, the nearest layer
       to `L_O + 16`, a tie going to the lower one (`block.Multilayer.Nearest`). O = C counts: a
       short update rounds back onto its own point and re-floors there. The rule is what keeps a
       step that crosses a low cell of a stair from landing on the layer under the deck, and
       what fails the ground under a deck less than 32 above it.

    Under those conditions every per-step `CanMove` between two points in the corridor holds,
    wherever the rounding lands: on a corridor of one-layer cells whatever the step lengths, and
    with cells of several layers for steps of at most `Lmax + 3`, the layer rule's bound. By
    induction along the chain, a state in cell O stands on L_O:
    - `CanMove` starts on `HeightNearest(O, L_O) = L_O`;
    - each border crossing goes from a corridor cell N on L_N into a corridor cell C in a direction
      of the quadrant, which N's NSWE allows (condition 2), and lands on
      `belowCell(C, L_N + 48) = L_C` (condition 3), so the walk stays on walking layers;
    - the step's target Z is `Height(T, L_O + 16) = L_T` (condition 4, trivially on one layer),
      and the final `goz == Height(target)` compares L_T with itself, so the next state stands
      on L_T.

    The test costs O(cells along the segment): no `CanMove` calls, a few microseconds.
    String-pull candidates take this test first; farther candidates add the exact check on the
    stretches that fail it (#307, "Longer segments" above). `TestNarrowCorridorAgreesWithExact`
    checks every segment the narrowed test passes and the old one failed against the exact check
    over its whole length and against random step sequences of the server's step chain, around the
    bridge, the stair and stacked floors 30, 40, 60 and 100 apart. `TestCorridorReachBothSigns`
    checks `corridorReach` against `CanMove`'s traced border walk at every sign of the world
    coordinates: the walk takes each crossing's row with `int()`, which truncates toward zero, so
    down for positive coordinates and up for negative ones (server `engine_query.go:46`).
  - **Exact check (short stretches only).** Where the corridor test fails (a doorway with partial
    NSWE, a bridge end, a stair with mixed layers), the stretch from the last corridor cell before
    the failure to the first after it is checked exactly:
    - It is a dynamic program over states keyed by rounded `(X, Y, Z)`.
    - It starts from every rounded point within one unit of the line and within `Lmax` before the
      stretch, on the walking layer the corridor gave its cell (#307; before, `Height` at the
      segment start's Z). A stretch at the segment's start starts from the start alone: the first
      step is bounded like the others. Every state it reaches past the stretch must stand on the
      corridor's walking layer there, where the corridor test takes over.
    - The server carries a float position inside each rounded point. So from each state, every
      rounded point within `Lmax + 1.5` ahead, within 1.5 units of the line, and between the state
      and the destination on each axis must pass `CanMove`, with Z from
      `Height(next, prevZ + 2*CellHeight)`. The float position stays within √2/2 of the line and
      rounding adds √2/2 more, so 1.5 bounds both (N2, `internal/nav/exact.go`).
    - The stretch passes when every reachable state does, up to the far side.
    - It runs on the segments the pull takes past the corridor test: within `exactCells` (8) cells
      of a waypoint, and farther ones while the route's budget lasts (#307, "Longer segments"
      above). A stretch is a few cells long, so it costs a few thousand short `CanMove` calls; N1
      benchmarks one call, and N3 sets the route thresholds from that measurement.
    - A segment whose exact check fails is split at the stretch, and the planner tries another
      way past it.
  - **What it does not cover**: a server tick that stalls past `Emax` (a GC pause, for example)
    inside a stretch that needed the exact check, or over a corridor cell of several layers, where
    a longer step can land on another layer. The ticker runs missed updates back to back
    (`commons/scheduler/ticker.go`), so a stall shows as one long step, and a move requested
    during one as a long first step: the same exposure. Corridors of one-layer cells stay immune
    to it. The exposure is per exact stretch and per cell of several layers walked, so it depends
    on the terrain crossed, not on segment length. `nav_blocked_total` measures what is left.
- **Sending**:
  - Every segment goes out from standstill, from the server-confirmed position, except a
    click-ahead at a checked corner (below).
  - A pawn walk (an approach to attack or cast) ends on the server's first 100 ms step in range,
    with no packet, up to a step short of the dead-reckoned end. The server stops the bot before it
    swings or casts and the packet carries its position then, so the world model adopts it
    exactly: every `Attack` position, and the position in the bot's own `MagicSkillUse` for a cast
    it asked for with a hit time of 500 ms or more (shorter casts may go out while walking:
    `stopForCast` stops only above a 50 ms template hit time, which cast speed can scale up).
  - **Wake on arrival** (#305). The walker sends the next segment one tick after the modeled end
    of the bot's own move. The walk wake brings the decision there instead of the next regular
    tick: `decisionAt` offers the end plus one tick while the walk is walking with a segment in
    flight or the last decision called `goTo`, and only while that time is later than the last
    walk wake. The wake is derived from the bot's motion, fires once per end and re-arms when the
    end moves later (a resample, a speed change, the next answer). It covers a normal answer, a
    reset mid-segment, a desync or door replan (at the end of the hold below: the last leg of the
    server's move plus one tick plus A) and a blocked stop (one tick later). The measured idle per waypoint is in "Walking efficiency".
  - **Click-ahead at checked corners** (#308; owner, 2026-11-25). A segment that is not the
    route's last sends the next one before its own move ends, so the server turns the walk at the
    corner instead of stopping there. A click while moving retargets the server's walk: a catch-up
    step along the old destination, then a fresh routed click from there, with the start-speed
    update count kept (see "Server behavior this rests on"). So the click's origin is wherever the
    server is when it takes the click, and every line from there must be one the walker checked
    (`walker_ahead.go`):
    - **When.** `aheadLead`, the answer latency A plus one position tick, before the modeled end of
      the segment in flight, once the server answered it. The modeled end errs late by the
      downlink, so the click reaches the server about a tick before the server's own arrival. The
      walk wake fires there first, then at the end plus a tick as before.
    - **The fan.** The server takes the click on the last stretch of the segment: the last
      speed × (`aheadLead` + 2 × `navEmax`) of the server's line from the segment's answer's origin
      to its end, the whole line when shorter, at the larger of run and walk speed. One `navEmax`
      covers the arrival model's error; the other a catch-up step the server refuses, which leaves
      the walk at its last update point (`catchUpLocked`). A click that comes after the arrival
      starts from the segment's end, which is in the fan.
    - **The check** (`nav.Planner.FanOpen`). Every line from a point within `FanBand` (2 units, the
      server's rounded step points stray 1.5 from the line) of that stretch to the next waypoint
      must hold. The planner checks the lines from the stretch's ends and from points at most half
      a cell apart between them, each from the layer nearest the stretch's height there:
      - `CanMove` to the waypoint at head height, as the server checks the click (the target's Z
        raised by the collision height);
      - the open-corridor test with the NSWE of the union of the quadrants of every line of the fan
        (the band's corners at both ends bound them), and the reach of the cells next to the line
        widened by √(4² + 2²), how far a line between two checked ones, from a point up to
        `FanBand` off the stretch, strays from the nearer one;
      - no avoided column (`Planner.Avoid`) on the line.

      The exact check vouches for one line only, not for the lines between two checked ones, so a
      fan needs the corridor test throughout. A segment whose fan fails is marked, and the next
      segment goes out from standstill as before.
    - **Not ahead**: into or out of water (the bot's move or the next segment), across a door cell
      (either segment: a door may toggle under the click), during the bot's own swing or cast,
      sitting, once the bot's own move has ended (the standstill send takes over), and after a
      segment whose own answer missed its fan.
    - **Origin.** `standing()` and the `!Moving` gate of `walkStep` belong to the standstill send:
      a click-ahead's origin is its fan, never a mid-move estimate snapped to a layer. The packet's
      origin field carries the dead-reckoned position; the server only bounds the click's 9900
      distance by it.
    - **Pacing**: the segment's one `MoveBackwardToLocation`, sent earlier through the frame pacer
      (`gateNone`); click-ahead adds no packet.
  - No move goes out while the bot's own swing or cast is in progress, because the server would
    defer it and answer `ActionFailed`.
- **Server answers to its own moves**:
  - A `MoveToLocation` for the bot whose origin equals its destination is a **blocked stop**. The
    step chain differed from the bot's check. So is a `StopMove` short of the stand point during an
    approach to talk. The walker counts `nav_blocked_total`, replans from the stop point, and
    avoids the refused part of the segment for this route: every plan of the walk keeps out of
    its geodata columns (`nav.Avoid`, per planner; the shared nav cache never sees it). The server
    stops before the step that failed (`creature.go:1384-1390`), so that step starts at the stop
    and spans at most `Lmax`. The refused part (#307, `Planner.BlockedEnd`) runs from the stop
    one step and a cell on, then to the end of the next stretch beyond that the corridor test
    fails, as far as the exact check walked it: a blocked stop means the bot's data differ from
    the server's (a stale door, a GM fence), so an open stretch can block too, but the next one
    the check only vouched for exactly is the likelier cause. A stop inside such a stretch refuses
    the whole rest of the segment, as before #307. The route's own start and goal columns stay
    allowed; a new destination clears the set. When the set cuts every way, the walk ends
    unreachable as blocked.
  - **Pinned** (#972): when a walk ends blocked and its last refused segment stopped at its start
    (the server never moved the bot), the walker counts it against that standing point
    (`walker.pinned`, which outlives the walk). The `walkPinnedWalks`-th (3) such walk in a row
    at the same point does not end unreachable: it plans again into `/unstuck` (Recovery). A
    segment the server walks, a blocked stop away from the segment's start, or the bot's teleport
    clears the count, so a walk that progresses still replans around its blocked stops as above.
  - A `MoveToLocation` answering the bot's click with another destination is a **desync**. The
    server routed or truncated, so the bot's geodata or door state differs from the server's. The
    walker counts `nav_desync_total`, logs the segment (from, to) with the server's origin and
    destination at warn level (`nav desync`), so a run names the leg its check got wrong. If the
    segment crosses a door cell, it counts `nav_door_replan_total` instead, which does not count
    toward unreachable.
  - **Hold after a desync** (#501). A routed answer is the route's first waypoint: the server
    queues the rest and sends each next leg as a new `MoveToLocation` at the end of the one before,
    with no click (`resolvePathLocked`, `finishLocked`, `segmentAdvanced`). That leg reaches the
    bot about when the bot models the last one's end, so a segment sent then would take the next
    leg for its answer and click over the server's route. After every desync, door replans
    included (a routed answer cannot be told from a truncated one on the wire), the walker holds:
    it sends nothing until no leg of the bot's own move arrived for one position tick plus the
    answer lag A after the modeled end of the last one received, or a `StopMove`, a blocked
    correction or a teleport confirms the standstill. The world model follows each leg as it
    arrives, and a leg with no click in flight is no answer, so it counts nothing. The walk wake
    moves with the hold. When the hold ends, a bot within the walk's arrival radius of its
    destination has arrived; otherwise the walker plans from where it stands. The hold applies
    only after a desync, and after a move of the bot's the walker did not click (below): the normal
    path keeps its one-tick wait.
  - **Hold after a move the walker did not click** (#502). Another rule's click that goes somewhere
    is resolved as a segment's is (`resolvePathLocked`), so it can be routed too, and the next leg
    of its route then reaches the bot about when the walker models its end, exactly as after a
    desync. Any `MoveToLocation` of the bot's that
    answers no click of the walker's and goes somewhere (the `default` case of `observeWalk`) sets
    the same hold; a blocked correction ends it. It costs the walk at most A after such a move.
  - **Long lines the server closed** (#502). In the home run of 2026-11-25, 11 of 14 `nav desync`
    lines named a segment the bot's geodata opens from the server's origin, at every collision
    height from 0 to 48 and across no door. `TestLiveLongLines` replays each one on the live server
    from a standstill, twice: the GM stands at the server's origin and clicks the segment's target
    as the walker did, and the server walks straight to the click every time, which is the bot's
    `CanMove` verdict too (the run's log is on #502). The line checks agree; what differed was the
    server's state when the click arrived. The answer the walker logged was a leg of a route the server was already
    walking, sent at the end of the leg before and taken for the click's answer, the race #501
    names:
    - hz893 then hz318 are one route through (-32168,-112056), (-30600,-112008) and
      (-28680,-111928): each click's "answer" is the route's next corner and the next click starts
      from it. hz387 then hz411 are another, through (-30312,-107512), (-30216,-107416) and
      (-28664,-105464). hz545 is a leg of the server's own route over the Orc village's north wall
      (#504): the GM's click there is a direct ground walk too.
    - hz275, hz27, hz668, hz336, hz20 and hz897 are single legs of a route started before the logged
      click. The home run's frames are not kept, so what started each route (a walker desync before
      #501's hold, or another rule's click) cannot be told; hz897's leg heads for the Orc town point
      plus the bot's collision height 23, a click of the bot's own toward it.
    - The walker in that run had no hold: #501 (PR #544) holds after a walker desync, and the hold
      above covers routes another rule's click started. No server gap: the live server's geodata,
      doors and fences close none of these lines.
  - **Late answer of a given-up segment** (#1274). The watchdog gives up a segment unanswered past
    `walkAnswerWait`, and the next segment goes out while the first answer may still be on its way:
    the bot's process can stall that long, and the wake that runs first after a stall may be the
    timer's, before the answer is read. The server takes the bot's clicks in the order it receives
    them (`network/movement.go` `startLiveMove`) and a `MoveToLocation` carries no click's number.
    So a move of the bot toward the end of a given-up segment, that is not also the end of the
    segment in flight, is the given-up segment's answer: it counts no desync and sets no hold, the
    segment in flight waits for its own answer, and `nav late answer` logs it at info level
    (`walker.lateAnswer`). Any other move forgets the given-up segments.
  - **Answers of earlier clicks before a segment's own** (#1309). The same order holds for every
    click the bot sent before the segment in flight, and the server sends a click's start frame
    first and its blocked correction after it (`move/controller.go` `blocked` runs from a timer
    step, never inside `MoveToLocation`), before it takes the next click (`startLiveMove` re-steers
    a walk under way and sends no stop or correction for it). So while a segment is unanswered:
    - A blocked correction farther than `walkSlop` from where the segment started is no answer of
      the segment: the segment's own first step closed at once is a start frame at its origin, and
      a block comes only after the start frame. `Brain.earlierStop` takes it. It is charged to the
      given-up segment whose start frame was read (`walker.stale`: a late answer, or an answered
      segment given up at its deadline), as a click-ahead's previous segment is (`staleStop`: at
      its end it is its arrival, short of it a blocked stop, `nav_blocked_total` and an avoided
      line on that segment's line). Otherwise, when a click of another rule went out before the
      segment (`walker.foreignAt`: an attack or talk approach blocked, a move), it charges
      nothing. The segment keeps waiting for its own answer either way.
    - A move toward elsewhere than the segment's end, after a click of another rule sent before
      it, is a leg of that click's route: no desync, no latency sample, `nav foreign answer` logs
      it at info level. A move click's legs are all `MoveToLocation`s. An attack or talk
      approach's start frame is a `MoveToPawn` (`controller.go` `MoveToPawn` sets the follow
      target on the start event, routed or not), which the walker never reads; the legs after it
      of a routed approach are `MoveToLocation`s (`segmentAdvanced` clears the follow target,
      `move/creature.go` `startNextWaypointLocked` starts the next leg). After a move click (`walker.foreignMove`; the server always answers it with a start
      frame) the segment keeps waiting, and the click keeps its place, so that every later leg of
      its route is read the same way until the segment's own answer. After an attack or talk
      click such a move cannot be told from the segment's own desync, so the harmless reading is
      taken: the segment is dropped and the walker holds, as after a desync, with no counter.
    - A late answer's segment the server routes is a limit: its first leg is read as its late
      answer, and its next leg, a move toward elsewhere sent before the server takes the segment in
      flight's click, cannot be told from that segment's own desync. It is read as the desync
      (`nav_desync_total`, a hold, then a replan; the pinned #1274 spec), which costs one replan.
      The walker's segments are straight lines the walker's check passed (`segmentOK`), so the
      server routes one only where its own check differs.
    - What cannot be told is read as before: a correction within `walkSlop` of where the segment
      started may be its own closed first step or an earlier click's block there, and is charged
      to the segment, which is then dropped; the segment's real answer, if it comes, is read as
      another rule's move (a hold, no counter). The same holds for a given-up segment whose own
      start frame was a closed first step (Origin equal to Dest). A click of another rule the
      server rejected (`ActionFailed`) sends no start frame: the first move after it, if it is
      the segment's desync, is read as that click's and counts none, and the segment then
      waits for an answer that does not come until the watchdog gives it up. A click older than
      `walkForeignWait` when the segment went out is taken as answered.
    - A correction after the segment's own answer is its own: the server cannot block an earlier
      click's walk once it took the next click.
  - **More desyncs in the home runs of 2026-12-14** (#1274) were not the server. The release the
    server moved to (v0.2.14 to v0.2.15) changed no movement, geodata or pathfinding file, and the
    excess followed the bot process's late wakeups (`wake_lag_us`), not the server or the bot's
    build:

    | run, window | desyncs per segment | wakes over 1 s late | mean route plan |
    | --- | --- | --- | --- |
    | aae2684, 12-13, whole (4 h) | 0.041 % | 21 | 24 ms |
    | 9b4abd0, 12-14, whole (4 h) | 0.163 % | 92,388 | 49 ms |
    | 09dcc86, 12-14 20:22 to 22:35 | 0.148 % | 44,587 | 44 ms |
    | 09dcc86, 22:35 to 04:31 | 0.043 % | 248 | 26 ms |

    In the `nav desync` lines most of the excess, about 70 %, is answers whose origin is the
    segment's start: about 177 an hour from 09dcc86's start to 22:05 and 18 an hour after, and about
    237 an hour in 9b4abd0 after 08:35 against 21 before. Among them, an answer toward the end of an
    earlier desynced segment of the same bot, at most 60 s before, shows 7 times in 9b4abd0 after
    08:35 and 6 times in 09dcc86 before 22:05, and never in aae2684 or in the two quiet windows:
    a click's answer read late. Some also answer a click of a few units with a move of hundreds.
    Answers with a far origin rose in the same hours (134 against 42 an hour, and 116 against 63)
    and were not examined. A line does not say which click its answer belongs to, so how many of
    them the rule above removes is not measured. What kept the bot's PC busy in those hours is not
    known: the same process and build were quiet after 22:35, which is consistent with the PC not
    scheduling the bot, not proof (#1287; the statement and its evidence are in `docs/home.md`,
    "Late wakeups"). The bot's own part, a timer wake running before the queued events were
    applied, is fixed: `Brain.Run` applies them first, so the answer of a walk segment already
    queued is read before the wake gives the segment up. `wake_stalls` in the metrics lists the
    minutes with a late wake for the next run.
  - **Answers around a click-ahead.** The connection keeps the server's order, so what the server
    sent about the previous segment before it took the click arrives before the click's answer,
    and that answer always moves (a direct click toward the next waypoint):
    - A blocked correction while the click is unanswered is the previous segment's. At that
      segment's end it is its arrival: a catch-up into a closed line keeps `routeBlocked` set
      through the retarget (`moveToLocationLocked` clears it only for a fresh move), and the walk
      then ends as blocked where it arrives (`arrivalHookLocked`). Short of the end it is a
      blocked stop of the previous segment, counted and avoided along that segment's line, never
      the click's; the click then starts from the stop point, off the fan.
    - A `StopMove` while the click is unanswered is likewise judged against the previous
      segment's end.
    - The click's answer has its origin checked against the fan. Off the fan the server walks a
      line the walker did not check: the walker stops following the route, keeps to the server's
      move and replans from where it ends. It sends no stop: that would be another packet and a
      fresh walk-speed start, and the server checked `CanMove` on the line itself (it routes
      otherwise, a desync), so what is left is a blocked stop, handled as any other. The segment
      starts at the server's origin from then on, so such a stop builds its avoided line from
      there.
    - A blocked correction at the end of an answered click-ahead (the sticky block again) is its
      arrival.
  - A segment starts where the server holds the bot. A talk click in reach answers with a
    `MoveToPawn` from the player's current location (`targeting.go` `thinkInteract`), and the bot
    stands exactly there, not on its own estimate of the approach's end: a cell off on a long
    segment, the bot's line and the server's cross other cells (#434).
  - After repeated blocked stops or desyncs on one route, the walker ends with status
    `unreachable: blocked` or `unreachable: desync` and shows it in the status snapshot, instead
    of looping.
  - `ActionFailed` is not a navigation signal: the server sends it for many other reasons,
    successful pick-up and talk included.
- **Progress watchdog**: from the arrival model the walker knows when each segment should arrive
  (injected clock). A segment unanswered after 2 s, or still on its way past its end plus half its
  run plus 2 s, counts as failed. This replaces "100 units closer per leg".
- **Recovery**: replan from where the server says the bot is.
  - A bot standing on one-way-out ground first drops, with one checked route, into an abstract
    SCC it reaches: one search outward in path-cost order (`Planner.RouteToNearest`, at most the
    walk's budget) lands on the first click target within 32 cells of the bot in such an SCC.
  - `/unstuck` is kept for a bot no route leaves: isolated ground, which reaches no abstract SCC
    (a closed pit, the restart area of acis_golang#5412), ground in water the bot cannot swim out
    of (no landing within `swimOutBudget`, or held above the zone, #972), a standing point
    where walks keep ending pinned (above), and a bot shut in by closed doors, whose walks to six
    places in a row end for one (`docs/walking.md`, "Shut in by closed doors", #1622). Each ask
    logs one INFO line `walk asks /unstuck` with
    the standing point, the reason and the pinned walk count.
    The server's recall is a five-minute cast; the walker holds every walk while it runs.
    A refused or cut-short recall is asked again `escapeRetry` (30 s) after the ask or the cast's
    end, at most three times in ten minutes; a recall that lands stops the asks for ten minutes
    from the landing (the landing may be isolated too); the server's petition refusal (system
    message 1043) stops the asks until a teleport (#286).
    The breaker (`escapeBreaker`, `escape.go`) is shared with rule "leader"'s `/unstuck` for a lost
    leader, so the two together send at most three in ten minutes, and a recall either asked
    blocks both. The petition refusal stays with the rule whose ask it answers: a refusal of the
    leader rule's ask in a boss zone does not stop the walker once the bot is out of it (#335).
  - Sidesteps and wall detours are deleted.
- **Pacing**:
  - one `MoveBackwardToLocation` per segment, through the frame pacer (`gateNone`);
  - a segment's next click waits for the server's answer plus the move's end and one tick (100
    ms), so at most 10 walker moves per second (16-unit segments) and about one per second
    typically, far below the server's 80 frames/s average;
  - `Action` (melee, cast, talk, pick-up) keeps its existing gates.

### 4. Consumers

| Consumer | Today | Redesigned |
| --- | --- | --- |
| Spot pick and walk (`spots.go`) | straight-line distance, hops, stall counter, one-hour avoid | candidates in the bot's SCC only, ranked by abstract distance; spot centre snapped inside its territory and SCC; `walker.goTo` |
| Trips (`travel.go`) | gatekeeper when nothing is in walking range | Dijkstra over {here, gatekeepers, their destinations, target} on abstract distances: walk edges cost distance over speed, teleport edges cost adena; only legs inside one SCC |
| Follow (`follow.go`) | slot point as drawn, legs, sidesteps, detours | slot snapped into the leader's SCC, one-way drops allowed toward the leader; route; re-plan on the same `Repath` and delay rules; out of sight, route to the last `PartyMemberPosition` |
| NPC visits and errands (`visit.go`, `town.go`, `shop.go`, `trainer.go`, `newbie.go`) | `Action` on the NPC, with no line check | walk to `StandPoint(npc, talkRange, line)`, then `Action`: the tracking walk's straight line is open |
| Melee and casting | `Action` or attack, with no line check | send the attack or cast only while the straight line to the target is open and within range, else walk to a stand point first; a moving monster is checked again at each decision, and a blocked stop moves the bot to a new stand point |
| Pick-up (`loot.go`) | `Action`; the server routes the walk | send it only when `CanMove(self, item at raw Z)` holds and the step chain reaches it, and, out of the server's pick-up range, the item's cell is in the bot's SCC (a straight walk down a ledge must not leave the bot on isolated ground, #278); else walk to `StandPoint(item, r, pickup)` in the bot's SCC first |
| Bows and spells at range | server chase | `StandPoint` with `CanSee` and the skill's or weapon's range |
| Flee (`rules.go`), idle drift, death return | straight point | a point in the bot's SCC (death return may take one-way drops), chosen away from the attacker or inside the drift radius, as checked segments; a drift point is in the open (no roof, floor or deck over it, `walker.open`) and, within the radius, one straight checked segment away; a bot standing under cover routes back out to an open point even inside the radius (#617) |

#### Spots behind siege gates (#1633, #1539)

The Wild Beast Reserve (clan hall 63), the Bandit Stronghold (35) and the Fortress of the Dead (64)
hold spawns inside gates that are closed as the server spawns them and open for the hall's siege
alone. A claim's route question still answers yes: the abstract graph's SCCs are labelled with every
door open, and with the gates closed `Route` finds a way in that no way out matches. At the Reserve
it is a long way round (some 27,000 units from the west) to the top of the wall beside the west gate
and a drop from about (55416,-93304,-1120) onto the floor at (55544,-93176,-1360). Read on the
owner's geodata with a walker-sized planner: 18 of 24 pairs of a start outside and a spot routed in
with the gates closed, 0 of 24 out; with them open, 20 of 24 both ways.

So the new brain does not farm such a spot (`brain/spots` `MarkGated`, at start, before any bot
walks). A spot is behind its gates when its centre lies in a siege zone (`zones/SiegeZone.xml`), no
cell search from it leaves the zone's bounds (by 256) with the doors as spawned, and one does with
the residence's gates (`<gates>` in `clanHalls.xml` and `castles.xml`) open. A search out of budget,
or one that leaves with neither, marks nothing: the Rainbow Springs' 8 spots are walled in with no
gate at all, in an SCC of their own that no walk from a town reaches. The check is read once, so a
castle's gated spot (none in the datapack) would stay shut during its own siege too. The planner must
be sized like a walker's (`Lmax`): with none, its pull fails at a diagonal gate opening and reads an
open gate as no route.

The Stronghold's and the Fortress's gated spots also spawn only during their hall's siege
(`spawnTime` `agit_*`): `Datapack.Spots` takes a maker with a spawn time for no spot since #1639.

The present brain reads no such mark, and neither does a GM's go order.

### 5. What is deleted

`unstick.go` (except the `/unstuck` for isolated ground); the detour and stall fields of `followState`;
`spotWaypoint`, `legToward`, `spotStalls`, `spotProgress`, `spotUnreachable`; `walkStuck` and the
errand back-off it drives; and the tests that pin those heuristics. Each consumer's PR deletes its
own heuristics, and nothing is kept alongside the new code. N6 (#158) and N7 (#159) moved the spot
rule and follow off `legToward`, `spotLeg`, `spotStalls` and `spotProgress`, which are gone.

## Owner decisions

Both were approved on 2026-11-21.

| # | Decision | Answer |
| --- | --- | --- |
| D13 | Who finds a bot's route | The bot, on the server's geodata (its own copy until it adopts the server's shared module, D62). Every move it sends is a segment it checked with the server's `CanMove` and step chain; the server's pathfinder is never relied on. Geodata is never loaded whole into memory: it is packed offline and mapped read-only, with regions read in place, as the game server does (section 1) |
| D13a | Walking without geodata | Not supported: `farmer`, `support`, `town` and `merchant` need a fresh geodata cache and nav cache, as `town` and `merchant` already need `-datapack`. Today's legs are not kept as a fallback |

## Testing

This repository is public and the server's datapack, geodata included, is private. So **no real
geodata is committed here, and CI never sees it.**

- **CI fixtures**: synthetic regions written in Go with `internal/geo/geotest` and packed with
  the bot's cache writer:
  - corridor, U-wall, a one-way ledge and a pit, a multilayer bridge, a closed and an open door,
    an enclosed pocket;
  - flat, complex and multilayer blocks.
- **`geo` memory** (CI):
  - opening a packed fixture cache grows the heap (`runtime.MemStats.HeapAlloc`) by less than a
    small fixed bound, far below the file's size, so nothing was copied;
  - a missing or stale cache is an error that names `bots geopack`, never a decode onto the heap
    (the shared module's `TestOpenCacheRefuses` holds that a refused open writes nothing).
- **`geo` codecs** (CI): each reader consumes exactly its input; the stored form round-trips.
- **Parity with the server** (local, against the owner's geodata). The checks below run before
  each PR that touches `internal/geo`, and the PR body reports the result as a "Geodata parity
  (local)" line, with the same rules as e2e scenarios:
  - N0 adds `bots geoquery -geodata <dir> -geoengine <geoengine.properties> -geodata-cache
    <cache> -out <file> [-seed 1] [-n 1000]`. It writes a curated query file in `geoprobe`'s dump
    format with the bot's answers (`internal/geo/geoquery`). The sites are sampled from the listed
    regions, `-n` of each kind:
    - walls: `canmove` both ways across a closed NSWE side and along it, and `los` across;
    - ledges: a neighbour at least 32 higher or lower; `canmove` and `validlocation` both ways, and
      the height on both sides;
    - multilayer cells: the heights described in "Settled by N0", plus `canmove` and
      `validlocation` from each layer;
    - random short pairs within 8 cells: `canmove`, `los` and `validlocation`.

    A query that reaches an unlisted region is dropped, because `geoprobe` loads every region file
    while the bot answers an unlisted region as open ground. The path category is not used. N0's
    run (seed 1, `-n 2000`) wrote 78,432 queries, and `geoprobe` reported `agreement=100.00%`.
  - `geoprobe -expected-dump <file> -config <geoengine.properties> -geodata
    <datapack>/data/geodata` runs from the server checkout without editing it, and must report
    full agreement. This is the server's own tool: it decodes every region onto its heap (several
    GB), on the owner's machine and only for this check, never in the bot's runtime.
    `geoprobe` runs on the default engine options whatever `-config` says
    (fatal10110/acis_golang#5747), while `geoquery` takes the file's: with a `MaxObstacleHeight`
    other than the default 32, `los` rows can disagree for that reason alone.
  - Doors and the step chain are not covered by `geoprobe`. A live e2e scenario covers both: it
    walks segments along walls, ledges and stairs, and compares every blocked stop with what
    `WalkSteps` predicts for the tick timings seen. A server issue asks `geoprobe` for a walk
    category, which would add an offline oracle (fatal10110/acis_golang#5435).
- **`nav`** (CI, synthetic regions):
  - every returned path passes both checks of the Goal, segment by segment;
  - the open-corridor test accepts open ground and the ground under a deck at least 60 above,
    and rejects corridors whose walking layer a crossing or a step leaves (the ground under a
    40 deck, a stair's mixed layers), partial NSWE or a climb over 48;
  - the exact check rejects a stretch that only some step sequences get through (a synthetic
    ledge edge, a step longer than `Lmax`), and agrees with `WalkSteps` run over random step
    sequences, and over a first step of every length up to `Lmax`
    (`TestFirstStepAgreesWithWalkSteps`);
  - entrances: a border with one-way terrain keeps separate nodes, and no run is merged across
    cells that are not mutually reachable;
  - cluster labels computed while a door is closed equal those computed with it open;
  - the cluster membership rule matches a whole-region SCC computed by brute force on every
    synthetic region, one-way-out ledges and isolated pockets included;
  - a closed door on the cheapest entrance-to-entrance path falls back to the door-free cost, not
    `unreachable: door`;
  - on door-free regions, `Route` succeeds exactly when `SameSCC` holds;
  - the pit is never entered by a default (`SameSCC`) route, and the ledge is taken down only by
    the one-way modes;
  - closed doors give `unreachable: door`;
  - budget exhaustion is reported;
  - a property test over random pairs checks the same invariants.
- **`nav` performance**: benchmarks with recorded thresholds, measured on the owner's geodata
  locally and reported in the N3 PR.
  - The route, distance and heap targets below were reset by the owner on 2026-11-23 (#256)
    from the #314 measurements, about 10% above them. They are now regression ceilings: a change
    that pushes a measure past its ceiling needs an owner decision. The first targets were
    abstract distance p99 ≤ 2 ms, a warm route p99 ≤ 10 ms, a cold route p99 ≤ 150 ms and
    ≤ 4 MB heap per route query, cold included. The leads deferred by the reset are in #315.
  - **Warm** (cluster LRU warm, pages resident):
    - `Locate` + `SameSCC` p99 ≤ 1 ms;
    - abstract distance p99 ≤ 15 ms;
    - a full 40000-unit route p50 ≤ 75 ms and p99 ≤ 750 ms, corridor tests and exact checks
      included.
  - **Cold** (first touch of the clusters and pages): `Locate` p99 ≤ 30 ms, and a full route
    p50 ≤ 100 ms and p99 ≤ 800 ms. A cold route happens at most once per destination per bot.
  - Heap per warm route query ≤ 4 MB. A cold route's heap has no target: its query scratch grows
    once on the first long search, bounded by the node budget and the free list's 32 MB per
    idle scratch (Cost bounds).
  - `navbuild` ≤ 15 minutes with half the cores, peak heap ≤ 1 GB. N3 reports the measured
    entrance and edge counts, then sets the nav cache's size bound from them.
- **Door table** (CI, `-race`): concurrent reports from many bots are serialized, every toggle
  reaches the engine, the per-bot dedupe drops repeats, and route-search reads never block on the
  table mutex. A misordered state is not tested as prevented (it is best effort, section 3); the
  walker test checks that it costs only a door replan.
- **`walker`** (events and an injected clock in, packets out):
  - segments in order, each from standstill;
  - a same-point `MoveToLocation` replans as blocked, and so does a `StopMove` short of a talk
    stand point;
  - another destination counts a desync, or a door replan on a door segment;
  - no move during the bot's own swing or cast;
  - the watchdog;
  - a bot on one-way-out ground drops into the nearest SCC, and only one on isolated ground (or
    pinned, #972) uses `/unstuck`.
- **Consumers**: today's rule tests rewritten against a nav built from the synthetic regions, so
  they no longer pin heuristics.
- **e2e** against the live server (`docs/e2e-live.md`), with the owner's geodata:
  - scenarios: a long walk across a region, the dark elven trip (#144), following over ledges
    (#147, #148), the grocer visit (#122), melee and pick-up around obstacles;
  - each asserts `nav_desync_total` = 0 on door-free routes, and `nav_blocked_total` ≤ 1 per 100
    segments;
  - the step-chain scenario above;
  - a door scenario asserts door replans and no plain unreachable.
  - Delivered by N8 (#160): every scenario that runs a whole bot through `runWatched`
    (`internal/e2e`) asserts the two thresholds, with `nav_segments_total` (the walker's segments
    and talk clicks) as the base of the blocked rate, and checks every blocked stop it saw: one
    `WalkSteps` predicts from the stop for the step seen is explained, so is one after a step
    longer than `Emax` on a segment that fails the open-corridor test, any other fails. The long
    walk is `TestLiveSpotSpread` (the trip of #144), the ledges `TestLiveFollowLedge` and
    `TestLiveFollowAcrossBand`, the grocer `TestLiveTownErrands`; `TestLiveNavStepChain` walks
    along Gludin's walls, `TestLiveNavStair` (#243) up and down a stair flight in the Dark Elf
    village, every cell of it multilayer under the cavern roof, `TestLiveNavMeleeObstacle` walks round an
    obstacle before its first click on the monster and asserts the click's origin has a straight
    walk to it, `TestLiveNavPickUpObstacle` (#239) kills wolves at a measured site until the bot turns
    to a drop where the straight walk from where it stands fails, and asserts that the bot walks to a
    `StandPickUp` stand point before its pick-up and that the item reaches its inventory, and
    `TestLiveLongLines` (#502) clicks the 11 long-line desyncs of the 2026-11-25 home run from a
    standstill and asserts the server's answer is direct exactly where the bot's `CanMove` opens
    the line, and
    `TestLiveNavDoor` toggles the doors of a Gludin clan hall (the GM's `//open`
    and `//close`, only on doors a scenario claims). A follower that sees a door change replans
    before it clicks, so door replans by the server's answer are rare: the door scenario asserts
    that a walk shut in by the closed doors ends unreachable for the door, that every walk ending
    unreachable ends for the door, and that the bot walks through once the door opens.

### Walking efficiency

`TestLiveWalkEfficiency` (`internal/e2e/walk_efficiency_live_test.go`, #304) measures the walker on
two fixed multi-corner routes in and around Talking Island village. A fresh human fighter (run speed
126) per route is recalled to the route's start and follows the GM, who stands still at its end, so
each run is one walk to a fixed point. The follow hold comes before the first segment and is not
measured.

- **town**: from the armory round the village houses to the master (`tiArmory` to `tiMaster`).
- **field**: across the open ground north-east of the village (`tiSpots` to `openGround`).

Each route logs one `walk-efficiency` line. Its fields:

- **length**: the summed ground length of the server's answers to the segments.
- **straight**: the ground distance from the first answer's origin to the last answer's end.
- **elapsed**: from the first segment's answer to the last segment's end at run speed.
- **route run / straight run**: length and straight distance at run speed.
- **efficiency**: length / (elapsed × run speed). **bot** is the bot's own
  `nav_walk_efficiency_permille`, timed from its first send to its arrival decision.
- **idle**: `nav_walk_idle_ms`, for each segment after the first, the time from the previous
  segment's modeled arrival to its send (mean and max; power-of-two buckets in the log line).

The scenario fails unless `nav_blocked_total` and `nav_desync_total` are both 0. Each walking lane
(#305, #306, #307, #308, #344) reruns it and appends its rows:

```sh
go test -count=1 -timeout 12m ./internal/e2e -run 'TestLiveWalkEfficiency' -v
```

| Route | Build | Date | Segments | Length | Straight | Elapsed | Route run | Straight run | Efficiency | Bot | Idle mean / max | Blocked | Desync |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| town | main 6199fe3 (before #305) | 2026-11-24 | 11 | 3295 | 3020 | 36.98 s | 26.15 s | 23.97 s | 0.707 | 0.691 | 1076 / 1706 ms | 0 | 0 |
| field | main 6199fe3 (before #305) | 2026-11-24 | 14 | 6503 | 5668 | 65.06 s | 51.61 s | 44.98 s | 0.793 | 0.788 | 1025 / 1857 ms | 0 | 0 |
| town | wf/walker-wake a3d8512 (after #305) | 2026-11-24 | 10 | 3235 | 3021 | 28.41 s | 25.67 s | 23.98 s | 0.904 | 0.894 | 100 / 101 ms | 0 | 0 |
| field | wf/walker-wake a3d8512 (after #305) | 2026-11-24 | 14 | 6494 | 5674 | 55.64 s | 51.54 s | 45.03 s | 0.926 | 0.921 | 100 / 101 ms | 0 | 0 |
| town | wf/follow-keepwalk 151a503 (after #306) | 2026-11-24 | 15 | 3260 | 3021 | 29.94 s | 25.87 s | 23.98 s | 0.864 | 0.855 | 100 / 101 ms | 0 | 0 |
| field | wf/follow-keepwalk 151a503 (after #306) | 2026-11-24 | 25 | 6777 | 5673 | 61.46 s | 53.79 s | 45.02 s | 0.875 | 0.870 | 100 / 101 ms | 0 | 0 |
| town | wf/nav-long-segments 95d875c (after #307) | 2026-11-24 | 9 | 3206 | 3021 | 27.92 s | 25.44 s | 23.98 s | 0.911 | 0.899 | 100 / 100 ms | 0 | 0 |
| field | wf/nav-long-segments 95d875c (after #307) | 2026-11-24 | 16 | 6748 | 5690 | 58.59 s | 53.56 s | 45.16 s | 0.914 | 0.908 | 100 / 100 ms | 0 | 0 |
| town | main 49f10a4 (before #308) | 2026-11-25 | 8 | 3227 | 3021 | 27.82 s | 25.61 s | 23.98 s | 0.921 | 0.909 | 100 / 100 ms | 0 | 0 |
| field | main 49f10a4 (before #308) | 2026-11-25 | 16 | 6731 | 5669 | 58.25 s | 53.42 s | 44.99 s | 0.917 | 0.912 | 100 / 101 ms | 0 | 0 |
| town | wf/nav-click-ahead 457f696 (after #308) | 2026-11-25 | 9 | 3214 | 3021 | 27.92 s | 25.51 s | 23.98 s | 0.914 | 0.902 | 100 / 101 ms | 0 | 0 |
| field | wf/nav-click-ahead 457f696 (after #308) | 2026-11-25 | 17 | 6837 | 5691 | 57.53 s | 54.26 s | 45.16 s | 0.943 | 0.932 | 56 / 101 ms | 0 | 0 |
| town | wf/nav-click-ahead 50ca07f (after #308) | 2026-11-25 | 10 | 3274 | 3033 | 28.65 s | 25.99 s | 24.07 s | 0.907 | 0.892 | 89 / 101 ms | 0 | 0 |
| field | wf/nav-click-ahead 50ca07f (after #308) | 2026-11-25 | 16 | 6784 | 5662 | 56.92 s | 53.84 s | 44.93 s | 0.946 | 0.935 | 60 / 101 ms | 0 | 0 |
| town | wf/nav-follow-long f6b61c1 (after #344) | 2026-11-25 | 6 | 3240 | 3046 | 26.92 s | 25.71 s | 24.18 s | 0.955 | 0.939 | 80 / 100 ms | 0 | 0 |
| field | wf/nav-follow-long f6b61c1 (after #344) | 2026-11-25 | 3 | 5696 | 5688 | 45.77 s | 45.21 s | 45.15 s | 0.988 | 0.980 | 100 / 100 ms | 0 | 0 |

On the baseline, the 10 town idles fell in the buckets up to 511 ms (1), 1023 ms (4) and 2047 ms
(5). The 13 field idles fell up to 255 ms (1), 511 ms (1), 1023 ms (4) and 2047 ms (7). A
segment waits about a second after its arrival, the brain tick of `docs/walking.md`.

After #305 every idle, 9 in town and 13 in the field, fell in the bucket up to 127 ms: the walk wake
sends each segment one position tick after the modeled end, so the idle is that tick by
construction. What the wake saves shows in the elapsed time: 8.6 s on the town route and 9.4 s on
the field route, efficiency 0.707 to 0.904 and 0.793 to 0.926, with no blocked stop or desync, so
no segment went out before the server's move had ended. The rest of the gap to run speed is the
start-speed updates and the answer latency of each segment (#306, #307, #308).

After #306 the scenario's follow walk takes segments of at most `movingSegment` (500): 15 instead
of 10 in town and 25 instead of 14 in the field. Every idle is still the one position tick (all in
the bucket up to 127 ms) and nothing was blocked or desynced, but each extra segment pays its
answer latency and the server's walk-speed start, and the shorter pull bends the field route 283
units longer: efficiency 0.904 to 0.864 in town and 0.926 to 0.875 in the field. That is the cost
of the cap toward a leader that stands still; the scenario's GM never moves. Owner, 2026-11-25:
a follow toward a leader that stands still takes the long segments of #307, without the cap (#344).

After #307 the pull reaches past the corridor test with exact-checked candidates, within the same
500 cap: 9 segments instead of 15 in town and 16 instead of 25 in the field, efficiency 0.864 to
0.911 and 0.875 to 0.914, the elapsed time 2.0 s and 2.9 s shorter. Every idle is still the one
position tick, and nothing was blocked or desynced. Fewer segments mean fewer answer latencies
and walk-speed starts, which is most of what the elapsed time saved.

After #308 the field route clicked 7 of its 16 later segments ahead in the first run (457f696)
and 6 of 15 in the second (50ca07f): those idled 0 ms (the bucket up to 0), the others one tick.
Its efficiency went from 0.917 to 0.943 and 0.946 (the bot's own from 0.912 to 0.932 and 0.935),
0.7 s and 1.3 s faster on a route 53-106 units longer, with nothing blocked or desynced. The town
route clicked none of its 8 later corners in the first run and 1 of 9 in the second: most of its
corners are where the string pull wraps a house or a fence, and a line from any point before such
a corner to the next waypoint cuts through the obstacle, so those fans fail and the segment goes
out from standstill as before (0.921 to 0.914 and 0.907, one or two segments more, within the
run-to-run spread of the route the pull takes). Only corners that wrap nothing qualify, mostly
where the 500 cap of a follow walk splits open ground, so the gain is under the 5-7% `walking.md`
estimated for every waypoint: about 3 points in the field, none in town.

After #344 the scenario's follow walk, toward a GM who never moves, takes the long segments of #307
without the 500 cap (`walkFollowStill`, `docs/walking.md`). The field route took 3 segments instead
of 15-17, on a route of 5696 units for a straight line of 5688: the long pull runs almost straight,
about 1100 units shorter than after #308. Its efficiency went from 0.943-0.946 to 0.988 (the bot's
own 0.980), 11 s faster. The town route took 6 segments instead of 8-10, efficiency 0.907-0.921
to 0.955 (the bot's own 0.939), about 1 s faster. Both are above the after-#305 rows (0.904 and
0.926) that #344 asked for. With fewer corners, click-ahead had less to do: town clicked 1 of its 5
later segments ahead (the bucket up to 0), the field none of its 2; every other idle was the one
position tick. Nothing was blocked or desynced. Toward a leader that moves the cap stays: the
`TestLiveFollowMovingLeader` row below kept its gaps at 306 / 380 ms, under the 1 s bound.

What #306 buys shows with a leader that moves. `TestLiveFollowMovingLeader` starts the bot 1900
from the field route's end, in sight of the GM, who paces 300 back and forth there while the bot
walks; the bot's follow delay is 1.5 s, so a re-path is pending for most of each leg. Its gaps are
the time from the modeled end of one of the bot's moves, as the server answered them, to the start
of the next:

```sh
go test -count=1 -timeout 12m ./internal/e2e -run 'TestLiveFollowMovingLeader' -v
```

| Build | Date | Legs | Segments | Gap mean / max | Idle mean / max | Blocked | Desync |
| --- | --- | --- | --- | --- | --- | --- | --- |
| main 673403d + the scenario (before #306) | 2026-11-24 | 11 | 18 | 1011 / 1841 ms | 739 / 1601 ms | 0 | 0 |
| wf/follow-keepwalk 151a503 (after #306) | 2026-11-24 | 6 | 13 | 311 / 401 ms | 100 / 101 ms | 0 | 0 |
| main 3f62617 (before #307) | 2026-11-24 | 7 | 17 | 326 / 399 ms | 100 / 101 ms | 0 | 0 |
| wf/nav-long-segments 0849cc1 (after #307) | 2026-11-24 | 12 | 14 | 349 / 381 ms | 100 / 101 ms | 0 | 0 |
| main 49f10a4 (before #308) | 2026-11-25 | 8 | 7 | 337 / 382 ms | 100 / 101 ms | 0 | 0 |
| wf/nav-click-ahead 457f696 (after #308) | 2026-11-25 | 7 | 7 | 321 / 382 ms | 100 / 101 ms | 0 | 0 |
| wf/nav-click-ahead 50ca07f (after #308) | 2026-11-25 | 18 | 15 | 358 / 383 ms | 100 / 101 ms | 0 | 0 |
| wf/nav-follow-long f6b61c1 (after #344) | 2026-11-25 | 12 | 12 | 306 / 380 ms | 91 / 101 ms | 0 | 0 |

Before #306 the bot stood through the follow delay after each segment that ended while a re-path
was pending; after it, the bot keeps walking to its old slot and turns to the new one when the
delay ends, so it arrives in about half the GM's legs. The gaps include the server's walk-speed
start of each move, which is why they exceed the bot's own idle.

#307's longer segments broke the scenario's start: it took the first waypoint of the bot's route
within 1900 of the end, and with segments as long as a click that waypoint was the end itself, so
the bot started at the goal and walked no leg. The start is now the point on the route where it
first comes within 1900, on the segment that crosses that distance. That start lies farther out
than the waypoint before #307 did, so the GM paces more legs; the rows are not comparable in legs.

After #308 the follower clicked none ahead in either run: every idle is still the one tick, and
the gaps are unchanged within the spread. The leader's slot moves on while a segment is in flight, and each move
past `walkSameDest` replans the walk, so the segment in flight rarely has a planned next waypoint.

## Delivery (milestone M7, "Own navigation", epic #151)

| PR | Scope | Closes or supersedes |
| --- | --- | --- |
| N0 (#152) | Settle the open server points by test: head-level Z on multilayer, the longest tick elapsed time `Emax` measured live, the echo of `pathDirect`. Write `bots geoquery`. File the server issue for a `geoprobe` walk category. Record the findings in this document | — |
| N1 (#153) | `internal/geo` copy with its dependencies (location, door template, geometry, properties, `doors.xml`): stored form, `ParseRegion` views, cache writer and reader, mmap on Unix and Windows, readers for `bots geopack`, queries, step chain `WalkSteps`, door overlay. Flags `-geodata`, `-geoengine` and `-geodata-cache`; `docs/home.md` steps (rsync with mtimes kept, `bots geopack`). Synthetic fixtures, memory test, local parity run, measured heap and RSS for the 139 regions | — |
| N2 (#154) | `internal/nav` on cells: directed edges, clearance cost, open-corridor test and exact stretch check, smoothing, snap, stand points (routes inside one cluster) | — |
| N3 (#155) | Hierarchy: entrances per crossing (merged only when mutually reachable), directed abstract graph, edges with a door set and a door-free cost, SCCs and condensation, the cluster-local Tarjan membership rule on static doors-open blocks (in X, one-way out, isolated), the byte-bounded LRU and per-walker pins, `bots navbuild` and its cache file, benchmarks and final thresholds | — |
| N4 (#156) | Door table (mutex writes, per-door atomic reads, per-bot dedupe), `DoorInfo` and `DoorStatusUpdate` decoders, toggles into the shared engine; door-aware route search with the doors-ignored second search | — |
| N5 (#157) | Walker: one-way-out drop and isolated-only `/unstuck`; step-chain position, `CanMove` plus the corridor test and exact check before sending, standstill sends, blocked (including the talk `StopMove`) and desync handling, watchdog, swing and cast hold. NPC visits, errands, melee, casting, pick-up and ranged approach on stand points. `unstick` sidesteps and `walkStuck` deleted | #122 class |
| N6 (#158) | Spots and trips on SCCs and abstract distance; hops, stalls and the hour-long avoid deleted | #144 |
| N7 (#159) | Follow on routes with one-way drops toward the leader; detour machinery deleted; flee, idle drift and death return | #147, #148 |
| N8 (#160) | e2e scenarios and metrics above; the PR rows of `docs/plan.md` updated for D13 | — |

N1 to N4 change no behavior. From N5 on, each PR moves one set of consumers over and deletes their
heuristics in the same PR. N5 needs N4, so no consumer uses routes that ignore doors.

Walking efficiency (the stop at every waypoint, short segments, the follower's hold, click-ahead at
checked corners) is planned in [`walking.md`](walking.md) and delivered by #304 to #308.

## Risks

- **The geodata copy drifts from the server's** (the server's geodata is updated and the local copy
  is not). The cache key rejects a changed local copy, and the desync counter catches a changed
  server copy at the first segment. `docs/home.md` keeps the geodata in the same rsync step as the
  datapack.
- **Tick jitter in the step chain.** Open corridors of one-layer cells are immune to it; one over
  cells of several layers, like the exact check, holds for steps up to `Lmax + 3`. The exact
  check covers every step length in `(0, Lmax]` on the stretches that need it; the clearance cost
  keeps routes off such stretches where it can; a blocked stop is a replan. What is left, ticks
  past `Emax` inside exact stretches or over cells of several layers, is measured by
  `nav_blocked_total` against its e2e threshold.
- **Stale or misordered door state** (a door no bot sees, changed by a script or timer, or events
  from lagging sessions): it shows up as door replans, never as plain unreachable.
- **Multilayer Z** (bridges, buildings): settled in N0 (the floor Z goes out; a layer less than
  twice the collision height under another is no click target), pinned by the parity queries.
- **Memory and CPU on the owner's machine**: one shared mapped engine and nav cache, both read in
  place; searches bounded by a budget and run synchronously, at most one full route per decision;
  offline builds. The thresholds above are acceptance criteria.
- **Windows mapping**: the server has no Windows mapping to copy. N1 tests the `MapViewOfFile`
  shim in the `windows` job of `.github/workflows/go.yml`.

## Gaps

- Fences and doors outside `doors.xml`: resolved in #162. Every door, siege and scripted doors
  included, is a `doors.xml` door, so N4 covers them all. Fences are GM-only and not modeled; a
  fence across a route shows up as blocked stops or desyncs ("Server behavior this rests on",
  "Dynamic objects outside `doors.xml`").
