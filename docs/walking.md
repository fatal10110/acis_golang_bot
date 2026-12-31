# Walking efficiency

Walking bots run a bit, stop, run again, stop again, and their walks take too long. This document
gives the cause, the fix, and how each fix is measured. It extends the walker of
`docs/navigation.md` (section 3, "Walker") and keeps its rule: every move a bot sends is a segment it
has checked against the server's own geodata code.

Tracked in milestone M7 (epic #151):

| Issue | Scope | Depends on |
| --- | --- | --- |
| #304 | Measurement: idle metric, live route timing | none (run first, as the baseline) |
| #305 | Walker sends the next segment when the move ends | none |
| #306 | Follower keeps walking through the follow delay; segment cap for moving destinations | #305 |
| #307 | Longer checked segments in `internal/nav` | #306 first or together |
| #308 | Click-ahead at checked corners (owner's sign-off 2026-11-25) | #304's numbers after #305-#307 |

The plan went through four rounds of independent review against the bot code and the server
reference. The last round left no blocker or major finding.

## Diagnosis

Server references are to the `acis_golang` checkout (`internal/gameserver/...`); bot references
are to this repository.

1. **Idle at every waypoint.**
   - The walker never clicks while the bot moves: every segment goes out from standstill (`walker.go`,
     `goTo`).
   - The next segment goes out only on a brain decision. Decisions run on the regular tick, 1 s plus
     0-0.5 s of jitter (`brain.go`, `defaultTick`, `defaultTickJitter`).
   - Nothing wakes the brain when a segment arrives. The server sends nothing on a normal arrival,
     and `MoveToLocation` and `StopMove` are not salient (`brain.go`, `salient`).
   - Result: about 0.6-1 s idle at every waypoint.
2. **Idle after a blocked stop or a desync.** Those answers are not salient either, so the replan also
   waits a full tick.
3. **Walk-speed restart.**
   - A player's move from standstill runs its first 5 position updates at the walk speed when running
     on land (`model/actor/move/creature.go`, `walkStartUpdates`, `updateSpeedLocked`;
     `model/actor/player/character_attack.go`, `moveStartSpeed`). In water or flying it starts at full
     speed.
   - Retargeting a move in flight keeps the update count (`moveToLocationLocked`).
   - Every stop therefore costs about 0.15 s more on restart.
4. **Short segments.** Measured on the owner's caches (`nav-water-main-v3.cache`, 100 sampled routes
   per length, collision height 23, Lmax = 126 × 0.2):

   | Route length | Segments per route | p25 | Median | p90 | Under 300 units |
   | --- | --- | --- | --- | --- | --- |
   | ~3000 units | 6.8 | 128 | 170 | 1729 | 73% |
   | ~10000 units | 20.4 | 128 | 151 | 2042 | 74% |

   - The p25 is exactly `exactCells` (8) × 16. When the corridor test fails, `pull` (`nav/route.go`)
     tries only candidates within 8 path cells, although `stepChainOK` (`nav/exact.go`) already
     exact-checks only the stretches that fail.
   - The corridor test fails often (62% of segments, `docs/navigation.md`, "nav performance"). It
     takes a full one-cell ring around every line cell, and it fails every multi-layer cell, even one
     whose other layer is far above or below.
5. **Follower hold.**
   - Each time the leader moves `Repath` (250) from the anchor, `ruleFollow` holds for `followDelay`
     (0.2-0.8 s) without calling `goTo` (`follow.go`).
   - A follower whose segment ends in that window stands until the hold ends, then resets the walk.
   - Other consumers whose destination moves more than `walkSameDest` also reset the route
     (`walkStep`). A reset lets the segment in flight run out and adds no hold of its own.

With today's segments, a 10000-unit walk has about 20 stops of about 1 s each, on top of the
running time.

## Why the bot does not just send the next segment early

The server does not queue moves. It keeps one destination per character, and a new
`MoveBackwardToLocation` replaces it at once (`moveToLocationLocked`):

1. a catch-up step moves the bot along the current segment to where it is now, P, short of the
   waypoint W1;
2. the server then aims from P straight at W2, cutting the corner at W1;
3. the click is a fresh one, so P to W2 goes through the server's route resolution
   (`resolvePathLocked`).

P to W2 is a line the bot never checked, and corners usually exist because something is in the way:
- if `CanMove(P, W2)` fails, the server's own pathfinder routes around (a desync);
- if a 100 ms step fails, the server stops the bot partway (a blocked stop);
- if neither route works, the server walks the bot to the first wall on the line.

