# Composition and level band

Who the [organizer](organizer.md) groups. Ships in P5a.

| Slot | Who | Why |
| --- | --- | --- |
| Leader | A Damage-role bot (any preset but `support`: `farmer`, `workshop`, `merchant`, `pvp`, ...), the heaviest then highest-level Damage candidate of its group by [Grouping](#grouping); a Support member may stand above it | It farms alone today, picks spots and pulls; its kit is the damage. |
| Healer (required) | A Support bot with the [healer flag](#healer) | Keeps the leader up, so the party rests less and takes stronger packs. |
| Third (optional) | Any other Support bot (a second healer, an orc mystic with its chants, a Support fighter), else a second Damage bot with no healer to lead with | Buffs, a second target for packs, more damage. |
| Fourth (optional) | Any of the above at `Size` 4; at the default `Size` 3 only a surplus healer ([Grouping](#grouping) step 3, #977) | Size up to `MaxSize`; a healer left out farms solo with one nuke. |

## Healer

From the S7 kit rows ([strategy](../strategy.md)): a human, elven or dark mystic from 7 (1011 Heal
@7), a Cleric, Elven Oracle or Shillien Oracle (heals @20), an Orc Shaman from 20 (1229 Chant of
Life, a party heal with a member under 50 %); not a level 1-6 mystic nor an orc mystic (1090 Life
Drain heals only itself). No tank flag: M10's margin (tank 1.5, normal 2.0, glass cannon 3.0) is per
row.

The heals are bought ([server](server.md#server-behavior), "Heals learned"), so the flag also needs
`Status.Heals`: true while the run's skill list (`World.Skills`, from `SkillList`,
`world.go:29-32`) holds its row's heal: 1011, 1015 or 1027 for a mystic, Cleric, Elven Oracle or
Shillien Oracle, 1229 for an Orc Shaman. `Status` has no skills today (`status.go:55-98`); the field
ships in P5b, and a bot that trains later counts from the next pass (inside a bot party, through
[errands](members.md#errands-in-a-bot-party)).

## Size, band, location

- **Size:** 3 by default, at most `MaxSize` 4 (persona defaults, D6), easy on spot caps (a third of
  a maker's `maximumNpcs`, `spotregistry.go` `spotCap`) and visibility (plan, "Where the cost is").
- **Level band:** forms only with every bot member within `Band` (3) levels of every other, breaks
  once the spread exceeds `MaxSpread` (5). Both are flags (`-party-band`, `-party-max-spread`) and
  panel settings (#1006, [cli](../cli.md#bot-parties)), `0 <= Band <= MaxSpread <= 80`; the
  defaults are the design's: exp falls once the party level is more than 5 above the
  monster, and under today's `SpotPolicy` (`Below` 2, `Above` 3, `spots.go:110-117`, `fits` at
  `spots.go:120-125`) a spot keeps the top member out of the falloff while its top monster lies in
  `[Lmax-3, Lmin+2]`, empty once `Lmax - Lmin > 5`. The 2 levels between are hysteresis. Players
  are not counted. A `MaxSpread` raised past 5 lets a party form and carry wider: its leader
  then prices the falloff instead of finding no spot (#1007, [spots](spots.md#fit-by-level)),
  taking the spots safe for `Lmin` ranked by the exp an hour the server pays the party at `Lmax`.
- **Exp cutoff:** the server's party exp cutoff (`players.properties` `PartyXpCutoffMethod`,
  `PartyXpCutoffLevel`, `PartyXpCutoffPercent`; server `player/party_reward.go` `Shares`) leaves a
  member out of a kill's share, so it earns nothing there. The organizer runs on the same rule
  (`Policy.XPCutoff`, flag `-party-xp-cutoff` and panel setting, #1007, [cli](../cli.md#bot-parties)):
  no auto party is formed, filled or kept with a bot member the cutoff leaves out, measured over
  its bot members (players are not counted), and one that a level-up or a stricter setting puts
  out breaks on the next pass as `xp cutoff`. `level N` (the server's default, 20, so the e2e
  stack is unchanged) counts a member at most N levels under the top one; `percentage P` one whose
  squared level is at least P % of the members' summed squared levels; `auto` one whose squared
  level outweighs the bonus the last member to join adds (`1 - 1/(1 + bonus[n] - bonus[n-1])` of
  the sum, the server's bonus table); `none` every member, so the band and spread alone bound the
  party. The cutoff adds to `Band` and `MaxSpread`, never widens them. A pin is kept as with every
  other break.
- **Location:** members share the leader's town (`Status.Town`) within `MaxTravel` (20000, straight
  line), the farmer's own reach for a spot.
- **Half:** in a split run (below) a group takes no bot of the other half than its bot members'.

### Halves of a split run

With `-brain-new-share S` and `0 < S < 1` the run plays two brains side by side, and the two
halves share spots, parties, the market and the ground (docs/composition.md, NB10), so a half that
takes the better spots lowers the other. The organizer keeps the halves out of each other's
parties where it forms them: `Candidate.NewBrain` is the half of a bot (the swarm's `Organizer`
and the panel's supervisor set it from `OrganizerConfig.NewBrain` and `Config.NewBrain`, which
`cmd/bots` builds from the same draw the bot's own config uses: `brainChoice.halves` for the swarm,
`brainHooks` for the panel), and `joins`
refuses a candidate whose half differs from that of any bot member of the group. Every path that
takes a member goes through `joins`: a leader's healer, the fill, a carried bot, the surplus
healer, a healer from another town (`away`, and `awayWhy`, so the reasons stay those of the same
planning), a demand party and the fill of a live party. A healer or a filler left out for its
half gets the reasons it gets for any other refusal (`seat none`, `no trip`); no reason is added.
With a share of 0 or 1, under `-brain`, or with no hook, every candidate has the same value and
the plans are the same as with no split (`TestPlanHalvesIdentical`). The panel's presets may differ
in brain without a share (`preset_brains`), so its supervisor's hooks answer for every run
(`brainHooks`), once at the run's start, and the run keeps that half until it ends.

What still mixes the halves:

- **Parties led by players.** A bot that follows a player's party (`playerLed`,
  [players](players.md)) and a player's `join` or `invite me` whisper (D28) take a bot of either
  half: the organizer plans bot parties only.
- **Party rooms.** A support bot volunteers for a room of any player ([rooms](rooms.md)); the
  room's leader is not a bot, so no half is asked.
- **Pinned parties and `Form`.** A pin is formed whatever band and composition say (`pins`), the
  half too, and a party formed before the split, or kept from before a restart, stays as it is: a
  live party that already holds both halves is neither broken nor filled further.
- **The market.** Both halves read and write the process's shared market registries (D53).
- **The ground.** Items dropped on it are taken by whichever bot reaches them first, and what bots
  pick up is the owner's decision (#1391).
- **The spots.** The spot registry and its claims are shared, so one half's party can hold the
  spot the other's wanted. That is no party matter, and the organizer does nothing about it.

The result of a split run is read with these limits named.

## Grouping

**Weights** (owner decision on #1008, amending D25): every preset may take part; the organizer
ranks the free candidates by a weight instead of a preset filter. A candidate weighs its preset's
weight times its role's factor (`Policy.Weights`, `botparty/weights.go`): the role is healer (a
`support` bot with the [healer flag](#healer)), Support (any other `support` bot) or Damage (every
other preset). The weights are the `-party-weights` flag and the `party_weights` panel setting (D6,
applies on the next pass): space- or comma-separated `preset=weight` entries (`crafter`, `farmer`, `hunter`, `hunter-market`, `hunter-party`, `hunter-supplies`, `hunter-town`,
`merchant`, `pvp`, `support`, `town`, `workshop`; 0 to 100; a preset left out weighs 0) and
optional `role:damage`, `role:healer`, `role:support` factors (0 to 100; 1 when left out). The
default is `farmer=1 merchant=1 pvp=1 support=1 workshop=1`: `town`, `crafter`, `hunter`, `hunter-market`, `hunter-party`, `hunter-supplies` and `hunter-town` weigh 0, and equal
weights keep the level order below, so a pool of farmers and supports groups as before. A candidate
that weighs 0 is never grouped (nor pinned, nor formed on the panel), and the next pass drops such
a member and breaks an auto party it leads (`leader ineligible`), except a stranded one, which a
party carries whatever it weighs (below, #1045). Among the others the heavier
Damage candidate leads first and the heavier candidate is taken first at every pick; the carry
rule (#946) still comes first. A leader is a Damage candidate that is not stranded: one that can
pick a spot for the group by today's spot choice (a workshop leader picks its spot by its hunt
targets, #1008).

**Farming phase** (#1008): a bot is free only while its preset farms (`Status.PartyCall` empty,
`botclient/partycall.go`): a store session open (`store`); a workshop in its town spell, before
its first spell or with its hunting spell over, and a `town` bot in its town spell (`town
spell`); a `pvp` bot on an arena trip (`arena`), in a duel (`duel`) or in a fight with a player
it hunted (`hunt`, for as long as it holds that player alive as its target).
When its preset calls it back, the next pass drops it from its auto party (`unparty`, cooled
down) or breaks the party it leads (`leader called back by its preset`); the party fills or breaks
under the rules below. A pin keeps such a bot, as it keeps one band or composition would not group.

**Loot rule** (owner decision on #1008, amending D27): a party that seats a `workshop` is formed
with loot rule 0, finders keepers (`Party.Keepers`): its leader's `lead` carries `Keepers`, so
every invitation offers rule 0, and the server keeps the rule of the invitation that formed the
party. The rule is set before the lead is first ordered (a new group, a pin, a party formed on the
panel) and kept. A workshop fits only a new group or a `Keepers` party, never a short party formed
by turn, and declines a by-turn invitation from its own `join` slot's leader. In the party it
collects the crafting-related drops ([members](members.md), loot).

**Spot drops** (#1019): a workshop publishes its hunt targets (`Status.HuntTargets`: the templates
its hunt wants, its recipe scrolls and the base materials its chains lack, recomputed every 30
seconds) and whether it spoils the monsters it fights (`Status.HuntSpoils`); a party leader at its
spot publishes the templates the spot's monsters drop and yield to a spoil (`Status.SpotDrops`,
`Status.SpotSpoils`). When filling, a short party whose leader's spot drops one of a free
workshop's targets, or spoils one for a workshop that spoils, takes that workshop first: after a
candidate it carries, before a heavier one, and no other group takes the workshop that pass, though
its leader comes first (`spotDrops`, `botparty/compose.go`). The workshop must fit that party: a
`Keepers` party (rule 0 above), in its band and reach; and the party must want it, so a stranded
workshop that party does not carry is not held from the party that does. With no such party the
plain weight order applies. A new group has no spot yet, so the match counts for live parties only.

**Healer first** (#1718): before the steps below, each auto party below `MaxSize` with no healer member
takes the heaviest, then nearest, free healer that fits it (its town, `MaxTravel`, `Band`, no pair
ban), the parties in the order of their leaders (heaviest, then highest level). That is the
party's one member of the pass. A healer member holds its seat while the party keeps it, dead, out
of range or offline. Without this, step 1 pairs every free Damage candidate with a healer and the
healers of the groups `FormPerPass` leaves waiting are taken by no other pick, so a party that lost
its healer stayed without one until it broke on `no healer`. A party whose town has no such healer
is filled by the steps below, and takes one of another town only in step 4.

Per town, in two steps; a member is taken only when the group's bot members, it included, stay
within `Band` of one another (a leader at 20 with a healer at 17 takes a third from 17 to 20).

1. *Leaders and healers:* Damage candidates from the heaviest down, of a weight from the highest
   level down, each take the heaviest, then nearest, free healer; with none, no party, and the
   Damage candidate is *healerless*.
2. *Third members:* groups in the same order each take the heaviest of the free Support candidates
   and the healerless Damage candidates, a Support one first of a weight, then the nearest. A
   Damage candidate with a healer always leads its own group.
3. *Surplus healers* (owner decision on #977): the same groups, and the auto parties at `Size`, in
   the same order, each seat the nearest free healer still left, up to `MaxSize`: at the default
   `Size` 3 it is the party's fourth member, and with the healer every party holds, its second
   healer (or third, after a healer third). Support thirds and healerless Damage candidates keep
   their step-2 priority. A healer left out farms solo (#996): on a spot that is not undead it
   must last its pack 4.0 times as long as a kill takes (`marginSoloHealer`, one step past the
   healer rows' glass cannon 3.0), on an undead spot its row's margin holds, and with no spot of its
   level that fits it claims the highest lower-level spot that does (`fitMargin`, `claimLower`)
   rather than hold in town or wait for a party. A persona's `Spots.Margin` replaces the widening.
4. *Healers to another town* (#977 rule 3, #995, #1720): a free healer no party of its town fits
   (`WhySeatNone` so far) joins, first, a live auto party of another town that holds no healer and
   took no member this pass, the parties in the order of their leaders, one healer each, whatever
   `FormPerPass`; else a healerless Damage candidate still free in another town. In both, its adena
   pays the gatekeeper trip and way back (`Candidate.PaidTowns`, from `Status.PaidTowns`:
   `townFare` from the town nearest it plus `wayBack` from there, none with karma, as `tripTown`
   prices a trip; a stranded healer pays none: it would join carried, #946). Band, pair bans and the exp cutoff hold as for any member (`joins`); the town
   and `MaxTravel` are not asked. Damage candidates from the heaviest down each take the first such
   healer in grouping's order, each pair a new party the Damage candidate leads, within what
   `FormPerPass` leaves this pass (`crossTown`, `compose.go`). The healer joins from where it
   stands and takes the trip to its leader's town ([members](members.md#joining-from-another-town)).
   A healer its town seats (step 3) or keeps for the next pass never goes, nor does a party that has a
   healer send for one.

Every free healer still in no party gets its reason in `State.Unseated` (`WhySeat*`, `plan.go`;
the supervisor logs each change): its group waits (`FormPerPass`), or the healerless Damage
candidate of another town it would join does; a party it fits took a member this pass (one a
pass, or a live party without a healer in another town whose trip it pays did); every party it fits
is at `MaxSize`; no party of its town fits it (reach, band, pair bans) and its adena pays the trip
to no town with a party without a healer or a healerless Damage candidate of its band
(`WhySeatNoTrip`); or no party of its town fits it and no such candidate stands anywhere
(`WhySeatNone`).

A stranded candidate (`Status.Stranded`, #946: no spot of its level in walking reach, no trip its
adena pays; [rooms, stranding](rooms.md#stranding)) is carried whatever its weight (a `town` bot
weighs 0 by default; owner 2026-12-14, #1045); a `hunter`, a `hunter-supplies` or a `hunter-town` plays in no party and is not (a `hunter-party` or a `hunter-market` is a bot with the party feature: it is carried, and in a party at a weight above 0). It leads no group, and a group whose leader
is above it *carries* it: at every pick of that group (healer, third member) it comes before any
nearer candidate, and it may stand as far as `MaxSpread` (5, the party's exp band) below every bot
member instead of `Band` (3), as long as the exp cutoff counts it. Step 2 takes such a candidate first, then a Support candidate, then a
healerless Damage one. So "higher level" is the leader's level above the stranded bot's, within the
spread that keeps the party whole ([breaks](organizer.md#breaks-and-drops)). No group whose
leader is on a town errand takes a stranded candidate (#1045): `Status.Errand` names the errand
(`train`, `classchange`, `shop`, `supply` and the other rules that walk a bot to a town NPC, a
trainer, class master, merchant or Symbol Maker visit under way, or `preparing` while the town
preparation holds it; `botclient/partylead.go` `statusErrand`). A carry handed to such a leader
waited in town on the errand and broke on no spot 3 to 15 minutes later (home run, parties 341,
377 and 400); a leader that farms, travels or picks a spot can take the carry trip, so it takes
the stranded candidate instead, and one on an errand still takes any other member. Nor does a
group whose leader holds no spot it can leave for one (`Status.NoWayOut`, `botclient/status.go`
`noWayOut`: none of its level in walking reach and no trip its adena pays, every far walk unsafe,
none that fits it, off the navigation, in water): it would hold the carry where it stands. Before
step 2's round, each group whose leader farms a spot (`Candidate.Spot`) takes the stranded
candidate it carries, so a farming leader carries it before one with no spot that comes first by
weight and level. A `pvp` bot is a
Damage candidate by its weight (#1008; before it, only while stranded or carried, #957): stranded,
it is carried as any other, and it is never a healer.

At most `FormPerPass` (2) new parties a pass, the first groups in that order; a Damage candidate
whose group waits is neither healerless nor a third meanwhile. A fill takes one member a pass in
step 2's order, then step 3's: a party at `Size` takes one surplus healer a pass, a new group any
up to `MaxSize`.

### Demand parties (DH5)

Before grouping, a pass may form one demand party for a hunt order of the demand ledger
(`PlanDemand`, docs/demand-hunts.md "DH5"), from the same free candidates and by the same rules:
a Damage leader and the nearest healer, within `Band`, banned with none and counted by the
`XPCutoff`, filled to `Size`. Its members that attack stand within the order's template level + 5;
its spot, in the leader's reach (`HuntReach`), may be below their band, the only rule it
relaxes. Grouping never fills a demand party, and every break above applies to it.

## Tests (planner unit, table-driven)

- `TestPlanStranded`: a stranded support 5 under the farmer comes before a nearer support, a
  stranded farmer before a nearer healerless one, a stranded healer before a nearer healer; one 6
  under the farmer or its healer, or at the farmer's level, is taken as any other; a stranded farmer
  leads none.
- `TestPlanLeaderIsDamage`: two farmers, one healer and one other support of one town form one
  party, the higher farmer leading.
- `TestPlanNeedsHealer`: a farmer with an orc-mystic support forms nothing, nor with a level-6
  human mystic; a level-7 one with `Heals` forms a party, as does a level-20 Orc Shaman with
  `Heals`; either with `Heals` unset forms nothing, and a party whose only healer reads it unset
  starts `NoHealerSince`.
- `TestPlanBand`: a support 4 levels under the farmer is out, 3 under joins; farmer 20 and healer
  17: a support at 23 is not the third, one at 20 is.
- `TestPlanThirdMember`: farmer F1 20, healer H1 19, orc-mystic support S 18, farmer F2 19 nearer F1
  than S: F1 takes H1 and S; without S, F2 is F1's third; with a second healer H2 free, F2 leads
  with H2 and F1 gets no third; with two free supports F1 takes the nearer; with H2 free, no S and
  `FormPerPass` 1, F2's group waits and F2 is not F1's third.
- `TestPlanSameTown`: bots of two towns, or beyond `MaxTravel`, never share a party.
- `TestPlanHalves`, `TestPlanHalvesDemand`, `TestPlanHalvesIdentical`: in a split run no group takes a bot of the other half (new party, fill, carried bot, surplus healer, another town, live party, demand party), the bots of one half form as they do without a split, and every bot on one half, whichever, plans exactly as today.
- `TestPlanFormPerPass`: six ready groups form two parties a pass.
- `TestPlanFillsSlot`: a short party gains one fitting free support per pass.
- `TestPlanHealerSeat` (#977): 3 farmers and 5 healers of one town and band end with every healer
  in a party, each pass listing a reason for every free healer left out, no party past `MaxSize`.
  `TestPlanHealerSeatOne`: a new party seats healers up to `MaxSize`, the next one full; a support
  third keeps its seat and the healer is fourth; an established party at `Size` takes a fourth, one
  at `MaxSize` none; a short party that filled this pass leaves the healer for the next; a waiting
  group's healer waits; out of band, of another town or pair-banned: no party; a stranded healer
  below is seated first.
- `TestPlanHealerCrossTown` (#995): a healer of town A no party there takes forms a party with a
  healerless farmer of town B its adena pays the trip to (B in `PaidTowns`), the farmer leading;
  with B unpaid or the healer stranded: `WhySeatNoTrip`; out of band or pair-banned: `WhySeatNone`; a healer its town
  seats as a second healer stays; with `FormPerPass` spent in its town: `WhySeatWaits`; a farmer of
  its own town past `MaxTravel` is no cross-town match.
- `TestPlanHealerCrossTownLive`, `TestPlanHealerCrossTownOwnTownFirst` (#1720): a live party without
  a healer takes one of another town that pays the trip, past `FormPerPass` and ahead of a new party
  there, one a pass; unpaid: `WhySeatNoTrip`; one with a healer sends for none; a healer its own town
  takes next pass stays.
