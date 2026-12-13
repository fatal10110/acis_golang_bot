# Decisions by rule and preset, from a home run

The table of ME2 ([`composition.md`](composition.md) section 8, #1132 and #1134): how much each
rule row and each feature group is played. It orders the feature groups of NB10. It does not define
a preset's feature set: a rule that did not fire in one run (an enchant, a class change at 40, an
Olympiad match) is still played. The set comes from the configuration (NB2).

## The run

| | |
| --- | --- |
| Build | `aae2684`, the run of [`brain-baseline.md`](brain-baseline.md) "The run" |
| Time | 2026-12-13, from 10:18:39; counts read at 14:20:43 (+02:00) |
| Bots | 1,000, all online |
| Source | the run's last dashboard snapshot, `metrics.rules_by_preset` |
| Decisions | 11,412,941 |

The plan expects this table from FE2's run (`composition.md`, "Delivery"). This run is older than
FE2's rest rules, which change when a bot rests and when its party waits for it, so the rest and
party counts of a later run may differ.

## What is counted

One count is one decision in which that rule was the first to match, a decision to hold still
included. It is not a count of actions, nor of time: a rule that waits counts again each time the
bot decides. A bot in store mode runs a shorter rule table with the same names, so its counts are
in these rows too (`handover` takes in the handovers of a store session).

