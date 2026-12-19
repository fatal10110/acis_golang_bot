# Decisions by rule and preset, from a home run

The table of ME2 ([`composition.md`](composition.md) section 8, #1132 and #1134): how much each
rule row and each feature group is played. It orders the feature groups of NB10. It does not define
a preset's feature set: a rule that did not fire in one run (an enchant, a class change at 40, an
Olympiad match) is still played. The set comes from the configuration (NB2).

## The run

| | |
| --- | --- |
| Build | `9b4abd0`, with each of FE2's four rest switches on for about half the accounts (0.5 share, drawn independently) |
| Time | 2026-12-14, from 07:26:56; counts read at 11:30:08 (+02:00) |
| Bots | 1,000, all online; about 4,005 bot-hours |
| Source | the run's last dashboard snapshot, `metrics.rules_by_preset` |
| Decisions | 10,728,663 |

This is the run of FE2's rest rules that the plan expects this table from (`composition.md`,
"Delivery"). It replaces the table read from the `aae2684` run
([`brain-baseline.md`](brain-baseline.md) "The run").

- **Half the bots had each rest switch on** (`-rest-on-need-share`, `-rest-plain-hit-share`,
  `-rest-with-party-share` and `-rest-for-rebuff-share`, all 0.5), so a count here mixes bots with a
  switch on and bots with it off. The snapshot does not split decisions by switch, and no effect of
  a switch can be read from these tables. The on/off comparisons are in the
  [run report on #1068](https://github.com/fatal10110/acis_golang_bot/issues/1068#issuecomment-7693928849).
- **The run was not clean.** The game server was redeployed at 08:22 and every bot reconnected
  once, which weakens a comparison with `aae2684`.

## What is counted

One count is one decision in which that rule was the first to match, a decision to hold still
included. It is not a count of actions, nor of time: a rule that waits counts again each time the
bot decides. A bot in store mode runs a shorter rule table with the same names, so its counts are
in these rows too (`handover` takes in the handovers of a store session).

Every decision of rule `rest` also has one cause (#1068), counted in `metrics.rest_causes` (by
cause) and `metrics.rest_causes_by_preset` (keyed `preset/cause`, only those seen), so the causes
of a preset add up to its `preset/rest`: `hp` and `mp` (a resource under its sit level, a rest
started for it included), `hp_band` and `mp_band` (held between the sit level and the stand
level, nothing low any more), `kept` (a rest another rule set, the crafter's), `leader` (a member
of a bot party holding a rest above its sit levels until its leader engages or stands) and `stand`
(the decision that stands the bot up).

The rows stand under the features of FM4a (`composition.md` section 5, "The rule rows by
feature").

## The order of the feature groups

The order of the groups that NB10 puts on top of the hunting core **still holds**: it is the same
in this run as in `aae2684`, by decisions.

| Order | Group | `aae2684` | Share | `9b4abd0` | Share |
| ---: | --- | ---: | ---: | ---: | ---: |
| 1 | **Party** | 3,436,239 | 30.1 % | 3,097,997 | 28.9 % |
| 2 | **Supplies** | 282,948 | 2.5 % | 293,201 | 2.7 % |
| 3 | **Market and trade** | 186,798 | 1.6 % | 158,442 | 1.5 % |
| 4 | **Town errands** | 73,999 | 0.65 % | 97,512 | 0.91 % |

NB10 and #1159 list them as supplies, town errands, party, market and trade.

How firm the order is:

- Party's first place rests on `follow`, which is 2,821,246 of its 3,097,997 decisions, 1,937,005
  of them by the support preset. Without `follow` party has 276,751, which is less than supplies:
  the order would be supplies, party, market and trade, town errands.
- Without the support preset's decisions the order is the same.

The special features are not among these groups: NB10 brings them with the presets that need them.
By decisions they are the store (141,964), the PvP modes (5,410), the valuables (5,179) and
crafting (2,274). The hunting core (6,926,684, 64.6 %) is in every profile and is not ordered.

`rest` is 1,644,235 decisions (15.3 %) here and was 2,142,951 (18.8 %) in `aae2684`. A share of
decisions is not the share of time that the acceptance of #1068 measures.

## By part and preset

| Part | All | Share | farmer | support | merchant | pvp | town | workshop |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| hunting core | 6,926,684 | 64.6 % | 3,761,125 | 1,911,548 | 364,176 | 426,008 | 340,979 | 122,848 |
| party | 3,097,997 | 28.9 % | 781,353 | 2,014,064 | 124,979 | 153,096 | 0 | 24,505 |
| supplies | 293,201 | 2.7 % | 153,695 | 81,248 | 20,783 | 14,588 | 11,200 | 11,687 |
| market and trade | 158,442 | 1.5 % | 60,099 | 14,265 | 73,056 | 3,715 | 4,977 | 2,330 |
| town errands | 97,512 | 0.91 % | 41,473 | 28,381 | 10,366 | 5,390 | 4,915 | 6,987 |
| store | 141,964 | 1.3 % | 0 | 0 | 62,421 | 0 | 0 | 79,543 |
| PvP modes | 5,410 | 0.05 % | 0 | 0 | 0 | 5,410 | 0 | 0 |
| valuables | 5,179 | 0.05 % | 0 | 0 | 5,179 | 0 | 0 | 0 |
| crafting | 2,274 | 0.02 % | 0 | 0 | 0 | 0 | 0 | 2,274 |
| all | 10,728,663 | 100 % | 4,797,745 | 4,049,506 | 660,960 | 608,207 | 362,071 | 250,174 |

The snapshot holds no count of bots by preset, so a column says how much of the run's decisions the
preset made, not what one bot of it does. The run's bot list has the counts: farmer 450, support
340, pvp 80, merchant 60, town 40, workshop 30. The `crafter` preset has no column: no account was
`crafter` in this run.

## By rule

The parts are in the order above, the features of a part by their decisions, and the rows of a
feature too. 27 of the 75 rows did not fire. They are still played: see the top of this document.

### Hunting core: 6,926,684 (64.6 %)

| Feature | Rule | All | farmer | support | merchant | pvp | town | workshop |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| combat | attacked | 1,763,419 | 1,081,912 | 421,636 | 123,748 | 76,597 | 39,645 | 19,881 |
| combat | outnumbered | 228,366 | 95,814 | 98,905 | 15,795 | 7,852 | 5,227 | 4,773 |
| combat | heal | 134,452 | 0 | 131,667 | 0 | 0 | 2,785 | 0 |
| combat | critical | 51,848 | 16,423 | 26,814 | 1,081 | 1,483 | 5,193 | 854 |
| combat | *all 4 rows* | *2,178,085* | *1,194,149* | *679,022* | *140,624* | *85,932* | *52,850* | *25,508* |
| rest | rest | 1,644,235 | 766,067 | 496,592 | 60,992 | 135,144 | 169,704 | 15,736 |
| spots | spot | 1,050,897 | 603,383 | 186,482 | 78,585 | 61,429 | 63,341 | 57,677 |
| buffs | rebuff | 606,933 | 311,632 | 239,241 | 1,942 | 45,373 | 8,745 | 0 |
| buffs | buffpotion | 3,614 | 2,127 | 541 | 353 | 211 | 245 | 137 |
| buffs | *all 2 rows* | *610,547* | *313,759* | *239,782* | *2,295* | *45,584* | *8,990* | *137* |
| farming | farm | 602,053 | 469,756 | 56,662 | 40,396 | 27,903 | 5,192 | 2,144 |
| loot | loot | 531,526 | 281,379 | 190,311 | 22,767 | 24,221 | 8,024 | 4,824 |
| loot | overweight | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| loot | overweight hold | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| loot | *all 3 rows* | *531,526* | *281,379* | *190,311* | *22,767* | *24,221* | *8,024* | *4,824* |
| idle | idle | 137,507 | 43,057 | 13,869 | 2,601 | 35,523 | 31,942 | 10,515 |
| death | dead | 85,606 | 41,544 | 30,164 | 7,602 | 4,708 | 129 | 1,459 |
| gatekeeper trip | travel | 79,307 | 45,318 | 16,119 | 7,651 | 5,217 | 769 | 4,233 |
| prompts | prompt | 3,953 | 1,307 | 1,719 | 224 | 172 | 13 | 518 |
| panel orders | command | 1,737 | 833 | 673 | 126 | 81 | 0 | 24 |
| panel orders | stay | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| panel orders | *all 2 rows* | *1,737* | *833* | *673* | *126* | *81* | *0* | *24* |
| death penalty | recover | 649 | 316 | 153 | 65 | 33 | 23 | 59 |
| spoil | sweep | 314 | 52 | 0 | 248 | 0 | 0 | 14 |
| shots | shots | 243 | 205 | 0 | 0 | 36 | 2 | 0 |
| PvP guards | guard | 25 | 0 | 0 | 0 | 25 | 0 | 0 |
| corpse casts | corpse | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| servitor | servitor | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| servitor | summon | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| servitor | *all 2 rows* | *0* | *0* | *0* | *0* | *0* | *0* | *0* |
| chat | chat | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| goal | goal | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

### Party: 3,097,997 (28.9 %)

| Feature | Rule | All | farmer | support | merchant | pvp | town | workshop |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| party | follow | 2,821,246 | 637,913 | 1,937,005 | 102,787 | 121,938 | 0 | 21,603 |
| party | assist | 122,354 | 74,702 | 19,985 | 11,744 | 14,675 | 0 | 1,248 |
| party | pull | 54,885 | 40,301 | 0 | 7,010 | 7,574 | 0 | 0 |
| party | leader | 46,636 | 16,226 | 24,394 | 2,436 | 2,486 | 0 | 1,094 |
| party | raise | 16,964 | 6,495 | 9,262 | 604 | 423 | 0 | 180 |
| party | party | 3,844 | 3,296 | 0 | 353 | 185 | 0 | 10 |
| party | craftgive | 276 | 171 | 72 | 33 | 0 | 0 | 0 |
| party | channel | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| party | fare | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| party | *all 9 rows* | *3,066,205* | *779,104* | *1,990,718* | *124,967* | *147,281* | *0* | *24,135* |
| party rooms | rooms | 19,573 | 1,738 | 11,677 | 12 | 5,776 | 0 | 370 |
| party buffer | buff reach | 8,984 | 137 | 8,847 | 0 | 0 | 0 | 0 |
| party buffer | combat rebuff | 3,235 | 374 | 2,822 | 0 | 39 | 0 | 0 |
| party buffer | *all 2 rows* | *12,219* | *511* | *11,669* | *0* | *39* | *0* | *0* |

### Supplies: 293,201 (2.7 %)

| Feature | Rule | All | farmer | support | merchant | pvp | town | workshop |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| shop | shop | 223,883 | 110,995 | 64,659 | 17,016 | 11,511 | 8,928 | 10,774 |
| supply trip | supply | 37,772 | 28,475 | 6,181 | 1,504 | 1,164 | 347 | 101 |
| supply trip | escape | 31,546 | 14,225 | 10,408 | 2,263 | 1,913 | 1,925 | 812 |
| supply trip | *all 2 rows* | *69,318* | *42,700* | *16,589* | *3,767* | *3,077* | *2,272* | *913* |

### Market and trade: 158,442 (1.5 %)

| Feature | Rule | All | farmer | support | merchant | pvp | town | workshop |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| trade | handover | 142,687 | 53,414 | 11,100 | 72,011 | 3,002 | 3,160 | 0 |
| market | market | 15,755 | 6,685 | 3,165 | 1,045 | 713 | 1,817 | 2,330 |

### Town errands: 97,512 (0.91 %)

| Feature | Rule | All | farmer | support | merchant | pvp | town | workshop |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| training | train | 86,064 | 39,550 | 28,362 | 6,378 | 5,093 | 4,692 | 1,989 |
| warehouse | warehouse | 10,775 | 1,801 | 0 | 3,978 | 0 | 0 | 4,996 |
| dyes | dyes | 188 | 0 | 0 | 0 | 73 | 115 | 0 |
| class change | classchange | 179 | 0 | 0 | 0 | 110 | 69 | 0 |
| gear | gear | 119 | 75 | 9 | 7 | 24 | 2 | 2 |
| enchant | enchant | 103 | 47 | 10 | 3 | 6 | 37 | 0 |
| newbie guide | newbie | 84 | 0 | 0 | 0 | 84 | 0 | 0 |
| multisell | shadow | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| multisell | exchange | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| multisell | *all 2 rows* | *0* | *0* | *0* | *0* | *0* | *0* | *0* |
| Seven Signs | signs | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| town hops | (no row) | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

### Store: 141,964 (1.3 %)

| Feature | Rule | All | farmer | support | merchant | pvp | town | workshop |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| store | store | 141,964 | 0 | 0 | 62,421 | 0 | 0 | 79,543 |

### PvP modes: 5,410 (0.05 %)

| Feature | Rule | All | farmer | support | merchant | pvp | town | workshop |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| arena | arena | 5,181 | 0 | 0 | 0 | 5,181 | 0 | 0 |
| arena | arena fight | 194 | 0 | 0 | 0 | 194 | 0 | 0 |
| arena | arena leave | 35 | 0 | 0 | 0 | 35 | 0 | 0 |
| arena | *all 3 rows* | *5,410* | *0* | *0* | *0* | *5,410* | *0* | *0* |
| duels | duel | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| olympiad | olympiad | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| olympiad | olympiad wait | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| olympiad | olympiad entry | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| olympiad | *all 3 rows* | *0* | *0* | *0* | *0* | *0* | *0* | *0* |
| party PvP | party buff | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| party PvP | party fight | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| party PvP | *all 2 rows* | *0* | *0* | *0* | *0* | *0* | *0* | *0* |
| siege | siege leave | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| siege | siege fight | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| siege | siege | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| siege | *all 3 rows* | *0* | *0* | *0* | *0* | *0* | *0* | *0* |
| player hunting | hunt | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| player hunting | challenge | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| player hunting | *all 2 rows* | *0* | *0* | *0* | *0* | *0* | *0* | *0* |

### Valuables: 5,179 (0.05 %)

| Feature | Rule | All | farmer | support | merchant | pvp | town | workshop |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| valuables | valuables | 5,179 | 0 | 0 | 5,179 | 0 | 0 | 0 |

### Crafting: 2,274 (0.02 %)

| Feature | Rule | All | farmer | support | merchant | pvp | town | workshop |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| workshop | workshop | 2,191 | 0 | 0 | 0 | 0 | 0 | 2,191 |
| crafting | recipe | 83 | 0 | 0 | 0 | 0 | 0 | 83 |
| crafting | announce | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| crafting | craft | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| crafting | *all 3 rows* | *83* | *0* | *0* | *0* | *0* | *0* | *83* |
| clan member | member | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| recipe project | (no row) | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