The bot also cannot click exactly at W1: latency and the server's 100 ms update phase blur the
server's position by tens of units. A click sent too early cuts the corner; one sent too late
arrives after the stop. So the fix first removes the waiting at the stop and the stops themselves
(#305, #306, #307), and treats click-ahead as a separate design (#308).

## Walker: send the next segment when the move ends (#305)

### Walk wake

The walk wake is derived from Self's motion and consumed once per value. No wake time is stored.

- At each `decisionAt`, the walk's due time is `Self.move end + positionTick`.
- It is offered only when both hold:
  - the walk's status is walking, and either a walker segment is in flight (`seg.sentAt` set) or
    the last decision called `goTo`. A new walker field `asked` is set in `walkStep` and cleared at
    the start of each decision;
  - the due time is later than `w.wokeAt`, the time the last walk wake fired.
- `Brain.wake` sets `w.wokeAt = now` once now is at or after the due time.
  - It does so where it spends `follow.wake`, before the Appearing branch: a paced Appearing returns
    before any decision.
  - It does so whether or not the decision reaches `goTo` (a hold, a higher rule, a paced send).

Consequences:
- `decisionAt` never stays in the past. A fired due time is at or before `wokeAt` and is not offered
  again, so the loop cannot spin on `timer.Reset(0)`.
- When Self's move end moves later after firing, the new due time is after `wokeAt` and the wake
  re-arms. That happens on a resample (UserInfo, ValidateLocation) or a speed change the server
  re-times (`retimeLocked`).
- A decision that a higher rule holds mid-segment (a salient self `StatusUpdate`) keeps the
  segment's arrival wake. A walk that no rule drives any more stops waking once its last segment
  ends.
- It covers every case in which the walker waits for a move's end:
  - a normal segment answer;
  - a reset to a new destination, which keeps the segment in flight (`reset`, `segmentDone`);
  - a desync or door replan: the server walks its own route, leg by leg, and the walker holds until
    one tick plus A past the modeled end of the last leg received (`walker.held`, `holdEnd`; #501),
    so the wake's due time is the hold's end while the walk is held;
  - a move of the bot's the walker did not click, which may be a leg of a route the server walks for
    another rule's click: the same hold (#502);
  - a blocked stop: `Self.move` stops at now, so the replan runs one tick later.
- Replans stay capped by `walkMaxBlocked`, `walkMaxDesync` and `walkMaxDoor` per route.

### One arrival model

Before #305, `observeWalk` computed the eta with `legTime` from `e.Origin`, before `World.Apply`
built `Self.move` from `sample(now, e.Origin)`. Neither knew the start speed. The change (#305):

- **Self-only motion fields**, held behind a pointer like `swimLine` so the `Object` record stays
  compact (`TestObjectRecordCompact`):
  - the request anchor: receipt of the answer that started the move from standstill;
  - whether start speed applies: running on land; not in water or flying; in walk mode the start
    speed equals the move speed.
- **The move's end is computed like the server's arrival timer**: ceil(travelTicks) × 100 ms, with
  the first 5 updates at `WalkSpeed`/10 per tick (`travelTicksLocked`, `rescheduleLocked`). Each change
  of move type along a wet line (wading in or out) adds one tick, since the server re-times there.
- **The anchor and the update count survive resample, MoveToPawn and a retarget while moving.**
  - Resample re-times from now, with updates done = floor((now − anchor) / 100 ms), for the distance
    left at the current speeds, as `retimeLocked` does. Counting fewer updates leaves more
    start-speed ticks and a later end, which is conservative.
  - MoveToPawn copies the Self-only fields instead of building a fresh literal; today it also drops
    `swim`.
- **Fresh start.** The anchor resets when a move starts from standstill. The bot's judgement of
  standstill errs late: its end is rounded up and anchored at the answer's receipt.
  - So any new Self move received within positionTick + A of the modeled end counts as a fresh start
    (anchor reset, start-speed ticks again), since the server may already have stopped and restarted
    its count.
  - A is the walker's own answer latency, from `seg.sentAt` to the answer's receipt: the maximum
    over its last 8 segments (`walkLags`), floored at positionTick. The bot measures no other
    round trip.
  - Counting a fresh start where the server only retargeted makes the end later: conservative.
- **The distance timed** is the larger of |e.Origin → dest| and |sample estimate → dest|. `sample`
  keeps the estimate within `snapDrift` (200).
- **A self `ValidateLocation` is adopted as is** (`SelfState.correct`, #464). The server sends one
  only when the bot's reported position drifts more than its move speed from the server's, and
  never adopts the report (`network/movement.go` `validateLivePlayerPosition`). So the bot moves to
  it however close it is to the estimate, and the move in flight and the next segment continue
  from it. `UserInfo` and other objects' reports keep the `snapDrift` smoothing.
- **No eta is stored any more.**
  - `segmentDone` holds when the segment is answered and now ≥ end + positionTick: the same
    quantity the wake uses.
  - The watchdog deadline is end + run/2 + `walkSlack`.
  - `observeWalk` keeps its answer classification before Apply.
- **Safety.**
  - The server arrives no later than request receipt + ceil(ticks) × 100 ms, re-timed the same way
    on a speed change. The bot's anchor is the answer's receipt, which is later.
  - So end + positionTick is never early unless the server's actor queue lags more than 100 ms plus
    latency. The click is then a retarget from just short of the waypoint, on the checked segment's
    line. `nav_blocked_total` and `nav_desync_total` measure it.

### Pacing

- One `MoveBackwardToLocation` per segment, through the frame pacer (`gateNone`).
- A segment's next click waits for the server's answer plus the move's end + 100 ms. That is at most
  10 walker moves per second (16-unit segments) and about 1 per second typically, far below the
  server's 80 frames/s.
- Replans after blocked stops and desyncs are capped per route. Route-planning CPU per replan is
  unchanged.

### Tests

Table-driven, with an injected clock:
- an answered segment: the next decision comes at the move's end + 100 ms, not at the next tick;
- the end for running on land, walk mode, swimming and a wade;
- a mid-walk UserInfo speed change, and a ValidateLocation: the wake moves later and re-arms;
- a decision held by a higher rule spends the wake, and the loop sleeps until the regular tick;
  with a segment in flight, a salient self StatusUpdate keeps the arrival wake;
- a reset mid-segment still wakes at that segment's end;
- a desync: replan at the end of the server's move; a blocked stop: replan one tick later; the
  counters still end the walk unreachable;
- a zero `wokeAt` fires at most one extra decision;
- an attack or talk click received right at the modeled end counts as a fresh start;
- a paced Appearing does not spin;
- `TestObjectRecordCompact` still holds.

## Follower and moving destinations (#306)

- **Keep walking through the follow delay.** While a follow delay is pending and the bot is
  traveling, `ruleFollow` keeps calling `goTo` toward the old slot instead of returning a hold, so
  the next segment goes out.
  - When the delay ends, the new slot resets the walk. The walker's reset lets the segment in flight
    run out and replans from its end.
  - A bot standing at its slot keeps the human-like delay before it moves.
- **Segment cap for moving destinations.** A segment in flight cannot be cut short, so a walk whose
  destination keeps moving must not commit to a long one.
  - `nav.Planner` gets `MaxSegment` (zero = `navSegment`), read by `inReach`. It therefore applies to
    every pull: `Planner.Route`, `Hierarchy.Route`, `RouteOneWay`, the one-way drop and the swim
    planner.
  - The walker sets a constant `movingSegment` = 500 for `walkFollow`, `walkMelee` and `walkFlee`,
    and `navSegment` for fixed destinations (`walkPlace`, `walkTalk`, `walkPickup`, `walkRanged`,
    `walkIdle`).
  - The cap is a constant, not a persona knob: a persona's `Repath` must not shrink melee or flee
    walks.
- **A leader that stands still (#344).** Owner, 2026-11-25: a follow toward a leader that stands
  still takes the long segments of #307, without the cap; the cap stays toward a leader that moves.
  Melee and flee keep the constant cap either way.
  - `ruleFollow` walks `walkFollowStill` (`navSegment`) while the leader stands still, else
    `walkFollow` (`movingSegment`). `followState.still` decides at each decision: the leader stands
    still once it was neither seen moving (`Object.Moving`) nor found more than `walkSameDest` from
    where it was at the last decision for `followStill` (3 s) in sight, or `followReportStill`
    (13 s) out of sight, where the server reports its position every 12 s
    (`PartyMemberPosition`): a report that moved means the leader may still be moving until the
    next one. A leader never seen moving stands still from the first decision.
  - A leader that starts moving changes the walk's purpose, which resets the walk: the segment in
    flight runs out (it cannot be cut short) and the walk replans from its end with the cap. A
    leader that stands still again for `followStill` turns the walk back to long segments the same
    way (the present brain; the new one keeps the route, below).
- **Planning less for a follower (#1613, the new brain only).** A follower's plan was most of the
  walker's planning time: long hierarchy routes to a leader far off, planned again at every shift
  of the leader.
  - **A kept slot.** While the walk to the slot is under way, `Party.Follow` does not take a new
    one for a leader whose shift from where it was taken is at most a quarter of the member's
    straight distance to the slot and at most 1000 units, at most 128 up or down, for at most 45 s
    after the slot was taken (`followSlot.holdsSlot`). The bound shrinks as the member closes in,
    so near its slot it takes a new one past `Repath` as before; a leader that teleported farther
    than that, or went more than 128 up or down, is past it at once.
  - **A kept route.** A change between `Follow` and `FollowStill` alone plans nothing while a
    route is under way (`Walker.keepsRoute`): a route cut to `movingSegment` stays through the
    leader's stops and starts; one with long segments is planned again once the leader moves
    (#344).
  - `BenchmarkFollow` (`internal/brain/party`) plays four scripted leaders and reports the plans a
    bot-minute and how far the member stayed behind.
- **A leader on another floor (#1672, the new brain only).** The map distance to a leader says
  nothing of its floor: it can be right over the member. `Walker.OtherFloor(a, b)` is true when
  the two are more than `openClear` (64) apart in height **and** the geodata cell of one of them
  holds another layer toward the other's height, so that one's level runs under or over there (a
  leader that stepped off a deck stands on a one-layer cell). A slope or a hill has one layer in
  its cells and is one floor however high: followers plan no more there.
  - `Party.Follow` takes a new slot once the leader stands on another floor than the slot (a
    kept slot still waits, above): against the slot and not where the leader stood when it was
    taken, so a leader that walks down stairs in steps shorter than `Repath` is followed. It
    reads no floor from a leader on the move, whose height lies between those of its move's ends.
  - A member that ends up off its slot's floor, after a fight, goes back: that is judged against
    the slot from `Walker.Standing`, as the walker judges arrival, so a member that arrived is
    never off it.
  - A slot drawn off a deck's edge onto the ground under it is replaced by the leader's own
    point: stairs put both floors in one SCC, so `InSCC` alone keeps it.
  - For a follow walk (`Follow`, `FollowStill`) a destination on another floor is a new one,
    however near on the map, and the walk has not arrived while the bot is under or over it. A
    leader on a floor no way leads to ends the walk unreachable. Other purposes are judged on the
    map, as before.
  - Rule `pull` runs above `follow`: it holds while the slot is on another floor than the
    leader, or the member stands off its slot's floor, so that `follow` gets the turn.
  - The present brain compares on the map only and still has this gap.
- **A leader across water (#942, #1276).** A follower swims to a leader across water when its
  swim budget covers the swim (what drowning leaves it, `docs/navigation.md`, "Swimming") and the
  dry route is at least 1.5 times and 3000 units longer than it, else it walks dry; every other
  walk keeps its dry route. Each follow plan logs its route kind, length and ratio to the straight
  line at DEBUG. A follow that stays unreachable because of water (the swim refused with water near
  the way, the leader in water, or the bot in water with no landing in reach) logs one INFO line
  `follow unreachable by water` per episode, until a follow plan finds a route, and counts
  `nav_follow_water_total`.
- **A leader across the map (#1613, the new brain).** Its way is often past what one search
  routes, every `Repath` step of its is a new slot, and each search that fails costs the cell route
  and then the swim route, about 0.45 s of a core each. The hierarchy search runs at every plan, as
  ever: a goal a few hundred units from a failed one often has a route. The swim search is not run
  again (`walker.swimFailed`) after one that found no way toward a goal 20000 units away or more,
  while all of these hold:
  - the failed swim search is under a minute old (`walkRetry`), no door changed since, and the swim
    limit grew no more than `swimRegrow` allows;
  - the bot is within 500 (`movingSegment`) of where that search started;
  - the goal moved at most an eighth of the failed way from the failed goal (2500 units or more).

  Measured on the far budget failures of one night's log (125 ways, `nav-main-v10.cache`): with the
  goal moved up to an eighth of the way or the bot 480 units, 2500 swim searches found no route, so
  a repeat's plan is the one the full search gives. Near goals, plans with refused columns or a karma
  or siege area, drops from one-way-out ground and every walk that is not a follow search the swim
  as before.
- **Tests.**
  - The leader moves `Repath` while the bot is mid-route: during the delay, the bot is never idle
    past its segment's end + 100 ms.
  - Follow (toward a leader that moves), melee and flee routes have no segment longer than 500; a
    follow toward a leader that stands still has longer ones, and a leader that starts moving
    mid-walk caps the walk from the end of the segment in flight (#344).
  - `Hierarchy.Route` and `RouteOneWay` honor `MaxSegment`.
- **Measured.** `TestLiveFollowMovingLeader` (a leader pacing around the end of the walk) and the
  cost of the cap on `TestLiveWalkEfficiency` (a leader standing still), then its removal there
  (#344), are in `docs/navigation.md`, "Walking efficiency".

## Longer checked segments (#307)

1. **Corridor margin from the server's own cell walk.**
   - Replace the one-cell ring with every cell within R of the segment's line.
   - R covers the band of step points (`bandRadius`, 1.5). It also covers the cells engine `CanMove`
     visits between two step points: it picks the next row with `int(oy + m*(checkX-ox))`, which
     truncates toward zero (`geo/engine/engine_query.go`), about 1 unit, worse at negative
     coordinates.
   - R is derived from that code and pinned by a property test: random step chains (`WalkSteps`,
     random step lengths up to Lmax, both coordinate signs) whose `CanMove` cell walks stay inside the
     corridor.
2. **Multi-layer cells.** A corridor cell with several layers passes when the step chain can only
   land on one of them.
   - Each corridor cell C gets a walking layer L_C, propagated from the segment's start floor.
   - C passes only when both hold:
     - for every corridor cell O within one step (Lmax + 2 × `stepSlack`) that a step can start from
       before reaching C, `Height(C, L_O + 2*CellHeight) == L_C`. Height is the nearest layer, ties
       down (`geo/engine/engine.go`; `stepLocked`);
     - for every corridor neighbour N, `belowCell(C, L_N + 48) == L_C` (`engine_query.go`).
   - A cell reached with two different walking layers fails. The climb condition (at most 48) is
     evaluated between walking layers.
   - Every `CanMove` of the chain then starts at goz = heightNearest(oz) = L_O, crosses cells by
     belowCell(goz + 48), and ends on goz == Height(target), both L_C.
   - **First step.** This rests on the first step being bounded like the others.
     - The server sets `rs.lastUpdate` at the request (`moveToLocationLocked`) and measures the first
       update from it (the position update, `playerPassed`).
     - So the "first step may be any length" assumption is dropped from the exact check and from
       `docs/navigation.md` ("Facts it rests on").
     - The exact check's start states for a stretch away from the segment's start take Z from the
       corridor's walking layer of their cell, not `Height(bp, a.Z)`. A stretch beginning on a deck
       reached by stairs then starts on the deck.
     - A test checks that the step-chain check and `WalkSteps` agree on a first step of every length
       up to Lmax.
   - **Stall caveat.**
     - The server's ticker runs missed updates back to back (`commons/scheduler/ticker.go`), so a
       request during a stall gets one long first step: the same Emax caveat as every step.
     - An arrival timer that fires before any update snaps to the destination without a `CanMove`,
       so it cannot block.
     - Single-layer corridors stay immune to stalls. Corridors over multi-layer cells now rest on
       step length, and `docs/navigation.md` ("What it does not cover") must say so.
   - The proof goes into `docs/navigation.md`. Multi-layer fixtures (bridge deck over ground, stacked
     floors 40, 60 and 100 apart, stairs) go into `TestStepChainAgreesWithWalkSteps` and the corridor
     tests.
3. **Farther exact-checked candidates.**
   - When the farthest corridor-clear candidate is shorter than the segment cap, `pull` tries farther
     path points, farthest first.
   - A candidate must pass `CanMove`, have failing stretches (`corridorStretches`) totalling at most S
     cells, then pass `stepChainOK`.
   - Work is capped per route, counted in `CanMove` calls (the exact check's per-state band checks
     plus each candidate's `CanMove`) and in corridor cells filled. Once the budget is spent, `pull`
     falls back to today's `exactCells` rule for the rest of the route.
4. **Width of the avoided line after a blocked stop.**
   - With longer segments, `walkBlocked`'s Avoid line from the stop point to the segment's end
     over-constrains.
   - A blocked stop means the bot's data differ from the server's (a stale door, a GM fence), so an
     "open" stretch can block too. The server stops before the failing step.
   - Avoid always the line from the stop point to one step (Lmax) plus one cell beyond it, then to
     the end of the first non-corridor stretch after that within the segment.
   - When the stop lies inside an exact-checked stretch, avoid the whole rest of the segment, as
     today.
5. **Stall exposure** applies per exact-checked stretch and per multi-layer corridor cell walked. It
   depends on the terrain crossed, not on segment length; `nav_blocked_total` keeps measuring it.
6. **Targets**, on the owner caches (the segment-length measurement and `BenchmarkOwnerNav`):
   - median segment at least 600 units, and under 25% of segments shorter than 300;
   - route CPU p50/p99 and per-route heap no worse than #256's latest numbers (warm route p50 112 ms,
     p99 850 ms);
   - replans per minute counted for a follower run, since every follow re-path replans.

## Measurement (#304)

- **Metric** `nav_walk_idle_ms`: for each walker segment, the time from the previous segment's
  modeled move end to this segment's send, in milliseconds. Per arrived walk,
  `nav_walk_efficiency_permille` = route length / (elapsed × run speed), in per mille.
- **Live e2e scenario** on the server stack: one fixed multi-corner route in a town and one in open
  field. For each, record:
  - elapsed time against straight running time;
  - segment count;
  - the idle histogram;
  - `nav_blocked_total` and `nav_desync_total`, both of which must be 0.
- Run it on `main` before #305, after #305 and #306, and after #307. The scenario is
  `TestLiveWalkEfficiency`; its numbers are in `docs/navigation.md`, "Walking efficiency".

## Plan metrics (#497)

- **Metric** `nav_plans_total`: the walker's route plans by outcome, counted where every walk plans
  (`planWalk`), whatever rule asked for the walk (spots, trainers, shops, follow): `ok` (a route),
  `budget` (the search ran out of `walkBudget`), `door`, `blocked` (the refused segments cut every
  way), `no_route`, `isolated` (the /unstuck asks counted too, but for a bot shut in by closed
  doors, whose ask counts as `door`) and `no_nav` (the bot off the navigation). `nav_plan_us` is each plan's duration on the brain's clock, in microseconds.
  Both are on the panel's dashboard ("Route plans") and in `/debug/vars`.
- **Plan causes (#1613)**. `nav_plan_causes_total` splits the new brain's plans by why each was
  made, counted once a plan beside `nav_plans_total`, so in a run of new brains the two add up to
  the same number (the present brain counts no cause). The dashboard shows it in "Route plans".
  - `new_goal`: a destination more than `walkSameDest` from the last walk's, the first walk, and the
    first after the bot's teleport. A walk another rule's walk came between counts so too.
  - `new_slot`: the same for a follow purpose: a new follow slot (or a new chase point of the
    party's PvP), and a leader on another floor.
  - `after_click`: the same goal, after another rule's move, attack or talk click dropped the route.
  - `watchdog`: the same goal, after the watchdog dropped the route: an unanswered or overdue
    segment, or one that no longer passes the check before it is sent.
  - `refused_again`: the same goal after the walk to it ended unreachable, asked again `walkRetry`
    later or for another purpose.
  - `other`: every other plan: the route dropped for a server answer (blocked, desync, door,
    StopMove, a move the walker did not send, a click-ahead off its fan), a change of purpose, a
    route walked out short of the goal, the plan after `/unstuck`, a bot pushed off after it
    arrived.

  The first cause after a plan holds, except that a new or refused goal replaces it.
- **Static places (#1613)**. The gatekeeper trip's search (`trip.SearchPath`) locates the
  gatekeepers and their destinations through the place table (`Walker.LocatePlace`,
  `docs/navigation.md`, "Cache"): one kept answer a cell for the process, so their clusters are not
  computed again for every search once the LRU dropped them. A cell in no abstract SCC is not kept.
- **Metric** `nav_follow_water_total` (#1276): the episodes of a follow that stayed unreachable
  because of water, counted with the INFO line `follow unreachable by water`.
- **Spot rule back-off**: a walk to a spot that ends unreachable gives the spot up for `walkRetry`
  and the bot picks the next candidate; after `spotFailMax` (3) such walks in a row it looks for no
  spot for `spotRetry`, the run's spots avoided past it, so each window tries the next three
  candidates. A bot the cell planner cannot route from runs at most 3 spot plans a minute instead
  of one per candidate. An arrival ends the run, and so does a search with no candidate left.

## Shut in by closed doors (#1622)

A spot is ranked with every door open (`nav.Hierarchy.Distance`), so a bot behind closed doors
picks one spot after another, and each walk ends `unreachable: door`. The night run of build
e99e52e had bots do so for up to two hours, most of them inside the Wild Beast Reserve, whose
gates the server opens only for the hall's siege.
The new brain no longer picks those spots (`docs/navigation.md`, "Spots behind siege gates").

The walker, in both brains, keeps the places its walks to a place (`Place`: spots, errands, party
and siege walks) ended for a closed door toward. Once it holds `walkShutPlaces` (6) of them, each
`walkShutApart` (1000 units) or more from the others, the bot is shut in: the walk whose search
still finds no way but through a door asks `/unstuck`, under the walker's breaker
(`docs/navigation.md`, "Recovery"), and counts as `door` in `nav_plans_total`. With the breaker
open the walk ends `unreachable: door` as before.

- A walk to a place that finds a route, to anywhere, clears the places: a bot that can walk
  somewhere is not shut in. A door that has opened wins over the run. The bot's own teleport
  clears them too.
- One place behind a door never fires, however often it is asked: it is one place. So is a
  player who moves about a closed room.
- A walk that ends for anything else (`route budget`, `no route`) neither counts nor clears.
- Walks of other purposes neither count nor clear: a monster, a drop or a leader behind a door
  says nothing of the bot, and a fight inside the closed ground must not clear the run. A door
  ending of the server's own answers (`walkMaxDoor` door replans) does not count: a route
  existed by the bot's doors.
- A member of a party it does not lead, a bot whose clan holds a clan hall and one taking part
  in its clan's siege do not leave, and their run starts over. The bot knows no hall's ground
  (the siegable halls are where bots get shut in, so a test by zone would undo the rule), only
  the hall its clan holds, from the roster the server sends on entering the world and on joining.

## Places no walk leaves (#1678, new brain)

Seven supports gained nothing in the whole night run of build `ba0b716` (2026-12-28 21:00 to
12-29 07:31). Three kinds of place held them, each confirmed on the owner's geodata and nav cache:

| Bots | Where | Why they stayed |
| --- | --- | --- |
| hz215, hz288, hz542, hz553, hz734 | the dry floor at z -4600 just west of x 65536, where water zone `22_13_water2` ends and tile 21_13 has none; hz215 before that on a 53-cell ledge off it (69631, -129037) | an abstract SCC with no gatekeeper and no spot reachable |
| hz910 | a closed pocket of 1457 cells in the Heine town zone (x 113280..114192, y 216992..217440) | the same |
| hz242 | in water zone `23_24_water22` off Innadril (116887, 218480) | rule `rest` held it |

**Cut off ground.** `spots.CutOff` is true on dry ground from which the abstract graph reaches, one
way drops included, no gatekeeper and no spot within the pick's reach (`Hierarchy.Reachable`). A
reachable gatekeeper counts at any distance, a spot only within the pick's straight-line reach (the
larger of `MaxTravel` and `Wander`), and price and the model play no part, so ground with a
gatekeeper the bot cannot pay is not cut off. The bot takes the walker's recall
(`Walker.LeaveGround`, the same as `LeaveWater`): a carried Scroll of Escape (item 736, a 20 s cast)
when nothing attacks it, else `/unstuck` (`RequestUserCommand` 52, skill 2099, a 5 minute cast),
both to the nearest town; the server refuses `/unstuck` only in the Olympiad, observer mode, the
festival, jail and boss zones. A seated bot stands up first: the server refuses a seated caster
(`ErrSitting`). A scroll is not bought: no merchant is reachable from such ground.
`RequestRestartPoint` is refused to the living, and a bot never dies on purpose.

The spot rule asks it for a solo bot that holds no spot, before the town preparation gate (the
errands that gate waits for cannot walk either), and rule `follow` for a member whose walk to its
leader ended unreachable. It is taken on that first decision, with no grace period: the verdict is a
fact of the ground, which waiting does not change. A bot so stays there for the cast (20 s or
5 min). A recall that fails is bounded below ("A recall that goes nowhere").
The bot says `no spot: cut off, no gatekeeper or spot reachable from where it stands`, which also
marks it as having no way out for the organizer (`Status.NoWayOut`).

**Water.** Rule `rest` matches nothing in a water zone and stands a seated bot up
(`Walker.InWater`). hz242 sat down and held there: heals kept it alive and drowning kept it under
`StandHP`, so no row below (the swim ashore among them) ever ran.

### A recall that goes nowhere (#1684)

Where no restart point covers the place the server finishes the cast and sends nothing
(`network/recall.go`, `recallLivePlayer`; Java returns null there too). Six supports of the night
run of build `1d1635a` asked `/unstuck` about every 5.5 minutes all night from the basin, 613 asks
in all: the breaker's 3 asks in 10 minutes never open for a 5 minute cast. So the walker notes a
recall whose cast ran to its end (`MagicSkillUse` of skill 2013 or 2099, no `MagicSkillCanceled`)
with no teleport within `escapeRetry` (30 s) of it. **The limit: one such recall per map tile.**
From that tile it asks neither the scroll nor `/unstuck` again, from the rule or from a walk, until
the bot is teleported. A cast cut short, refused or never started says nothing about the place.

### The way off by water (#1684)

The basin is the whole floor of tile 21_13, 4.2 million geodata cells at z -4672..-4528 by the
server's `CanMove`: tile 21_13 has no restart point and no water zone below y -131072, so the floor
under the sea level is dry ground to the server. A straight walk east stops at x 65439 (a cliff up to
a strip one cell wide at x 65528, z -4300). South of y -142200 the floor itself runs into water zone
`22_13_water2` along x 65544, so there is a way out: walk south into that water, swim up onto the
strip, walk it north and then the tile's north edge west, and swim about 1330 units into
`21_14_water1` to the shore at (58664, -130216, -3776), where a gatekeeper is reachable.

Once a recall took it nowhere, a bot on cut off ground walks this (`walk/leave.go`, purpose
`Leave`). The route is the swimming planner's to the nearest dry ground with a gatekeeper in reach
(`Hooks.GateFrom`; `Walker.SwimOut`, under the swim out gate), over water and dry columns within 256
units of a water zone only (`leaveShore`): without that bound the search floods the basin and needs
more than 2 million cells, with it about 440,000. From dry ground no stretch of water may pass the
server's whole breath at the bot's swim speed (60 s times the race multiplier; the longest here is
1330 to 1375 units, a dwarf's 48 s at speed 34 is 1632): the bot never enters water counting on the
HP drowning takes. The walk keeps the turn of rules `spot` and `follow` until it lands, in the water
too, and every replan searches the same way. `TestOwnerLeaveBasin` walks the six positions of the
night through it: 25 segments, each passing `CanMove`, longest swim 1334. The search takes about
0.7 s (1.2 to 3 s the first time in a process), after the cut off verdict's own 2 s.

Ground this does not get a bot off: farther than 256 units from water, with no such way in one
breath, or only over a wide dry stretch with no way between two waters. There the bot holds after
its one recall and says `no spot: cut off, ...`.

### The way in (#1684)

With `Hooks.WayFrom` (`spots.WayFrom`: a gatekeeper or a spot reachable) a follower takes no leg
that ends on dry ground with no way: no one way drop onto it (`Walker.drop`, and `Walker.target`
toward a leader down there), no swim that ends on it from ground with a way or from the water
(`endsStranded`), and no swim out that lands on it (`landsFor`). A swim whose end has a way may
cross such ground, as the way off does. A bot already on it swims and walks as before, and takes no
one way drop to more of it.

The drop was the way in: from the strip over the basin (x 65528, ground that reaches the basin and
is reached from no abstract SCC) a follow plan drops into the nearest one it reaches, the basin.
`TestOwnerStripDrop` clicks from (65528, -133544) to (65432, -133544, -4600), the very point the
night of build `ba0b716` logged for hz215 9 s after it swam up onto that strip. hz563's own way in
(night of `1d1635a`) is not in its log.

Of the 23 geodata tiles in no restart point's map list, a sample of the top layer every 128 units
(SCCs of at least 20 samples) finds dry ground with no way on 19: mostly the whole of an open sea or
border tile no walk joins (16_10, 16_19, 16_20, 17_12, 17_18, 17_19, 18_12, 18_13, 19_11, 20_11,
24_25, 26_15, 26_16), 29,895 of 32,617 samples of 24_22, the basin's 21_13, and the few hundred of
18_17 and 20_25; none on 24_13, 26_11 and 26_12; 18_11, 19_25 and 24_24 had no dry sample. No bot
was logged standing on any of them but 21_13.

## Click-ahead at checked corners (#308)

Deferred until #304's numbers after #305-#307, then approved by the owner (2026-11-25): it replaced
the "No click-ahead" rule of `docs/navigation.md` (Walker, Sending). It saves only the walk-speed
restart, the answer latency and one position tick per waypoint: about 5-7% at a 600-unit median
segment. The design is in `docs/navigation.md`, Walker, "Click-ahead at checked corners" and
"Answers around a click-ahead"; the measured numbers in "Walking efficiency".

Server facts, checked:
- retargeting a move in flight keeps the start-speed update count;
- the catch-up step is speed × (time since the last update) (`catchUpLocked`), bounded like every
  step. The old "catch-up step of any length" wording in `docs/navigation.md` was corrected by
  #305 (part of #308).

Requirements any click-ahead design must meet:
- Send early only when every line from every possible P (the last stretch of the current segment,
  widened by the timing uncertainty) to the next waypoint passes:
  - `CanMove` with the head-height target;
  - the step-chain check, with NSWE over the union of the lines' quadrants.
- Check the origin in the server's answer (after catch-up) against the checked fan. A miss is an
  unchecked line: stop and replan.
- Tell a stale blocked correction or `StopMove` of the previous segment, arriving after the early
  click, from the new segment's answer. Today `observeWalk` would charge it to the new segment and
  build a wrong Avoid line.
- Handle a click that lands after the server already stopped blocked: it starts from the stop
  point, outside the fan.
- Handle the sticky block: a catch-up into a closed line makes `routeBlocked` sticky, and the arrival
  at the next waypoint is then reported as a blocked correction, which `walker.go` currently reads as
  an arrival.
- Rework `standing()` and the `!Moving` gate in `walkStep`. `standing()` snaps a mid-move estimate to
  a layer, and both assume a standstill origin.

How the design meets them, in order:
- `nav.Planner.FanOpen` checks the fan: lines from points at most half a cell apart along the last
  stretch, widened by the timing uncertainty (the click's lead plus twice `Emax`), each with
  `CanMove` at head height and the corridor test with the union of the quadrants and a reach widened
  to the lines between two checked ones.
- The answer's origin must lie within 2 units of the fan's stretch; a miss stops the route, and the
  walker replans once the server's move ends.
- While the click is unanswered, a blocked correction or `StopMove` is judged against the previous
  segment (the connection keeps the server's order): its blocked stop builds its Avoid line on its
  own line.
- A click after a blocked stop starts from the stop point: its answer misses the fan, see above.
- A blocked correction at the end of a segment, previous or clicked ahead, is its arrival.
- `standing()` and the `!Moving` gate stay the standstill send's; a click-ahead's origin is its fan.
