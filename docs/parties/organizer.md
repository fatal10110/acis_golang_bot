# The organizer

`internal/botparty`, new and pure, ships in P5a; P5b wires it in `internal/botregistry` (supervisor
wiring, `Sent` polling, the registry fields and pin rows, `TestSupervisorPartyTick`). Who is grouped
with whom: [composition](composition.md). The orders it sends: [orders](orders.md).

## Plan

A pure planner with no goroutine, no clock of its own and no wire dependency:

```go
// Plan returns the organizer's next state and the orders that move the parties toward the groups
// policy wants, given its current state and every candidate bot, at now. It never mutates s.
func Plan(s State, cands []Candidate, p Policy, now time.Time) (State, []Order)
```

- **Candidate** (one per registry bot with a live run): account, character name, role (preset,
  D21), class id, level, healer flag and `Status.Heals` ([composition](composition.md#healer)),
  town, the towns whose gatekeeper trip and way back its adena pays (`Status.PaidTowns`, #995),
  position, HP, live party (leader and member names), `Status.Stranded` and
  `Status.Carried` ([stranding](rooms.md#stranding)), slot (`Status.Party`),
  `Status.PartyLeft`, `NewRun`, `Sent` (below), the panel's standing order, `Status.Whispered`,
  run state (online in the world, or reconnecting), registry party mode. It holds only what the
  supervisor reads this pass; every timer lives in `State`.
- **State** (returned by one pass, handed to the next): `Parties []Party`; `Freed
  map[account]time.Time` (when a bot left a party; starts `Cooldown`); `PairBans
  map[[2]account]time.Time` (until when two bots may not share a party, `RePairAfter`).
- **Party**: id, leader, members, formed at, state (`forming`, `active`, `broken`) and why, pinned,
  and timers (zero while the condition fails, set the first pass it holds): `NoHealerSince` (no
  living healer member online); `NoSpotSince` (leader online in the world, `Spot` empty; farming
  beside sets `Spot`, and a gone leader is timed by `LeaderGoneSince`); `LeaderGoneSince` (below);
  `GoneSince map[account]time.Time` (member not online in the world); `BehindSince
  map[account]time.Time` (member online but out of party range, 1500, of the leader; offline
  snapshots keep stale positions, [server](server.md#the-bot-today)).
- **Order:** `lead <names>`, `join <leader> <members>` or `unparty` for one account.

**`LeaderGoneSince`** holds while the leader is not online in the world, or is online with `lead`
answered nil and leads no party or another (read only from an online snapshot). Before `lead` is
delivered only the first condition counts; after, members never accepting (10 `InviteRetry`
rounds by `LeaderGone`) break the party. "Leads no party" counts only while a bot member is online:
with every member gone the server dispersed the party (`party/party.go:337`), so each is timed by
its `GoneSince` and the leader's timer starts the first pass one is back unpartied. A party turns
`active` on the first pass whose online leader snapshot lists one of its bot members.

## Supervisor wiring

The supervisor goroutine owns the `State` (and `FormParty`, `DissolveParty` edit it there): no new
goroutine or shared table. `PartyTick` (30 s, injected clock) joins `Run`'s `select`
(`supervisor.go:252-274`) beside the cool-down `arm` (`supervisor.go:572-589`) and the flush
(`armFlush`, `supervisor.go:310-321`); orders go through `Bot.Command`, which never blocks
(`mailbox.go:136-152`).

## Swarm wiring

`bots swarm` has no registry and no supervisor: `botregistry.Organizer` runs the same pass over the
swarm's bots (#395). Its `Run` is one goroutine `runSwarm` starts before the bots and joins after
every bot returned (a signal, or the credential breaker); it owns the `State` and every bot's
`Sent`, polls the answers and hands the orders through `Bot.Command` exactly as the supervisor
does (the shared `partyLink`, `botregistry/organizer.go`), every `PartyTick` on the swarm's clock,
on `DefaultPolicy`. Every bot is a `NewRun` on the first pass only: a swarm bot keeps one `Bot`
(and its mailbox) for the whole process. With no registry there is no party mode and no pin, so
`Unpin` is ignored and no panel call exists. A swarm runs one preset (`-persona`), and grouping
needs a Damage bot and a `support` healer, so `-support N` makes the last N bots of a `farmer` swarm
play `support`; a swarm of one preset forms nothing. `-no-parties` runs no organizer; a swarm whose
preset the weights put at 0 (`town`, `crafter`, `hunter`, `hunter-market`, `hunter-party`, `hunter-supplies`, `hunter-town` by default) starts none.
With `-brain-new-share` strictly between 0 and 1 the organizer is given each bot's half
(`OrganizerConfig.NewBrain`, `cmd/bots/brain_halves.go`) and keeps the two halves out of each
other's parties ([composition](composition.md#halves-of-a-split-run)). The panel's supervisor
takes the same hook (`Config.NewBrain`), which answers in every run (`brainHooks`), as
`preset_brains` may put presets on different brains with no share. The registry saves no bot's
half: a restart draws it again from the preset's naming and the account.

## Which orders arrived

`Bot.Command` answers `ErrBusy` when the mailbox (4 deep, `mailbox.go:11`) is full, else returns a
channel answered once a session's brain carried the order out; between sessions it waits
(`mail.queued`). The supervisor keeps per account the last order handed to the current run and its
answer channel (`Sent`), and polls every open channel without waiting before each pass:

| `Sent` state | Meaning | What `Plan` does |
| --- | --- | --- |
| none, or `ErrBusy` at `Command` | never entered the mailbox | plans the order again |
| `ErrBadCommand` at `Command` | `Command.valid` refused it (a bug) | logs it, breaks that party, never resends |
| pending | in the mailbox or queued for the next session | reads nothing into the slot and sends that bot no further order (a break's `unparty` included) until the answer |
| answered with an error (`ErrStopped`, `ErrWhispered`) | not carried out | plans the order again, after `ErrWhispered` only once `Whispered` clears |
| answered nil | the brain set the slot | from now on an empty slot means the bot cleared it itself |

The brain sets or clears the slot, publishes at once (`publishStatus` with force), then answers;
answers are polled before snapshots are read. Every run gets a new `Bot` (`supervisor.go` `start`,
the `Live` hook; `cmd/bots/ui.go:218`): such a candidate is `NewRun` and its `Sent` is dropped (the
old mailbox answers `ErrStopped`). Against the record: a new or undelivered run lacking its slot is
ordered it again; a delivered run whose slot reads empty cleared it itself and is
[dropped](#breaks-and-drops); a delivered run whose slot differs gets its recorded slot (only the
organizer sets slots); a run in no record with a slot set gets `unparty`.

## Formation order

A bot must hold its `join` slot before its leader's invitation arrives, or the persona and the claim
table (one bot per non-GM leader, `partyclaim.go:61-73`) decide. So `join` goes first and `lead`
on a later pass, once every named member's `join` was answered nil. A membership change re-sends
every remaining member its `join`; a fill sends the new and longer `join`s before the longer
`lead`; a drop sends the shorter lists in any order.

## Eligible bots

Online in the world, a weight above 0 (`Policy.Weights`, #1008: the `-party-weights` flag and
the `party_weights` panel setting; by default every preset but `town`, `crafter`, `hunter`, `hunter-market`, `hunter-party`, `hunter-supplies` and `hunter-town` (the last three have a persona with no party,
#1124, so no weight groups them; `hunter-party` and `hunter-market` have the party and weigh 0 until a weight names them),
[composition](composition.md#grouping)) or stranded (`Status.Stranded` or `Status.Carried`: a
stranded bot is carried whatever it weighs, #1045), its preset in a farming phase (`Status.PartyCall`
empty), party mode not `off`, no
standing panel order (`stay`, `go`, `follow`, `assist`), `Status.Whispered` false (`Order` shows only the standing order,
`status.go:91,137`; a whispered one lives in the brain's `orders`, `command.go:183-193`), in no
party but a bot party the organizer formed, and with a town (a travel map).

## Breaks and drops

A member is **dropped** (that pass) when it cleared its slot, was gone past `LeaderGone` (5 min, the
plan's leader wait; back sooner, it is re-invited), fell behind (past `BehindFor`, 10 min; the pair
banned for `RePairAfter`, the leader ousting it) or was made ineligible on purpose (mode `off`,
weighted to 0 unless it is carried (`Status.Carried`, #1045: it stays until its party ends or its preset calls it back; a `town` bot's town spell begins once it is back in a town), called back by its preset (`PartyCall`), a standing or whispered order): out of
the record, cooled
down, `unparty` if it has a live run and no order pending (else once answered; meanwhile at most a
`PartyTick` in the [join hold](members.md#join-hold)), shorter `join`s and `lead` to the rest. One
fitting free candidate a pass fills a short party, a healer first for one with no healer member
([composition](composition.md#grouping), #1718). A party without a healer also takes, past that,
one of another town that pays the trip and that no party of its own town takes (step 4 there, #1720);
working parties are never merged or reshuffled.

The `party broken` line of a `no healer` or a `no bot member` break names the member the party
lacks (`Party.Missing`, #1718): `missing` (the account), `cause` (`left` or `timeout`, as it cleared
its own slot; `behind`; `gone`; `ineligible`; `in a player's party`; `left the pin`; and for a
healer still a member `dead` or `offline`, the latter one with no live run too), then what it was doing when the party dropped it, or at
the break for one still a member: `rule`, `errand`, `dead`, `distance` from its leader (-1
unknown) and `ago`, the time from then to the break. For `no healer` it is a healer member, else the
latest healer dropped.

An auto party is **broken** (an `unparty` to every member, the leader first) when:

- the leader is gone past `LeaderGone` (`LeaderGoneSince`), made ineligible on purpose (weighted
  to 0 or no Damage bot, `leader ineligible`), called back by its preset (`PartyCall`, `leader
  called back by its preset`, #1008) or cleared its slot itself;
- no living healer member has been online for 10 minutes (`NoHealerSince`);
- the online leader has had no spot, held or beside, for `NoSpotFor` (15 minutes, longer than a
  death, supply trip or errands; [spots](spots.md#gatekeeper-trip)); leader and members are then
  paired no more for `RePairAfter` (30 minutes, `PairBans`). The timer holds while the leader's
  carry trip stands (`Status.CarryTrip`, #1045: it leads a member that joined stranded and its
  gatekeeper trip to a spot of the band is planned or under way, the fare call included;
  `Party.CarryTripSince`, `holdNoSpot`): the time the trip stood does not count, and the party
  does not break on no spot meanwhile. A leader carrying with no trip and no safe far walk logs
  why at INFO (`party leader: carrying a stranded member, no carry trip`). A party re-formed with
  the same leader is a new record, its timers from zero;
- no bot member is left: `unparty` to the leader alone, never an empty `lead`
  (`mailbox.go:137-139`);
- the bot members' spread exceeds `MaxSpread` (5, `-party-max-spread`; a panel setting the
  supervisor's next pass reads, so a lowered one breaks the parties over it then);
- the server's party exp cutoff (`XPCutoff`, `-party-xp-cutoff`, a panel setting too) leaves a bot
  member out of a kill's share, `xp cutoff` (#1007, [composition](composition.md#size-band-location));
- the panel dissolves it or switches auto parties off ([panel](panel.md)).

A freed bot waits `Cooldown` (5 min from `Freed`) before it is grouped again. Auto parties live in
the supervisor's memory and form again after a panel restart.

A drop from a party that lives on writes no organizer line. The dropped member logs what it did while
out of range ([members](members.md#the-line-of-a-member-left-behind-1720-new-brain-only), #1720;
new brain).

## Pinned parties

Registry (`botregistry.Bot`): `PartyMode` (`""` auto, `"off"`), and for a pin `PartyGroup` (a name)
and `PartyLead`, written atomically like the other fields. A pin forms from its group whatever band
and composition say, and of the breaks above only `DissolveParty` and a bot leaving the pin (below)
apply: a pinned bot only gone
keeps its place and gets its slot again with a live run. While the pinned leader is offline its members get no `join`, first or
resent (one holding its slot stands in the join hold at most `JoinWait`, then plays its persona);
once it is online, `join`, then `lead`. Pin orders replace an earlier standing order, not a whispered one
(`ErrWhispered`, above).

A bot leaves the pin, not ordered back, when its delivered slot reads empty with `PartyLeft`
`left` (any [slot clear](orders.md#slot-clearing) after the pin), or the panel sets it `off`
or out of `farmer` and `support`. `Plan` drops it as an auto member, dissolving the pin (an
`unparty` to each, leader first) when it was the leader or no bot member is left; the supervisor
rewrites the pin rows from the returned records (clearing that bot's `PartyGroup` and `PartyLead`,
every bot's for a dissolved pin, `DissolveParty` included), so no pass or restart re-forms it.
`PartyLeft` `timeout` gets `join` again once the leader is online; an auto party treats both values alike.

## Tests

Planner (unit, table-driven: `State`, candidates, fixed `now` in; `State` and orders out):

- `TestOrganizerHalves`, `TestSupervisorHalves` (`organizer_brain_test.go`): a farmer and a healer of two halves get no order from the swarm's organizer or the panel's, of one half or with no hook they form; `TestBrainHalves` (`cmd/bots`): the hook is nil at a share of 0 or 1 and under `-brain`, and gives the bot's own draw otherwise.
- `TestPlanSkipsIneligible`: `merchant`, `crafter`, `town`, mode `off`, a standing order,
  `Whispered`, a reconnecting run, a player's party.
- `TestPlanBreaks`: each break gives `unparty`, leader first, at its timer (10, 15 or `LeaderGone`
  minutes; one minute short, nothing). `Spot` empty online starts `NoSpotSince`, a claim or beside
  clears it, offline starts none; the no-spot break bans the leader with each member. Spread 5
  holds, 6 breaks; a player far above does not count. A party of two whose member cleared its slot:
  `unparty` to the leader, never an empty `lead`. A gone member keeps its place, unordered, at
  `LeaderGone` minus one minute and clears it on return; at `LeaderGone` it is dropped (cool-down,
  shorter lists) and the next pass fills. A member set `off`, preset changed, given a standing
  order or `Whispered` is dropped that pass. A stale position starts no `BehindSince`; a stale
  leader snapshot naming its party starts `LeaderGoneSince` and breaks at `LeaderGone`. Party of
  two, member gone: the partyless leader starts none; the member back at `LeaderGone` minus one
  minute starts it, with no break before the re-invitation. A member dropped with `join` pending
  gets `unparty` the pass after it is answered nil. `forming` with `lead` undelivered starts no
  `LeaderGoneSince`; delivered and no party, it breaks at `LeaderGone`. A leader snapshot listing a
  bot member turns the party `active`.
- `TestPlanState`: a forming pass returns the party `forming`; a new condition sets its timer to
  `now`, a gone one clears it; a freed bot gets `Freed`, a fallen-behind pair `PairBans`; the input
  `State` is unchanged.
- `TestPlanFormationOrder`: the first pass orders each member `join` (leader and other bot members)
  and no `lead`; `lead` comes the pass after every `join` was answered nil, not while one is pending
  or refused; a fill orders the new and every longer `join` before the longer `lead`.
- `TestPlanSlotResent`: a `NewRun` member with no slot, or one whose order got `ErrBusy` or an error
  answer, is ordered again; one pending with an empty slot is kept, ordered nothing and not cooled
  down over several passes; only one answered nil whose slot then reads empty is dropped (and the
  leader gets its shorter `lead`); a leader so breaks the party.
- `TestPlanSlotDiffers`: a delivered member whose slot names another leader is ordered its recorded
  slot; an `ErrBadCommand` record breaks its party and is not resent.
- `TestPlanSpreadSettings`: with `MaxSpread` 25 (cutoff `none`) a group carries a stranded candidate
  21 levels below its leader, not with 20 or the defaults; `Band` 4 takes a healer 4 levels under
  the farmer.
- `TestSupervisorPartySettings`: `party_band` and `party_max_spread` out of bounds, or a band over
  the spread in effect, are refused with nothing saved or applied; a raised spread lets an auto
  party of spread 6 form and stay, and lowered again the next pass breaks it as `level spread`.
- `TestXPCutoffCounts`, `TestPlanXPCutoff`, `TestPlanXPCutoffKeeps`: the cutoff against the
  server's `Shares` as a table; a stranded candidate 25 below is carried under `none` and `level
  25`, never under `level 20`; a party kept under `none` breaks as `xp cutoff` once it is `level
  20`.
- `TestSupervisorPartyXPCutoff`: a `party_xp_cutoff` the server does not name is refused; an auto
  party of spread 21 is refused under `level 20`, forms under `none` and breaks as `xp cutoff` once
  the setting is back at `level 20`.
- `TestPlanWeights`, `TestPlanCalledBack`, `TestPlanKeepers`, `TestParseWeights` (#1008): weight
  0 never grouped (`town`, `crafter` by default; a preset or a role factor set to 0), but carried
  while stranded (`TestPlanStrandedTown`, `TestPlanCarriedTown`, #1045); the heavier
  leads first and is taken first, though lower or farther; equal weights take a Support before a
  Damage candidate; a Damage factor reverses it; the carry rule before a heavier candidate; a bot
  its preset calls back is not free, dropped as a member, breaks the party it leads, kept by a
  pin; a new party seating a workshop is `Keepers` and its lead says so, one without is by turn,
  and a short by-turn party never takes a workshop where a `Keepers` one does.
  `TestPlanSpotDrops` (#1019): a workshop goes to the short `Keepers` party whose leader's spot drops
  its hunt target (or spoils one, for a workshop that spoils) though another leader fills first;
  with no match, or a party formed by turn, out of its band or not carrying a stranded one another
  leader carries, the first leader takes it. `TestPlanSpotDropsRank`: the match ranks before a
  heavier Support candidate in the matching party's pick.
  `TestSupervisorPartyWeights`: refused weights, the free pool and `FormParty` by weight and
  `PartyCall`, a workshop leader's lead under finders keepers, and a party broken once its leader
  is weighted to 0.
- `TestPlanCooldown`: a freed bot is not grouped before 5 minutes, nor re-paired with the member
  that fell behind before 30.
- `TestPlanPinned`: a pin forms out of band and no break applies (a bot gone past `LeaderGone`, no
  healer, no spot, spread past `MaxSpread`); a member with `PartyLeft` `left` (a GM's `leave`, a
  standing order after the pin, a GM's `invite me`) is dropped, gets no `join` after and is no
  longer pinned; the leader so dissolves the pin (an `unparty` to each, the leader first);
  `timeout` gets `join` again once the leader is online; while the leader is offline no member gets
  a `join`; a member set `off` leaves the pin.

Supervisor (unit, injected clock, fake runs, `-race` in CI):

- `TestSupervisorPartyTick`: plans every 30 s through `Bot.Command`; a busy mailbox is retried
  next pass without blocking; answers are polled without waiting and set `Sent`; a new run drops
  its `Sent`; one pass's `State` is the next pass's; a pin whose registry rows the test writes
  forms again after a restart; a member that left the pin has its rows cleared and does not.
