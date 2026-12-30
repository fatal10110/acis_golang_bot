# The new brain: its design

Item 7 of the gate (`docs/composition.md` section 9, #1147; this document is #1148). It turns
"Its shape" (NB1 to NB12) into a design, from phase 1's measurements, and states for each item of
"What the new brain must keep" how the design keeps it. Whether phase 2 starts, changes or stops
is the owner's decision (#1147), not this document's.

**Measured at** `7e34b1b` (main, 2026-12-16). `docs/brain-crossings.md` was regenerated at that
commit by #1281, which revised the analyzer's map to section 1's table; every count below that
comes from it is of that file, and every line count of the table is of the files at that commit.
This document first measured at `1390095`: the 20 commits of code between the two (among them
`swim_budget.go` and `multisell_counts.go`) are in the new counts, so a count that moved may have
moved for them and not for the map. Counts marked
*estimate* come from a pattern scan described where they are used, and a PR that depends on one
counts it again (the plan's rule, "Gaps", "Estimates").

## 0. Inputs: the gate's items 1 to 6

| Item | State on 2026-12-15 |
| --- | --- |
| 1. BT1 and the first four contracts of BT4 | Met: #1083, #1088 to #1091 closed. #1087 stays open for BT4e (#1092), the two tables that grow with the features; its six owner questions are answered (2026-12-15, #1092) and the specs follow the answers |
| 2. The hunter's spec sets and the rate | Met: #1093, #1097 closed; `docs/spec-rate.md` |
| 3. FE1, RS0, RS1 | Met: #1098, #1112, #1117 closed |
| 4. FM2, FM4, TR1 | Met by the work (#1118, #1122 to #1124, #1126, #1127 closed); the parents #1121 and #1125 are open |
| 5. ME1 to ME5 | Met: #1131, #1133 to #1137 closed; tables `brain-crossings.md`, `rule-decisions.md`, `errand-stops.md`, `brain-baseline.md` |
| 6. SH0, SH3, SH4 and every other SH part whose server issue landed | **Not fully met.** Closed: SH0 #1082, SH1 #1139, SH2 #1140, SH4 #1142, SH8 #1146. All six server issues (fatal10110/acis_golang#5652 to #5657) are closed. **SH6 #1144 is open**: its server issue (#5657) landed, its lanes run beside this one and none has merged. SH3 #1141, SH5 #1143 and SH7 #1145 are merged in substance and open only for the e2e run on a stack at the pinned release, which waits for #5 (and server #4528); SH3's unfed inputs are #1268 |

The kernel spike of item 8 (#1149, closed; `internal/botclient/spike_events_test.go`) is an input
too: section 4 answers each of its findings.

What this design rests on that phase 2 has not shown: the package boundaries (nothing here was
compiled), an absent handler of a feature that is off, a form for `send`'s hook order, and the
orders of `decide` and `send` (the spike tried 4 of 36 orders that matter, all of `handle`).

## 1. Packages and features (NB1, NB2)

### The tree

| Package | What it holds | Imports |
| --- | --- | --- |
| `internal/brain` | The kernel: `Run`, the loop, the event lists (section 4), the rule tables, the `decide` and `send` lists, the per-event record, the wiring of features and of the D71 interfaces (section 5), the constructor NB9 hands the session | every package below |
| `internal/brain/<feature>` | One package for each FM4 feature, plus the always-on ones (below); one Go type holding that feature's state | the packages below it in the layer order, and the base packages |
| `internal/brain/facts` | The fact types, the derived events and the per-event record's type: values, no behavior beyond reading them | `internal/botclient` only |
| `internal/brain/kit` | What features take from today's kernel files: `holds[K]`, `alarm`, the build of a bot (a fact the kernel computes), the skill toggles, `stepState`, the worn kind (`wornKind`: `StepFeed.Worn`, `BuffWeapon(buffs, worn)`) | `botclient`, `botwire`, `charmodel`, `datapack`, `facts` |
| `internal/brain/view` | Functions with no state of their own that read the world model, the configuration, game data and facts: the calls the estimate below finds pure | `botclient`, `facts` |
| `internal/brain/walk` | The walker and the escape breaker (`walker*.go`, `water_escape.go`, `escape.go`), the swim-out (`swim_out.go`: `Walker.SwimOut`, `SwimFor`, `NavPoint`, `Locate`) and `EdgeCross`, the arena opponent's walk into the swing margin, which pvp wires as the kernel's `Brain.edge` | `botclient`, `botmetrics`, `botwire`, `nav`, `view` |
| `internal/brain/errand` | NB6's helpers: the approach to an NPC, the wait for an answer, `giveUp` (`visit.go`, `giveup.go`) and the errand interface | `botclient`, `facts`, `kit`, `view`, `walk` |
| `internal/brain/needs` | NB7's list of what the bot wants (a want: row, tier, whole, keep, most, ingredient, rider, the feature that asked) and keeps, from providers the features register on wiring and the readers read when they decide (`needs.go`) | nothing |

`internal/botclient` keeps what NB1 says (session, login, reader, world model, events,
registries, configuration types, `Action`, the pacer). Nothing under `internal/brain` is imported
by `botclient`.

### Layers

A package imports only packages of a lower layer, and inside a layer only those before it.
The layers are NB10's groups, so a group written later can call the groups already written:

0. base: `facts`, `kit` and `view` below all, then `walk` and `errand`, and `needs` (it imports no package);
1. the hunting core and the always-on features;
2. the supplies;
3. the other town errands;
4. the party (see "The order of the groups");
5. the market and trade;
6. the special features;
7. the kernel.

Inside a layer the order is the one with the fewest places that cross upward (a search over
single moves, run on the measurements):

`view < walk < errand < combat < spots < rest < servitor < spoil < chat < inspect < outcome <
orders < status < trip < usemeter < buffs < shots < pvp < death < farming < loot < corpse <
deathpenalty < partyclaim < prompts < goal < idle < shop < supplytrip < warehouse < gear < dyes <
enchant < multisell < newbie < sevensigns < townhops < training < classchange < partybuffer < party <
partyrooms < trade < market < crafting < clan < valuables < workshop < project < store <
duels < olympiad < playerhunting < partypvp < arena < siege < kernel`.

The packages that the analyzer measures apart since #1281 (`deathpenalty`, `partyclaim`,
`partyrooms`, the six PvP modes) were placed by the same search inside their layers; `prompts`,
`goal` and `idle`, which it cannot see, are last in layer 1 (section 5). The modes are in layer 6,
`prompts`, `goal` and `idle` in layer 1, as the table below gives.

### A feature that is off

The kernel builds a feature's value only when the profile's set names it (NB2), and registers its
handlers, rules, filters, `send` hooks and stop calls only then; a handler of a feature that is
off is absent from every list. A call into a lower feature that is off goes through a nil
pointer: every exported method of a feature is safe on a nil receiver and returns that feature's
"off" answer, and each package has a test that calls each exported method on nil. A fact of a
feature that is off is its zero value; a derived event with no handler is dropped; a D71
interface whose implementation is off is nil and its caller checks. The constructor still
refuses a set that names a feature the brain lacks (NB2).

One entry has a second feature (`featureEntry.also`, #1531): the store's place is wired, and its `wire`
runs, when the set names the store or the workshop, since the workshop's stores are the store's on the present
brain whatever the set holds of the store; `peek` finds the value then, and the loot sell store stays the store
switch's own test.

The exception is the always-on part of a feature (#1355). The present table has five rows that
run whatever the persona names, `command` and `stay` (panel orders), `duel`, `siege leave` and
`store` (`always: true`), and `Run` releases the stop of every row (`rooms`, `store`, `craft`,
`spot`) whatever the persona holds. The new brain keeps that behavior, and the choice is the
feature table's, not the rule file's: the rule tables have no flag, and a row is supplied by
the entry of its feature. An entry has a second call, `always`, that the kernel runs for every
set, before the entry's `wire`, which still runs only when the set names the feature. The
`always` call supplies rows (`supplyRule`, `supplyStoreRule`), stops (`supplyStop`, for a stop
whose row is absent) and the store's fact (`supplyStoreFact`, so the store table is chosen from
the moment the store session starts, as `decide` does today) of the entry's own feature and
nothing else: a row, stop or fact of another feature panics, named or not, and so does a
handler, a call, a filter or a `send` hook supplied there. A row of a feature the set does not
name supplied anywhere else panics too. The stop column still runs in the rule table's order.

An entry's `always` and `wire` share one value. The value of a feature that is off is not built
by `wire`, so the always part builds what it reads itself, and for a feature that is named
`wire` must act on the same one: the brain holds one value for a place, and `valueOf(b, place,
build)` returns it, building it on the first call (a package variable would be shared by every
bot of the process). Only the entry of a place builds its value. A feature above reads the value
of a lower one with `peek(b, place)`, which answers the zero value (nil) for a feature that is
off, even when its always part built one, and panics for a place not in the layer order or not
below the entry that reads it. When the feature is on, the row of an entry that has
an always part is supplied once: by the always part with its stop (or the stop through
`supplyStop` and the row by `wire` without one), and the stop runs once; a row with a stop of
its own and a stop supplied apart panics when the rules are linked. The alternative, the
profile's set naming these features, was not taken: it would make a persona that is silent on
duels, sieges or the store a different bot on each brain. The hunter's table
(`TestHunterRuleRows`) keeps exactly `duel`, `siege leave` and `store` as the rows it holds
beside its features' own.

### The feature table is open by file

`internal/brain/features.go` holds no list of features. A feature lands as
`internal/brain/feature_<name>.go`, whose `init` calls `register` with its entry (`place`, the
package's name in the layer order; `feature`; `wire`, `always` and `tags`), and as
`internal/botclient/spec_brains_<name>_test.go`, whose `init` calls `registerSpecs` with its
specs, so two features never edit one file. The wiring order is the layer order above, kept in
`layerOrder` and held to the line of this section by a test, whatever order Go loads the files
in. The table is built at first use and panics for a place that is not in the list, a place
with two entries, a feature two entries carry, and an entry that wires nothing; the first test
that builds a brain fails on it. A package of the five always-on ones (`status`, `inspect`,
`outcome`, `usemeter`, `partyclaim`) has no `Feature`: its entry has the zero feature, its
`wire` runs for every set, and it has no always part. Every other entry has a feature, and the
table panics for one that has none. The kernel's own specs stay in `spec_brains_test.go`.

From the groups of features on, each feature gets one note file in `docs/new-brain/` (`<name>.md`: what it holds and the choices behind it); the first is `errand.md`.

### The features

One package for each of FM4's 48 features (`persona_parts.go`), and five that every brain holds
because their effects are outside the bot ("What can turn a feature on at run time"): `status`,
`inspect`, `outcome` (the stay record), `usemeter` and `partyclaim` (the party claims). The door
table stays in `botclient` (`DoorReporter`), fed by the kernel's `doors.Observe` entry.

"Present code" names the measured features (`testdata/crossing_features.txt`: since #1281 one for
each package, by file) the package is built from; "lines" is their non-test files at `7e34b1b`;
"rows" are
the play table's rule rows of the feature (`rules.go`); "specs" counts the `TestSpec` functions
whose revised tag (section 2) names it, so a spec of two features counts in both.

| Layer | Package | FM4 feature | Present code | Lines | Rows | Specs |
| --- | --- | --- | --- | ---: | --- | ---: |
| 0 | `walk` | — | walker, escape (`walker*.go`, `water_escape.go`, `escape.go`, `swim_budget.go`) | 2,237 | — | 1 |
| 0 | `errand` | — | visit, giveup | 487 | — | 1 |
| 0 | `view` | — | items, townnames, and 125 functions moved from others (section 5) | 222 | — | 0 |
| 1 | `death` | death | death (but `deathpenalty.go`); `ruleDead` is `rules.go`'s | 910 | dead | 22 |
| 1 | `deathpenalty` | death penalty | `deathpenalty.go` | 143 | recover | 7 |
| 1 | `prompts` | prompts | `rulePrompt` of `rules.go` (the prompt answers of the kernel's files are it) | in kernel | prompt | 11 |
| 1 | `orders` | panel orders | command | 797 | command, stay | 9 |
| 1 | `combat` | combat | combat, engage, cast, rotation, finisher, restraint, undead | 1,670 | critical, heal, outnumbered, attacked | 36 |
| 1 | `pvp` | PvP guards | pvp, but the files of the six modes: the fight against players and `pvp_guards.go`, `pvp_karma.go` | 4,439 | guard | 9 |
| 1 | `spoil` | spoil | spoil | 270 | sweep | 6 |
| 1 | `corpse` | corpse casts | corpse | 306 | corpse | 6 |
| 1 | `servitor` | servitor | servitor | 899 | servitor, summon | 8 |
| 1 | `chat` | chat | chat | 205 | chat | 6 |
| 1 | `shots` | shots | shots | 622 | shots | 6 |
| 1 | `loot` | loot | loot, lootslots, weight | 1,478 | overweight, overweight hold, loot | 32 |
| 1 | `rest` | rest | rest (`rules.go`'s `ruleRest`, `rest_levels.go`, `rest_party.go`, `rest_causes.go`) | 494 | rest | 53 |
| 1 | `buffs` | buffs | buffpotion | 96 | rebuff, buffpotion | 9 |
| 1 | `trip` | gatekeeper trip | travel, escape (`escape_town.go`), strand | 1,170 | travel | 16 |
| 1 | `spots` | spots | spots, starter, earn, hunt, danger | 2,933 | spot | 25 |
| 1 | `farming` | farming | farm | 153 | farm | 12 |
| 1 | `goal` | goal | `ruleGoal` of `rules.go` | in kernel | goal | 4 |
| 1 | `idle` | idle | `ruleIdle` of `rules.go` | in kernel | idle | 6 |
| 1 | `status` | always on | status | 473 | — | 8 |
| 1 | `inspect` | always on | inspect | 545 | — | 1 |
| 1 | `outcome` | always on | outcome | 331 | — | 14 |
| 1 | `usemeter` | always on | usemeter | 444 | — | 4 |
| 1 | `partyclaim` | always on | `partyclaim.go` | 257 | — | 0 |
| 4 | `party` | party | party (but `partyclaim.go`, `partymatch.go`, `party_buffer.go`), follow, channel, raise | 5,041 | raise, party, channel, assist, fare, craftgive, leader, pull, follow | 65 |
| 4 | `partyrooms` | party rooms | `partymatch.go` | 472 | rooms | 4 |
| 4 | `partybuffer` | party buffer | support, `party_buffer.go` | 863 | combat rebuff, buff reach | 10 |
| 2 | `shop` | shop | shop, reagents, arrows | 1,645 | shop | 27 |
| 2 | `supplytrip` | supply trip | supplytrip, townprep | 666 | escape, supply | 8 |
| 5 | `market` | market | market, chain, customersale, demand | 3,457 | market | 1 |
| 5 | `trade` | trade | trade, handover | 1,138 | handover | 12 |
| 3 | `classchange` | class change | classchange | 248 | classchange | 0 |
| 3 | `training` | training | trainer | 583 | train | 12 |
| 3 | `gear` | gear | gear, ledger (`ledger_sources.go`) | 3,524 | gear | 4 |
| 3 | `multisell` | multisell | multisell, shadow, exchange | 1,663 | shadow, exchange | 0 |
| 3 | `dyes` | dyes | dyes | 547 | dyes | 0 |
| 3 | `warehouse` | warehouse | warehouse | 1,014 | warehouse | 0 |
| 3 | `enchant` | enchant | enchant | 335 | enchant | 0 |
| 3 | `newbie` | newbie guide | newbie | 145 | newbie | 0 |
| 3 | `sevensigns` | Seven Signs | sevensigns | 762 | signs | 2 |
| 3 | `townhops` | town hops | town | 236 | — (planned by `travel`) | 0 |
| 6 | `store` | store | store | 1,923 | store | 3 |
| 6 | `valuables` | valuables | valuables, ads, whispers | 2,507 | valuables | 1 |
| 6 | `clan` | clan member | clan | 486 | member | 0 |
| 6 | `crafting` | crafting | craft, crystal, recipe | 3,273 | announce, recipe, craft | 2 |
| 6 | `project` | recipe project | project, scrollsale | 1,266 | — | 0 |
| 6 | `workshop` | workshop | workshop | 1,216 | workshop | 0 |
| 6 | `duels` | duels | `pvp_party_duel.go`; the duel parts of `pvp_world.go`, `pvp_ground.go`, `pvp_counters.go` and `pvp_finding.go` stay in those files | 86 | duel | 1 |
| 6 | `olympiad` | olympiad | `pvp_olympiad.go` | 525 | olympiad, olympiad wait, olympiad entry | 0 |
| 6 | `partypvp` | party PvP | `pvp_party.go` | 448 | party buff, party fight | 0 |
| 6 | `arena` | arena | `pvp_arena.go` | 436 | arena leave, arena fight, arena | 0 |
| 6 | `siege` | siege | `pvp_siege.go` | 618 | siege leave, siege fight, siege | 0 |
| 6 | `playerhunting` | player hunting | `pvp_finding.go` (the challenge is in it) | 436 | hunt, challenge | 0 |
| 7 | `internal/brain` | — | kernel (`alarm.go`, `brain.go`, `build.go`, `holds.go`, `rules.go`), `hunter.go`, `decodeskip.go` | 3,835 | — | 45 |

The play table has 75 rows of the present brain and one of its own (`leave`, #1701); the store's table has 6 more, which repeat five of them and add
`store`. The hunter's 19 features hold 27 of the 75 (`dead`, `prompt`, `command`, `critical`,
`guard`, `heal`, `servitor`, `outnumbered`, `sweep`, `corpse`, `chat`, `shots`, `overweight`,
`attacked`, `overweight hold`, `recover`, `rest`, `summon`, `rebuff`, `buffpotion`, `stay`, `loot`,
`travel`, `spot`, `farm`, `goal`, `idle`), counted from `rules.go` against `huntingPart`; NB10's
27 stands and the plan's "26 to 30" is settled.

The analyzer's map was revised to this table once (#1281): each package is a feature of
`testdata/crossing_features.txt`, assigned its files, and its header says which files and which
functions go to the packages the table builds from a part of a file. D72 keeps every rule body in
its file while two brains exist, so a package is measured only as far as it is files of its own:

- Eight packages are whole files and are measured as such: `deathpenalty` (`deathpenalty.go`),
  `partyclaim` (`partyclaim.go`), `partyrooms` (`partymatch.go`), and the PvP modes `olympiad`,
  `partypvp`, `arena`, `siege`, `playerhunting` (`pvp_olympiad.go`, `pvp_party.go`, `pvp_arena.go`,
  `pvp_siege.go`, `pvp_finding.go`).
- `duels` is `pvp_party_duel.go`, and its other code (the duel functions of `pvp_world.go`,
  `pvp_ground.go`, `pvp_counters.go` and `pvp_finding.go`, named in section 5) stays in those
  files and is counted to `pvp` and `playerhunting`.
- `prompts`, `goal` and `idle` are `rulePrompt`, `ruleGoal` and `ruleIdle` of `rules.go`, and
  `death`'s `ruleDead` is there too: `rules.go` stays the kernel's in the map and section 5
  resolves the three by hand.
- Files the table did not name: `swim_budget.go` goes to `walk` (the walker's `wetFor`, with
  the follower's `followSwim` and `followWater`, which `party` calls down), `escape.go` (the escape
  breaker) to `walk` as the tree says, `ledger_sources.go` to `gear`, `party_buffer.go` to
  `partybuffer`, `multisell_counts.go` to `multisell`; `hunter.go` (`HunterPersona`, which composes
  the hunting part) and `decodeskip.go` stay with the kernel.

## 2. The specs by feature (gate item 7, "the tags are revised here once")

Phase 1 tagged each spec with `// Features:` in free text: 78 distinct tags on 176 of the 216
`TestSpec` functions, in 32 of the 43 spec files; 40 have none (the session, limits, first decision and shared
prefixes, and the shop's files). The revision maps every tag to a package of section 1, and each
untagged spec by what it asserts:

| Package | Present tags |
| --- | --- |
| kernel | errands, metrics, session, send limits, panel, rule attribution, registry; untagged: the session's lifecycle specs, `TestSpecKeepalive`, `TestSpecSiegeListsKeepTheBypassGate`, `TestSpecLimitsCatch`, `TestSpecSwitchFeatureOff`, `TestSpecFirstDecision`, `TestSpecFirstDecisionToFightBack` (with pvp) |
| errand | errand give-up |
| death | death, death record, entered dead, repeated-death breaker, PvP deaths, death trail; untagged `TestSpecSessionDeathRestarts`, `TestSpecSessionDeathWithNoVillage`, `TestSpecSessionDeathInPartyWaits` (with party) |
| deathpenalty | death penalty, death penalty record |
| prompts | prompts, party prompts; untagged `TestSpecSessionPrompts` |
| orders | panel orders |
| combat | combat, critical, cast refusal, cast end, once-per-target skills, caster stop, cast marks, toggles; untagged `TestSpecDrinksPotionGained` |
| pvp | PvP guards, war targets, karma, PvP fight count |
| spoil, corpse, servitor, chat, shots, loot, rest, buffs, spots, farming, goal, idle | the tag of the same name (servitor also "servitors"); untagged `TestSpecSeatedStandsUpRecovered` (rest), `TestSpecPassesOverClaimedSpot` (spots); `TestSpecRuleAttribution` is tagged status too (its last assertion reads the status's latest rule) |
| trip | gatekeeper trip; untagged `TestSpecEscapeTownGearTrip` |
| status, inspect, usemeter | status; inspect; use meter |
| outcome | spot outcomes |
| party | bot party, player's party, assist, party window, party lead, party slot, party, party fare, crafting hand-over, party travel, leader watch, stranding, organizer, pull; untagged `TestSpecSoloHealerTrait`, `TestSpecMemberFollowsLeader`, `TestSpecDeclinesClaimedLeader` |
| partybuffer | party buffer, buffer |
| shop | shop; untagged: every spec of `spec_shop_test.go`, `spec_shop_book_test.go`, `spec_shop_sale_test.go` |
| supplytrip | supply trip |
| training | trainer, trainer give-up; untagged `TestSpecTrainerPageOpensSkillList` |
| gear, trade, store, valuables, crafting, duels, market | gear; trade; private store; valuables round; crafting; duel; customer sale |

Tags the table does not name, and where they went: `spot table` (the spot table is fed by the
stay record) to `outcome`; `danger` and `water` to `spots`; `walking` to `walk`; `travel` to `trip`;
`rebuff` to `buffs`; `party match rooms` to `partyrooms`; `session end` and `process stalls` to
`kernel`. The specs of `spec_signs_test.go` are tagged `sevensigns`; `TestSpecEscapeTownGearTrip`
is `trip, supplytrip, gear`.

The 37 `TestSpecOrder...` functions name the packages of their two features and run for a brain
only when both are in its list (`brain-orders.md`); a pair whose two features are one package
(`party lead` and `party window`) names it once, and the spec runs when that package is in the
list. Counts by package are in section 1's table; by layer: kernel 45, base 2, the hunting core
and the always-on 310, supplies 35, town errands 18, party 79, market and trade 13, special 7.

The revision is applied: every `TestSpec` function of the 60 spec files (261 specs) has one
`// Features:` line of package names of section 1 in its doc comment, and `kernel` stands for
`internal/brain`. The counts in section 1's "Specs" column are recomputed from these tags at
this revision, and include the specs added since `7e34b1b`. A spec is selected by its tag per
brain and never skipped by it (`docs/agents/test-strategy.md`).

### Registration per brain (k-contracts, #1155)

The suite runs every `TestSpec` on the present brain. For the new brain it runs the specs
registered in `internal/botclient/spec_brains_test.go` (the kernel's) and the
`spec_brains_<name>_test.go` of each feature (`TestNewBrainSpecs1` to `6`, a sixth each, so that
CI runs them in processes of their own): a spec whose tags are each
`kernel` or a tag of `brain.Tags()`, the tags of the features in the brain's table. A spec
whose feature the brain lacks is not in the list, so it does not run and is not counted as
skipped. `TestBrainRegistration` parses the `// Features:` line of every `TestSpec` (a line may
run on to a second and ends at the period) and fails when the list and the tags disagree, so the
first feature that lands makes it fail until its specs are listed, and so does a spec listed
twice. The brain under a spec is found by the name of the test running it
(`TestNewBrainSpecs<n>/...`), and a spec reaches the other brain only through the one builder of the suite (`newSpecBuilt`), which installs the limits check
whichever brain it builds.

The driver (`driver_test.go`) steps a brain through `botclient.Stepped`, the arms of `Run` as
exported methods: the new brain has them in `internal/brain/step.go`, and `botclient.Stepping`
adapts the present brain. `brain.NewPartial` builds the brain the suite runs: the features of the
table the persona names, without the refusal `New` makes for a set that names a feature the
table lacks, which no spec's configuration (every feature) could pass.

A tag says which features a spec needs, and `kernel` is its subject. Nine specs tagged `kernel`
alone assert a frame that a rule writes, or a registry a feature holds, so they could not pass on a
brain without it; their tags name the feature they need and each registered when it landed:
`TestSpecFirstDecision` (rest), `TestSpecSiegeListsKeepTheBypassGate` (siege),
`TestSpecSwitchFeatureOff` (the features of its rows, with the project last), `TestSpecBrainMetrics`
(kernel, rest, spots, prompts, party, partybuffer, valuables, pvp: it was tagged `walk` as well, a package of
the kernel and no feature, so the tag was dropped, comment only, in the presets lane, #1165, and it registers
in `spec_brains_metrics_test.go`), `TestSpecSessionEndsWith` (orders: a GM's logout),
`TestSpecSessionEnter` (prompts, status), `TestSpecSessionLogoutRefused` (prompts),
`TestSpecSessionReleasesAtEachEnd` (prompts, inspect, orders, partyclaim, spots, store, market,
crafting) and `TestSpecSessionRunReleasesBeforeItReturns` (the same without orders). The kernel's own proof of each row they share is in `internal/brain/contracts_test.go`.

Three more specs were retagged when `chat`, `prompts` and `goal` landed (#1157), because their
bodies need a feature beyond the one their tag named: `TestSpecHunterDeclinesADuel` (the duel
decline is the `duels` row after `pvp`'s reaction to the challenge: `prompts, duels, pvp`),
`TestSpecSessionPrompts` (an exempt partner's trade is `trade`'s and a resurrection is `death`'s:
`prompts, trade, death`) and `TestSpecHunterGoal` (the goal gives way in a fight, which is
`combat`'s `attacked` row: `goal, combat`). Their bodies are unchanged; they register with the last
of their features.

Five specs were retagged when the first third of `pvp` landed (#1157), comment only, so that each
registers with the feature whose rule it plays: `TestSpecHunterGuardStopsTheAttack`,
`TestSpecHunterGuardEscapesTheCast` and `TestSpecOrderGuardBeforeFightCount` (`pvp, guard`),
`TestSpecOrderKarmaFilterBeforeRules` (`pvp, kernel, guard, training`: at karma 0 it clicks the
trainer, the row `train`, so `guard` alone makes it due only once `training` lands) and
`TestSpecOrderPvPAfterApply` (`pvp, combat, playerhunting`: the war-enemy hunt). Their bodies are
unchanged. The second third (the guards, #1157) registered the three `pvp, guard` specs and
`TestSpecOrderKarmaBeforeApply` (below), none changed.

`TestSpecOrderKarmaBeforeApply` was retagged when `death` landed (#1157), comment only, `death, combat,
pvp, guard`: it counts the death to a player (`karmaEvent`, pvp's third), which `death` alone does not
write. Its body is unchanged; it registers with pvp's guard part. The helper `newLogged` of
`spec_orders_death_test.go` builds the new brain too under `TestNewBrainSpecs` (the logger goes in the
configuration the driver hands the builder), as `newSpec` does; the present brain's path is as it was.

`TestSpecInspection` was retagged when `inspect` landed (#1157), because its body asks for the
parts of three features above the inspect, the valuables ledger, a workshop's market state and the
open recipe project (`inspect, kernel, valuables, workshop, project`). Its body is unchanged; it
registers with the last of them, `project`, whose lane also moves its builder from `newSpecOf` to
`newSpecBuilt`. Until then `TestSpecInspectionAnswers` is the inspect's own spec on the new brain:
the request of no rule, the fresh and the stale answers and the answer at the session's end, on the
model alone.

### The hunter's set on the new brain (hunter-live, #1157), with the supplies (supplies-live, #1160), the town errands (town-live, #1161) and the party (party-live, #1162)

`brain.New` accepts `botclient.HunterPersona()`, and the persona the hunter preset builds in `cmd/bots`
(the parts, the travel map's item index, the party and authority hooks): `TestNewAcceptsTheHunterSet` and
`TestNewBrainPlaysTheHunter`. The hunter with supplies is the hunting core and the shop and the supply
trip: `botclient.HunterSuppliesPersona()`, the preset `hunter-supplies` (the parts `farms` and `walks`, the
datapack, the Damage role, weight 0 in the bot parties), `TestNewAcceptsTheHunterSuppliesSet` and the same
test for the preset. The hunter with the town errands is the hunter with supplies and the errands of a bot
in town (`errandsPart`: the class change, the trainer, the gear, the multisell's rental and exchange, the
dyes, the warehouse, the enchanting, the Newbie Guide, the Seven Signs pass and the town hops):
`botclient.HunterTownPersona()`, the preset `hunter-town` (the same parts and weight), and
`TestNewAcceptsTheHunterTownSet`, which also finds each errand's feature wired. It sets no `Persona.Town`
and names no Seven Signs members (`-sevensigns-members` is the `pvp` preset's), so its town hops and its
Seven Signs sign-up never fire as a preset; the live scenarios that play them give the policy
(`TestLiveTownErrands` the town persona's, `TestLiveSevenSignsJoin` its named member). The hunter in a party is the hunter with the town errands and the party (`partyPart`: leading, joining and
following one, the party rooms and the party's buffer): `botclient.HunterPartyPersona()`, the preset `hunter-party`
(the parts `farms` and `walks`, the datapack, the Damage role, weight 0 in the bot parties: a run puts it in bot
parties only by naming it in `-party-weights`), and `TestNewAcceptsTheHunterPartySet`, which also finds the party,
the rooms and the buffer wired. Its persona has the party feature, so it is a candidate of the organizer at any
weight above 0, and it does not refuse a lead, a join or a follow with `ErrNoPartyFeature` (#1123) as the other
hunters' presets do. The hunter at the market is the hunter in a party and the market and the trade
(`marketPart`: the visit at other players' stores and workshops, the demand hunts, the customer sale, the trade's
hand-overs and the party's fares): `botclient.HunterMarketPersona()`, the preset `hunter-market` (the same parts, the
Damage role and weight 0), and `TestNewAcceptsTheHunterMarketSet`, which finds the market and the trade wired with the
party's and the trade's hooks of the fares set. Its persona has no store, workshop, crafting, project or valuables, so
it sells no recipe scroll (the project, which sets `Hooks.PostScrollSale` and `ProjectOpen`, is not in its set) and opens no
store; its trip's `Hooks.SaleTown` is the market's, the customer sale's item half (#1163); the market board (`BrainConfig.Market`) is the run's store registry, which exists only with `-workshops`; the
new brain takes `-workshops` now (the workshop preset is one it plays, #1165), and what it reads of the board is
`StoreRegistry.Snapshot` and `StoreRegistry.Town` (read in `internal/brain/market/board.go`; `docs/new-brain/market.md`).
The hunter at the clan's crafting is the town hunter and the clan member's and the crafting's two features (`clanCraftPart`:
`craftingPart` without the recipe project and the workshop, which have entries now and are not in this set): `botclient.HunterCraftPersona()`, a
persona with no preset (the crafter's cycle, the clan invitation and the member option are the scenario's: the
crafter's and the clan member's live scenarios, `docs/new-brain/live-craft.md`), and `TestNewAcceptsTheHunterCraftSet`.
The store's, the valuables' and the CP store's live scenarios need no persona of their own: they play the scenario's persona with the
new brain's session (`docs/new-brain/live-store.md`, `TestNewAcceptsTheStoreLivePersonas`).
**The seven presets (#1165).** `brain.Supports` accepts the persona of every preset of the catalog: the
seven of the panel (farmer, support, town, merchant, crafter, workshop, pvp) and the hunters after them:
`TestNewAcceptsEachPreset` (`internal/brain/presets_set_test.go`) builds each with `New` and `Session`, and
`TestNewBrainPlaysTheHunter` (`cmd/bots`) asks the same of the persona the catalog builds, and refuses only the
fake `lacking` preset. A preset names a feature the table lacks no more, so `-brain new` and
`-brain-new-share` refuse none of them at start. Every preset names the new brain (`TestEveryPresetPlaysTheNewBrain`;
the owner's decision on #1165 of 2026-12-28): the present brain stays selectable by `-brain present`, by a split of the
fleet (`-brain-new-share`) or, in `bots ui`, by naming the preset (`-preset-brains`, the `preset_brains` setting), until
#1168 deletes it. Every spec whose tags
the table covers runs on the new brain (`TestNewBrainSpecs1` to `6`, registered by `TestBrainRegistration`, the
limits check on each as on the present brain).

Registration at this revision, by the script that reads the `Features:` line of every `TestSpec` against
`brain.Tags()` and the registered list (the figures `TestBrainRegistration` holds): 944 `TestSpec` functions,
56 tags in the table beside `kernel`, 944 registered by their tags, none unregistered, and
`newBrainWaiting` is empty and stays, with its guard. The lists that stood here (the specs waiting on the
arena, the recipe project, the siege, the workshop and `walk`) are done: each registered with its feature
(`spec_brains_<feature>_test.go`), and the notes of those lanes are the record of what each did.

The errand tables of `spec_errands_test.go` are one test for each errand (the trainer with the bot of no
errand, the supply trip, the store, the shop, the hunter), so a row registers with its own errand's feature:
`ErrandStatusShop`, `ErrandStatusSupply`, `ErrandStatusTrainer` and `ErrandStatusStore` are registered. The hunter's `ErrandPartyInvitationHunter`, `ErrandStatusHunter` and `ErrandTradeRequestHunter` are
registered with `trip` (`spec_brains_trip_test.go`) and `trade`.

The seam of a session on the new brain is `botclient.SessionBrain` (the one method, `Run`) and
`SessionBrainFunc`, the constructor that may refuse, set as `BotConfig.NewSession`; it wins over
`BotConfig.NewBrain`, which stays `BrainFunc` returning `*Brain` for the driver and the spec suite. A
refusal ends the bot with `ErrBrainRefused` and no second login: the check is made at start,
`brain.Supports(persona)`, by `bots swarm` (the persona and `-workshops`' preset) and by `bots ui` (each
run and the panel's preset check). `-brain present|new` overrides the preset's own brain of every bot for one run
(`preset.brainName` is the profile's choice, the new brain for every preset; `preset_brains`, `bots ui`
only, names single presets' brains over it and under `-brain`), and
`-brain-new-share S` splits the fleet instead, S of the bots on the new brain and the rest on the present
one, drawn by account (`brainDraw`, `cmd/bots/brain_share.go`): the two do not combine, the same account plays the same
brain on every start, restart and restore, and with a share above 0 every preset of the run must be one
the new brain plays (the checks above run for every preset, whatever an account draws). With a share strictly between 0 and 1 the bot party organizer keeps the two halves out of each other's parties (`Candidate.NewBrain`, `docs/parties/composition.md`, "Halves of a split run"); the spots, the market and the ground stay shared. There is one swim-out
gate for the process: the new walker takes `botclient.SwimOutGate()` (#1353).

## 3. The contracts and where each is kept (gate item 7, first point)

| Contract (BT4, `brain-orders.md`) | Where the new brain keeps it | What proves it |
| --- | --- | --- |
| `handle` before `World.Apply`: the 14 hooks and the captures (`inParty`, `member`) | The kernel's event lists, one file: each kind's `before` list starts from the template (section 4) | `TestSpecOrder...BeforeApply` (11), `TestSpecOrderEnteredDeadBeforeDeathRecord`, `TestSpecOrderSpotJoinAfterApply` |
| `handle` after `Apply`, before the switch | Each kind's `after` list, from the template | `TestSpecOrder...AfterApply`, `TestSpecOrderMeterBeforeCombatState`, `TestSpecOrderMeterBeforeStayEnd` |
| The switch's orders (spoil and corpse around `castRefused`, `castAt`'s clear, the gatekeeper flag, the reverse on `Die`) | The per-kind lists; `castRefused` a derived event emitted in the `SystemMessage` list at today's place | `TestSpecOrderSpoilBeforeCastRefused`, `...CorpseBeforeCastRefused`, `...StandCasterBeforeCastEnd`, `...OnceCastBeforeCastEnd`, `...GatekeeperFlagBeforeTripEnd`, `...CorpseBeforeSpoilOnDie`, `...DeathLogBeforeSpotLeave` |
| Values from hook to hook (`pvpAt`, the penalty mark, the gatekeeper flag, `enteredDie`, the captured membership) | Fields of the per-event record (`facts.Record`), owned by the kernel, reset for each event | the same specs |
| The tail (`reactAt`) | The record carries `pvpAt`; the kernel arms `reactAt` after the lists | `TestSpecOrderPvPAfterApply` |
| `decide`: the table chosen first, then 18 calls before the first rule (17 counted, and the ground-pile line's `groundLogTick`, #1391), 3 that matter | The kernel's rule file: the store fact chooses the table; a `before` list in that file, in today's order, of entries features supply; the two filters (karma, stays) are entries that return a skip set, computed before the rows | `TestSpecOrderJoinTripBeforeFollowTrip`, `...KarmaFilterBeforeRules`, `...BufferStaysBeforeRules`, `...PlayerTownBeforeRules` |
| The rule table: order, names, attribution, first match wins, the stop column | The kernel's rule file, one list of names under the comment of its order; rows supplied by features; a row's `stop` is the feature's stop call | the rule names the specs assert (every `want`), `TestSpecSessionReleasesAtEachEnd` (not run on the new brain until its features land); the kernel alone: `internal/brain/contracts_test.go` (`contractProofs`) |
| `send`: the pacer and `out.Send` before any record; `guardSent` before `fightSent`; the rest free | The kernel's `sent` list in one file, after the pacer and the writer (section 4) | `TestSpecOrderSendBeforeRecord`, `TestSpecOrderGuardBeforeFightCount` |
| `wake`'s calls around the three (`tidyPartyClaim`, `resolveOrder` before; `standDieCheck`, `publishStatus`, `send`, `edgeCross` after) | The kernel's wake, in that order; `tidyPartyClaim` from `partyclaim`, `resolveOrder` from `orders`, `publishStatus` from `status`, `edgeCross` from `walk` | the order and session specs; `brain-orders.md` names them outside its lists, and the kernel's PR adds their rows |
| The limits | The present pacer's code (`botclient`, NB9 exports it); every frame through the kernel's one `send`; the driver's check on every spec; the guard under the sender (NB9) | `spec_limits_test.go`, the driver's frame check |
| How a session starts and ends | The kernel's `Run`: nil and the same four errors (exported by NB9), the releases (the rule table's stop column and the end list) before it returns, the first decision on entry | `spec_session_test.go` (13), `TestSpecFirstDecision*`; the specs that need a feature are not registered on the new brain, so the kernel alone: `internal/brain/contracts_test.go` (`contractProofs`: #1090) |
| What the process reads | `status`, `inspect`, `outcome`, `usemeter` (always on); the metric names through the same `botmetrics.Bot`; the log records in the features that write them today (the death record in `death`, the trainer's give-up in `training`, ER1's line in `errand`) | `spec_process*_test.go` |
| What an errand under way blocks | The errand fact (`facts.Errand`: which errand, under way, a town errand, its NPC visits), held by the kernel as the list of the errands (`internal/brain/errands.go`; NB6's interface, one implementation for every errand) and computed from it when read (`docs/new-brain/errand.md`), read by the party, the trade, the status | `spec_errands_test.go` tables |
| Exclusive states (duel, private store, bot party) | Facts: `facts.Duel` (pvp), `facts.Store` (store), `facts.BotParty` (party), each with one definition | `TestSpecStateBotParty` and its kin; BT4e (#1092) adds the rest |

## 4. Events, decisions and sends (NB3, NB4 and the spike)

NB3 stands: two lists per event kind, `before` and `after` `World.Apply`, in one file, filled with
handler names the features supply. The spike's findings change it as follows.

1. **The template is larger than five places.** Thirteen handlers run on every kind, in seven
   slots: the meter, the walker's answer, the party captured before `Apply`, `enteredDead`, the
   death penalty mark and its log, the trail, `pvpEvent`, the fight meter, the party's end, the
   spot weight, the stay and the tail. The template is that list of seven slots; every kind's two
   lists start from it, so a kind added later holds all seven.
2. **A template entry that also does work of one kind is split.** The every-kind part stays in
   the template slot; the one-kind part (`meterEvent` on `InventoryUpdate`, `deathLog` on `Die`,
   the walk answers) becomes an entry of that kind's list at the same slot, so the order is the
   same.
3. **A derived event takes no template.** "Every kind" is every kind the server sends; a derived
   event runs only its own list, at the point it is emitted.
4. **Each handler declares the kinds it reads,** and a kernel test holds the lists to the
   declarations: a handler on a list for a kind it does not declare, or missing from one it does,
   fails.
5. **Conditions around a group of calls** (the bot's own cast; its own teleport with or without a
   loading screen) become derived events: "own cast answered" and "own warp", emitted by `combat`
   and `walk`, each with its list. A guard per handler is used only where one handler alone
   carries the condition.
6. **The arm's inline writes** become named handlers with an owner: `engaged`, `opened`,
   `castAt`, `tries` in `combat`; `unseen` in `combat` (from `cast_sight.go`).

Also from the spike: `enteredDie` is a field of the record; `castRefused` is a derived event; a
session's end sets the record's stop flag, which ends the list and the batch.

**`decide`.** The 17 calls are a `before` list in the rule file, in today's order. Three orders
matter (`brain-orders.md`), all specified; the rest are free. The filters are entries that return
a skip set, so a row is skipped only through them.

**`send`.** One `sent` list in the kernel's send file, run after `pace.allow` and `out.Send`, with
`pace.sent` and `metrics.Sent` first. Each entry declares the action kinds it reads, as handlers
do, and the same test holds it. Two orders matter (`guardSent` before `fightSent`, and the record
after the send), both specified. No form for `send` was tried by the spike; the kernel's PR is
its first test.

## 5. Crossings: what replaces each (gate item 7, second point)

### Method

The input is ME1's crossings at `7e34b1b` (main when #1281 revised the map): 588 ordered pairs of
packages (2,454 call, 1,104 read and 496 write places), one call-connected group of 49 packages,
150 shortest cycles, 117 of them mutual pairs. Since #1281 the analyzer's features are section 1's
packages (`testdata/crossing_features.txt`, which names each one's files), so a pair of
`brain-crossings.md` is a pair of packages. The map is by file name, and D72 keeps every rule body
in its file while two brains exist, so the analyzer divides a package only as far as it is files of
its own:

- **Measured apart, by file:** `deathpenalty` (`deathpenalty.go`), `partyclaim` (`partyclaim.go`),
  `partyrooms` (`partymatch.go`), `olympiad` (`pvp_olympiad.go`), `partypvp` (`pvp_party.go`),
  `arena` (`pvp_arena.go`), `siege` (`pvp_siege.go`), `playerhunting` (`pvp_finding.go`) and
  `duels` (`pvp_party_duel.go`).
- **`duels` is the one file only.** The duel code of `pvp_world.go` (`duel`, `inDuel`, `duelFoe`,
  `ruleDuel`, `takesDuels`, `declineDuel` and their helpers), `pvp_ground.go` (`duelGroundOK`,
  `duelClearOK`, `duelHeld`, `duelGroundStop`), `pvp_counters.go` (`DuelResult`, `duelDecided`) and
  `pvp_finding.go` (`heardDuel`, `duelReady`, `duelGround`, `duelBlocked`, `mayDuel`, `foeMayDuel`,
  `answerDuel`) stays in those files, so it is counted to `pvp` and to `playerhunting`, and its
  crossings are rows of those two. The M18 PR that moves it to `duels` checks their rows for the
  duel names.
- **Not measured apart: `prompts`, `goal`, `idle`.** They are `rulePrompt`, `ruleGoal` and
  `ruleIdle` of `rules.go`, a kernel file, so the tables count them to the kernel (so is `ruleDead`,
  `death`'s). A function-level run of the same analyzer, a throwaway patch of `crossings_test.go`
  not kept (the map names files), gave their places by hand, in "Prompts, goal and idle" below.

Every place of the tables gets one resolution by these rules; the counts are of places, summed by
script from the regenerated tables and the lists below:

1. **Inside** one package: no crossing is left, and the analyzer lists none, apart from 8
   places of `castOn` and `flee`, which this section gives to `combat` (below). The earlier map
   listed 4,233 places at this commit, between measured features; the revised one lists 4,054, all
   between packages.
2. **View:** a call that reads only the world model, the configuration, the build and game data
   moves into `view` (589 places, 125 functions).
3. **Kernel:** a feature's use of the kernel's files moves to `kit` or becomes a fact (215
   places; the table below).
4. **Down:** a package uses a lower one by its exported methods; a field read becomes an accessor
   and a field write a method of the owner (2,447 places).
5. **Up**, from a lower package to a higher one, by what the place does:
   - a read, or a call that changes nothing but a cache: a **fact** the higher one publishes (492);
   - a question about what the bot keeps or wants (keeps, wants, valuables, junk, upgrades): an
     entry of NB7's **needs list**, each with the feature that asked (68);
   - a call that changes the higher one's state and returns nothing the caller uses: a **derived
     event** the higher one handles (184);
   - a call that changes its state and returns an answer the caller uses in the same step: a
     **small interface** declared by the caller and wired by the kernel (D71) (51 places, 40
     methods, 34 interfaces, listed below).

The class of a name is the first resolution's where it had one (by pair, else by name). The
names that are new (the PvP modes') are classed by the same rule: a call that returns nothing is an
event (`unableSeen`, `siegeEvent`, `arenaEnd`, the `...Seen` handlers); one that returns an `Action`
the caller runs is an interface (`partySleep`, `answerDuel`); the rest read.

Which call reads only, changes a cache, or changes state is an *estimate*: a scan of each
method's body for assignments through its receiver or the brain and of the calls it makes, with
the caches named (`built*`, `gearVal`, `gearModel`, `towns`, `fares`, `members`, `board`,
`pvpMix.version`, the pacer's refill). Spot checks: `worn` is a read with a cache; `preparing`
disarms its gate lazily and is read as a fact the owner keeps current; `errandRunning` and
`onErrand` are the errand fact (NB5); `gearModel.value` writes only its memo (`gear_model.go`), so
it is a fact although the scan's transitive writes reached the world through names it shares with
other methods. A PR that writes a pair checks its rows and, where a row is
wrong, amends this section.

### Prompts, goal and idle

Their rule bodies stay in `rules.go` (D72), so the tables above count them to the kernel. The
function-level run found 16 places in them (12 calls, 4 reads), resolved here by hand and not in the
totals above:

| from | to | places | resolution |
| --- | --- | ---: | --- |
| prompts | view | 2 | `Brain.slotAnswer` and `Brain.workshops`, two of the 125 |
| prompts | party | 1 | fact: `Brain.strandLeft` (whether the bot left that leader's party as stranding it) |
| prompts | partyrooms | 1 | interface: `Brain.answerRoomInvite` (its answer is the action this step sends) |
| prompts | trade | 1 | interface: `Brain.ruleTrade` (an open trade holds the bot; its answer is the action) |
| idle | combat | 2 | down: `Brain.turnAround` |
| idle | walk | 6 | down: `Brain.goTo` (2) and the walker's `dest`, `purpose` and `status` through accessors |
| idle | kernel | 3 | `kit`: `Brain.toggle` (2); `Brain.driftPoint` (1) moves with `idle` |
| goal | — | 0 | nothing: `ruleGoal` selects nothing of another package |

`prompts` is in layer 1 and the three it calls are higher (`party`, `partyrooms`, `trade`), so its
two interfaces and its fact are upward places of its own; with them the D71 list has 36
interfaces and 42 methods. Each of the three features' own prompts (the party invitation by
`party`, a room's by `partyrooms`, a trade's by `trade`) would remove both interfaces if the
feature answered its prompt itself; this design keeps `prompts` one rule, as the play table has
it, and leaves the choice to the M18 PR of `prompts`.

### The order of the groups

NB10's list (and #1159's) is the order of the groups used here: supplies, town errands, party,
market and trade. ME2's table (`rule-decisions.md`) ranks the groups by their
decisions, party first, and is no order of layers. The upward places the layers leave between the
four groups under each order (the places from the hunting core up into the four groups are counted
too; they are the same under every order; the places of `view` and of the kernel are left out):

| Order | Upward places |
| --- | ---: |
| supplies, town errands, market and trade, party (fewest) | 728 |
| supplies, town errands, party, market and trade (NB10's list, used here) | 737 |
| party, supplies, market and trade, town errands (ME2's) | 805 |
| party, market and trade, town errands, supplies (most) | 859 |

NB10's order costs 9 places more than the cheapest and 68 fewer than ME2's, each place a fact, an
event or an interface instead of a call. The choice is the document's own and the owner's to
change: the design works either way, since a crossing is resolved by the layer order whatever it
is. Changing the order moves rows between "down" and the up columns of the tables below; the
import graph and the upward pairs of this document were counted under ME2's order and are not
re-derived here: the first PR that writes a pair re-reads its row against the layers of section 1
(an import of `party`, `partybuffer`, `trade` or `market` from `shop`, `supplytrip`, `training`,
`warehouse`, `gear`, `enchant` or another town errand is now upward, and a pair of the other way
round is now a call). The order inside each layer is the one the search found for the layers of
ME2's order, kept as it was: a package's place inside a layer depends only on the pairs of that
layer, which moving whole layers does not change (an assumption, not a new run: the search is no
script of the repository).

The packages the analyzer now measures apart take their place in the order by a search over single
moves inside their layer, as the rest did: `deathpenalty` and `partyclaim` after `corpse`, then
`prompts`, `goal` and `idle` (by hand, last of the hunting core), `partyrooms` after `party`, and
the six PvP modes after `store`, in the order `duels < olympiad < playerhunting < partypvp < arena <
siege`. The mode packages are layer 6, as section 1 gives them, so the places of `pvp` into a mode
are upward (a fact or an event) and a mode's use of the lower groups is down.

### The graph after the resolution

No cycle is left between packages: every import goes down a layer or to a package before it in
the order. The graph of calls (an import for a command) and of reads (an import for a query or a
field) the resolution leaves, the kernel apart (it imports every package), and every package also
importing `facts`, `kit` and `view`:

| package | calls (imports for a command) | reads (imports for a query or a field) |
| --- | --- | --- |
| siege | walk, combat, spots, pvp, olympiad, playerhunting, view | party |
| arena | walk, errand, combat, spots, status, trip, pvp, supplytrip, gear, playerhunting, view | party |
| partypvp | walk, combat, orders, pvp, partybuffer, playerhunting, view | — |
| playerhunting | combat, spots, pvp, partyrooms, duels, view | orders, party |
| olympiad | errand, combat, pvp, view | classchange |
| duels | orders, pvp, view | partybuffer |
| store | errand, orders, shop, trade, market, gear, multisell, crafting, valuables, workshop, view | trip, warehouse, dyes, newbie, training, classchange |
| project | errand, spots, trip, party, shop, supplytrip, trade, market, warehouse, gear, clan, valuables, view | workshop |
| workshop | walk, spots, status, trade, market, warehouse, gear, enchant, multisell, crafting, clan, view | shots |
| valuables | walk, shots, shop, trade, market, warehouse, gear, view | enchant, crafting, clan |
| clan | usemeter, shots, shop, warehouse, gear, view | crafting |
| crafting | chat, orders, party, shop, warehouse, multisell, view | — |
| classchange | errand, training, view | — |
| training | walk, errand, spots, party, shop, view | orders |
| townhops | errand, spots, status, trip, enchant, view | — |
| sevensigns | walk, errand, pvp, shop, multisell, view | — |
| newbie | errand, view | — |
| multisell | walk, errand, shots, shop, market, gear, view | orders |
| enchant | combat, party, gear, view | — |
| dyes | errand, shots, pvp, shop, gear, view | — |
| gear | errand, spots, status, trip, shots, pvp, loot, shop, supplytrip, market, warehouse, view | usemeter |
| warehouse | errand, loot, party, market, view | — |
| market | walk, errand, spots, trip, usemeter, shots, pvp, death, shop, supplytrip, trade, view | — |
| trade | walk, status, party, shop, view | — |
| supplytrip | walk, errand, spots, status, trip, usemeter, shots, loot, deathpenalty, party, shop, view | death |
| shop | errand, usemeter, buffs, shots, loot, party, view | — |
| partyrooms | errand, party, view | trip, pvp |
| party | walk, errand, combat, spots, rest, chat, orders, status, trip, usemeter, pvp, death, loot, partybuffer, view | — |
| partybuffer | walk, combat, rest, servitor, orders, pvp, view | — |
| idle | combat, walk, view | — |
| goal | — | — |
| prompts | view | — |
| partyclaim | — | — |
| deathpenalty | combat, usemeter, view | — |
| corpse | combat, pvp, view | spoil |
| loot | walk, combat, usemeter, shots, pvp, view | — |
| farming | combat, spots, servitor, pvp, death | — |
| death | walk, spots, servitor, orders, pvp, view | — |
| pvp | walk, combat, spots, usemeter, view | shots |
| shots | usemeter, view | — |
| buffs | combat, spots, rest, servitor, usemeter, view | — |
| usemeter | outcome, view | — |
| trip | errand, spots, status, view | — |
| status | walk, spots, view | orders |
| orders | spots, chat, inspect, view | — |
| outcome | spots, servitor, view | — |
| inspect | errand, spots, view | — |
| chat | view | — |
| spoil | combat, view | — |
| servitor | combat, spots, rest, view | — |
| rest | combat, spots, view | — |
| spots | walk, errand, combat, view | — |
| combat | walk, view | — |
| errand | walk, view | — |
| walk | view | — |
| view | — | — |

Today, on the same packages, the reads alone have 21 mutual pairs and the calls 98
(the 125 functions of `view` left out); ME1's call graph is one group.

### What features take from the kernel's files

| Name | Places | Used by | Becomes |
| --- | ---: | --- | --- |
| `Brain.build` | 66 | combat, spots, rest, servitor, spoil, outcome, status, pvp, death, corpse, partybuffer, party, shop, gear, dyes, training, classchange, playerhunting, partypvp | fact (the build) |
| `holds.held` | 34 | combat, spots, trip, pvp, party, partyrooms, shop, market, warehouse, multisell, newbie, sevensigns, townhops, training, workshop, playerhunting | `kit` |
| `Brain.toggle` | 31 | walk, errand, combat, spoil, pvp, death, farming, loot, corpse, partybuffer, party, supplytrip, market, store, olympiad, playerhunting, partypvp, arena, siege | `kit` |
| `holds.set` | 21 | combat, spots, trip, pvp, party, partyrooms, shop, supplytrip, market, warehouse, multisell, newbie, sevensigns, training, playerhunting | `kit` |
| `alarm.at` | 13 | chat, partybuffer, party | `kit` |
| `holds.prune` | 8 | combat, spots, pvp, party, partyrooms, market | `kit` |
| `Brain.stepState` | 7 | combat, pvp, partypvp | `kit` |
| `Brain.buffWeapon` | 5 | partybuffer | `kit` |
| `alarm.armed` | 4 | chat, partybuffer, party | `kit` |
| `logoutState.requested` | 3 | inspect, orders | kernel; event "logout ordered", fact for `inspect` |
| `rule.name` | 3 | party | fact of the decision |
| `Brain.requestLogout` | 2 | orders | kernel; event "logout ordered" |
| `Brain.wornKind` | 2 | combat, pvp | `kit` |
| `buildKey.class` | 2 | pvp, gear | fact (the build) |
| `holds.extend` | 2 | spots, party | `kit` |
| `logoutState.commanded` | 2 | orders | kernel; event "logout ordered", fact for `inspect` |
| `Brain.send` | 1 | inspect | an action the kernel sends |
| `buildKey.level` | 1 | gear | fact (the build) |
| `buildKey.role` | 1 | gear | fact (the build) |
| `buildKey.servitorLines` | 1 | gear | fact (the build) |
| `logoutState.pending` | 1 | inspect | kernel; event "logout ordered", fact for `inspect` |
| `rule.stays` | 1 | party | fact of the decision |
| `stepState.breaking` | 1 | pvp | `kit` |
| `stepState.interrupt` | 1 | pvp | `kit` |
| `stepState.peel` | 1 | pvp | `kit` |
| `stepState.player` | 1 | combat | `kit` |

`Brain.build` and `buildKey`: the build is a fact the kernel computes once per decision and event
(today's cache). `holds`, `alarm`: types in `kit`. `Brain.toggle`, `stepState`, `buffWeapon`,
`wornKind`: `kit` functions over the world and the build (they read no feature's state).
`logoutState` and `requestLogout`: the kernel owns the logout; `orders`
emits "logout ordered", and `inspect` reads a fact of it. `rule.name`, `rule.stays`: facts of the
decision (the rule that holds, the stay filter). `Brain.send` from `inspect`: the answer is an
action the kernel sends like any other, attributed to the panel's inspect.

Two methods take an owner the measurement does not give them, and the tables of this section count
them there:

- `Brain.flee` and `fleePoint` (`rules.go`), with the `fleeing` run of `brain.go`, are `combat`'s:
  flee orders the servitor out (`servitorStop`), casts the kit's Flee skill (`castOn`), and walks
  (`goTo`), so it is no `kit` function. `combat` calls it from its own rows (critical, outnumbered,
  attacked), and `pvp`'s break-off calls it down. What it reads above `combat` is a
  `combat.Hooks` field of the feature that owns it: `ServitorStop` (the servitor's stop order,
  answered with the frame; none while servitor is off) and `KarmaLine` (`pvp`'s karma margin).
- `Brain.castOn` (`support.go`) is the cast action every caster uses (stand, wait out a cast,
  `sightWalk`, select, cast), not a party buffer's service: it moves down into `combat`, its lowest
  user, where `castPending` and `sightWalk` already are. `servitor`, `pvp`, `party` and
  `partybuffer` call it down, and a brain without `partybuffer` still casts.
- The walker and the sit/stand toggle are no entry of the table (`walk` has no feature), so the
  kernel builds one of each per brain (`internal/brain/walker.go`) on the first call of `walker`
  and `sitStand`, from the `wire` of the first feature that takes them (`combat`), and registers
  what the kernel calls on the walker once (the template's `walk`, the call `walkAsked`, the hook
  `walkSent`, the wake source). The walker's hooks to features above it (`Karma`, `Siege`,
  `StoodAt`, `Dry`) are late bound: the feature that owns the fact sets its field of `walkHooks`
  in its own `wire`. `combat`'s own upward facts are `combat.Hooks`, which each feature above sets
  for its fields through `Combat.Hooks()` in its `wire`; a nil field is that feature off, and the
  comment on the field gives the answer. With `pvp` wired it sets `Hooks.Fight = pvp.Fight` (`feature_pvp.go`); in a set without `pvp`, `combat` answers `mayFight` for a
  player by the party, channel and bot-marker rules and the flagged-player rule of its persona.
  That fallback leaves out what the present `fightRule` adds with the PvP modes on: it does not
  refuse a clan mate or ally (`Object` carries no clan ids), does not fight a player of the bot's
  arena for being in it, and never fights a flagged owner's summon. Combat's rows must not run
  against players in a set without `pvp`'s `Fight`.
- The rows of combat's second half (critical, heal, outnumbered, attacked, with the fight and the
  flee they run) were counted to the kernel's rule files in the measurement, so the pairs they call
  upward were in no row of the table below. They are `combat`'s (`rules.go`, `fight.go`, `flee.go`,
  `support.go` of the package), and each upward name is a `combat.Hooks` field, set by the feature
  that owns it, with its off answer on the field: `Escaping` (supplytrip: false), `PvPFoe`,
  `FirstSummon`, `KarmaLine`, `SupportAllowed`, `PoleHeld`, `PoleReposition`, `SwingHeld`,
  `SelectPending`, `MeleeInRange` and the pvp layer's `PkFightBack`, `PvPCast` (pvp: false, none,
  or the plain rotation), `InOlympiad` (olympiad: false; `OlympiadFoe` is the drawn opponent, a
  different moment), `DefendTarget` (party: none), `AssistTarget` (partybuffer: none),
  `LootQueued` (loot: false, so a stance with nothing to fight holds the turn as the present row
  does), `ServitorOrder`, `ServitorLeading` and `ServitorStop` (servitor: none; the servitor's
  state builds the frame, so they answer with the action, and the first measurement's fact
  `servitorStop` has no type), `RestWithheld` (rest: false). `partyFoe` is the one D71
  interface (`Hooks.PartyFoes`, none while partypvp is off). `partySkillHeld` is no hook: combat
  works it out from `SupportAllowed` over the members within `partyBuffReach`, so a party heal near
  a flagged mate waits with pvp off as well (the off answer of `SupportAllowed` is the persona's
  `PvPPolicy.MaySupport`; a nil `*pvp.Pvp` has no persona and fails closed, a clean player only, so
  a caller with pvp off asks the policy itself). `unfought` asks `mayFightKind`, the fallback of `Fight` below, for what
  the present code asks `fightRule`. The record of the items the bot used (`usedAt`, which the
  potions' reuse reads) is `combat`'s, written by the sent hook `usedAtSent` and read with
  `Combat.UsedAt`; the other readers of it (buff potion, death penalty, pvp's items) call it down.
  `rng` for the side step, the disengage and the flee heading is the kernel's, passed in
  `Deps.Rand`.
- `rest` (`internal/brain/rest`, `feature_rest.go`) is the rule "rest", its levels, the party's rest
  rules and the causes. It takes the sit/stand toggle from the kernel (`sitStand`, the one window)
  and combat's `SitDown` for the sit with the toggles off and Relax first; a persona that names rest
  and not combat sits with the plain toggle, and `knowsAttackSkill` is read from the build and the
  world, not from combat, so such a persona still sits under its reserve. The held spot, `fitMargin`
  and `spotInput` are `spots.Farm`, `Spot`, `FitMargin` and `SpotInput`; the crew is spots'
  `Hooks.Crew` (party), read when it is called. What it takes from features above it is
  `rest.Hooks`, each nil field the feature off: `BuffsMembers` and `RebuffCost` (partybuffer: no
  rebuff stand level), `LeaderEngaged` (the owner of the assist plan, party or partybuffer: false;
  the present `leaderEngaged` reads the plan `leaderHit` keeps, so that owner implements it with the
  same rule: a hit or cast of the leader on a creature the bot may fight within `AttackerWindow`,
  the bot in a bot party whose leader is the one it assists) and `FarmSpell` (townhops'
  `townRota.farm`: false, so a rotating bot with spots stays in its town spell until townhops is
  wired; a persona with no spot registry is in its town spell as the present brain has it). `Slot`
  is the party slot, the kernel's `view.Slot`. What it gives is `Withheld` (combat's
  `Hooks.RestWithheld`, set by the entry), `Resting`, and `Keep`, the way crafting starts the rest
  it keeps (`resting` set with no hold of the rule's own). The rule is counted by its cause where the
  rule is: the entry wraps the row, so the causes of a preset add up to its "preset/rest" with no
  kernel slot (the first row to match is the decision).
- `orders` (`internal/brain/orders`, `feature_orders.go`) is the panel's commands and the GM's
  whispered ones: the handler `heard` of `CreatureSay` (which the chat's shim held until it landed:
  chat's `Heard` takes the whisper that is no command), the mail arm, the verdict arm, the standing
  order at the session's start, the wake's `resolveOrder`, the sent hook `orderReplySent` (a
  withdrawal or an answer to an invitation ends the withdrawal waiting, a frame of the reply's kind
  clears the reply; the party's `leavePartySent` stays the party's) and the rows `command` (both
  tables) and `stay`, which the always part supplies for every set. A persona that names no panel
  orders has the rows, idle, and nothing else: the mail is refused (`ErrNoCommands`) and `heard` is not
  registered, so a persona with chat and no panel orders gets no whisper reply on the new brain
  (the present brain runs `heard` for every persona), and a party without panel orders sends no
  withdrawal or reply either (`peek` answers nil to the party's `Reply` and `Withdraw`; the present
  rows run for every persona): the party has landed and left it so (`feature_orders.go`), a difference of the brains. The panel's lead and join
  drop the standing order in the orders (stay, roam, follow, assist, the pending follow, the link's
  order; the reply and the withdrawal are kept) before `SetSlot`, which sets the slot, the leader or
  members it names and the spot's reweigh and clears none of that. `go` is `spots.GoTo`, the claim and the visit
  write that were `goToSpot`; with spots off it is `ErrNoSpots`. The logout is the derived event
  `LogoutOrdered{Commanded: true}`, emitted from the mail and the verdict arms (outside an event list:
  its list is the kernel's one handler). Each upward call is a field of `orders.Hooks`, nil the
  feature off, set by its owner with `peek[*orders.Orders](b, "orders").Hooks()`: party
  (`ClearSlot`, `SetSlot`, `Unparty`, `HeardJoin`, `InviteMe`, `DropPlans`; `DropWatch` is death's `ResetWatch`), partybuffer
  (`AssistTarget`, read by `Orders.Assist`, which is combat's `Hooks.Assist`), loot
  (`StayLeavesMateDrops`), supplytrip and townhops (`ToSpot`: the town preparation gate and the town
  spell the present `goToSpot` ended; the present `start` arms the preparation before the standing
  order, the new `starts` run in layer order, so the owner arms it unless a spot is held),
  crafting (`HeardCraft`, `HeardClan`, `CraftOrder`; a craft order of a player who is not the clan
  leader asks the authority through `Orders.Ask`), project (`AbandonProject`), playerhunting
  (`HeardDuel`) and valuables (`WhisperHeard`). What the features above read is `Followed`,
  `Following`, `Assisted`, `Assisting`, `Staying`, `Whispered`, `Standing`, `Withdrawing` and
  `Replying`, and what the party writes is `Reply` and `Withdraw`.
- `servitor` (`internal/brain/servitor`, `feature_servitor.go`) is the rows "servitor" and "summon",
  the orders, the upkeep and the model. It has no `Hooks`: every call the present code makes goes
  down, to combat (`MayFight`, `Attackers`, `Restrained`, `CastPending`, `CastReady`, `CastOn`,
  `EngagedOn`, `OpenedOn`), spots (`Farm`, `Died`), rest (`Withheld`) and view (`SummonFrom`,
  `SkillData`, `Carried`). Corpse's `summonFrom` is no hook either: `view.SummonFrom` is the one
  function, and the corpse feature calls it for `CorpseKit.Summons`. The entry sets combat's
  `ServitorOrder`, `ServitorLeading` and `ServitorStop` (`Stop` is the flee's, a stop with no target
  named) and spots' `Servitor` (`Model`; spots' `SpotMargin` reads it, so outcome and death read the
  margin from spots and nothing is exported for them). The gate is the before-first-rule call
  `summonGate` (`Servitor.Gate`, which writes `Ready`). What the features above read: `UpkeepBlocks`
  and `FreshPull` (farming's pull gate), `Buff` (the rebuff row of buffs and partybuffer, after
  `idleStep` and `sightedBuff`, before `kitRebuff`; its `buffRetry` is a copy of support.go's, and the
  buff records are its own, keyed by servitor and skill), `Life` (the shop's reagent count; a
  `servitor.Reagent{Item, Count}`, so no constructor was added to the surface) and `Ready`. The sent
  hooks are `upkeepSent` (casts) and `servitorSent` (the two orders); the handlers `servitorRefused`
  (1864 holds the orders), `servitorBuffCanceled`, `servitorDied` (the second death within
  `ServitorDeathWindow` at the farmed spot calls `Spots.Died`; the bot's own death is spots'
  `spotDied`, and one Die is one or the other), `servitorBuffStarted` (on `OwnCastAnswered`) and
  `pet` (the log-once of a pet's window).
- `status` (`internal/brain/status`, `feature_status.go`) is the snapshot of `botclient.Status` while
  online: one of the five packages every brain holds, so no feature and no always part. The entry
  supplies the start (a forced publish, after the starts of the layers below, the orders' standing
  order among them) and the after call `publishStatus` (the last of the calls after the rules: it
  takes the rule that held and publishes at most once a second, as `publishStatus(now, false)` does
  before the send). The snapshot is one keyed literal that keeps only the preset, the reconnect count
  and the error of the board's last one, so no field of an earlier snapshot survives (and the fields
  nothing outside the brain reads are never selected on a `botclient.Status`, which
  `TestSpecStatusReaders` would count as a read). The offline `Bot.publish` stays in botclient. Without
  a panel link nothing is published. Spots read `NearestTown` (`Hooks.NearestTown`, set by the entry;
  the trip calls it, too: nil without a travel map, a copy). `NoSpot` is composed here: the gates (a
  member of a bot party that does not lead it, `Hooks.TownSpell`, `Hooks.Preparing`) then spots' `Why`;
  `Stuck` is spots' `Stuck`; `Walk` is the walker's `Failed`, read from the kernel's walker if a
  feature below built one (status builds none). The orders' `Whispered` is read through `peek`; the
  standing order is the link's, which the present brain publishes for every persona. The strings of the
  gates, the stuck text and the five reasons of `noWayOut` are copies, byte for byte, pinned by a
  test. Each upward call is a field of `status.Hooks`, nil the feature off, set by its owner with
  `peek[*status.Status](b, "status").Hooks()`, with the field's value off in its comment: pvp (`PvP`),
  partybuffer (`BuffsMissing`, `BuffsLapsed`), party (`Stranded`, `Carried`, `CarryTrip`,
  `PartyCall`), market (`Demand`, which writes the seven demand fields of the `Status` it is given),
  warehouse (`Stash`), gear (`PaidTowns`), crafting (`Crafter`), valuables (`Ledger`) and project
  (`Project`); and, for the gates and the errand, townhops (`TownSpell`: `rotates() && !rota.farm`,
  which has no side effect, unlike `rotate`, so `spots.Hooks.Rotate` is not reused), supplytrip
  (`Preparing`), trip (`TripActive`; a bot with spots off has no trip to report either) and the errands
  (`Errand`: the first of "train", "classchange", "shop", "dyes", "supply" and "store" (`store.active`)
  that holds, which waits for the kernel's errand fact; the rule's own errands, a private store of the
  world, the trip and the preparation are status's). Two differences from the present brain follow from
  the layer order: the town preparation is armed by supplytrip's start, which runs after the status's
  forced publish, so the first snapshot of a session shows no "preparing" until the first decision; and
  a feature that is off answers its hook's off value where the present brain computes some of them from
  kept state whatever the persona names (stranded, carried, the ledger, the project).
- `outcome` (`internal/brain/outcome`, `feature_outcome.go`) is the spot stay record, always on: the stay
  opens at the bot's first arrival at its spot (`Arrive`), pauses on its own teleport (`Pause`, the handler
  `stayPause` of `OwnWarp`, which the kernel's `ownWarp` emits) and ends when it gives the spot up
  (`End`), which hands the `botclient.Outcome` to the queue and feeds the spot table. The entry sets
  spots' `StayArrive` and `StayEnd`; the template handler `stay` (`Event`) feeds the open stay once the
  world applied each event, and the Die arm `stayDeath` (`Dying`) notes before it whether the bot's own
  death is a monster's. The rule bodies are botclient's `outcome.go` and `spotstay_table.go`, whose kept
  half is the `Outcome` record, its queue and the `SpotTable`. Its `Hooks`: `Fought` (usemeter sets it to
  `Meter.Fought`) and `SummonOwner` (pvp sets it to `Pvp.OwnerName`, its table of summon owners from
  `NPCInfo` titles, which pvp's second third wires with the killer; off, a summon is no player's, so a
  death a summon alone caused is not a monster's).
  The party's crew is no hook of the outcome's own: the model of a margin above 0 reads
  `spots.Hooks().Crew` when the stay opens, which the party sets once. `killer` is a copy over the world
  and `attackerNPC` a copy of the death log's: both read only the world, and the death feature may call
  its own. `Drank(id, n)` is usemeter's call, down. Nothing is exported for the features above.
- `usemeter` (`internal/brain/usemeter`, `feature_usemeter.go`) is the use meter and the supply list,
  always on: the template handlers `meter` (`Accrue`) and `fightMeter` (`Fight`) and the early
  InventoryUpdate handler `meterInventory` (`Spent`). Its `Hooks` replace the D71 row 31 and the shots
  pairs: `Shots` returns the `usemeter.Weapon` of each weapon the shots are bought for (the shots
  feature fills the shot items that charge it, `Shots`, and the one it buys, `Buy`, so `buyShot`,
  `shotsFor` and `shotWeapons` are one fact and botclient's unexported `weapon` is not exported) and
  `PrepArmed` is supplytrip's `townPrep.armed`; off, no shots and a gate that does not hold. What the
  features above read: `Fought`, `Minutes`, `Rate`, `FirstShotRate`, `ShotNeed`, `Targets`, `Supplies`,
  `Short`, `WeightCap`, `TripTarget`, `Wants`, `RefillRow` and `Refills` (rows are `usemeter.Row`, which the
  shop turns into its `buyRow`; `tripCount`, `restockOf`, `soldNear`, `supplyPotion`, `supplyCures` and
  `shotStock` are view's).
- `pvp` (`internal/brain/pvp`, `feature_pvp.go`) landed in thirds (#1157): the first is the world
  model and the fight rule: `pvp_world.go`, `pvp_area.go`, `pvp_sighted.go` and the layer's record
  of `pvp_layer.go`. The template's slot "pvp" is its handler `Keep` (the opponent records, the
  owners and radii of the summons, the war marks, the duel's packets and messages; it returns the
  reaction time, which the entry writes to the record's `PvPAt`); the other features' wake times are
  added with `AddWake` (olympiad, siege and the guards, which `pvpEvent` took the earliest of). It
  sets combat's `Duel` (read at the clock's now, so a stale duel is dropped at the decision, not at
  the next event; `Foe` is `DuelFoe`, which `forced` compared), `Fight`, `StandIn`, `MoveOK`,
  `SameArena`, `CastInRange`, `StepHeld`, `LongCastHeld`, `Archetype`, `SupportAllowed`, `PoleHeld`
  and `PoleReposition`. With pvp on, combat no longer answers by its fallback: the clan mate and ally
  refusal, the arena rule and the flagged owner's summon are the present `fightRule`'s, each branch
  held by a test. What it reads from the features above, from the modes and from its own thirds is `pvp.Hooks`, each
  field with its off answer on it, called where the present code calls the function it replaces:
  `InOlympiad`, `OlympiadFoe` (olympiad), `PartyDuelLive` (duels), `SameField`, `SiegeAlly`,
  `SiegeFoe`, `CombatZone` (siege), `DuelRefused`, `UnableToDuel`, `WhisperDropped` (playerhunting),
  `PartyStrike`, `HealSeen` (partypvp), `BuffedAt` (partybuffer), `PkVictim`, `PkAllowed`,
  `SummonPays`, `FirstSummon`, `PetHealSeen`, `RootCast`, `RootSeen`, `RootResisted`, `GuardClicked`,
  `InterruptEnded`, `DuelDecided`, `DamageHeld` (the second third: guards, break-off, karma; set by
  `Pvp.Wire`, which the entry calls),
  `DuelGround`, `DuelHeld`, `DuelGroundStop`, `GearSeen`, `Event` (the last third: the duel ground and the
  gear's mix table, also set by `Pvp.Wire`) and `Forget`, `ForgetPet`, `ForgetAll` (what partypvp keeps per
  object in sight). What the features above
  read is exported and nil-safe: `Fight`/`Kind` (`FightKind`, the rule that matched, recorded on the
  opponent), `Duel(now)` (a copy with the phase, name, opponent, result) and `DuelRef(now)` (the live
  record the duels feature writes: foes, down, the foe it picked), `InDuel`, `DuelFoe`, `DuelFoeOf`,
  `DuelOpponent`, `Asked`, `SameArena`, `InArena`, `RadiusOf`, `Bystander`, `SummonOwner`,
  `OwnerName`, `Owners`, `Opponent(s)`, `AtWar`, `SupportAllowed`, `SightedFoe` and `SightedBuff` (the
  out-of-combat cast of the Sighted step, through combat's `CastOn`: the buffs row calls it after
  `idleStep`, before `kitRebuff`, and the servitor's `Buff` after it). `skillData`, `skillAt` and
  `partyMate` are `view.SkillData`, `view.SkillAt` and `view.PartyMate`; `killer` is a
  `Pvp` method (the second third, `karma.go`). The cast order (`pvpCast` and what only it calls:
  `interruptCast`, `controlDue`, `kiteWalk`, `kitePoint`, `pvpSteps`) is the second third's
  `PvPCast`, which goes through combat's `TryStep`; `pvpRows` is the last third's `PvPRows`, and `Peels` is
  partypvp's whole body. `StandIn`'s first summon, `StepHeld`'s flag guard and `SwingHeld` are set by
  the second third; `MoveOK`'s duel ground and the duel follow are the hooks above, which the last third sets. `Combat.StepState` is exported for the step gates pvp's own
  steps read. The present brain's `ruleDuel`, `declineDuel` and `takesDuels` are the duels feature's;
  the challenge it answers is `Asked`, and the duel it writes is `DuelRef`.
  The second third (the guards, the break-off and the karma: `guards.go`, `breakoff.go`, `karma.go`,
  `summon.go`, `counters.go`, `cast.go` and the cast order of `pvp_layer.go`) adds the tag `guard`.
  The entry supplies the row `guard` (`GuardRule`, between `escape` and `heal`), the call `karmaTick`,
  the handlers `karma` (`KarmaEvent`, in the `dying` slot of a Die and a DeleteObject, so the bot's
  death reads the attackers before the world clears them) and `castCool` (`CastCool`, the cool time
  of the own cast answered), the sent hooks `guardSent`, `fightSent`, `interruptSent` and `cureSent`,
  `b.edge` (`EdgeCross`, the arena opponent's walk into the swing margin), a `wakeFirst` call
  (`InterruptsDue`) and the guards' wake (`AddWake(GuardWake)`). It sets combat's `PvPFoe`,
  `FirstSummon`, `PkFightBack`, `PvPCast` (the PvP order: item, break-off, kite, then the steps in
  groups through `Combat.TryStep`, the one cast path), `SelectPending`, `SwingHeld`, `MeleeInRange`
  and `KarmaLine`; the walker's `KarmaArea`; outcome's `SummonOwner` (`OwnerName`); status' `PvP`
  (`Status`); and spots' `KarmaWalkFailed` (now `func(spot int)`), whose karma lift is the one spots
  method `Forgive(spots)` (the avoid of those spots, the run of failed walks, the retry wait and the
  spot held). Combat exports what the order reads (`TryStep`, `Forced`, `Disengage`,
  `SpiritshotCharged`, `HealReady`, `PotionReady`, `Sustains`, `Profile`, `Rank*`, `CastTimeout`) and the
  duel's skipped stand points with `walk.Walker.RouteClear` (the walked route against `moveOK`, which
  the present `routeClear` was). New `pvp.Hooks` with their off answers: `FieldHolds` (siege: a point in
  the running battlefield), `SiegeDied`, `ArenaActive`, `ArenaEnd`, `ArenaDied` (the arena trip: pvp
  keeps the five-in-an-hour window), `PartyFight`, `PartySleep`, `Sleeps` (partypvp), `KarmaLifted`
  (set by the entry to `Spots.Forgive`) and `DuelGroundStop` (the last third; it gets whether the
  guards' intention is on the foe). `Pvp.Fighters(id)` is the present `pvpFighters` (the reference
  opponent with the reported profile), which playerhunting reads too. The pvp's per-object `Forget*`
  hooks stay free: the second third's per-object state (`petHeals`) is dropped in `Keep` itself.
  Pacing: the guard sends one Esc per cast and one disengage move; the kite is one walker segment a
  decision; an interrupt, control or DOT cast waits for the cast timeout, the skill's reuse and the
  frame pacer; a CP potion or cure is bound by the items' 500 ms reuse and the pacer.
  The last third (`ground.go`, `cpstock.go`, `mix.go`, `rows.go`: `pvp_ground.go`, `pvp_cpstock.go`, the mix
  table of `pvp_gear.go` and `pvpRows`) sends nothing and starts no goroutine. `Pvp.Wire` sets
  `DuelGround` (the step keeps off forbidden ground and clear of aggressive monsters: both of the
  present `duelGroundOK` and `duelClearOK`, which `MoveOK` and the kite read), `DuelHeld`,
  `DuelGroundStop` (its `intent` argument is the guards' intention on the foe), `GearSeen` and `Event`
  (the mix table's clock, kept only at a `GearWeight` above 0). `Deps.Meter` is the supply meter the
  CP stock reads (the entry takes it with `peek`; off, the stock asks for nothing). What the features
  above read is exported and nil-safe: `CPUnits`, `CPHeld`, `CPShort`, `CPLack` (the market errand and
  the priest stop), `AggroDiscs` (playerhunting's clear-of-monsters check, with `AggroDisc.At`/`R`),
  `PvPRows` (the engage estimate and the gear model), and `MixVersion`, `MixRows`, `MixShares` with
  `MixRow` (the gear model's PvP side). `gearPvP`, `gearModel.pvpValue`, `fighter` and `delta` touch the
  gear model's own types and are the gear feature's; they read the mix through those exports.
  `pvp_refgear.go` ports nothing: it is the travel map's data code (`TravelMap.RefFighter`, which
  `Pvp.ref` and `MixShares` call), and `keepsPvPItem` and `supplyCures` are `view.KeepsPvPItem` and
  `view.SupplyCures`.
- `corpse` (`internal/brain/corpse`, `feature_corpse.go`) is the row "corpse" and one handler on four
  lists (`SystemMessage` before `castOutcome`, `Die` before `spoil`, `DeleteObject`, and the own cast
  answered after `castAt`). It has no `Hooks` and the entry sets none: every call the present code
  makes goes down, to combat (`Attackers`, `CastReady`, `CastPending`, `LastCast`, `CastReach`,
  `CastAnswered`), spoil (`Spoiled`: the bot's mark or another player's leaves the corpse to the sweep),
  pvp (`Bystander`, `RadiusOf`) and view (`SkillData`, `SummonFrom`). The lane note that corpse "sets
  servitor's `summonFrom`" is read as the servitor hand-off has it: nothing to set, `view.SummonFrom`
  is the one function. Nothing of corpse is read by the features above it. Two things are second
  copies, as spoil's message numbers are: combat's `castTimeout`, which the 1247 handler needs to lift
  exactly the hold `CastSent` put on the skill (it reads `LastCast` first and calls `CastAnswered`
  after: that call zeroes the time the hold is computed from), and combat's `critSustain`, which the
  drain bound reads. With combat off the row never matches (combat's `CastReach` would answer "no
  approach", i.e. in reach, for every corpse). With pvp off Corpse Burst is never cast: the present
  brain always has the world's `Bystander` and `RadiusOf`, and a burst with no answer for players
  could hit one; a persona that names corpse without the pvp guards loses the burst, keeps the summon
  and the drain, and reads every collision radius as 0 (the reach test is then stricter: the gap it must cross grows by both radii).
  With spoil off no corpse is spoiled. The pvp's per-object `Forget` hooks are not corpse's: it drops
  its own corpse on `DeleteObject`.
- `shots` (`internal/brain/shots`, `feature_shots.go`) is the row "shots", the send hook `shotSent`
  (`Sent`: the request for the retry, and a request off marks the template as the bot's own off) and the
  handler `shotEnabled` (`Enabled`: the server's enable clears that mark). The retry is exactly
  `view.ShotRetry`. The entry sets `usemeter.Hooks.Shots` to `Shots.Meter`: one `usemeter.Weapon` for
  the wielded weapon plus `Hooks.NextWeapon`'s, each with its `Shots` and `Buy`; the hook is read at call
  time. The package keeps its own `Weapon` (grade, soulshots, spiritshots, attack speed, swing, reuse),
  copied from `TravelMap.Weapons()` through the accessors of `surface_shots.go`, so botclient's
  `weapon` stays unexported. Its hooks, each with its off answer on it: `NextWeapon` (the gear errand's
  `nextWeapon`, D71 row 20, set by the shop: off, the wielded weapon only), `MarketPrices` (the market's
  listing prices: off, no market source) and `FallsBack` (gear's `fallsBack`: off, no weapon is kept to
  fall back to). The clan crafters' grades are `view.MemberShotGrades`, read directly. The features above
  call down, all nil-safe: `Table`, `WeaponOf`, `Worn`, `Kinds`, `ShotsFor`, `Weapons`, `Sourced`,
  `Carried`, `Target`, `Backed(w, carried)`, `CarriedOnly(weaponTemplate)`, `Use`, `BuyShot`, `Wants`
  (as `usemeter.Row`, which the shop turns into its `buyRow`), `Usable`, `Keeps`, and `Disabled(id)`,
  which olympiad calls where the stadium strips the shots (the present `shotOff` write). What is left to
  the lanes that own it, because each needs the gear model: `shotIn`, `shotValues` and `fallsBack`
  (gear, multisell) call `Backed`, `ShotsFor`, `CarriedOnly`, `Table`, `Kinds` and `Sourced`; the
  clan-member ore supply (`shotore.go`, 102 lines, counted under shots by the measurement) is the
  clan's and the workshop's, and is not part of this package. With `Persona.AutoShots` unset the row
  never matches.
- `buffs` (`internal/brain/buffs`, `feature_buffs.go`) is the rows "rebuff" (`Rule`) and "buffpotion"
  (`PotionRule`) and the send hook `buffSent` (`Sent`). It owns the record of the buffs cast
  (`BuffedAt(target, skill)`, with the present filter: the kit's buffs and a PvP self step) and the
  cubic summons skipped for want of a reagent. The rebuff row is the present order: combat's `ToggleCast`
  with the toggles off, `Rest.Withheld`, combat's `IdleStep`, `Hooks.Sighted`, `Servitor.Buff`, then
  `KitRebuff`. Pvp sits above buffs, so `wirePvPBuffs` (`feature_pvp_buffs.go`, called at the end of
  pvp's wire) sets `buffs.Hooks.Sighted` to `Pvp.SightedBuff` and `pvp.Hooks.BuffedAt` to
  `Buffs.BuffedAt`; with buffs off pvp's record is none (never cast), with pvp off the sighted step is
  skipped. Hooks of buffs, each with its off answer: `Sighted`, `PartyTrip` (the party's `partyTrip`:
  false) and `MateAt` (the party's `mateAt`: none, so a member never drinks beside a leader). The buff
  potion reads combat's `UsedAt` for its 5 s wait, so with combat off neither row matches (nothing would
  bound them). `KitRebuff(buffs, now)` is the party buffer's `ruleCombatRebuff` step, and `BuffedAt` its
  retry read; `PotionRow()` is the shop's comfort-tier purchase (a `usemeter.Row`). Combat gained
  `PartySkillHeld`, `Affords` and `CasterCentered`, exported for it; `partyBuffReach` is a second copy
  of combat's, which the party buffer's lane takes over with its file.
- `death` (`internal/brain/death`, `feature_death.go`) is the row "dead" (both tables), the handlers
  `enteredDead` and `deathMark` (every kind, before `Apply`; the first writes `Record.EnteredDie`, the
  second `Record.Penalty`), `deathLog` and `recordDeath` (`Die`, before `Apply`), `trail` and
  `penaltyLog` (every kind, after it), `revived` (`Revive`), `leader` (the seven kinds of its list),
  the calls after a decision (`entrySettled`, `trailRuled`, `standDieCheck`) and the sent hooks
  `restartSent`, `dlgAnswerSent`, `escapeSent` and `escapeScrollSent`. The restart and resurrection
  records (`restartLog`, `offerAnswered`, `resurrectedLog`, with `raiseState.answered` and `restarted`)
  are death's whole: nothing of them is party's, so the "raise" hook has no field. `partyDetail` is a
  copy that reads the world. The present `restartedAt`, the offer's close and `lead.escapeAt` are written
  by the sent hooks, so a frame the pacer refused loses none of them. Hooks (nil is the party off, the
  answer is on each field): `Crew` (spots' `Hooks.Crew`, which the party sets once), `PartyTrip`,
  `ChaseRecall`, `RecallAfterLeader`, `LeaderReported`, `ClearJoin` (the join hold's end: the link's slot
  and its "timeout" `PartyLeft`, `leaveSlot`, and `ResetWatch`), `TripActive` (supplytrip's `active`,
  which `escapeScrollSent` reads) and `Revived` (supplytrip's `armPrep`). Death sets spots'
  `Hooks.DeathBars` and `Hooks.DeathsBroke` and answers farming's `deathShuns` as `Death.Shuns(npc,
  now)`, which farming reads down.
  **The row "leader" is the party's** (`playTable`): the party's entry supplies it with `Death.Leader`
  and sets death's hooks from its own wire (`peek[*death.Death](b, "death").Hooks()`). The watch is
  death's: `Death.Watch()` is a copy (`ID`, `Name`, `Lost`, `Teleported`, `Seen`, `Told`, `EscapeAt`,
  `Refused`, `Home`, `Broke`, `ScrollAt`, `Landing`, `Sat`, `Partyless`) for party and supplytrip to
  read down (trip is before death in `layerOrder` and cannot `peek` it, so `wireDeath` sets
  `trip.Hooks.LeaderTeleported` from `Watch().Teleported`: the party does not), `ResetWatch()` is what `b.lead = leaderWatch{}` becomes (party's `leavePartySent`, a stay,
  `leaveSlot`; orders' `Hooks.DropWatch`, which `wireDeath` sets, covers the withdrawal answered) and `MarkBroke()` is `partyTripEvent`'s write of `broke`.
  The handler `leader` is death's and runs for every set that names death; the `escapeScrollSent` hook
  is death's too (it writes `ScrollAt`; supplytrip sets `Hooks.TripActive`). The orders' `Followed()` is
  read through the orders value; with the panel orders off the bot follows its party's leader, as the
  present brain with no commands does. The breaker's walker is the kernel's: `walk.Walker.Escape()` is
  the one breaker, and its own `Sent` counts every /unstuck, so `escapeSent` writes only the rule's
  `EscapeAt`. Kept code the package reads is in `surface_death.go` (`World.LastHit`'s readers and
  `DotKind`). Second copies: `restartRetry`, `escapeRetry`, `earnMargin`, the message numbers 202 and
  1043, the /unstuck command (as walk has them), and `attackerNPC` and `killer` (outcome's copy of the
  first, pvp's `OwnerName` for the second).
- `trip` (`internal/brain/trip`, `feature_trip.go`) is rule "travel", the planners and the strand and
  escape-town code: `travel.go` but `NewTravelMap`, `strand.go` and `escape_town.go`. The entry
  supplies the row, the handler `tripPage`, the sent hook `tripSent` (select, talk and bypass), and the
  handlers of the bot's own warp: `gatekeeperFlag` (sets `Record.Gatekeeper` from `Trip.Gone()`, read by
  the handlers of the arena, the supply trip and the trainer's hop, which run after it) then `tripWarp`.
  `ownWarp`, which nothing emitted, is the kernel's now (`walker()` registers it: the derived
  `OwnWarp` for the bot's own `TeleportToLocation`, so idle's anchor and the spot's arrival run too).
  A spot claimed after a landing is the derived event `facts.SpotClaimed`, emitted through spots'
  `Hooks.Claimed` and handled by `onwardEnd`. The entry sets spots' `PlanTrip`, `StarterTrip`, `LowerTrip` (D71 row
  23), `TripActive`, `Onward` and `UnpaidUntil` and status's `TripActive`. The trainer hop's
  `teleported(gatekeeper)` is no hook: training reads `Record.Gatekeeper` in its own handler of
  `OwnWarp`. Hand-off, set through `peek[*trip.Trip](b, "trip").Hooks()`, nil the feature off with the
  off answer on each field: party (`Regrouping`, `GatherHold`, `FareHold` (D71 row 29), `CannotFollow`;
  `LeaderTeleported` is death's: `wireDeath` sets it from the leader watch it owns), townhops (`PlanHop`: it starts its trip with `Trip.Begin`; `hopAt` is its own),
  sevensigns (`SignsEnters`, `SignsRefused`), and, for the supply trip's goal town, supplytrip
  (`SupplyCause`, `SupplyWalk`, `SetGoal`, `SetWalk`), gear (`GearTown`), project (`SaleTown`, D71 row 30: the scroll half, over the market's loop `Market.SaleTownWith`)
  and market (`BuyTown`, and `SaleTown`: the customer sale's item half, which the project's hook replaces). What the features above call down: `Active`, `Gone`, `Follow`, `Gatekeeper`,
  `Dest`, `Price`, `Goal`, `EndedAt`, `Onward`/`SetOnward` (the planners reset it; a caller whose plan
  failed gives it back), `Begin` and `BeginFollow` (the party's join trip and the trip to a player
  leader's town; `leaderTownAt` is the party's), `End`, `Shun`/`Shunned`, `Fare()` (the leader's call
  record, reset with the trip), `Unpaid`/`UnpaidUntil` (a failed fare call; the party also calls
  `Spots.RetryAt`), `RegroupUntil`/`EndRegroup`, `PlanTrip`, `StarterTrip`, `LowerTrip`, `PlanPath`, `PlanQuery`
  (the trainer hop's `Query{Landing, GateWalk, MaxHops, NoGap}`), `SearchPath`, `FarmsNear`, `WayBack`,
  `TownFare` (a copy of gear's, over the trip's own town table), `EscapeTown`, `TripStart`, `PlanGoal`
  and `WalkInstead`. Differences from the present brain: the visit's give-up on a refused follow trip
  passes the destination's fare to `CannotFollow` (the present brain read it after `end` had cleared it,
  and logged 0); a bot with the trip off keeps no way back in `WayBack`, and answers nil from `EscapeTown` and
  `TripStart` and does not turn `WalkInstead` into a walk (the hooks and the status are the trip's own
  value: the present brain computes all three with `FeatureGatekeeperTrip` off). The supply trip, which
  owns the trip's off state, must set its own walk flag when the trip is nil and fall back to
  `Status.NearestTown` for its start town (hand-off to supplytrip). `OwnWarp` carries no `Gatekeeper`
  field: whether the teleport ends a gatekeeper trip is `Record.Gatekeeper`, set by `gatekeeperFlag`.
- `loot` (`internal/brain/loot`, `feature_loot.go`) is the rows "overweight" (`Overweight`), "overweight
  hold" (`OverweightHold`) and "loot" (`Rule`), one handler `loot` on the seven kinds it reads (`Event`:
  Attack, MagicSkillUse, SpawnItem, DropItem, GetItem, DeleteObject and the bot's own TeleportToLocation),
  the handlers `lootFailed` (`Failed`) and `lootRefused` (`Refused`), the send hook `lootSent` (`Sent`, every
  kind: any frame that is no pickup ends the answer a click waits for) and the call `groundLogTick`, a new
  slot of `beforeFirstRule` after `karmaTick` (the ground-pile line of #1391: the present brain writes it
  at every decision of every set, and so does the new one: every set names loot, because every persona is
  composed from the hunting part, which holds it; `TestEverySetNamesLoot`, #1421). The entry sets combat's `Hooks.LootQueued`
  (`Queued`) and orders' `Hooks.StayLeavesMateDrops`. The per-object forgetting is the handler's own, on
  DeleteObject, GetItem and the warp: pvp's `Forget`, `ForgetPet` and `ForgetAll` are not used (and with
  pvp off they would never fire). Rule names, `GroundLoot`, `LootPolicy`, the claims (`GroundClaims`) and
  the grace times (`lootRetry` 3 s, `lootFoughtFor` 1 min, `dropRetry` 30 s, `lootGrace` 15 s,
  `lootRaidGrace` 300 s, `lootMisses` 3, `lootPause` 2 min) are the present ones. The wanted-first order, the loot counters (`Metrics`, `End`) and the walk check (`walkClear`) are the new brain's own: `docs/new-brain/loot.md` (#1550). Hooks of loot, each with
  its off answer on it: `Keeps` (shop's `keepsItem`, D71 row; off, the keep that needs no shop: adena, the
  Scroll of Escape, `Shop.Keep`, `Potions`, `Shots`, the Restock items, the use meter's supplies, shots'
  `Keeps`, shadow items, the PvP cures and Recovery scroll, `Persona.Holds`, and the consumables of the
  build: the arrows of the wielded bow, the reagents of the kit's known skills (a summon's life through
  servitor's `Life`) and the build's buff potion; left out for the shop's own state: enchant scrolls,
  spellbooks, dyes, the exchange's and the projects' materials, the next bow of the gear errand; the shop
  sets its own superset), `BeatsWorn` (gear's `beats` and not `bagFills`, folded into one fact because `bagFills` reads
  only gear's tables: off, no ground gear is taken), `WearsNext`, `Valuable` and `KeepsForSet` (gear's and
  valuables': off false, so the overweight recovery drops by weight alone) and the party's keeper:
  `KeeperTakes` (false), `KeptForKeeper` (false), `KeepForKeeper(id, own)` (nothing; loot takes the head
  out of its queue itself), `KeeperFits` (true) and `RequeueKept` (nothing; the party puts an item back with
  `Requeue`). What the features above call down, all nil-safe: `Fits(item)` (the present `lootFits`, the
  party's `keeperFits` reads it), `Own(id)`, `Requeue(id, own)` and `Queued`. Not loot's, left to the
  lane that owns it: all of `weightstash.go` (the half-speed stash is the warehouse's), `weightpenalty.go`
  but the band (`view.WeightBand`, new exports `ImmobileBand` and `SlowBand`), `bagFull` and `spareJewelry`
  of `lootslots.go` (shop's `junk` and `startShop`), `craftAside`, `saleScroll`, `preparing` and
  `shopVisit.v` (reads of the shop's keep). Differences from the present brain: with combat off no blow is
  a fight, so nothing is queued as a kill's (the present brain always applies the fight rule; with pvp off
  it is combat's fallback `MayFightKind`); `Walker.PickUpOpen` and `StandPointWhere` size the walker's
  plan first, as every call of the present `b.walker()` did; the kernel records every stand-up of the
  bot (`stoodAt`), which the present brain keeps in the store's state for every stand-up, and the store's own
  record (`walkLate.StoodAt`) replaces it; combat gained `Unfought` and `MayFightKind`, `surface_loot.go`
  the link's `GroundLogged`.
- `farming` (`internal/brain/farming`, `feature_farming.go`) is the row "farm" and `farmTarget` (`Target`).
  It owns `idleSince` and `idleSeen`: the entry sets spots' `Hooks.FarmTarget`, `Hooks.Left` (both fields
  are cleared, `leaveSpot`) and `Hooks.Arrived` (`idleSince` only), and chains the value it finds there,
  so the party's entry, which comes after it in `layerOrder` and clears its `gatherSince` and `buffSince`
  on the same two signals, must do the same: save the previous `Left` and `Arrived` and call them. The
  spot is read through `farming.Place` (`Farm()`, `Spot(i)` and the new nil-safe `Spots.MoveOn(now, d)`),
  an interface of the three methods of `*spots.Spots` so that a test holds the bot at a spot without a
  claim (the one test seam; `inTerritory` is a second copy of spots' own). Hooks (nil is the party off,
  the answer is on each field): `Gathering` (party's `gathering`: false, no leader waits for a member).
  The party sets it through `peek[*farming.Farming](b, "farming").Hooks()`; `Brain.gathering` also writes
  party's own `gatherSince` and `buffSince`, which stay the party's. Reads down: combat (`Attackers`,
  `Restrained`, `MayFight`, `Fight`), servitor (`UpkeepBlocks`, `FreshPull`), pvp (`Duel`, with the zero
  duel when pvp is off: the phase is idle) and death (`Shuns`), each nil-safe. With combat or spots off
  the row never matches. `World.Monster` stays in botclient. There is no per-object map, so none of pvp's
  `Forget` hooks is farming's.
- `deathpenalty` (`internal/brain/deathpenalty`, `feature_deathpenalty.go`) is the row "recover", before
  "rest" in the play table. `applyDeathPenalty` stays in the world (`World.Apply`); `penaltyLog` and
  `deathMark` are death's. The scroll's reuse is read as `Combat.UsedAt`, combat's `usedAtSent` record
  (a persona without combat reads none and the row never matches: no record would pace the scroll).
  `Deps.TripStart` is `Trip.TripStart`, passed by the entry (the package imports no trip). Hooks
  (nil is the shop off): `Floor` (shop's floor of the supplies tier, `Brain.floor`; unset, `Trip` is
  false: no shop buys the scroll). For the later lanes, nil-safe: supplytrip calls `Trip()`
  (`penaltyTrip`, cause `causePenalty`), the shop's budget calls `Wants()` (`[]usemeter.Row`, which it
  turns into its `buyRow`s, first of the supplies tier) and `Keeps(id)` (the keep set). The present
  callers stay on the present brain's own bodies.
- The toggle's settle window belongs to the kernel with the toggle: the handler `toggled` (the
  server's `ChangeWaitType` of the bot ends it) and the sent hook `walkSent` (a sent `ActSitStand`
  opens it, and the walker's own `Sent` runs there) are registered on the first call of `walker`
  or `sitStand`, so a brain whose set lacks `combat` still gets a window.

### The D71 interfaces

Every use, each declared by the caller and wired by the kernel. Each is one interface with one
implementation; a PR that finds a fact or an event fits removes it here.

| # | Caller | Implemented by | Methods |
| --- | --- | --- | --- |
| 1 | clan | project | `Brain.projectClanRows` |
| 2 | combat | partypvp | `Brain.partyFoe` |
| 3 | crafting | workshop | `Brain.crystalLoot` |
| 4 | death | party | `Brain.partyTrip` |
| 5 | errand | party | `Brain.spawnWalk`, `Brain.townLeash` |
| 6 | loot | warehouse | `Brain.startPrivate` |
| 7 | market | gear | `Brain.sourcePieces` |
| 8 | market | warehouse | `Brain.startPrivate` |
| 9 | orders | party | `Brain.clearSlot` |
| 10 | orders | valuables | `Brain.whisperHeard` |
| 11 | party | workshop | `Brain.huntOver` |
| 12 | partybuffer | party | `Brain.defendTarget`, `Brain.partyTrip` |
| 13 | pvp | partypvp | `Brain.partySleep` |
| 14 | pvp | playerhunting | `Brain.answerDuel` |
| 15 | shop | dyes | `Brain.plannedDye` |
| 16 | shop | gear | `Brain.jumpGoal` |
| 17 | shop | market | `Brain.shopGoal` |
| 18 | shop | multisell | `Brain.shadowNext` |
| 19 | shop | supplytrip | `Brain.loadSendsHome` |
| 20 | shots | shop | `Brain.nextWeapon` |
| 21 | spots | market | `Brain.claimHuntSpot` |
| 22 | spots | townhops | `Brain.rotate` |
| 23 | spots | trip | `Brain.starterTrip` |
| 24 | spots | workshop | `Brain.workshopRotate` |
| 25 | supplytrip | workshop | `Brain.huntOver` |
| 26 | trade | market | `Brain.buysItem`, `Brain.postItemSale` |
| 27 | trade | project | `Brain.postScrollSale`, `Brain.projectComplete` |
| 28 | trade | store | `Brain.storeLoot` |
| 29 | trip | party | `Brain.fareHold` |
| 30 | trip | project | `Brain.saleTown` |
| 31 | usemeter | shots | `Brain.shotWeapons` |
| 32 | valuables | store | `Brain.tradeReady` |
| 33 | workshop | store | `Brain.buyWork`, `Brain.productWork` |
| 34 | chat | valuables | `Brain.ruleWhisper`, `Brain.whisperSent` |

The errand interface of NB6 (is it under way, the NPC visits it holds, is it a town errand, drop
it) is not a D71 use: every errand implements it.

Row 34 was a fact and an event in the first count (#1157): `ruleWhisper` returns the action `chat` sends, so
it is the class of rule 5 for a call whose answer the caller uses in the same step, and the PR that
wrote `chat` moved it here; `valuables` implements it, and its `whisperSent` counts the reply once sent.

### Every upward pair

The pairs with an upward place, in the layer order, and what replaces each name. Every other pair
is a down call, inside one package, or a move to `view` or `kit`. The three hand rows of "Prompts,
goal and idle" are not in it.

| from | to | places | fact | needs list (NB7) | derived event | interface (D71) |
| --- | --- | ---: | --- | --- | --- | --- |
| view | status | 1 | `Brain.nearestTown` |  |  |  |
| walk | spots | 7 | `Brain.swimOut`, `navPoint.m` |  | `spotVisit.adrift`, `swimFor.dest`, `swimFor.drops`, `swimFor.walk` |  |
| walk | pvp | 1 | `Brain.karmaArea` |  |  |  |
| walk | store | 1 | `storeState.stoodAt` |  |  |  |
| walk | siege | 1 | `Brain.siegeArea` |  |  |  |
| errand | orders | 1 | `orders.follow` |  |  |  |
| errand | party | 2 |  |  |  | `Brain.spawnWalk`, `Brain.townLeash` |
| combat | spots | 2 | `spotCand.i` |  |  |  |
| combat | rest | 1 | `Brain.restWithheld` |  |  |  |
| combat | servitor | 3 | `Brain.servitorLeading`, `Brain.servitorOrder`, `Brain.servitorStop` |  |  |  |
| combat | orders | 1 | `Brain.assisted` |  |  |  |
| combat | pvp | 28 | `Brain.castInRange`, `Brain.duelFoe`, `Brain.fightKind`, `Brain.fightRule`, `Brain.firstSummon`, `Brain.inDuel`, `Brain.karmaLine`, `Brain.longCastHeld`, `Brain.meleeInRange`, `Brain.moveOK`, `Brain.poleHeld`, `Brain.poleReposition`, `Brain.pvpFoe`, `Brain.selectPending`, `Brain.standIn`, `Brain.stepHeld`, `Brain.supportAllowed`, `Brain.swingHeld` |  | `Brain.pkFightBack`, `Brain.pvpCast` |  |
| combat | partybuffer | 2 | `Brain.buffsMembers`, `assistPlan.target` |  |  |  |
| combat | olympiad | 2 | `Brain.olympiadFoe`, `Brain.inOlympiad` |  |  |  |
| combat | supplytrip | 1 | `Brain.escaping` |  |  |  |
| combat | party | 1 | `Brain.defendTarget` |  |  |  |
| combat | loot | 1 | `Brain.lootQueued` |  |  |  |
| combat | partypvp | 3 | `Brain.selfHealer` |  |  | `Brain.partyFoe` |
| combat | siege | 2 | `Brain.sameField`, `Brain.siegeAlly` |  |  |  |
| spots | servitor | 2 | `Brain.servitorModel`, `Brain.spotMargin` |  |  |  |
| spots | outcome | 3 | `Brain.stayArrive`, `Brain.stayEnd`, `spotStay.open` |  |  |  |
| spots | status | 1 | `Brain.nearestTown` |  |  |  |
| spots | trip | 13 | `Brain.farmsNear`, `Brain.planTrip`, `travelTrip.onward`, `travelTrip.unpaidUntil`, `travelTrip.v` |  | `travelTrip.onward` | `Brain.starterTrip` |
| spots | pvp | 1 | `Brain.karmaWalkFailed` |  |  |  |
| spots | death | 5 | `Brain.deathBars`, `Brain.deathsBroke` |  |  |  |
| spots | farming | 1 | `Brain.farmTarget` |  |  |  |
| spots | party | 13 | `Brain.bandPackFits`, `Brain.claimHunt`, `Brain.farmsBand`, `Brain.logNoCarryTrip`, `Brain.misfit`, `Brain.partyCrew`, `Brain.partyExpRates`, `crew.attackers`, `crew.healers` |  |  |  |
| spots | supplytrip | 2 | `Brain.preparing`, `townPrep.armed` |  |  |  |
| spots | market | 10 | `Brain.demandCands`, `Brain.demandHolds`, `Brain.huntHolds`, `Brain.huntMoves`, `Brain.overClaimed`, `DemandSettings.Weight` | `Brain.claimWantsAt`, `Brain.demandWants`, `Brain.releaseWants` |  | `Brain.claimHuntSpot` |
| spots | warehouse | 4 | `WarehouseStatus.Contents`, `warehouseErrand.private` |  |  |  |
| spots | sevensigns | 1 | `Brain.signsFarms` |  |  |  |
| spots | townhops | 2 | `townRota.farm` |  |  | `Brain.rotate` |
| spots | workshop | 9 | `Brain.workshopGear` |  | `workshopCycle.hunt`, `workshopCycle.targets`, `workshopKey.common`, `workshopKey.commonLevel`, `workshopKey.dwarven`, `workshopKey.dwarvenLevel` | `Brain.workshopRotate` |
| spots | project | 1 | `projectSession.hunt` |  |  |  |
| spots | siege | 2 | `Brain.siegeBlocks` |  |  |  |
| rest | partybuffer | 2 | `Brain.buffsMembers`, `Brain.rebuffCost` |  |  |  |
| rest | party | 1 | `Brain.partyCrew` |  |  |  |
| servitor | partybuffer | 7 | `buffKey.target` |  | `buffKey.skill`, `buffKey.target` |  |
| servitor | shop | 15 | `reagent.count`, `reagent.item` |  | `reagent.count`, `reagent.item` |  |
| chat | valuables | 5 |  |  |  | `Brain.ruleWhisper`, `Brain.whisperSent` |
| inspect | shop | 1 | `shopVisit.v` |  |  |  |
| inspect | market | 1 | `marketVisit.active` |  |  |  |
| inspect | warehouse | 2 | `WarehouseStatus.Contents`, `warehouseErrand.private` |  |  |  |
| inspect | multisell | 1 | `Brain.shadowInspection` |  |  |  |
| inspect | valuables | 10 | `valuableEntry.ask`, `valuableEntry.carried`, `valuableEntry.released`, `valuableEntry.rounds`, `valuableEntry.stored`, `valuableKey.enchant`, `valuableKey.template`, `valuables.entries` |  |  |  |
| inspect | workshop | 2 | `Brain.workshopFarms`, `Brain.workshopGear` |  |  |  |
| inspect | project | 9 | `Brain.projectCarried`, `Brain.projectCovers`, `Brain.projectInput`, `Brain.projectStored`, `projectBook.open` |  |  |  |
| inspect | store | 17 | `manufactureSession.fees`, `manufactureSession.orders`, `storeState.active`, `storeState.adenaAtOpen`, `storeState.bought`, `storeState.craft`, `storeState.kind`, `storeState.products`, `storeState.productsSold`, `storeState.sold`, `storeState.spent`, `storeState.step` | `Brain.buyNeeds` |  |  |
| outcome | usemeter | 2 | `useMeter.fought` |  |  |  |
| outcome | party | 1 | `Brain.partyCrew` |  |  |  |
| orders | loot | 1 |  |  | `Brain.stayLeavesMateDrops` |  |
| orders | party | 13 |  |  | `Brain.heardJoin`, `Brain.playerInviteMe`, `Brain.setPartySlot`, `Brain.unparty`, `Brain.wakeBy` | `Brain.clearSlot` |
| orders | townhops | 1 |  |  | `Brain.farmNow` |  |
| orders | crafting | 3 |  |  | `Brain.craftOrder`, `Brain.heardClan`, `Brain.heardCraft` |  |
| orders | valuables | 1 |  |  |  | `Brain.whisperHeard` |
| orders | project | 1 |  |  | `Brain.abandonProject` |  |
| orders | playerhunting | 1 |  |  | `Brain.heardDuel` |  |
| status | pvp | 1 | `Brain.pvpStatus` |  |  |  |
| status | partybuffer | 2 | `Brain.buffsMissing`, `Brain.lapsesWithin` |  |  |  |
| status | party | 5 | `Brain.carryTrip`, `Brain.partyCall`, `Brain.statusErrand`, `Brain.stranded`, `partyStrand.carried` |  |  |  |
| status | market | 1 | `Brain.demandStatus` |  |  |  |
| status | warehouse | 1 | `warehouseErrand.stashed` |  |  |  |
| status | gear | 1 | `Brain.paidTowns` |  |  |  |
| status | crafting | 1 | `Brain.crafterStatus` |  |  |  |
| status | valuables | 1 | `valuables.ledger` |  |  |  |
| status | project | 1 | `projectBook.status` |  |  |  |
| trip | death | 1 | `leaderWatch.teleported` |  |  |  |
| trip | party | 3 | `Brain.regrouping` |  | `Brain.cannotFollowTrip` | `Brain.fareHold` |
| trip | supplytrip | 6 | `supplyTrip.cause`, `supplyTrip.walk` |  | `supplyTrip.goal`, `supplyTrip.walk` |  |
| trip | market | 1 |  |  | `Brain.buyTown` |  |
| trip | gear | 2 | `Brain.townFare` |  | `Brain.gearTown` |  |
| trip | sevensigns | 2 | `Brain.signsEnters`, `Brain.signsRefused` |  |  |  |
| trip | townhops | 1 | `Brain.planHop` |  |  |  |
| trip | project | 1 |  |  |  | `Brain.saleTown` |
| usemeter | shots | 7 | `Brain.buyShot`, `weapon.atkSpd`, `weapon.reuse`, `weapon.soulshots`, `weapon.spiritshots`, `weapon.swing` |  |  | `Brain.shotWeapons` |
| usemeter | supplytrip | 1 | `townPrep.armed` |  |  |  |
| shots | shop | 2 | `shopList.products` |  |  | `Brain.nextWeapon` |
| shots | market | 1 | `marketBook.prices` |  |  |  |
| shots | gear | 8 | `Brain.valuer`, `Brain.worn`, `gearItem.part`, `gearModel.role`, `gearModel.tank` | `Brain.beatsBy` |  |  |
| shots | multisell | 1 |  | `Brain.keptWeapon` |  |  |
| shots | clan | 2 |  |  | `clanShots.grades`, `clanShots.table` |  |
| pvp | partybuffer | 3 | `Brain.healSkill` |  | `buffKey.skill`, `buffKey.target` |  |
| pvp | party | 2 | `Brain.channelMate` |  |  |  |
| pvp | gear | 23 | `gearInputs.key`, `gearItem.part`, `gearModel.build`, `gearModel.buildOf`, `gearModel.calib`, `gearModel.dressed`, `gearModel.in`, `gearModel.norm`, `gearModel.pvp`, `gearModel.value`, `outfit.dyes`, `outfit.key`, `outfit.sets`, `outfit.shot`, `outfit.w` |  | `gearModel.pvp` |  |
| pvp | duels | 3 | `Brain.partyDuelFoe`, `Brain.partyDuelLive` |  |  |  |
| pvp | olympiad | 6 | `Brain.inOlympiad`, `Brain.olympiadFoe` |  | `Brain.olympiadEvent` |  |
| pvp | playerhunting | 11 | `Brain.engages`, `Brain.nearestPlayer`, `Brain.noHunt`, `Brain.pvpFighters` |  | `Brain.unableSeen`, `findState.hold`, `findState.whisper` | `Brain.answerDuel` |
| pvp | partypvp | 7 | `Brain.partyFight`, `Brain.partyStrike`, `Brain.sleeps` |  | `Brain.healSeen`, `Brain.launchSeen`, `Brain.partyAttack` | `Brain.partySleep` |
| pvp | arena | 5 | `arenaTrip.active` |  | `Brain.arenaEnd`, `arenaTrip.died` |  |
| pvp | siege | 8 | `Brain.battlefield`, `Brain.fieldZone`, `Brain.sameField`, `Brain.siegeAlly`, `Brain.siegeFoe` |  | `Brain.combatZoneSeen`, `Brain.siegeDied`, `Brain.siegeEvent` |  |
| death | party | 10 | `Brain.leaderReported`, `Brain.partyCrew`, `Brain.partyDetail`, `Brain.recallAfterLeader`, `raiseState.restarted` |  | `Brain.chaseRecall`, `Brain.leaveSlot`, `raiseState.answered`, `raiseState.restarted` | `Brain.partyTrip` |
| farming | party | 2 | `Brain.gathering` |  |  |  |
| loot | party | 6 | `Brain.craftAside` | `Brain.keepForKeeper`, `Brain.keeperFits`, `Brain.keeperTakes`, `Brain.keptForKeeper`, `Brain.requeueKept` |  |  |
| loot | shop | 6 | `shopVisit.v` | `Brain.junk`, `Brain.keepsItem`, `Brain.uses` |  |  |
| loot | supplytrip | 1 | `Brain.preparing` |  |  |  |
| loot | warehouse | 17 | `WarehouseStatus.Known`, `privateQueue.ahead`, `warehouseErrand.openDue`, `warehouseErrand.private`, `warehouseErrand.queue`, `warehouseErrand.retryAt`, `warehouseErrand.running`, `warehouseErrand.stashed` |  | `WarehouseRequest.Anchor`, `WarehouseRequest.Deposit`, `WarehouseRequest.Look`, `WarehouseRequest.Reach`, `WarehouseRequest.stash`, `warehouseErrand.stashed` | `Brain.startPrivate` |
| loot | gear | 23 | `Brain.pieceScore`, `Brain.worn`, `gearItem.grade`, `gearItem.part`, `gearState.refused` | `Brain.beats`, `Brain.keepsForSet`, `Brain.spareSetPiece`, `Brain.upgrade`, `Brain.wearsNext` |  |  |
| loot | valuables | 3 |  | `Brain.valuable`, `Brain.valuableFees` |  |  |
| loot | project | 1 | `Brain.saleScroll` |  |  |  |
| loot | store | 1 | `storeState.stoodAt` |  |  |  |
| deathpenalty | shop | 1 |  | `Brain.floor` |  |  |
| partyclaim | partyrooms | 2 | `roomAsk.leader`, `roomVolunteer.asked` |  |  |  |
| partybuffer | party | 3 | `Brain.townOf` |  |  | `Brain.defendTarget`, `Brain.partyTrip` |
| partybuffer | partyrooms | 2 | `Brain.onErrand` |  |  |  |
| partybuffer | shop | 3 | `reagent.count`, `reagent.item` |  |  |  |
| partybuffer | enchant | 1 | `Brain.inTown` |  |  |  |
| party | partyrooms | 1 | `Brain.knownGM` |  |  |  |
| party | shop | 4 | `shopVisit.v` |  | `shopVisit.teleported`, `shopVisit.v` |  |
| party | supplytrip | 8 | `Brain.onFoot`, `supplyTrip.active`, `townPrep.armed` |  |  |  |
| party | trade | 17 | `Brain.boardTown`, `handoverRun.post`, `handoverRun.rows`, `handoverRun.takes` |  | `handoverRun.failed`, `handoverRun.handed`, `handoverRun.id`, `handoverRun.post`, `handoverRun.price`, `handoverRun.rows`, `handoverRun.sale`, `handoverRun.sent` |  |
| party | market | 5 | `Brain.huntHolds`, `Brain.readBoard`, `marketVisit.end`, `marketVisit.v` |  | `marketVisit.v` |  |
| party | warehouse | 3 | `warehouseErrand.running` |  | `warehouseErrand.fail`, `warehouseErrand.v` |  |
| party | gear | 1 | `gearState.until` |  |  |  |
| party | dyes | 5 | `dyeVisit.v` |  | `dyeVisit.end`, `dyeVisit.v` |  |
| party | enchant | 1 | `Brain.inTown` |  |  |  |
| party | multisell | 6 | `exchangeErrand.v`, `shadowErrand.v` |  | `exchangeErrand.end`, `exchangeErrand.v`, `shadowErrand.end`, `shadowErrand.v` |  |
| party | newbie | 2 | `newbieVisit.v` |  | `newbieVisit.v` |  |
| party | townhops | 1 | `townRota.farm` |  |  |  |
| party | training | 8 | `trainerVisit.npc`, `trainerVisit.v`, `trainerVisit.walk` |  | `trainerVisit.reset`, `trainerVisit.v`, `trainerVisit.walk` |  |
| party | classchange | 7 | `classVisit.v` |  | `classVisit.asked`, `classVisit.menu`, `classVisit.v` |  |
| party | valuables | 2 | `Brain.errandRunning`, `sessionRound.phase` |  |  |  |
| party | workshop | 3 | `workshopCycle.town`, `workshopCycle.until` |  |  | `Brain.huntOver` |
| party | store | 3 | `storeState.stoodAt` |  | `storeState.active` |  |
| party | partypvp | 1 | `Brain.inParty` |  |  |  |
| party | arena | 4 | `arenaTrip.active` |  |  |  |
| partyrooms | shop | 1 | `shopVisit.v` |  |  |  |
| partyrooms | supplytrip | 1 | `supplyTrip.active` |  |  |  |
| partyrooms | dyes | 1 | `dyeVisit.v` |  |  |  |
| partyrooms | newbie | 1 | `newbieVisit.v` |  |  |  |
| partyrooms | training | 1 | `trainerVisit.npc` |  |  |  |
| partyrooms | classchange | 1 | `classVisit.v` |  |  |  |
| partyrooms | valuables | 2 | `Brain.errandRunning`, `sessionRound.phase` |  |  |  |
| partyrooms | store | 1 |  |  | `storeState.active` |  |
| partyrooms | arena | 1 | `arenaTrip.active` |  |  |  |
| shop | supplytrip | 1 |  |  |  | `Brain.loadSendsHome` |
| shop | market | 5 | `Brain.workshopOre` | `Brain.chainKeeps`, `Brain.chainLacks`, `Brain.demandKept` |  | `Brain.shopGoal` |
| shop | gear | 14 | `Brain.pieceScore`, `Brain.spend`, `Brain.worn`, `gearItem.part` | `Brain.gearWants`, `Brain.keepsForSet`, `Brain.upgrade` | `Brain.gearGoal` | `Brain.jumpGoal` |
| shop | dyes | 2 |  | `Brain.dyeWants` |  | `Brain.plannedDye` |
| shop | multisell | 4 | `Brain.merchantGoal` | `Brain.exchangeKeeps`, `Brain.exchangeWants` |  | `Brain.shadowNext` |
| shop | training | 3 | `trainerVisit.npc` |  | `trainerVisit.again`, `trainerVisit.doneLevel` |  |
| shop | crafting | 3 | `crystalYield.count` | `Brain.crystalGearWants` | `Brain.noteShopBuy` |  |
| shop | clan | 1 | `Brain.memberFees` |  |  |  |
| shop | valuables | 2 |  | `Brain.valuable`, `Brain.valuableFees` |  |  |
| shop | project | 3 | `Brain.saleScroll` | `Brain.projectKeeps`, `Brain.projectLacks` |  |  |
| supplytrip | trade | 1 |  |  | `handoverRun.post` |  |
| supplytrip | market | 4 | `Brain.demandFound` |  | `Brain.buyTown`, `Brain.demandTripped`, `craftChain.due` |  |
| supplytrip | gear | 5 | `Brain.towardGoal` |  | `Brain.gearTown`, `gearState.fetchDue`, `gearState.fetchLooked` |  |
| supplytrip | enchant | 1 | `Brain.inTown` |  |  |  |
| supplytrip | townhops | 1 | `Brain.farmOver` |  |  |  |
| supplytrip | workshop | 1 |  |  |  | `Brain.huntOver` |
| supplytrip | project | 1 |  |  | `projectSession.due` |  |
| supplytrip | store | 1 | `storeState.stoodAt` |  |  |  |
| trade | market | 10 | `Brain.boardWorkshop`, `Brain.readBoard` | `Brain.chainStock`, `Brain.wantSaleOver`, `Brain.workshopNeed` | `Brain.ruleItemBuy` | `Brain.buysItem`, `Brain.postItemSale` |
| trade | clan | 1 | `Brain.recipeScrolls` |  |  |  |
| trade | valuables | 3 |  | `Brain.valuable`, `Brain.valuableGoods` |  |  |
| trade | workshop | 5 | `workshopCycle.refused`, `workshopCycle.sessions`, `workshopCycle.step`, `workshopCycle.town` |  | `sessionSelector.forceWorkshop` |  |
| trade | project | 11 | `Brain.buysScroll`, `Brain.handoverOrder`, `Brain.projectOrderable`, `projectBook.open` |  |  | `Brain.postScrollSale`, `Brain.projectComplete` |
| trade | store | 7 | `Brain.lootPrice`, `storeState.prices`, `storeState.step` |  | `Brain.endSession`, `storeState.active` | `Brain.storeLoot` |
| market | warehouse | 21 | `WarehouseRequest.Withdraw`, `WarehouseRequest.empty`, `WarehouseStatus.Contents`, `WarehouseStatus.Known`, `privateQueue.ahead`, `warehouseErrand.from`, `warehouseErrand.openDue`, `warehouseErrand.queue`, `warehouseErrand.retryAt`, `warehouseErrand.running` |  | `WarehouseRequest.Anchor`, `WarehouseRequest.Reach`, `WarehouseRequest.Withdraw`, `warehouseErrand.private` | `Brain.startPrivate` |
| market | gear | 11 | `Brain.gearGrade`, `Brain.worn`, `gearItem.kind`, `gearItem.part` |  | `Brain.gearGoal`, `Brain.gearPlan` | `Brain.sourcePieces` |
| market | multisell | 11 | `Brain.exchangeOffer`, `Brain.viaExchange`, `exchangeOffer.cost`, `exchangeOffer.fromStores`, `exchangeOffer.spend` |  |  |  |
| market | sevensigns | 1 | `Brain.signsFarms` |  |  |  |
| market | clan | 2 | `Brain.recipeScrolls` |  |  |  |
| market | workshop | 4 | `Brain.workshopGear` |  | `workshopCycle.buys` |  |
| market | project | 24 | `Brain.projectWorkshopOrder`, `Brain.recipeBook`, `Brain.saleScroll`, `Brain.storedOf`, `projectBook.open`, `projectSession.carriedAt`, `projectSession.hunt`, `projectSession.lacks`, `projectSession.more`, `stepShare.short`, `stepShare.take` | `Brain.projectKeepSet`, `Brain.projectLacks` | `Brain.endProject`, `projectSession.due` |  |
| warehouse | gear | 4 |  |  | `Brain.queueSetFetch`, `gearState.fetchDue`, `gearState.fetchLooked` |  |
| warehouse | crafting | 1 |  | `Brain.warehouseWant` |  |  |
| warehouse | valuables | 1 |  |  | `valuables.markDeposited` |  |
| warehouse | project | 3 |  |  | `Brain.queueProject`, `projectSession.due` |  |
| gear | enchant | 6 | `enchantScroll.grade`, `enchantScroll.weapon` |  | `enchantScroll.grade`, `enchantScroll.weapon` |  |
| gear | multisell | 10 | `Brain.merchantGoal`, `exchangeErrand.refused`, `exchangeOffer.batch`, `exchangeOffer.short` | `Brain.keptOverShadow`, `Brain.keptWeapon`, `Brain.shadowToWear` | `Brain.multisellTown`, `Brain.plannedExchange` |  |
| gear | clan | 3 | `Brain.memberMaterials`, `memberState.inHold`, `memberState.wired` |  |  |  |
| gear | valuables | 2 | `Brain.ownHold` | `Brain.valuableUnworn` |  |  |
| enchant | store | 1 |  |  | `storeState.active` |  |
| multisell | crafting | 1 |  |  | `Brain.crystalExchange` |  |
| multisell | store | 1 | `Brain.freeCrystals` |  |  |  |
| classchange | olympiad | 2 | `Brain.nobleDue` |  |  |  |
| crafting | clan | 1 | `Brain.shotGradesNow` |  |  |  |
| crafting | workshop | 45 | `Brain.crystalWorth`, `Brain.workshopLearn`, `workshopCycle.aged`, `workshopCycle.bought`, `workshopCycle.productSeen`, `workshopCycle.shopGear`, `workshopKeep.crystals`, `workshopKeep.materials`, `workshopKeep.products` | `Brain.unwantedGear`, `Brain.workshopKeep` | `Brain.endWorkshopCraft`, `Brain.tripWorkshopCraft`, `Brain.workshopReplan`, `workshopCycle.aged`, `workshopCycle.bought`, `workshopCycle.productSeen`, `workshopCycle.shopGear` | `Brain.crystalLoot` |
| crafting | store | 8 | `buyListed.gear`, `buyListed.row`, `buySession.held`, `buySession.rows`, `storeState.buy` |  |  |  |
| clan | valuables | 1 |  | `Brain.valuable` |  |  |
| clan | project | 4 | `projectBook.open` |  | `Brain.projectToClan` | `Brain.projectClanRows` |
| valuables | project | 1 |  | `Brain.projectKeeps` |  |  |
| valuables | store | 10 | `Brain.called`, `Brain.storeListed`, `Brain.storePrice` |  | `storeState.active` | `Brain.tradeReady` |
| workshop | store | 8 | `Brain.called`, `storeState.kind`, `storeState.products` |  | `Brain.pickSession`, `storeState.active` | `Brain.buyWork`, `Brain.productWork` |
| duels | playerhunting | 2 | `Brain.duelGround`, `Brain.nearestPlayer` |  |  |  |
| playerhunting | arena | 1 | `arenaTrip.active` |  |  |  |
| playerhunting | siege | 1 | `siegeState.fields` |  |  |  |

The 125 functions that move to `view`: `Brain.adena`, `Brain.affords`, `Brain.agreedDeal`, `Brain.arenaAt`, `Brain.bagFull`, `Brain.between`, `Brain.bookRoom`, `Brain.botLevels`, `Brain.bowEquipped`, `Brain.bowWaits`, `Brain.buffDue`, `Brain.buffDueWithin`, `Brain.buyListable`, `Brain.buyPrice`, `Brain.carried`, `Brain.carriedLoose`, `Brain.carrying`, `Brain.castReach`, `Brain.castReady`, `Brain.chatDelay`, `Brain.classOf`, `Brain.craftGiveFrom`, `Brain.craftLevel`, `Brain.craftStock`, `Brain.crafting`, `Brain.demandSettings`, `Brain.dualsOn`, `Brain.firstShotRate`, `Brain.fitBand`, `Brain.gatherHold`, `Brain.gearClass`, `Brain.gearFits`, `Brain.gearItem`, `Brain.giveUp`, `Brain.hold`, `Brain.huntLeads`, `Brain.huntReceiver`, `Brain.immobile`, `Brain.inBotParty`, `Brain.inTradeRange`, `Brain.inviteSent`, `Brain.isShadow`, `Brain.itemSaleOn`, `Brain.keepsPvPItem`, `Brain.keepsRecovery`, `Brain.keepsScroll`, `Brain.leader`, `Brain.leaderStands`, `Brain.leading`, `Brain.leadsBotMembers`, `Brain.leadsBotParty`, `Brain.leadsWide`, `Brain.learnable`, `Brain.learnableBy`, `Brain.liveServitor`, `Brain.loadFits`, `Brain.manufactureWork`, `Brain.mateRestrained`, `Brain.mayFlee`, `Brain.memberActive`, `Brain.memberShotGrades`, `Brain.merchantPays`, `Brain.missingItem`, `Brain.monsterOnly`, `Brain.nearestNPC`, `Brain.partyClaimEvent`, `Brain.partyHunt`, `Brain.partyMate`, `Brain.partyMateNamed`, `Brain.penaltyLog`, `Brain.projectScroll`, `Brain.projectShare`, `Brain.projectsOn`, `Brain.raiseScrollWants`, `Brain.rawWorn`, `Brain.reaches`, `Brain.reactDelay`, `Brain.reagentOf`, `Brain.recipeWorth`, `Brain.recoveryWants`, `Brain.releaseCraftBoard`, `Brain.releasePartyClaim`, `Brain.reported`, `Brain.restockOf`, `Brain.rotates`, `Brain.safeToEscape`, `Brain.sameArena`, `Brain.scrollSaleOn`, `Brain.shareLevel`, `Brain.shotStock`, `Brain.shotTable`, `Brain.shotWithoutCrystal`, `Brain.shotsFor`, `Brain.signsMode`, `Brain.skillAt`, `Brain.skillData`, `Brain.slotAnswer`, `Brain.slotted`, `Brain.slowed`, `Brain.soldNear`, `Brain.soldWithin`, `Brain.spell`, `Brain.spiritshotCharged`, `Brain.spotItems`, `Brain.spotNear`, `Brain.spotWeight`, `Brain.stepShares`, `Brain.summonAffords`, `Brain.summonFrom`, `Brain.summonLife`, `Brain.supplyCures`, `Brain.supplyPotion`, `Brain.takesDuels`, `Brain.tripChoose`, `Brain.tripCount`, `Brain.unarmedBow`, `Brain.unsaved`, `Brain.valuableUnit`, `Brain.valuablesByScore`, `Brain.vitals`, `Brain.weightCap`, `Brain.withdrawRows`, `Brain.workshopInput`, `Brain.workshopShot`, `Brain.workshops`.

### Corrections to the tables above, from the lanes that landed (#1160, #1161)

The tables above are the plan's; a lane that ported a feature found where they were wrong or have a
row it did not use. The sources are `docs/new-brain/shop.md`, `supplytrip.md`, `townhops.md`,
`errand.md`, `training.md`, `classchange.md`, `newbie.md`, `gear.md`, `warehouse.md`, `sevensigns.md`,
`multisell.md`, `dyes.md`, `enchant.md` and `partybuffer.md`; the tables are left as they were written and this list is what reads over them.

- **`party | supplytrip` (8 calls up, `Brain.onFoot`, `supplyTrip.active`, `townPrep.armed`) is not a
  hook.** `slotMember`, `leaderTeleported`, `nearSlotLeader`, `inBotParty`, `leading` and `partyTrip` come
  from below: the slot, `InBotParty` and `Leading` are `view`, the leader watch is `Death.Watch()`,
  `partyTrip` is `Trip.Follow() && Trip.Active()`. The party lane has nothing to set for the supply trip.
- **`loot | supplytrip` (`Brain.preparing`)** has no counterpart: the new loot package has no hook for
  it, and nothing sets one.
- **`spots | supplytrip` (`Brain.preparing`, `townPrep.armed`) and `usemeter | supplytrip`
  (`townPrep.armed`)** are spots' `Preparing` hook and usemeter's `PrepArmed`, both set by the supply
  trip's entry.
- **`supplytrip | gear` (`Brain.towardGoal`)** is the supply trip package's own: it reads only the goal,
  the trip and the walker. The goal town of each cause is the trip's hook.
- **`supplytrip | store` and `walk | store` (`storeState.stoodAt`)** are the kernel's `Deps.StoodAt`,
  refined by the store when it is on, not a hook.
- **`supplytrip | townhops` (`Brain.farmOver`)** is a hook the supply trip has (`Hooks.FarmOver`) and
  townhops sets (`th.FarmOver`). It is set: `wireTownHops` sets `supplytrip.Hooks.FarmOver` through `peek`
  (#1446, in the warehouse lane's change; `TestTownHopsFarmOverIsTheSupplyTrips`, and the split spec
  `TestSpecSupplyCauseTownSpell` registered with supplytrip, townhops and spots), which supersedes the
  gap noted here and in `townhops.md`.
- **`supplytrip | enchant`, `partybuffer | enchant`, `party | enchant` (`Brain.inTown`)**: `inTown` is
  `view.TownOf` (#1469), the one zone-then-circle test that returns the town point: the supply trip,
  townhops, the shop, enchant (`Enchant.InTown`) and party (`Party.TownOf`, which is partybuffer's
  `Hooks.TownOf`) read it. A lane never reads `peek[*enchant.Enchant]`'s `InTown` for another feature:
  enchant may be off on its persona.
- **The arrival of the supply trip is the derived event `facts.TownArrived`**, with the reserved
  hook names `stashArrival`, `projectArrival`, `chainArrival`, `gearArrival` and `handoverArrival` (rows
  `supplytrip | trade`, `market`, `gear`, `project`); the hooks of the same rows are `DemandFound`,
  `BuyCalled`, `DemandTripped`, `GearPaid`, `FarmOver`, `HuntOver`, `Stash` and `StashOpen`.
- **Without the gatekeeper trip** (`Trip` nil) the supply trip sets its own walk flag and finds its start
  town through `Status.NearestTown`. The warp handlers run `supplyWarp` before `tripWarp` and `shopWarp`
  (the list asserted in `internal/brain/events_test.go`). `ToSpot` is chained: the supply trip and townhops
  each save the hook they find and call it after their own. The errand veto of `Town` is kept (`errand.md`).
- **D71 row 5 (`errand | party`, `Brain.spawnWalk`)**: `errand.Visitor.SpawnWalk` is exported and
  `errand.Config.Party` is the one seam that restricts the shop's spawns too; the shop builds its own
  `Visitor`, and `Brain.visitor` (`feature_party.go`) sets `Config.Party` on each visitor it builds when the party is wired.
- **D71 rows 15 to 19 and `shop | *` (rows 1326 to 1335 of the pairs)** are hooks of the shop, each with
  its off answer: `LoadSendsHome` (supplytrip, row 19: false), `ShopGoal` (market, row 17: none),
  `MerchantGoal` and `ExchangeKeeps` (multisell; row 18 `ShadowNext`), `JumpGoal` (gear), `GearGoal`,
  `Spend`, `Unsaved`, `KeepsForSet`, `NextWeapon`, `WearsNext`, `FallsBack` (gear), `PlannedDye` (dyes),
  `NoteBuy` (crafting), `MemberFees` (clan), `Valuable` and `ValuableFees` (valuables). `Uses` does not
  read the needs list: the shop's keeps are the hooks `PlannedDye` and `ExchangeKeeps`, the resurrection
  scrolls are `view.RaiseScroll` and the enchant scrolls `botclient.EnchantScroll`.
- **Two tier orders the needs list gets wrong** once its providers land: the workshop tier's
  `crystalGearWants` (crafting) must come before `workshopOre` (market), #981, and the gear tier's order
  is the exchange, then gear, then the dyes. The supplies tier is the shop's own rows in the present order
  (the death penalty, the books, Restock, shots, usemeter, arrows, reagents, Extra), and the comfort tier
  is gated by `ShopPolicy.Comfort`.
- **`shop | training`**: a bought book is the derived event `facts.BookBought`, which training handles
  as `booksBought` (`Training.BooksBought`, resetting `doneLevel` and setting `again`); a class change is
  `facts.ClassChanged`, handled as `trainClassChanged`.
- **`training`'s reads up** (`docs/new-brain/training.md`): `trainHeld` (leading, carrying, spot farming,
  stranded carry) is `Hooks.Held`, set by party, off is false; `townLeash` and `spawnWalk` are
  `errand.Visitor.Leash` and `SpawnWalk` (the visitor's `Party`, nil: no leash, every spawn);
  `inBotParty` is `view.InBotParty`; the gatekeeper hop's `teleported` is the handler `trainWarp` of
  `facts.OwnWarp`, which follows `gatekeeperFlag` in the list; `Active` is `npc != 0` (the walk to a spawn
  is no visit); the trainer is the one errand that keeps the walk to a spawn apart from its visit, so the
  errand package has seven small exports for it (`Visitor.WalkTo`, `NewVisitOf`, `Visit.SetWalkAt`,
  `Visit.SetStand`, `Visitor.Leash`, `TalkRange`, `TalkReach`) and the surface has `ToggleNeverCovered`.
  Party's `ownTrip` also reads `!b.train.hop.driving()`: the new party reads the nil-safe `Training.HopDriving`
  (`training/hop.go`, `party/town.go`), so a bot that joins a player's party mid-hop keeps its trip.
- **The shop's town** is `view.TownOf` (#1469), the one in-town test shared with supplytrip, townhops,
  enchant and party: the town zone that holds the point and a gatekeeper, else the nearest town within
  `StoreTownRadius`.
- **Section 6 additions** (`internal/botclient/surface_shop.go`): `shopList.ID`, `Products`, `Sells`,
  `crystalYield.Count` and the function `EnchantScroll`; `buyRow` and `sellRow` are `botwire.BuyRow` and
  `SellRow`, `supply` is `usemeter.Supply`.
- **The errands of the town set (#1161), from the lanes that landed them.**
  - **`classchange`**: the trainer's reset is the derived event `facts.ClassChanged`, handled by training as
    `trainClassChanged` (`doneLevel` and `needSP` to 0); `TestSpecClassChangeTransfer` is registered with
    training. `Hooks.NobleDue` stays off (nil is false) until olympiad sets it, so the four olympiad-tagged
    class change specs (`ClassChangeNoble`, `...NobleBeforeProfession`, `...NobleDue`, `...GMSetClass`) wait for
    it.
  - **`newbie`**: the guide is not picked by `Visitor.Pick`. The present `startNewbie` skips shunned guides
    one by one and has none of `pickVisit`'s party gates, so the package ports the loop; its visitor has no
    `Following` and no `Party`, and a party's filters (the `stays` rows, `endOwnVisits`) hold the visit back
    as they do now.
  - **`gear`**: D71 row 17 (`shop | market | shopGoal`) is `shop | gear`: the gear's wire sets the shop's
    `ShopGoal`, so the market's must not. `bagFills`, `jewelryCap` and `spareJewelry` (`lootslots.go`) are
    gear's, and loot's `BeatsWorn` is gear's `beats` and not `bagFills`. `armorGain` with `setValuer` is not
    ported. The register of the gear tier's wants uses `needsList().Add` with `Layer: index("gear")` (the
    dyes use `needsAdd`), so the order inside the tier is exchange, gear, dyes, as the tier-order bullet above
    says. `Gear.Until` and `InFlight` are what the party's `townStep` and the enchant read. The take-off guard
    is ported as it is (#1444 is the owner's), and a dual weapon's swing is the kernel's `Brain.heldSwing`, set
    for every persona (#1463).
  - **`warehouse`**: the hooks of the stash (`Upgrade`, `FallsBack`, `KeepsForSet`, `SpareSetPiece`,
    `Valuable`, `ValuableFees`, `MarkDeposited`, `SaleScroll`, `CraftAside`, `Crafting`, `CrafterWant`, and the
    three `Queue*`) are set by the features that own them in their own wire, off answers false or nothing: with
    the shop off the stash banks nothing. The three `Queue*` hooks are called from the rule in the present
    order (stash, project, chain, set fetch) and not events; the way back after a keeper without a private link
    is the derived `Deps.Unlinked`. The errand is `errandCounted` (`warehouse`, `gear`, `enchant`, `shadow`,
    `exchange` are in `errandOrder`), `Town()` true, `Visits()` the keeper's visit.
  - **`multisell`**: the rental and the exchange are one package with two rules (`shadow`, `exchange`) and no
    shared errand (the owner's #776 is untouched). Both visits count where the present brain missed them:
    `townVisits` already listed them, so a party member with one under way is held in the leader's town, and
    with the prompts feature on an invitation that arrives during one is met as on an errand. A set naming
    multisell without gear rents and exchanges nothing (the weighing is gear's). `Hooks.MarketPrice`,
    `FreeCrystals` and `CrystalBatch` are the market's, the store's and the crafting's, off is no price, every
    loose unit free and no batch. The kernel's `OwnWarp` list is `supplyWarp`, `tripWarp`, `shopWarp`,
    `exchangeWarp`, `dyesWarp`. `multisell.Trip` is the exported port of `multisellTrip`, which the Seven Signs
    pass uses.
  - **`dyes`**: `dyeDraws` values a symbol by `Gear.ModelDyes()` and `Gear.DyeGain`, the budget reads
    `Dyes.Wants()` (tier gear, `Whole`, `Keep: fee`), the shop's keep set `Dyes.PlannedDye`, the floor is
    `Shop.Floor(needs.TierGear)` and `Shop.Reserve()` (nil-safe).
  - **`enchant`**: ranks by `Gear.PieceScore`, reads `Gear.Until`, `Combat.Attackers` and `Hooks.StoreActive`
    (the store sets it, nil is false), and `botclient.EnchantScroll`, `EnchantBlessed`, `Enchantable`,
    `EnchantSafeMax(Full)` and `PartFullArmor` (`surface_enchant.go`).
  - **`sevensigns`**: it sets `trip.Hooks.SignsEnters` and `SignsRefused` and `spots.Hooks.SignsFarms`, reads
    pvp's CP stock and the shop's `Floor(TierSupplies)` (each off answers as the feature off: no pvp, no priest
    stop; no shop, a floor of 0, where the present brain read the persona's `KeepAdena`), and counts in no
    errand: the present brain's `onErrand`, `townErrandUp`, `townVisits`, `endOwnVisits` and `statusErrand` do not
    name it. `SignsFarms` is set by the sevensigns entry, and the market has landed.
  - **`partybuffer`**: the notes of `partybuffer.md` that call it the future owner of hooks and list eight specs
    as unregistered are done: the eight are registered (the one that waited on the party registered with it).
- **The preset has no Town policy and no Seven Signs members.** `errandsPart` sets neither, so `hunter-town`
  hops through no gatekeeper (`hops()` needs `Town.HopMax`) and signs up with no one (`-sevensigns-members` is
  the `pvp` preset's); `TestLiveTownErrands` and `TestLiveSevenSignsJoin` give the policy and play it on both
  brains (`docs/e2e-live.md`).

## 6. The surface of kept code (gate item 7, third point; #1151)

ME1's Surface table (`brain-crossings.md`, "Surface", at `7e34b1b`) is the list, name by name:
643 unexported names of kept code that brain code uses. #1151 exports them by these rules:

- **Methods, functions, constants, variables and types** (180 methods, 19 functions, 149
  constants, 20 variables, 32 types) are exported under their own name, capitalized, except the
  names only code that stays in `botclient` uses (below).
- **Fields of kept types other than `TravelMap`** (180): read ones get an accessor; the 110
  written ones are written today by brain code, and each gets the owner's method that states the
  write, or moves with its feature (the `PartyClaims` writes are the `partyclaim` package's, which
  calls the registry's methods).
- **`TravelMap`** (63 fields, 32 methods): section 7.
- **Kept code the measurement counts as features.** Two files hold code that stays in `botclient`
  although the analyzer's map gives them to a package (`travel.go` to `trip`, `decodeskip.go` to
  the kernel): `travel.go`'s builder, `NewTravelMap` (which
  `cmd/bots` calls, with `setHennas`), and `decodeskip.go`'s `gameDecodeError` and
  `loginDecodeError` (which `login.go` and `character.go` call). The names only they use stay
  unexported: the eight functions `indexBuffPotions`, `indexMaxCharges`, `indexMultisells`,
  `indexPotions`, `indexShots`, `indexSkillStacks`, `indexSupply`, `indexWeights`; the method
  `TravelMap.setHennas`; the type `decodeError`. The rest of `travel.go` goes with `trip`; of
  `decodeskip.go` only `Brain.skipped` is brain code (the kernel's), the rest is the session's.
  The map of #1281 gives them these owners; the names above do not change.
- **Not exported:** the 46 fields brain code writes and never reads. The writes go through the
  owner's methods (the bullet on fields) or stay in kept code:
  - `TravelMap` (14, written only by `NewTravelMap`): `aggro`, `bosses`, `corpseTimes`,
    `maxCharges`, `monsters`, `npcLevels`, `potions`, `reagents`, `refMobs`, `skillStacks`,
    `stacks`, `supply`, `undead`, `unwielded`, `unworn`;
  - `decodeError` (5, written only by its two constructors): `err`, `key`, `length`, `login`,
    `packet`;
  - `PartyClaims` (5, the `partyclaim` package's, through the registry's methods): `byBot`,
    `byLeader`, `carried`, `fares`, `roomJoins`;
  - the other 22, each through a method or constructor of its owner type that #1151 adds:
    `AdBoard` `last`, `perHour`, `regionGap` (valuables); `Channel` `asked` and `ChannelParty`
    `askedAt` (party); `CraftBoard` `clans` (crafting); `OutcomeQueue` `ch` (outcome); `SelfState`
    `answerLag` (walk) and `coolEnd` (pvp); `World` `heldSwing` (the kernel); `demandPiece` `most`, `gradePiece` `item`, `most`, `pays`, `wantPiece`
    `units` (market, gear); `marketBuyRow` `count`, `marketCraftRow` `product`, `marketListing`
    `name` (store); `multisellPages` `cache`, `html` (shop, warehouse); `stockCount` `count`, `item`
    (workshop).

  A name of this list that gains a reader is exported then.
- **Added to it:** the four errors of a session's end, the session's constructor (NB9), the
  pacer's methods (`pacer` is in the table), and what `view`'s 125 functions read that the table
  does not list yet (they are brain code today, so their names are in the table already; a
  function that moves into kept code instead adds its own exported name).

**What the hunter's first features need (#1332; the exports lane of the hunter wave).** Read from
the present files of chat, prompts, goal, idle, `partyclaim`, combat, spots, spoil, rest and
inspect against `botclient`'s exported surface. A value type that kept code hands out (a method of
`TravelMap`, a field of `BrainConfig`) is exported under its own name with an accessor for each
field, like `StackEffect` (the fields stay unexported, so the present code that builds the values
does not change).

- **Exported.** `TravelMap.IsDance` (combat's rotation, #1324). `SpotTable.Factors` (spots: the
  value a spot earns a bot; the table's `price` stays behind it, `Factors` returns 1s while it is
  0). `Reagent` (`Item`, `Count`; the result of `TravelMap.ReagentOf`: combat's `affords`,
  `castReady`, `reagentOf`). `ShotItem` (`Kind`, `Grade`, `Beginner`) and `BuiltinShots` (the shot
  table of `TravelMap.Shots()`; combat's `spiritshotCharged`). `ItemDrop` (`Item`, `Each`, `Spoil`;
  `TravelMap.Drops()`: spots' `spotItems`). `PotionHeal` (`Total`, `Rate`; `TravelMap.Heals()`:
  spots' pack danger). `ChatLog` with `NewChatLog`, `Allows` and `Record` (chat: the whisper caps;
  the type stays in `botclient` because `session.go` creates it for each bot and hands it to the
  brain of each session).
  `GearItem` (`Part`, `Kind`, `Grade`, `Tmpl`; the value of `TravelMap.Gear()`: `reported`'s weapon
  template), `Worn` (the arrangement `TravelMap.SetFuncs` takes: `PutEquipped` fills it as
  `rawWorn` does, `Weapon`, `Body`, `Shield` read it; the slot constants stay unexported, so no
  index is open to a caller), `ProfessionKit` and `LineKits` (the kit of a class and the kits of
  a line: `shareLevel`, `mateRestrained`, `classBuffs`), `SpotPoints` with `Get`, `Put`,
  `SpotPointKey` (`Spot`, `SCC`) and `SpotPointHit` (`NewSpotPointHit`, `Point`, `Member`, `OK`:
  the process-shared cache of `SpotRegistry.Points()`; the hit carries a `Point` and a
  `nav.Member`, which the new brain's `walk.NavPoint` holds, so spots' `spotpoints.go` keeps the
  once-per-spot-and-SCC property of #496).
- **No gap.** `SpotRegistry.spots` (`Spots()` and `Len()` exist; the Surface row is a leftover of
  reading the field). The `PartyClaims` fields (`partyclaim` goes through the registry's
  methods, which are exported). `stepState` (`kit.StepState` exists). Prompts, goal and idle (their
  rule bodies touch only `World`, the persona, the rng and `Brain` methods that section 5
  resolves). `reach`, `leaderView`, `arenaPos` and `zoneEdge` are brain code, not kept code: they
  move with `castReach`, `leader`, `sameArena` into the feature that owns them (combat's lane
  for the first, the rest's for `leader`), and `castReach` reads `TravelMap.CastRanges()`, which
  exists.
- **Stays with its feature.** The `spotstay` file group is not a package of section 1: `stayFeed`
  and `stayDeathEvent` stay in `botclient` with the stay record of the outcome wave, and read
  `SpotTable`'s `price` there. `tableScale` does not wait for them: its only callers are spots',
  and it moves with spots, written over the exported `Factors` (which returns 1s at price 0, so
  no `Price()` is needed). `giveUp`, `penaltyLog`,
  `releaseCraftBoard`, `releasePartyClaim`, `partyClaimEvent`, `inviteSent` and `gatherHold` are
  impure and stay with their features (see the view comment on #1332).
- **Unblocked by this section, no kept-code name left.** `reported`, `rawWorn`, `withRates`,
  `slotOf`, `unreported` and `compareSkillRefs` are brain code of `view` (section 5): they read
  `GearItem.Tmpl`, `Worn`, `TravelMap.SetFuncs`, `Skills`, `ArmorSetSkills`, `Classes` and
  `EffectRates`, all callable now, so combat's finisher and spots' danger call them down, not up.
  Until `view` takes the port, combat's finisher reads `botclient.Reported` (`surface_combat.go`),
  a wrapper over the present `Brain.reported` that keeps its rate cache.
  `shareLevel`, `mateRestrained` and `classBuffs` read `ProfessionKit` and `LineKits`: first
  needed by spots (`earn.go`, `hunt.go`, `spot_value.go`). `workshopInput`, `shotWithoutCrystal`
  and `workshopShot` read `ShotItem.Beginner`, `TravelMap.Recipes()`, `Prices()` and
  `SpawnedSold()` and the world: first needed by spots (`hunt.go`) and inspect
  (`inspect_market.go`), then workshop and market. `spotPoint` (the cache's reader) goes with
  spots' `spotpoints.go`.
- **Every name of #1332 is exported or recorded here** (the issue's body and its three comments, name by name; the
  frozen list was 7e34b1b's):
  - *Exported (#1396 and the feature lanes):* `TravelMap.IsDance` and `SpotTable.Factors` (the methods); `Reagent`,
    `ShotItem`/`BuiltinShots`, `ItemDrop`, `PotionHeal`, `ChatLog` (`Allows`, `Record`, `JoinAllows`, `Full`,
    `Count`), `GearItem` (`Part`, `Kind`, `Grade`, `Tmpl`), `Worn`, `ProfessionKit`, `LineKits`, `SpotPoints` with
    `SpotPointKey` and `SpotPointHit` (`NewSpotPointHit`); the weapon accessors (`surface_shots.go`) and `shotsFor`,
    `firstShotRate`, `attackPeriod` (`internal/brain/shots`: `Shots.ShotsFor`; `internal/brain/usemeter`:
    `Meter.FirstShotRate`); the valuables ledger (`surface_valuables.go`), `valuableUnit` and `valuablesByScore`
    (`internal/brain/valuables`: `Unit`, `ByScore`), `agreedDeal` (`internal/brain/trade`); `shopList`
    (`ID`, `Products`, `Sells`) and `crystalYield.Count` (`surface_shop.go`); `buyRow` and `sellRow`
    (`botwire.BuyRow`, `SellRow`), `supply` (`usemeter.Supply`), `projectShare` and `reaches` (`view.ProjectShare`,
    `Reaches`), `stepShare` (`StepShare`, `NewStepShare`); the project's book (`ProjectBook`, `NewProjectBook`,
    `Open`, `SetOpen`, `AddPlayed`: `surface_project.go`, which `feature_project.go` and the market's `ProjectOpen`
    hook read); `botLink` (`BrainConfig.AttachLink` builds the panel link a test gives a brain, `Link` reads it, and
    its setters, `Stand` among them); the gear slot (`GearSlot`, `SlotOf` and the `Slot*` constants,
    `surface_gear.go`: `shop` and `gear` each alias them; `shop` sits below `gear` in the layer order, so it cannot
    call the gear's own `slotOf`, and the alias is not a copy of the logic).
  - *Stays in `botclient`, no brain user:* the `SpotTable` fields `cells`, `pools` and `price` (the table's own
    state under `mu`; `Feed`, `Cell`, `Rate` and `Factors` are the exported methods the brain's `outcome` and `spots`
    call, and `stayFeed` and `stayDeathEvent`, which read `price`, stay with the stay record). No code under
    `internal/brain` names one: `rg` finds none.
  - *Stays kernel-internal, the guard under the session's sender:* `frameBurst`, `gateGaps`, the constants `gateNone`,
    `gateEmote`, `gateBypass`, `gateCraft`, `gateMultiSell`, `gateCount` and the `gate` type. Their users are
    `guard.go` (`guardBucket`, `guardGap`: the send guard the session owns), `harness.go` and the `Pacer`
    (`pacing.go`). The brain only hands the value of `Action.Gate()` to `Pacer.Allow` and `Sent`, which needs no
    name for the type; the gates a brain sets itself are exported (`GateChat`, `GateDrop`, `CraftGap`) with
    `FrameRate`, `KeepaliveAfter`, `NewPacer` and `WriteInstant`. `internal/brain/pvp` names none of them: its
    guards (`guards.go`) are the karma guards, not the sender's. The issue's open question, "the `gate` type is
    #1330's decision", is answered: it stays unexported.
  - *Nothing to export:* `projectScroll`, a method of the present brain over `projectBook.open` (the new brain has
    `Project.Scroll` and the market's own `projectScroll` over the `ProjectOn` and `ProjectOpen` hooks); `giveUp`,
    `penaltyLog`, `releaseCraftBoard`, `releasePartyClaim`, `partyClaimEvent`, `inviteSent` and `gatherHold` (impure,
    above).
- **The kernel's exports of #1360 (`surface_kernel.go`).** `NewConnLost(err)` builds a `ConnLost`
  with its cause, `NewDecodeSkipped(raw, err)` a `DecodeSkipped`, `opcodeKey.Op` and `Sub` read a
  key, `burstSkip.Count`, `Length` and `Err` read one opcode's burst skips and
  `BrainConfig.SetBurstSkips` sets them (a session's `Bot.sessionBrain` does; the kernel's
  `newBrain` logs and counts each opcode once, `skippedInBurst`, sharing `decodeLogged` with the
  world's skips; held by `TestBurstSkips`). A `Mail` was never missing a constructor: `CommandMail`
  and `InspectMail` build one, and the accessors `Answer`, `Cmd`, `Deadline`, `Inspect` and
  `Queued` read it. `BotConfig.NewBrain` is no longer on the list: the first session on the new
  brain (hunter-live, #1157) declared the smallest seam it needs, above (section 2). The idle
  anchor on a spot's arrival and the earn give-up is `Idle.Anchor`, set by `wireIdle` as
  spots' `Hooks.Anchor` (`TestIdleAnchorHook`).

The 60 names whose only user is the kernel are in the export list too: the new kernel needs them.

## 7. `TravelMap` (gate item 7, the fifth question)

**Not split.** `TravelMap` stays one type behind `BrainConfig.Travel`, and the new brain reads it
only through methods.

- It is written once: every field is set by the builder in `travel.go` (the one method that
  assigns its receiver, `setHennas`, is called only by the builder), and then shared read-only
  across the bots' goroutines. That ownership is what a split would have to keep, and one type
  keeps it most simply.
- 45 of its 63 fields are read by packages other than `trip`, which holds the builder's file; 18
  are read only there or by no brain code.
  The new brain's features read the 45 through methods #1151 adds, beside the 31 methods they use
  today. A split into parts (places, items and prices, recipes, fights, merchants) behind the same
  methods would change only kept code, which both brains share in a split run (NB10), for no
  reader of the new brain: its features see methods either way.
- The parts can still be cut later, as a change of kept code with no behavior change; NB12's move
  of kept types into files of their own is the natural place, one file per group of methods.

## 8. The cost (gate item 7, the sixth point; the M18 rows)

**What is measured.** `spec-rate.md`: a feature set of specs, a mean of 14 `TestSpec` functions,
took 44 minutes of lane time from start to merge (35 to 62). It is a rate of specs on the present
brain, not of rewriting a feature.

**What is assumed.** Nothing measures a rewrite. For sizing, this document assumes one lane per
package up to 1,500 present lines and one more for each further 1,500, at the lane time of a code
lane of this repository (several hours, not the 44 minutes of a spec set). The hunter's PRs
(#1156) are the first measurement; M18 is resized from them before the groups start.

**Specs still to write.** A feature is rewritten only after its specs are green (NB10). By section
2, these packages hold fewer than 3 specs and need a set: in the hunter's row `partyclaim` (1);
in the town errands `classchange`, `gear`, `multisell`, `dyes`, `warehouse`, `enchant`, `newbie`,
`sevensigns`, `townhops` (9); in the party `partyrooms` (1); in market and trade `market` (1); in
the special features `valuables`, `clan`, `crafting`, `project`, `workshop` and the six PvP modes
(11). That is 23 sets, about 23 × 44 minutes, 17 lane-hours, at the measured rate. The kernel's
and the hunter's rows are exempt from the rule except where a package has no spec at all: their
sets are phase 1's (#1093, #1097), written for the hunter as a whole, so `errand`, `goal` and
`inspect` (1 spec each) need none; `partyclaim` (none) needs one, written in the hunter's row,
the layer section 1 gives it.

| Row | Features | Present lines | Lanes at the assumption | Specs today | Sets to write |
| --- | --- | ---: | ---: | ---: | ---: |
| NB9 (#1151) | the seam, the exports of section 6, the guard | — | 3 (#1152 to #1154) | — | — |
| Kernel (#1155) | the kernel, `facts`, `kit`, `view`, `walk`, `errand`; the tags of section 2 | 3,835 + 2,946 | 7 | 34 | — |
| The hunter (#1156) | 19 + 5 always-on | 18,400 (pvp's 4,439 included) | 25 | 226 | 1 |
| Party (#1162) | 3 | 6,376 | 6 | 53 | 1 |
| Supplies (#1160) | 2 | 2,311 | 3 | 27 | 0 |
| Market and trade (#1163) | 2 | 4,595 | 4 | 10 | 1 |
| Other town errands (#1161) | 10 | 9,057 | 13 | 11 | 9 |
| Special (#1164) | 12 | 13,220 (the six PvP modes' 2,549 included) | 16 | 8 | 11 |
| Presets (#1165), NB7 and RS2 (#1166, #1167) | — | — | as filed | — | — |
| NB12 (#1168) | the present brain's 60,740 lines of measured features, less the kept types | — | 1 | — | — |

The pvp code is counted once: `pvp`'s 4,439 lines in the hunter's row, the six modes' 2,549 in the
special row, as the analyzer's map now divides them. In total: 48 features and 5 always-on packages, and 23 spec sets.
The rows sum to 78 lanes at the assumption: 74 for the kernel and the six groups, the rewrite
itself, and 4 for NB9's seam (3) and NB12 (1); the presets', NB7's and RS2's issues are as filed
and not counted.

## 9. What the new brain must keep, item by item (gate item 7, the seventh point)

| Item (`composition.md`) | How the design keeps it |
| --- | --- |
| One goroutine owns the brain and the world model; an injected clock; one writer a connection; the reader joined before the next dial; one owner for every shared value | Kept. The kernel's `Run` is the brain's goroutine, as today; features are values it calls, with no goroutine of their own. The clock and the sender come from the constructor (NB9). Shared values keep today's owners: `TravelMap` read-only after the build (section 7), the registries with their own locks, the door table. Facts and the record are written and read on the brain's goroutine only |
| The ordered rule table: first match wins, one place with its reasons, public names, attribution | Kept: section 3; the rule names and the rule a frame is attributed to do not change where behavior does not (NB4) |
| The order of the hooks on an event, for its four reasons | Kept: the per-kind `before` and `after` lists (section 4); writes of the brain's own (`castAt`) are named handlers in the list; one feature on both sides of `Apply` has an entry in each list; values between hooks are the record's; two features in one order on one kind and the other on another are two lists |
| `decide`'s 17 calls and two filters, its two tables; `send`'s 38 hooks; the calls when `Run` ends | Kept: the `before` list, the filters as skip sets, the two tables, the `sent` list, the stop column (section 4). Untried: the spike did not build these forms |
| How a session ends: what `Run` returns for each end, the releases before the connection closes | Kept: the kernel returns nil and the four errors NB9 exports, as today, and runs the stop column and the end list before it returns (section 3) |
| What the process reads | Kept: the always-on packages, the same metric names and log records (section 3). In a split run both brains write the same registries through the same kept code |
| Errands share an outline and little else | Kept: each errand is its feature's own state machine; `errand` holds the helpers and the interface, no script |
| What can turn a feature on at run time | Kept: a feature an order or a class change can turn on is in the profile's set and idle from the start (NB2); the always-on packages are in every brain |
| The limits, the login rate, the resource cap | Kept: the pacer's code, the driver's check, the guard (NB9); the login gate is not touched; memory and CPU against ME4's baseline in the split run (NB10) |
| A brain without a travel map, or without navigation | Kept: `TravelMap` stays optional behind `BrainConfig.Travel`, and a feature checks for a nil map where today's code does; `walk` without navigation walks straight, as today |

No item is broken.

## 10. What this changes in the plan

- **NB3:** the template is seven slots of thirteen handlers, entries doing one kind's work are
  split, derived events take no template, handlers declare their kinds, and the conditions around
  groups of calls are derived events (section 4). `composition.md` points here.
- **NB5:** the D71 uses are the 34 of section 5 (36 with the two of `prompts`), and NB7's needs list is also the way features ask
  each other what the bot keeps.
- **NB8:** `TravelMap` has 63 fields at `7e34b1b` (60 at `1390095`, not 59), and is not split.
- **NB10:** the order of the groups is NB10's own (supplies, town errands, party, market and trade), with its cost stated (section 5).
- **M18:** the sizes and the order of section 8. The issues are amended to this document after it
  merges (the amendment is part of #1148's acceptance).

## 11. Gaps

- **SH6 (#1144) is not merged,** and SH3, SH5 and SH7 wait for the e2e stack (#5). The gate's item
  6 is open on that.
- **The resolution is an estimate.** The classes of section 5 come from a scan of method bodies,
  not from types; each M18 PR checks the rows of its pairs.
- **Three packages are not measured apart,** `prompts`, `goal` and `idle` (rule bodies of
  `rules.go`, kept there by D72), and `duels` only in its one file (section 1); section 5 resolves
  them by hand, and an M18 PR that moves their code checks those rows.
- **`decide`'s and `send`'s forms are untried;** the kernel's PR is their first test.
- **The rewrite rate is assumed,** not measured; the hunter measures it.
- **`supplytrip.Hooks.FarmOver` is wired** (#1446): `wireTownHops` sets it (the warehouse lane's change), held by
  `TestTownHopsFarmOverIsTheSupplyTrips` and `TestSpecSupplyCauseTownSpell`; the issue is still open on GitHub and
  can close. The hunter with the town errands has the feature but no Town policy, so its hops never fire as a
  preset; `TestLiveTownErrands` plays them with the policy given.
- **34 D71 interfaces** (36 with `prompts`') is more than an exception sounds like. The owner allowed them for this case
  (PQ14); the list says where facts or events did not fit by the estimate's rules.