The rows stand under the features of FM4a (`composition.md` section 5, "The rule rows by
feature").

## The order of the feature groups

The groups that NB10 puts on top of the hunting core, by decisions in this run:

1. **Party**: 3,436,239 (30.1 %)
2. **Supplies**: 282,948 (2.5 %)
3. **Market and trade**: 186,798 (1.6 %)
4. **Town errands**: 73,999 (0.65 %)

NB10 and #1159 list them as supplies, town errands, party, market and trade.

How firm the order is:

- Party's first place rests on `follow`, which is 3,173,054 of its 3,436,239 decisions, 2,184,510
  of them by the support preset. Without `follow` party has 263,185, which is less than supplies:
  the order would be supplies, party, market and trade, town errands.
- Without the support preset's decisions the order is the same.

The special features are not among these groups: NB10 brings them with the presets that need them.
By decisions they are the store (132,998), the PvP modes (12,446), crafting (4,343) and the
valuables (3,551). The hunting core (7,279,619, 63.8 %) is in every profile and is not ordered.

## By part and preset

| Part | All | Share | farmer | support | merchant | pvp | town | workshop |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| hunting core | 7,279,619 | 63.8 % | 4,048,034 | 1,925,359 | 381,148 | 406,075 | 357,232 | 161,771 |
| party | 3,436,239 | 30.1 % | 822,686 | 2,250,232 | 156,752 | 178,891 | 0 | 27,678 |
| supplies | 282,948 | 2.5 % | 142,974 | 79,624 | 19,426 | 14,195 | 14,041 | 12,688 |
| market and trade | 186,798 | 1.6 % | 77,859 | 18,814 | 79,514 | 4,107 | 4,642 | 1,862 |
| town errands | 73,999 | 0.65 % | 32,446 | 22,949 | 7,567 | 3,660 | 2,791 | 4,586 |
| store | 132,998 | 1.2 % | 0 | 0 | 58,641 | 0 | 0 | 74,357 |
| PvP modes | 12,446 | 0.11 % | 0 | 0 | 0 | 12,446 | 0 | 0 |
| crafting | 4,343 | 0.04 % | 0 | 0 | 0 | 0 | 0 | 4,343 |
| valuables | 3,551 | 0.03 % | 0 | 0 | 3,551 | 0 | 0 | 0 |
| all | 11,412,941 | 100 % | 5,123,999 | 4,296,978 | 706,599 | 619,374 | 378,706 | 287,285 |

The snapshot holds no count of bots by preset, so a column says how much of the run's decisions the
preset made, not what one bot of it does. The `crafter` preset has no column: it made no decision
in this run. The snapshot does not say why, so read it as not seen, not as unused.

## By rule

The parts are in the order above, the features of a part by their decisions, and the rows of a
feature too. 27 of the 75 rows did not fire. They are still played: see the top of this document.

### Hunting core: 7,279,619 (63.8 %)

| Feature | Rule | All | farmer | support | merchant | pvp | town | workshop |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| rest | rest | 2,142,951 | 1,178,167 | 538,973 | 93,861 | 133,612 | 179,038 | 19,300 |
| combat | attacked | 1,677,706 | 1,003,562 | 417,446 | 110,448 | 78,891 | 42,114 | 25,245 |
| combat | outnumbered | 217,715 | 77,563 | 110,478 | 11,981 | 7,770 | 4,808 | 5,115 |
| combat | heal | 112,654 | 323 | 110,421 | 0 | 0 | 1,910 | 0 |
| combat | critical | 50,060 | 14,767 | 27,285 | 791 | 1,561 | 4,638 | 1,018 |
| combat | *all 4 rows* | *2,058,135* | *1,096,215* | *665,630* | *123,220* | *88,222* | *53,470* | *31,378* |
| spots | spot | 1,018,676 | 562,657 | 184,337 | 80,727 | 50,239 | 64,774 | 75,942 |
| buffs | rebuff | 621,155 | 355,388 | 214,557 | 2,032 | 40,723 | 8,455 | 0 |
| buffs | buffpotion | 3,658 | 2,141 | 607 | 307 | 180 | 267 | 156 |
| buffs | *all 2 rows* | *624,813* | *357,529* | *215,164* | *2,339* | *40,903* | *8,722* | *156* |
| farming | farm | 585,779 | 453,914 | 64,551 | 38,558 | 20,452 | 5,819 | 2,485 |
| loot | loot | 523,168 | 260,235 | 194,025 | 20,647 | 24,410 | 7,522 | 16,329 |
| loot | overweight | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| loot | overweight hold | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| loot | *all 3 rows* | *523,168* | *260,235* | *194,025* | *20,647* | *24,410* | *7,522* | *16,329* |
| idle | idle | 142,342 | 41,178 | 12,101 | 3,059 | 39,877 | 37,002 | 9,125 |
| death | dead | 91,034 | 44,156 | 31,587 | 9,418 | 3,850 | 90 | 1,933 |
| gatekeeper trip | travel | 86,236 | 51,443 | 16,759 | 8,699 | 4,209 | 761 | 4,365 |
| prompts | prompt | 3,851 | 1,333 | 1,419 | 263 | 160 | 12 | 664 |
| panel orders | command | 1,669 | 773 | 670 | 139 | 63 | 0 | 24 |
| panel orders | stay | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| panel orders | *all 2 rows* | *1,669* | *773* | *670* | *139* | *63* | *0* | *24* |
| death penalty | recover | 596 | 284 | 143 | 52 | 38 | 21 | 58 |
| spoil | sweep | 226 | 48 | 0 | 166 | 0 | 0 | 12 |
| shots | shots | 124 | 102 | 0 | 0 | 21 | 1 | 0 |
| PvP guards | guard | 19 | 0 | 0 | 0 | 19 | 0 | 0 |
| corpse casts | corpse | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| servitor | servitor | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| servitor | summon | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| servitor | *all 2 rows* | *0* | *0* | *0* | *0* | *0* | *0* | *0* |
| chat | chat | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| goal | goal | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

### Party: 3,436,239 (30.1 %)

| Feature | Rule | All | farmer | support | merchant | pvp | town | workshop |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| party | follow | 3,173,054 | 682,663 | 2,184,510 | 135,521 | 145,340 | 0 | 25,020 |
| party | assist | 115,136 | 71,646 | 17,593 | 10,748 | 14,039 | 0 | 1,110 |
| party | pull | 64,490 | 47,218 | 0 | 6,965 | 10,307 | 0 | 0 |
| party | leader | 34,246 | 10,362 | 18,891 | 1,995 | 2,163 | 0 | 835 |
| party | raise | 16,305 | 6,362 | 8,306 | 972 | 518 | 0 | 147 |
| party | party | 3,148 | 2,620 | 0 | 362 | 130 | 0 | 36 |
| party | craftgive | 348 | 114 | 45 | 189 | 0 | 0 | 0 |
| party | channel | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| party | fare | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| party | *all 9 rows* | *3,406,727* | *820,985* | *2,229,345* | *156,752* | *172,497* | *0* | *27,148* |
| party rooms | rooms | 19,210 | 1,238 | 11,102 | 0 | 6,340 | 0 | 530 |
| party buffer | buff reach | 7,602 | 140 | 7,458 | 0 | 4 | 0 | 0 |
| party buffer | combat rebuff | 2,700 | 323 | 2,327 | 0 | 50 | 0 | 0 |
| party buffer | *all 2 rows* | *10,302* | *463* | *9,785* | *0* | *54* | *0* | *0* |

### Supplies: 282,948 (2.5 %)

| Feature | Rule | All | farmer | support | merchant | pvp | town | workshop |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| shop | shop | 212,619 | 102,726 | 60,786 | 15,463 | 11,064 | 10,576 | 12,004 |
| supply trip | supply | 38,236 | 25,901 | 8,083 | 1,810 | 1,668 | 720 | 54 |
| supply trip | escape | 32,093 | 14,347 | 10,755 | 2,153 | 1,463 | 2,745 | 630 |
| supply trip | *all 2 rows* | *70,329* | *40,248* | *18,838* | *3,963* | *3,131* | *3,465* | *684* |

### Market and trade: 186,798 (1.6 %)

| Feature | Rule | All | farmer | support | merchant | pvp | town | workshop |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| trade | handover | 174,569 | 72,349 | 16,645 | 78,314 | 3,620 | 3,641 | 0 |
| market | market | 12,229 | 5,510 | 2,169 | 1,200 | 487 | 1,001 | 1,862 |

### Town errands: 73,999 (0.65 %)

| Feature | Rule | All | farmer | support | merchant | pvp | town | workshop |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| training | train | 64,545 | 30,243 | 22,731 | 4,016 | 3,508 | 2,759 | 1,288 |
| warehouse | warehouse | 8,832 | 1,998 | 0 | 3,539 | 0 | 0 | 3,295 |
| dyes | dyes | 244 | 115 | 117 | 0 | 12 | 0 | 0 |
| gear | gear | 110 | 56 | 6 | 4 | 41 | 0 | 3 |
| class change | classchange | 95 | 0 | 81 | 0 | 14 | 0 | 0 |
| enchant | enchant | 90 | 34 | 14 | 8 | 2 | 32 | 0 |
| newbie guide | newbie | 83 | 0 | 0 | 0 | 83 | 0 | 0 |
| multisell | shadow | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| multisell | exchange | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| multisell | *all 2 rows* | *0* | *0* | *0* | *0* | *0* | *0* | *0* |
| Seven Signs | signs | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| town hops | (no row) | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

### Store: 132,998 (1.2 %)

| Feature | Rule | All | farmer | support | merchant | pvp | town | workshop |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| store | store | 132,998 | 0 | 0 | 58,641 | 0 | 0 | 74,357 |

### PvP modes: 12,446 (0.11 %)

| Feature | Rule | All | farmer | support | merchant | pvp | town | workshop |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| arena | arena | 10,168 | 0 | 0 | 0 | 10,168 | 0 | 0 |
| arena | arena fight | 2,175 | 0 | 0 | 0 | 2,175 | 0 | 0 |
| arena | arena leave | 103 | 0 | 0 | 0 | 103 | 0 | 0 |
| arena | *all 3 rows* | *12,446* | *0* | *0* | *0* | *12,446* | *0* | *0* |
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

### Crafting: 4,343 (0.04 %)

| Feature | Rule | All | farmer | support | merchant | pvp | town | workshop |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| workshop | workshop | 4,299 | 0 | 0 | 0 | 0 | 0 | 4,299 |
| crafting | recipe | 44 | 0 | 0 | 0 | 0 | 0 | 44 |
| crafting | announce | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| crafting | craft | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| crafting | *all 3 rows* | *44* | *0* | *0* | *0* | *0* | *0* | *44* |
| clan member | member | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| recipe project | (no row) | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

### Valuables: 3,551 (0.03 %)

| Feature | Rule | All | farmer | support | merchant | pvp | town | workshop |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| valuables | valuables | 3,551 | 0 | 0 | 3,551 | 0 | 0 | 0 |
