# The new brain: its design

Item 7 of the gate (`docs/composition.md` section 9, #1147; this document is #1148). It turns
"Its shape" (NB1 to NB12) into a design, from phase 1's measurements, and states for each item of
"What the new brain must keep" how the design keeps it. Whether phase 2 starts, changes or stops
is the owner's decision (#1147), not this document's.

**Measured at** `1390095` (main, 2026-12-15). `docs/brain-crossings.md` was regenerated at that
commit for this document; every count below that comes from it is of that file. Counts marked
*estimate* come from a pattern scan described where they are used, and a PR that depends on one
counts it again (the plan's rule, "Gaps", "Estimates").

## 0. Inputs: the gate's items 1 to 6

| Item | State on 2026-12-15 |
| --- | --- |
| 1. BT1 and the first four contracts of BT4 | Met: #1083, #1088 to #1091 closed. #1087 stays open for BT4e (#1092), the two tables that grow with the features; its owner questions are open and this design keeps today's behavior for each |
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
| `internal/brain/<feature>` | One package for each FM4 feature, plus the always-on ones (below); one Go type holding that feature's state | the packages below it in the layer order, and the four base packages |
| `internal/brain/facts` | The fact types, the derived events and the per-event record's type: values, no behavior beyond reading them | `internal/botclient` only |
| `internal/brain/kit` | What features take from today's kernel files: `holds[K]`, `alarm`, the build of a bot (a fact the kernel computes), the skill toggles, `stepState` | `botclient`, `facts` |
| `internal/brain/view` | Functions with no state of their own that read the world model, the configuration, game data and facts: the calls the estimate below finds pure | `botclient`, `facts` |
| `internal/brain/walk` | The walker and the escape breaker (`walker*.go`, `water_escape.go`, `escape.go`) | `botclient`, `facts`, `kit`, `view` |
| `internal/brain/errand` | NB6's helpers: the approach to an NPC, the wait for an answer, `giveUp` (`visit.go`, `giveup.go`) and the errand interface | `botclient`, `facts`, `kit`, `view`, `walk` |

`internal/botclient` keeps what NB1 says (session, login, reader, world model, events,
registries, configuration types, `Action`, the pacer). Nothing under `internal/brain` is imported
by `botclient`.

### Layers

A package imports only packages of a lower layer, and inside a layer only those before it.
The layers are NB10's groups, so a group written later can call the groups already written:

0. base: `facts`, `kit` and `view` below all, then `walk` and `errand`;
1. the hunting core and the always-on features;
2. the party (ME2's first group, see "The order of the groups");
3. the supplies;
4. the market and trade;
5. the other town errands;
6. the special features;
7. the kernel.

Inside a layer the order is the one with the fewest places that cross upward (a search over
single moves, run on the measurements):

`view < walk < errand < combat < spots < rest < servitor < spoil < chat < inspect < outcome <
orders < status < trip < usemeter < buffs < shots < pvp < death < farming < loot < corpse <
partybuffer < party < shop < supplytrip < trade < market < warehouse < gear < dyes < enchant <
multisell < newbie < sevensigns < townhops < training < classchange < crafting < clan < valuables
< workshop < project < store < kernel`.

For this order only, the packages split out of one measured feature (below) are counted as that
feature, since the measurement cannot see them apart; their layers are the ones the table below
gives (the PvP modes in layer 6, `prompts`, `goal` and `idle` in layer 1).

### A feature that is off

The kernel builds a feature's value only when the profile's set names it (NB2), and registers its
handlers, rules, filters, `send` hooks and stop calls only then; a handler of a feature that is
off is absent from every list. A call into a lower feature that is off goes through a nil
pointer: every exported method of a feature is safe on a nil receiver and returns that feature's
"off" answer, and each package has a test that calls each exported method on nil. A fact of a
feature that is off is its zero value; a derived event with no handler is dropped; a D71
interface whose implementation is off is nil and its caller checks. The constructor still
refuses a set that names a feature the brain lacks (NB2).

### The features

One package for each of FM4's 48 features (`persona_parts.go`), and five that every brain holds
because their effects are outside the bot ("What can turn a feature on at run time"): `status`,
`inspect`, `outcome` (the stay record), `usemeter` and `partyclaim` (the party claims). The door
table stays in `botclient` (`DoorReporter`), fed by the kernel's `doors.Observe` entry.

"Present code" names the measured features (`testdata/crossing_features.txt`, a file's prefix
unless listed) the package is built from; "lines" is their non-test files at `1390095`; "rows" are
the play table's rule rows of the feature (`rules.go`); "specs" counts the `TestSpec` functions
whose revised tag (section 2) names it, so a spec of two features counts in both.

| Layer | Package | FM4 feature | Present code | Lines | Rows | Specs |
| --- | --- | --- | --- | ---: | --- | ---: |
| 0 | `walk` | — | walker | 1,937 | — | 0 |
| 0 | `errand` | — | visit, giveup | 487 | — | 1 |
| 0 | `view` | — | items, townnames, and 125 functions moved from others (section 5) | 222 | — | 0 |
| 1 | `death` | death | death (but `deathpenalty.go`), `ruleDead` | 986 | dead | 14 |
| 1 | `deathpenalty` | death penalty | `deathpenalty.go` | in death | recover | 4 |
| 1 | `prompts` | prompts | `rulePrompt` and the prompt answers of the kernel files | in kernel | prompt | 6 |
| 1 | `orders` | panel orders | command | 796 | command, stay | 9 |
| 1 | `combat` | combat | combat, engage, cast, rotation, finisher, restraint, undead | 1,670 | critical, heal, outnumbered, attacked | 33 |
| 1 | `pvp` | PvP guards | pvp: the fight against players and `pvp_guards.go`, `pvp_karma.go` | 6,853 (all of pvp) | guard | 6 |
| 1 | `spoil` | spoil | spoil | 270 | sweep | 3 |
| 1 | `corpse` | corpse casts | corpse | 306 | corpse | 3 |
| 1 | `servitor` | servitor | servitor | 899 | servitor, summon | 5 |
| 1 | `chat` | chat | chat | 205 | chat | 6 |
| 1 | `shots` | shots | shots | 619 | shots | 3 |
| 1 | `loot` | loot | loot, lootslots, weight | 1,328 | overweight, overweight hold, loot | 22 |
| 1 | `rest` | rest | rest | 259 | rest | 53 |
| 1 | `buffs` | buffs | buffpotion | 96 | rebuff, buffpotion | 4 |
| 1 | `trip` | gatekeeper trip | travel, escape (`escape_town.go`), strand | 1,162 | travel | 9 |
| 1 | `spots` | spots | spots, starter, earn, hunt, danger | 2,933 | spot | 15 |
| 1 | `farming` | farming | farm | 153 | farm | 12 |
| 1 | `goal` | goal | `ruleGoal` | in kernel | goal | 1 |
| 1 | `idle` | idle | `ruleIdle` | in kernel | idle | 3 |
| 1 | `status` | always on | status | 473 | — | 4 |
| 1 | `inspect` | always on | inspect | 545 | — | 1 |
| 1 | `outcome` | always on | outcome | 331 | — | 6 |
| 1 | `usemeter` | always on | usemeter | 428 | — | 4 |
| 1 | `partyclaim` | always on | `partyclaim.go` | in party | — | 0 |
| 2 | `party` | party | party (but `partyclaim.go`, `partymatch.go`), follow, channel, raise | 5,888 | raise, party, channel, assist, fare, craftgive, leader, pull, follow | 43 |
| 2 | `partyrooms` | party rooms | `partymatch.go` | in party | rooms | 0 |
| 2 | `partybuffer` | party buffer | support | 489 | combat rebuff, buff reach | 10 |
| 3 | `shop` | shop | shop, reagents, arrows | 1,577 | shop | 21 |
| 3 | `supplytrip` | supply trip | supplytrip, townprep | 666 | escape, supply | 6 |
| 4 | `market` | market | market, chain, customersale, demand | 3,457 | market | 1 |
| 4 | `trade` | trade | trade, handover | 1,138 | handover | 9 |
| 5 | `classchange` | class change | classchange | 248 | classchange | 0 |
| 5 | `training` | training | trainer | 531 | train | 10 |
| 5 | `gear` | gear | gear, ledger | 3,407 | gear | 1 |
| 5 | `multisell` | multisell | multisell, shadow, exchange | 1,629 | shadow, exchange | 0 |
| 5 | `dyes` | dyes | dyes | 547 | dyes | 0 |
| 5 | `warehouse` | warehouse | warehouse | 977 | warehouse | 0 |
| 5 | `enchant` | enchant | enchant | 335 | enchant | 0 |
| 5 | `newbie` | newbie guide | newbie | 145 | newbie | 0 |
| 5 | `sevensigns` | Seven Signs | sevensigns | 758 | signs | 0 |
| 5 | `townhops` | town hops | town | 236 | — (planned by `travel`) | 0 |
| 6 | `store` | store | store | 1,923 | store | 4 |
| 6 | `valuables` | valuables | valuables, ads, whispers | 2,507 | valuables | 1 |
| 6 | `clan` | clan member | clan | 486 | member | 0 |
| 6 | `crafting` | crafting | craft, crystal, recipe | 3,273 | announce, recipe, craft | 2 |
| 6 | `project` | recipe project | project, scrollsale | 1,266 | — | 0 |
| 6 | `workshop` | workshop | workshop | 1,216 | workshop | 0 |
| 6 | `duels` | duels | `pvp_party_duel.go` and the duel parts of pvp | in pvp | duel | 1 |
| 6 | `olympiad` | olympiad | `pvp_olympiad.go` | in pvp | olympiad, olympiad wait, olympiad entry | 0 |
| 6 | `partypvp` | party PvP | `pvp_party.go` | in pvp | party buff, party fight | 0 |
| 6 | `arena` | arena | `pvp_arena.go` | in pvp | arena leave, arena fight, arena | 0 |
| 6 | `siege` | siege | `pvp_siege.go` | in pvp | siege leave, siege fight, siege | 0 |
| 6 | `playerhunting` | player hunting | `pvp_finding.go` and the challenge | in pvp | hunt, challenge | 0 |
| 7 | `internal/brain` | — | kernel (`alarm.go`, `brain.go`, `build.go`, `escape.go`, `holds.go`, `rules.go`), decodeskip | 3,833 | — | 33 |

The play table has 75 rows; the store's table has 6 more, which repeat five of them and add
`store`. The hunter's 19 features hold 27 of the 75 (`dead`, `prompt`, `command`, `critical`,
`guard`, `heal`, `servitor`, `outnumbered`, `sweep`, `corpse`, `chat`, `shots`, `overweight`,
`attacked`, `overweight hold`, `recover`, `rest`, `summon`, `rebuff`, `buffpotion`, `stay`, `loot`,
`travel`, `spot`, `farm`, `goal`, `idle`), counted from `rules.go` against `huntingPart`; NB10's
27 stands and the plan's "26 to 30" is settled.

Where the measurement cannot see the split: eleven packages come out of a measured feature that
the analyzer does not divide (`deathpenalty` from death; `prompts`, `goal`, `idle` from the
kernel's files; `partyrooms`, `partyclaim` from party; the six PvP modes from pvp). Their
crossings with each other and with their source are inside one measured feature, so section 5
does not resolve them. The first step of M18 that touches them revises
`testdata/crossing_features.txt` to this table, as its header asks, and resolves what the
analyzer then shows by section 5's rules; this document is amended with the result (#1281).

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
| spoil, corpse, servitor, chat, shots, loot, rest, buffs, spots, farming, goal, idle | the tag of the same name (servitor also "servitors"); untagged `TestSpecSeatedStandsUpRecovered` (rest), `TestSpecPassesOverClaimedSpot` (spots) |
| trip | gatekeeper trip; untagged `TestSpecEscapeTownGearTrip` |
| status, inspect, usemeter | status; inspect; use meter |
| outcome | spot outcomes |
| party | bot party, player's party, assist, party window, party lead, party slot, party, party fare, crafting hand-over, party travel, leader watch, stranding, organizer, pull; untagged `TestSpecSoloHealerTrait`, `TestSpecMemberFollowsLeader`, `TestSpecDeclinesClaimedLeader` |
| partybuffer | party buffer, buffer |
| shop | shop; untagged: every spec of `spec_shop_test.go`, `spec_shop_book_test.go`, `spec_shop_sale_test.go` |
| supplytrip | supply trip |
| training | trainer, trainer give-up; untagged `TestSpecTrainerPageOpensSkillList` |
| gear, trade, store, valuables, crafting, duels, market | gear; trade; private store; valuables round; crafting; duel; customer sale |

The 37 `TestSpecOrder...` functions name two features each and run for a brain only when both are
in its list (`brain-orders.md`). Counts by package are in section 1's table; by layer: kernel 33,
base 1, the hunting core and the always-on 226 (deathpenalty 4, prompts 6, goal 1 and idle 3 included),
party 53, supplies 27, market and trade 10, town errands 11, special 8.

Applying the revision to the `// Features:` comments is a test-only edit of the spec files (the 32 tagged today and those with untagged specs), done in the
kernel's first PR (#1155) so that it lands with the registration of specs per brain (NB10); this
document does not edit them, to stay out of the spec files the running lanes edit.

## 3. The contracts and where each is kept (gate item 7, first point)

| Contract (BT4, `brain-orders.md`) | Where the new brain keeps it | What proves it |
| --- | --- | --- |
| `handle` before `World.Apply`: the 14 hooks and the captures (`inParty`, `member`) | The kernel's event lists, one file: each kind's `before` list starts from the template (section 4) | `TestSpecOrder...BeforeApply` (11), `TestSpecOrderEnteredDeadBeforeDeathRecord`, `TestSpecOrderSpotJoinAfterApply` |
| `handle` after `Apply`, before the switch | Each kind's `after` list, from the template | `TestSpecOrder...AfterApply`, `TestSpecOrderMeterBeforeCombatState`, `TestSpecOrderMeterBeforeStayEnd` |
| The switch's orders (spoil and corpse around `castRefused`, `castAt`'s clear, the gatekeeper flag, the reverse on `Die`) | The per-kind lists; `castRefused` a derived event emitted in the `SystemMessage` list at today's place | `TestSpecOrderSpoilBeforeCastRefused`, `...CorpseBeforeCastRefused`, `...StandCasterBeforeCastEnd`, `...OnceCastBeforeCastEnd`, `...GatekeeperFlagBeforeTripEnd`, `...CorpseBeforeSpoilOnDie`, `...DeathLogBeforeSpotLeave` |
| Values from hook to hook (`pvpAt`, the penalty mark, the gatekeeper flag, `enteredDie`, the captured membership) | Fields of the per-event record (`facts.Record`), owned by the kernel, reset for each event | the same specs |
| The tail (`reactAt`) | The record carries `pvpAt`; the kernel arms `reactAt` after the lists | `TestSpecOrderPvPAfterApply` |
| `decide`: the table chosen first, then 17 calls before the first rule, 3 that matter | The kernel's rule file: the store fact chooses the table; a `before` list in that file, in today's order, of entries features supply; the two filters (karma, stays) are entries that return a skip set, computed before the rows | `TestSpecOrderJoinTripBeforeFollowTrip`, `...KarmaFilterBeforeRules`, `...BufferStaysBeforeRules`, `...PlayerTownBeforeRules` |
| The rule table: order, names, attribution, first match wins, the stop column | The kernel's rule file, one list of names under the comment of its order; rows supplied by features; a row's `stop` is the feature's stop call | the rule names the specs assert (every `want`), `TestSpecSessionReleasesAtEachEnd` |
| `send`: the pacer and `out.Send` before any record; `guardSent` before `fightSent`; the rest free | The kernel's `sent` list in one file, after the pacer and the writer (section 4) | `TestSpecOrderSendBeforeRecord`, `TestSpecOrderGuardBeforeFightCount` |
| `wake`'s calls around the three (`tidyPartyClaim`, `resolveOrder` before; `standDieCheck`, `publishStatus`, `send`, `edgeCross` after) | The kernel's wake, in that order; `tidyPartyClaim` from `partyclaim`, `resolveOrder` from `orders`, `publishStatus` from `status`, `edgeCross` from `walk` | the order and session specs; `brain-orders.md` names them outside its lists, and the kernel's PR adds their rows |
| The limits | The present pacer's code (`botclient`, NB9 exports it); every frame through the kernel's one `send`; the driver's check on every spec; the guard under the sender (NB9) | `spec_limits_test.go`, the driver's frame check |
| How a session starts and ends | The kernel's `Run`: nil and the same four errors (exported by NB9), the releases (the rule table's stop column and the end list) before it returns, the first decision on entry | `spec_session_test.go` (13), `TestSpecFirstDecision*` |
| What the process reads | `status`, `inspect`, `outcome`, `usemeter` (always on); the metric names through the same `botmetrics.Bot`; the log records in the features that write them today (the death record in `death`, the trainer's give-up in `training`, ER1's line in `errand`) | `spec_process*_test.go` |
| What an errand under way blocks | The errand fact (`facts.Errand`: which errand, under way, a town errand, its NPC visits), written by the errand interface of NB6 for every errand, read by the party, the trade, the status | `spec_errands_test.go` tables |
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

The input is ME1's crossings at `1390095`: 744 ordered pairs of measured features (2,479 call,
1,169 read and 508 write places), one call-connected group of 70 features, 168 shortest cycles,
130 of them mutual pairs. Mapped to section 1's packages (the analyzer's feature granularity),
every place gets one resolution by these rules:

1. **Inside** one package: no crossing is left (383 places).
2. **View:** a call that reads only the world model, the configuration, the build and game data
   moves into `view` (566 places, 125 functions).
3. **Kernel:** a feature's use of the kernel's files moves to `kit` or becomes a fact (223 places;
   the table below).
4. **Down:** a package uses a lower one by its exported methods; a field read becomes an accessor
   and a field write a method of the owner (2,239 places).
5. **Up**, from a lower package to a higher one, by what the place does:
   - a read, or a call that changes nothing but a cache: a **fact** the higher one publishes (461);
   - a question about what the bot keeps or wants (keeps, wants, valuables, junk, upgrades): an
     entry of NB7's **needs list**, each with the feature that asked (68);
   - a call that changes the higher one's state and returns nothing the caller uses: a **derived
     event** the higher one handles (173);
   - a call that changes its state and returns an answer the caller uses in the same step: a
     **small interface** declared by the caller and wired by the kernel (D71) (45 places, 36
     methods, 32 interfaces, listed below).

Which call reads only, changes a cache, or changes state is an *estimate*: a scan of each
method's body for assignments through its receiver or the brain and of the calls it makes, with
the caches named (`built*`, `gearVal`, `gearModel`, `towns`, `fares`, `members`, `board`,
`pvpMix.version`, the pacer's refill). Spot checks: `worn` is a read with a cache; `preparing`
disarms its gate lazily and is read as a fact the owner keeps current; `errandRunning` and
`onErrand` are the errand fact (NB5); `gearModel.value` writes only its memo (`gear_model.go`), so
it is a fact although the scan's transitive writes reached the world through names it shares with
other methods. A PR that writes a pair checks its rows and, where a row is
wrong, amends this section.

### The order of the groups

NB10 says ME2 orders the groups, and ME2's table (`rule-decisions.md`) gives party, supplies,
market and trade, town errands, the order section 1 uses. The upward places the layers leave
between the four groups under each order (the places from the hunting core up into the four groups
are counted too; they are the same under every order):

| Order | Upward places |
| --- | ---: |
| supplies, town errands, market and trade, party (fewest) | 484 |
| supplies, town errands, party, market and trade (NB10's list) | 493 |
| party, supplies, market and trade, town errands (ME2's, used here) | 561 |
| party, market and trade, town errands, supplies (most) | 615 |

ME2's order costs 77 places more than the cheapest, each a fact, an event or an interface instead
of a call; it builds first the group that most decisions run in (party, 28.9 % of the decisions of
run 9b4abd0, against supplies 2.7 %). Which weighs more is the owner's choice: the design works
either way, since a crossing is resolved by the layer order whatever it is, and changing the order
moves rows between "down" and the up columns of the table below.

### The graph after the resolution

No cycle is left between packages: every import goes down a layer or to a package before it in
the order. The graph of calls (an import for a command) and of reads (an import for a read or a
query) the resolution leaves, the kernel apart (it imports every package), and every package also
importing `facts`, `kit` and `view`:

| package | calls (imports for a command) | reads (imports for a query or a field) |
| --- | --- | --- |
| store | errand, shop, trade, gear, multisell, crafting, valuables, workshop | orders, trip, market, warehouse, dyes, newbie, training, classchange |
| project | errand, spots, shop, supplytrip, trade, market, warehouse, gear, clan, valuables | trip, party, workshop |
| workshop | walk, spots, trade, warehouse, gear, multisell, crafting | status, shots, market, enchant, clan |
| valuables | walk, shots, shop, trade, warehouse, gear | market, enchant, crafting, clan |
| clan | usemeter, shots, shop, warehouse, gear | crafting |
| crafting | chat, orders, party, shop, warehouse, multisell | — |
| classchange | errand, training | pvp |
| training | errand, spots, party, shop | orders |
| townhops | errand, spots, trip | status, enchant |
| sevensigns | walk, errand, pvp, shop, multisell | — |
| newbie | errand | — |
| multisell | walk, errand, shop, gear | orders, shots, market |
| enchant | — | combat, party, gear |
| dyes | errand, pvp, shop, gear | shots |
| gear | errand, spots, trip, pvp, loot, shop, supplytrip, market, warehouse | status, usemeter, shots |
| warehouse | errand, loot, party, market | — |
| market | errand, spots, trip, usemeter, shots, pvp, shop, supplytrip, trade | walk, death |
| trade | walk, party, shop | status |
| supplytrip | walk, errand, spots, trip, usemeter, shots, death, loot, party, shop | status |
| shop | errand, usemeter, buffs, shots, loot, party | — |
| party | walk, errand, combat, spots, chat, orders, trip, usemeter, death, loot, partybuffer | rest, status, pvp |
| partybuffer | combat, servitor, pvp | rest, orders |
| corpse | — | combat, spoil, pvp |
| loot | walk, errand, spots, usemeter, shots | combat, pvp |
| farming | combat, spots | servitor, pvp, death |
| death | spots | combat, servitor, orders, trip, pvp |
| pvp | walk, errand, combat, spots, trip, usemeter | view, orders, status, shots |
| shots | usemeter | — |
| buffs | spots, usemeter | combat |
| usemeter | outcome | — |
| trip | errand, spots | status |
| status | spots | view, walk, orders |
| orders | spots, chat, inspect | — |
| outcome | — | spots, servitor |
| inspect | errand | spots |
| chat | — | — |
| spoil | combat | — |
| servitor | combat, spots | rest |
| rest | — | combat, spots |
| spots | walk, errand | combat |
| combat | walk | — |
| errand | walk | — |
| walk | — | — |
| view | — | — |

Today, on the same packages, the reads alone have 65 mutual pairs and the calls 61; ME1's call
graph is one group.

### What features take from the kernel's files

| Name | Places | Used by | Becomes |
| --- | ---: | --- | --- |
| `Brain.build` | 66 | classchange, combat, corpse, death, dyes, gear, outcome, party, partybuffer, pvp, rest, servitor, shop, spoil, spots, status, training | fact (the build) |
| `holds.held` | 34 | combat, market, multisell, newbie, party, pvp, sevensigns, shop, spots, townhops, training, trip, warehouse, workshop | `kit` |
| `Brain.toggle` | 31 | combat, corpse, death, errand, farming, loot, market, party, partybuffer, pvp, spoil, store, supplytrip, walk | `kit` |
| `holds.set` | 21 | combat, market, multisell, newbie, party, pvp, sevensigns, shop, spots, supplytrip, training, trip, warehouse | `kit` |
| `alarm.at` | 13 | chat, party, partybuffer | `kit` |
| `holds.prune` | 8 | combat, market, party, pvp, spots | `kit` |
| `Brain.stepState` | 7 | combat, pvp | `kit` |
| `Brain.buffWeapon` | 5 | party, partybuffer | `kit` |
| `alarm.armed` | 4 | chat, party, partybuffer | `kit` |
| `escapeBreaker.open` | 4 | death, party, walk | `walk` |
| `logoutState.requested` | 3 | inspect, orders | kernel; event "logout ordered", fact for `inspect` |
| `rule.name` | 3 | party | fact of the decision |
| `Brain.requestLogout` | 2 | orders | kernel; event "logout ordered" |
| `logoutState.commanded` | 2 | orders | kernel; event "logout ordered", fact for `inspect` |
| `escapeBreaker.landed` | 2 | death, walk | `walk` |
| `escapeBreaker.walker` | 2 | death, walk | `walk` |
| `buildKey.class` | 2 | gear, pvp | fact (the build) |
| `holds.extend` | 2 | party, spots | `kit` |
| `Brain.wornKind` | 2 | combat, pvp | `kit` |
| `stepState.player` | 1 | combat | `kit` |
| `buildKey.level` | 1 | gear | fact (the build) |
| `buildKey.role` | 1 | gear | fact (the build) |
| `buildKey.servitorLines` | 1 | gear | fact (the build) |
| `Brain.send` | 1 | inspect | an action the kernel sends |
| `logoutState.pending` | 1 | inspect | kernel; event "logout ordered", fact for `inspect` |
| `rule.stays` | 1 | party | fact of the decision |
| `stepState.breaking` | 1 | pvp | `kit` |
| `stepState.interrupt` | 1 | pvp | `kit` |
| `stepState.peel` | 1 | pvp | `kit` |

`Brain.build` and `buildKey`: the build is a fact the kernel computes once per decision and event
(today's cache). `holds`, `alarm`: types in `kit`. `Brain.toggle`, `stepState`, `buffWeapon`,
`wornKind`: `kit` functions over the world and the build (they read no feature's state).
`escapeBreaker`: `walk`. `logoutState` and `requestLogout`: the kernel owns the logout; `orders`
emits "logout ordered", and `inspect` reads a fact of it. `rule.name`, `rule.stays`: facts of the
decision (the rule that holds, the stay filter). `Brain.send` from `inspect`: the answer is an
action the kernel sends like any other, attributed to the panel's inspect.

Two methods take an owner the measurement does not give them, and the tables of this section count
them there:

- `Brain.flee` and `fleePoint` (`rules.go`), with the `fleeing` run of `brain.go`, are `combat`'s:
  flee orders the servitor out (`servitorStop`), casts the kit's Flee skill (`castOn`), and walks
  (`goTo`), so it is no `kit` function. `combat` calls it from its own rows (critical, outnumbered,
  attacked), and `pvp`'s break-off calls it down. What it reads above `combat` is a fact:
  `servitorStop` (the servitor's stop order, which changes nothing until the kernel sends it) and
  `karmaLine` (`pvp`'s karma margin).
- `Brain.castOn` (`support.go`) is the cast action every caster uses (stand, wait out a cast,
  `sightWalk`, select, cast), not a party buffer's service: it moves down into `combat`, its lowest
  user, where `castPending` and `sightWalk` already are. `servitor`, `pvp`, `party` and
  `partybuffer` call it down, and a brain without `partybuffer` still casts.

### The D71 interfaces

Every use, each declared by the caller and wired by the kernel. Each is one interface with one
implementation; a PR that finds a fact or an event fits removes it here.

| # | Caller | Implemented by | Methods |
| --- | --- | --- | --- |
| 1 | clan | project | `Brain.projectClanRows` |
| 2 | combat | pvp | `Brain.partyFoe` |
| 3 | crafting | workshop | `Brain.crystalLoot` |
| 4 | death | party | `Brain.partyTrip` |
| 5 | errand | party | `Brain.spawnWalk`, `Brain.townLeash` |
| 6 | loot | warehouse | `Brain.startPrivate` |
| 7 | market | gear | `Brain.sourcePieces` |
| 8 | market | warehouse | `Brain.startPrivate` |
| 9 | orders | party | `Brain.clearSlot` |
| 10 | orders | valuables | `Brain.whisperHeard` |
| 11 | party | workshop | `Brain.huntOver` |
| 12 | partybuffer | party | `Brain.defendTarget` |
| 13 | pvp | partybuffer | `Brain.assistTarget` |
| 14 | shop | dyes | `Brain.plannedDye` |
| 15 | shop | gear | `Brain.jumpGoal` |
| 16 | shop | market | `Brain.shopGoal` |
| 17 | shop | multisell | `Brain.shadowNext` |
| 18 | shop | supplytrip | `Brain.loadSendsHome` |
| 19 | shots | shop | `Brain.nextWeapon` |
| 20 | spots | market | `Brain.claimHuntSpot` |
| 21 | spots | townhops | `Brain.rotate` |
| 22 | spots | trip | `Brain.starterTrip` |
| 23 | spots | workshop | `Brain.workshopRotate` |
| 24 | supplytrip | workshop | `Brain.huntOver` |
| 25 | trade | market | `Brain.buysItem`, `Brain.postItemSale` |
| 26 | trade | project | `Brain.postScrollSale`, `Brain.projectComplete` |
| 27 | trade | store | `Brain.storeLoot` |
| 28 | trip | party | `Brain.fareHold` |
| 29 | trip | project | `Brain.saleTown` |
| 30 | usemeter | shots | `Brain.shotWeapons` |
| 31 | valuables | store | `Brain.tradeReady` |
| 32 | workshop | store | `Brain.buyWork`, `Brain.productWork` |

The errand interface of NB6 (is it under way, the NPC visits it holds, is it a town errand, drop
it) is not a D71 use: every errand implements it.

### Every upward pair

The pairs with an upward place, in the layer order, and what replaces each name. Every other pair
is a down call, inside one package, or a move to `view` or `kit`.

| from | to | places | fact | needs list (NB7) | derived event | interface (D71) |
| --- | --- | ---: | --- | --- | --- | --- |
| view | status | 1 | `Brain.nearestTown` |  |  |  |
| walk | spots | 7 | `Brain.swimOut`, `navPoint.m` |  | `spotVisit.adrift`, `swimFor.dest`, `swimFor.drops`, `swimFor.walk` |  |
| walk | pvp | 2 | `Brain.karmaArea`, `Brain.siegeArea` |  |  |  |
| walk | store | 1 | `storeState.stoodAt` |  |  |  |
| errand | orders | 1 | `orders.follow` |  |  |  |
| errand | party | 2 |  |  |  | `Brain.spawnWalk`, `Brain.townLeash` |
| combat | spots | 2 | `spotCand.i` |  |  |  |
| combat | rest | 1 | `Brain.restWithheld` |  |  |  |
| combat | servitor | 3 | `Brain.servitorLeading`, `Brain.servitorOrder`, `Brain.servitorStop` |  |  |  |
| combat | orders | 1 | `Brain.assisted` |  |  |  |
| combat | pvp | 31 | `Brain.castInRange`, `Brain.duelFoe`, `Brain.fightKind`, `Brain.fightRule`, `Brain.inDuel`, `Brain.karmaLine`, `Brain.longCastHeld`, `Brain.meleeInRange`, `Brain.moveOK`, `Brain.olympiadFoe`, `Brain.poleHeld`, `Brain.poleReposition`, `Brain.sameField`, `Brain.selectPending`, `Brain.selfHealer`, `Brain.siegeAlly`, `Brain.standIn`, `Brain.stepHeld`, `Brain.swingHeld` |  | `Brain.pkFightBack`, `Brain.pvpCast` | `Brain.partyFoe` |
| combat | partybuffer | 1 | `assistPlan.target` |  |  |  |
| combat | party | 1 | `Brain.buffsMembers` |  |  |  |
| spots | servitor | 2 | `Brain.servitorModel`, `Brain.spotMargin` |  |  |  |
| spots | outcome | 3 | `Brain.stayArrive`, `Brain.stayEnd`, `spotStay.open` |  |  |  |
| spots | status | 1 | `Brain.nearestTown` |  |  |  |
| spots | trip | 13 | `Brain.farmsNear`, `Brain.planTrip`, `travelTrip.onward`, `travelTrip.unpaidUntil`, `travelTrip.v` |  | `travelTrip.onward` | `Brain.starterTrip` |
| spots | pvp | 3 | `Brain.karmaWalkFailed`, `Brain.siegeBlocks` |  |  |  |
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
| rest | party | 3 | `Brain.buffsMembers`, `Brain.partyCrew`, `Brain.rebuffCost` |  |  |  |
| servitor | partybuffer | 7 | `buffKey.target` |  | `buffKey.skill`, `buffKey.target` |  |
| servitor | shop | 15 | `reagent.count`, `reagent.item` |  | `reagent.count`, `reagent.item` |  |
| chat | valuables | 5 | `whisperOut.to`, `whisperQueue.out` |  | `Brain.ruleWhisper`, `Brain.whisperSent`, `whisperQueue.out` |  |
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
| orders | pvp | 1 |  |  | `Brain.heardDuel` |  |
| orders | party | 13 |  |  | `Brain.heardJoin`, `Brain.playerInviteMe`, `Brain.setPartySlot`, `Brain.unparty`, `Brain.wakeBy` | `Brain.clearSlot` |
| orders | townhops | 1 |  |  | `Brain.farmNow` |  |
| orders | crafting | 3 |  |  | `Brain.craftOrder`, `Brain.heardClan`, `Brain.heardCraft` |  |
| orders | valuables | 1 |  |  |  | `Brain.whisperHeard` |
| orders | project | 1 |  |  | `Brain.abandonProject` |  |
| status | pvp | 1 | `Brain.pvpStatus` |  |  |  |
| status | party | 7 | `Brain.buffsMissing`, `Brain.carryTrip`, `Brain.lapsesWithin`, `Brain.partyCall`, `Brain.statusErrand`, `Brain.stranded`, `partyStrand.carried` |  |  |  |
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
| usemeter | shots | 5 | `Brain.buyShot`, `weapon.atkSpd`, `weapon.soulshots`, `weapon.spiritshots` |  |  | `Brain.shotWeapons` |
| usemeter | supplytrip | 1 | `townPrep.armed` |  |  |  |
| shots | shop | 2 | `shopList.products` |  |  | `Brain.nextWeapon` |
| shots | market | 1 | `marketBook.prices` |  |  |  |
| shots | gear | 8 | `Brain.valuer`, `Brain.worn`, `gearItem.part`, `gearModel.role`, `gearModel.tank` | `Brain.beatsBy` |  |  |
| shots | multisell | 1 |  | `Brain.keptWeapon` |  |  |
| shots | clan | 2 |  |  | `clanShots.grades`, `clanShots.table` |  |
| pvp | partybuffer | 11 | `Brain.healSkill`, `Brain.patients`, `assistPlan.seen`, `assistPlan.target` |  | `buffKey.skill`, `buffKey.target` | `Brain.assistTarget` |
| pvp | party | 7 | `Brain.channelMate`, `Brain.onErrand`, `partyStrand.carried` |  |  |  |
| pvp | supplytrip | 3 | `Brain.onFoot`, `supplyTrip.active` |  |  |  |
| pvp | gear | 22 | `Brain.townFare`, `gearInputs.key`, `gearModel.build`, `gearModel.buildOf`, `gearModel.calib`, `gearModel.dressed`, `gearModel.in`, `gearModel.norm`, `gearModel.pvp`, `gearModel.value`, `outfit.dyes`, `outfit.key`, `outfit.sets`, `outfit.shot`, `outfit.w` |  | `gearModel.pvp` |  |
| pvp | classchange | 1 | `classVisit.nobleAsked` |  |  |  |
| death | party | 6 | `Brain.leaderReported`, `Brain.partyCrew`, `Brain.recallAfterLeader` |  | `Brain.chaseRecall`, `Brain.leaveSlot` | `Brain.partyTrip` |
| death | shop | 1 |  | `Brain.floor` |  |  |
| farming | party | 2 | `Brain.gathering` |  |  |  |
| loot | party | 6 | `Brain.craftAside` | `Brain.keepForKeeper`, `Brain.keeperFits`, `Brain.keeperTakes`, `Brain.keptForKeeper`, `Brain.requeueKept` |  |  |
| loot | shop | 6 | `shopVisit.v` | `Brain.junk`, `Brain.keepsItem`, `Brain.uses` |  |  |
| loot | supplytrip | 1 | `Brain.preparing` |  |  |  |
| loot | warehouse | 17 | `WarehouseStatus.Known`, `privateQueue.ahead`, `warehouseErrand.openDue`, `warehouseErrand.private`, `warehouseErrand.queue`, `warehouseErrand.retryAt`, `warehouseErrand.running`, `warehouseErrand.stashed` |  | `WarehouseRequest.Anchor`, `WarehouseRequest.Deposit`, `WarehouseRequest.Look`, `WarehouseRequest.Reach`, `WarehouseRequest.stash`, `warehouseErrand.stashed` | `Brain.startPrivate` |
| loot | gear | 23 | `Brain.pieceScore`, `Brain.worn`, `gearItem.grade`, `gearItem.part`, `gearState.refused` | `Brain.beats`, `Brain.keepsForSet`, `Brain.spareSetPiece`, `Brain.upgrade`, `Brain.wearsNext` |  |  |
| loot | valuables | 3 |  | `Brain.valuable`, `Brain.valuableFees` |  |  |
| loot | project | 1 | `Brain.saleScroll` |  |  |  |
| loot | store | 1 | `storeState.stoodAt` |  |  |  |
| partybuffer | party | 1 |  |  |  | `Brain.defendTarget` |
| partybuffer | shop | 3 | `reagent.count`, `reagent.item` |  |  |  |
| party | shop | 5 | `shopVisit.v` |  | `shopVisit.teleported`, `shopVisit.v` |  |
| party | supplytrip | 9 | `Brain.onFoot`, `supplyTrip.active`, `townPrep.armed` |  |  |  |
| party | trade | 17 | `Brain.boardTown`, `handoverRun.post`, `handoverRun.rows`, `handoverRun.takes` |  | `handoverRun.failed`, `handoverRun.handed`, `handoverRun.id`, `handoverRun.post`, `handoverRun.price`, `handoverRun.rows`, `handoverRun.sale`, `handoverRun.sent` |  |
| party | market | 5 | `Brain.huntHolds`, `Brain.readBoard`, `marketVisit.end`, `marketVisit.v` |  | `marketVisit.v` |  |
| party | warehouse | 3 | `warehouseErrand.running` |  | `warehouseErrand.fail`, `warehouseErrand.v` |  |
| party | gear | 1 | `gearState.until` |  |  |  |
| party | dyes | 6 | `dyeVisit.v` |  | `dyeVisit.end`, `dyeVisit.v` |  |
| party | enchant | 2 | `Brain.inTown` |  |  |  |
| party | multisell | 6 | `exchangeErrand.v`, `shadowErrand.v` |  | `exchangeErrand.end`, `exchangeErrand.v`, `shadowErrand.end`, `shadowErrand.v` |  |
| party | newbie | 3 | `newbieVisit.v` |  | `newbieVisit.v` |  |
| party | townhops | 1 | `townRota.farm` |  |  |  |
| party | training | 9 | `trainerVisit.npc`, `trainerVisit.v`, `trainerVisit.walk` |  | `trainerVisit.reset`, `trainerVisit.v`, `trainerVisit.walk` |  |
| party | classchange | 8 | `classVisit.v` |  | `classVisit.asked`, `classVisit.menu`, `classVisit.v` |  |
| party | valuables | 4 | `Brain.errandRunning`, `sessionRound.phase` |  |  |  |
| party | workshop | 3 | `workshopCycle.town`, `workshopCycle.until` |  |  | `Brain.huntOver` |
| party | store | 4 | `storeState.stoodAt` |  | `storeState.active` |  |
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
| crafting | clan | 1 | `Brain.shotGradesNow` |  |  |  |
| crafting | workshop | 45 | `Brain.crystalWorth`, `Brain.workshopLearn`, `workshopCycle.aged`, `workshopCycle.bought`, `workshopCycle.productSeen`, `workshopCycle.shopGear`, `workshopKeep.crystals`, `workshopKeep.materials`, `workshopKeep.products` | `Brain.unwantedGear`, `Brain.workshopKeep` | `Brain.endWorkshopCraft`, `Brain.tripWorkshopCraft`, `Brain.workshopReplan`, `workshopCycle.aged`, `workshopCycle.bought`, `workshopCycle.productSeen`, `workshopCycle.shopGear` | `Brain.crystalLoot` |
| crafting | store | 8 | `buyListed.gear`, `buyListed.row`, `buySession.held`, `buySession.rows`, `storeState.buy` |  |  |  |
| clan | valuables | 1 |  | `Brain.valuable` |  |  |
| clan | project | 4 | `projectBook.open` |  | `Brain.projectToClan` | `Brain.projectClanRows` |
| valuables | project | 1 |  | `Brain.projectKeeps` |  |  |
| valuables | store | 10 | `Brain.called`, `Brain.storeListed`, `Brain.storePrice` |  | `storeState.active` | `Brain.tradeReady` |
| workshop | store | 8 | `Brain.called`, `storeState.kind`, `storeState.products` |  | `Brain.pickSession`, `storeState.active` | `Brain.buyWork`, `Brain.productWork` |

The 125 functions that move to `view`: `Brain.adena`, `Brain.affords`, `Brain.agreedDeal`, `Brain.arenaAt`, `Brain.bagFull`, `Brain.between`, `Brain.bookRoom`, `Brain.botLevels`, `Brain.bowEquipped`, `Brain.bowWaits`, `Brain.buffDue`, `Brain.buffDueWithin`, `Brain.buyListable`, `Brain.buyPrice`, `Brain.carried`, `Brain.carriedLoose`, `Brain.carrying`, `Brain.castReach`, `Brain.castReady`, `Brain.chatDelay`, `Brain.classOf`, `Brain.craftGiveFrom`, `Brain.craftLevel`, `Brain.craftStock`, `Brain.crafting`, `Brain.demandSettings`, `Brain.dualsOn`, `Brain.firstShotRate`, `Brain.fitBand`, `Brain.gatherHold`, `Brain.gearClass`, `Brain.gearFits`, `Brain.gearItem`, `Brain.giveUp`, `Brain.hold`, `Brain.huntLeads`, `Brain.huntReceiver`, `Brain.immobile`, `Brain.inBotParty`, `Brain.inTradeRange`, `Brain.inviteSent`, `Brain.isShadow`, `Brain.itemSaleOn`, `Brain.keepsPvPItem`, `Brain.keepsRecovery`, `Brain.keepsScroll`, `Brain.leader`, `Brain.leaderStands`, `Brain.leading`, `Brain.leadsBotMembers`, `Brain.leadsBotParty`, `Brain.leadsWide`, `Brain.learnable`, `Brain.learnableBy`, `Brain.liveServitor`, `Brain.loadFits`, `Brain.manufactureWork`, `Brain.mateRestrained`, `Brain.mayFlee`, `Brain.memberActive`, `Brain.memberShotGrades`, `Brain.merchantPays`, `Brain.missingItem`, `Brain.monsterOnly`, `Brain.nearestNPC`, `Brain.partyClaimEvent`, `Brain.partyHunt`, `Brain.partyMate`, `Brain.partyMateNamed`, `Brain.penaltyLog`, `Brain.projectScroll`, `Brain.projectShare`, `Brain.projectsOn`, `Brain.raiseScrollWants`, `Brain.rawWorn`, `Brain.reaches`, `Brain.reactDelay`, `Brain.reagentOf`, `Brain.recipeWorth`, `Brain.recoveryWants`, `Brain.releaseCraftBoard`, `Brain.releasePartyClaim`, `Brain.reported`, `Brain.restockOf`, `Brain.rotates`, `Brain.safeToEscape`, `Brain.sameArena`, `Brain.scrollSaleOn`, `Brain.shareLevel`, `Brain.shotStock`, `Brain.shotTable`, `Brain.shotWithoutCrystal`, `Brain.shotsFor`, `Brain.signsMode`, `Brain.skillAt`, `Brain.skillData`, `Brain.slotAnswer`, `Brain.slotted`, `Brain.slowed`, `Brain.soldNear`, `Brain.soldWithin`, `Brain.spell`, `Brain.spiritshotCharged`, `Brain.spotItems`, `Brain.spotNear`, `Brain.spotWeight`, `Brain.stepShares`, `Brain.summonAffords`, `Brain.summonFrom`, `Brain.summonLife`, `Brain.supplyCures`, `Brain.supplyPotion`, `Brain.takesDuels`, `Brain.tripChoose`, `Brain.tripCount`, `Brain.unarmedBow`, `Brain.unsaved`, `Brain.valuableUnit`, `Brain.valuablesByScore`, `Brain.vitals`, `Brain.weightCap`, `Brain.withdrawRows`, `Brain.workshopInput`, `Brain.workshopShot`, `Brain.workshops`.

## 6. The surface of kept code (gate item 7, third point; #1151)

ME1's Surface table (`brain-crossings.md`, "Surface", at `1390095`) is the list, name by name:
622 unexported names of kept code that brain code uses. #1151 exports them by these rules:

- **Methods, functions, constants, variables and types** (173 methods, 19 functions, 147
  constants, 19 variables, 29 types) are exported under their own name, capitalized, except the
  names only code that stays in `botclient` uses (below).
- **Fields of kept types other than `TravelMap`** (175): read ones get an accessor; the 106
  written ones are written today by brain code, and each gets the owner's method that states the
  write, or moves with its feature (the `PartyClaims` writes are the `partyclaim` package's, which
  calls the registry's methods).
- **`TravelMap`** (60 fields, 31 methods): section 7.
- **Kept code the measurement counts as features.** Two files hold code that stays in `botclient`
  although the analyzer's map gives them to a feature: `travel.go`'s builder, `NewTravelMap` (which
  `cmd/bots` calls, with `setHennas`), and `decodeskip.go`'s `gameDecodeError` and
  `loginDecodeError` (which `login.go` and `character.go` call). The names only they use stay
  unexported: the eight functions `indexBuffPotions`, `indexMaxCharges`, `indexMultisells`,
  `indexPotions`, `indexShots`, `indexSkillStacks`, `indexSupply`, `indexWeights`; the method
  `TravelMap.setHennas`; the type `decodeError`. The rest of `travel.go` goes with `trip`; of
  `decodeskip.go` only `Brain.skipped` is brain code (the kernel's), the rest is the session's.
  The map is revised with the rest (#1281).
- **Not exported:** the 41 fields brain code writes and never reads. The writes go through the
  owner's methods (the bullet on fields) or stay in kept code:
  - `TravelMap` (13, written only by `NewTravelMap`): `aggro`, `bosses`, `corpseTimes`,
    `maxCharges`, `monsters`, `npcLevels`, `potions`, `reagents`, `refMobs`, `skillStacks`,
    `stacks`, `supply`, `undead`;
  - `decodeError` (5, written only by its two constructors): `err`, `key`, `length`, `login`,
    `packet`;
  - `PartyClaims` (5, the `partyclaim` package's, through the registry's methods): `byBot`,
    `byLeader`, `carried`, `fares`, `roomJoins`;
  - the other 18, each through a method or constructor of its owner type that #1151 adds:
    `AdBoard` `last`, `perHour`, `regionGap` (valuables); `Channel` `asked` and `ChannelParty`
    `askedAt` (party); `CraftBoard` `clans` (crafting); `OutcomeQueue` `ch` (outcome); `SelfState`
    `answerLag` (walk); `demandPiece` `most`, `gradePiece` `item`, `most`, `pays`, `wantPiece`
    `units` (market, gear); `marketBuyRow` `count`, `marketCraftRow` `product`, `marketListing`
    `name` (store); `stockCount` `count`, `item` (workshop).

  A name of this list that gains a reader is exported then.
- **Added to it:** the four errors of a session's end, the session's constructor (NB9), the
  pacer's methods (`pacer` is in the table), and what `view`'s 125 functions read that the table
  does not list yet (they are brain code today, so their names are in the table already; a
  function that moves into kept code instead adds its own exported name).

The 51 names whose only user is the kernel are in the export list too: the new kernel needs them.

## 7. `TravelMap` (gate item 7, the fifth question)

**Not split.** `TravelMap` stays one type behind `BrainConfig.Travel`, and the new brain reads it
only through methods.

- It is written once: every field is set by the builder in `travel.go` (the one method that
  assigns its receiver, `setHennas`, is called only by the builder), and then shared read-only
  across the bots' goroutines. That ownership is what a split would have to keep, and one type
  keeps it most simply.
- 45 of its 60 fields are read by features other than the builder; 15 are the builder's alone.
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
| Kernel (#1155) | the kernel, `facts`, `kit`, `view`, `walk`, `errand`; the tags of section 2; the analyzer's map | 3,833 + 2,646 | 7 | 34 | — |
| The hunter (#1156) | 19 + 5 always-on | 20,312 (pvp's 6,853 included) | 25 | 226 | 1 |
| Party (#1162) | 3 | 6,377 | 5 | 53 | 1 |
| Supplies (#1160) | 2 | 2,243 | 3 | 27 | 0 |
| Market and trade (#1163) | 2 | 4,595 | 4 | 10 | 1 |
| Other town errands (#1161) | 10 | 8,813 | 13 | 11 | 9 |
| Special (#1164) | 12 | 10,671 + the PvP modes | 10 | 8 | 11 |
| Presets (#1165), NB7 and RS2 (#1166, #1167) | — | — | as filed | — | — |
| NB12 (#1168) | the present brain's 59,490 lines of measured features, less the kept types | — | 1 | — | — |

The pvp code is counted once, in the hunter's row; the modes' share of it moves to the special
row when the analyzer's map is revised. In total: 48 features and 5 always-on packages, and 23 spec sets.
The rows sum to 71 lanes at the assumption: 67 for the kernel and the six groups, the rewrite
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
- **NB5:** the D71 uses are the 32 of section 5, and NB7's needs list is also the way features ask
  each other what the bot keeps.
- **NB8:** `TravelMap` has 60 fields, not 59, and is not split.
- **NB10:** the order of the groups is ME2's, with its cost stated (section 5).
- **M18:** the sizes and the order of section 8. The issues are amended to this document after it
  merges (the amendment is part of #1148's acceptance).

## 11. Gaps

- **SH6 (#1144) is not merged,** and SH3, SH5 and SH7 wait for the e2e stack (#5). The gate's item
  6 is open on that.
- **The resolution is an estimate.** The classes of section 5 come from a scan of method bodies,
  not from types; each M18 PR checks the rows of its pairs.
- **Eleven packages are not measured apart** (section 1); their crossings are resolved when the
  analyzer's map is revised (#1281).
- **`decide`'s and `send`'s forms are untried;** the kernel's PR is their first test.
- **The rewrite rate is assumed,** not measured; the hunter measures it.
- **32 D71 interfaces** is more than an exception sounds like. The owner allowed them for this case
  (PQ14); the list says where facts or events did not fit by the estimate's rules.
