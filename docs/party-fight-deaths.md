# Party deaths at the party's own spot: what the healer was doing

The night 8 measurement of #1738 (build 92e72e4, 2027-01-01 21:00 to 01-02 07:31, 1,000 bots, all
on the new brain), the first night whose `bot: died` line names the mates, their casts and the
party's monsters. The earlier count of nights 6 and 7 is on #1738.

## Conclusion

- **The largest state of a living healer is "out of reach"**: 253 of 753 deaths (34 %), 179 of
  them with the nearest living healer more than 3,000 away, so not at the fight. That is the ground
  of #1720 and #1732. No death rate can be given for it (see "Limits").
- **The largest play cause that has a control is the Bishop, who never heals.** No recorded Bishop
  cast is an HP heal. In 107 deaths (14 %) a living Bishop with MP was in reach, or was the dead
  bot, and no other healer could act. Low spot parties with a Bishop and no Elder lose their leader
  0.24 times an hour, with an Elder 0.13.
- The control is weak evidence of cause (see "Limits"). The defect itself is not in doubt.
- **No code changes here.** The Bishop's heal list is a class kit in `internal/botclient`, which
  this lane does not edit under the PQ11 pause (`plan.md`, D72): #1761.

## Who is counted

753 deaths: members walking with their leader (`walk=with`) and leaders who died with a spot and
mates in the line, within 2,500 of the party's spot (the leader's last kept `spots: route`),
the `godard04_2416` makers left out (#1688; 318 deaths). Also dropped: 443 beyond 2,500 and 133 at
a spot with no outcome position. "Near" is a spot whose `max_level` is at least the leader's level minus 8, "low" any
other. Columns are the leader's deaths and the members' deaths, near and low apart.

## The healer's state

The best state any living healer among the dead bot's mates was in, in the order of the rows,
casts of the last 8 s. Healers are classes 10, 15, 16, 17, 25, 29, 30, 38, 42, 43 and 49 to 52.

| state | leader near | leader low | member near | member low | total |
| --- | --- | --- | --- | --- | --- |
| no healer in the party | 18 | 8 | 17 | 8 | 51 |
| the dead bot is the only healer | 0 | 0 | 102 | 44 | 146 |
| the other healers all dead | 20 | 5 | 19 | 12 | 56 |
| healing the dead bot | 23 | 15 | 9 | 4 | 51 |
| group heal | 14 | 2 | 13 | 2 | 31 |
| healing another | 0 | 0 | 3 | 2 | 5 |
| casting a buff, nuke or Recharge | 22 | 6 | 14 | 2 | 44 |
| in reach, no cast in the window | 16 | 43 | 23 | 27 | 109 |
| reading an escape scroll | 1 | 0 | 0 | 0 | 1 |
| out of MP (under 10 %) | 0 | 1 | 0 | 4 | 5 |
| out of reach (over 600) | 69 | 89 | 46 | 49 | 253 |
| distance unknown | 0 | 1 | 0 | 0 | 1 |
| **all** | 183 | 170 | 246 | 154 | 753 |

With a 5 or 15 s window "out of reach" is 254 or 248, and "in reach, no cast" 136 or 82. Of the
109 in reach with no cast, the only healers in reach were Bishops in 57.

## Monsters

| monsters on the dead bot | leader near | leader low | member near | member low | total |
| --- | --- | --- | --- | --- | --- |
| 0 or 1 | 57 | 18 | 126 | 36 | 237 |
| 2 | 51 | 29 | 64 | 38 | 182 |
| 3 | 24 | 32 | 26 | 28 | 110 |
| 4 or more | 51 | 91 | 30 | 52 | 224 |

| whom the party's monsters last hit | leader near | leader low | member near | member low | total |
| --- | --- | --- | --- | --- | --- |
| all on the dead bot | 159 | 140 | 203 | 120 | 622 |
| of them, the dead bot a healer | 0 | 0 | 89 | 43 | 132 |
| split | 24 | 30 | 43 | 34 | 131 |
| of them, some on a healer | 9 | 15 | 27 | 20 | 71 |

The dead bot: the leader 353, a healer 167, another member 233. A mate already dead (`hp=0`): 235.
The killer was at most 10 levels below the dead bot in 422, 11 to 20 in 118, over 20 in 213.

## Time since arrival

The age of the leader's party stay (`outcomes.jsonl`, which starts at arrival) at the death, and
deaths a party stay hour of that age. 260 of the 753 fall in no stay of their leader (some before
it arrived, some after its stay ended), so the rates are floors.

| stay age | near: hours | leader deaths/h | member deaths/h | low: hours | leader deaths/h | member deaths/h |
| --- | --- | --- | --- | --- | --- | --- |
| under 2 min | 7 | 5.6 | 4.0 | 107 | 0.20 | 0.07 |
| 2 to 10 min | 15 | 3.7 | 4.4 | 268 | 0.17 | 0.09 |
| 10 to 30 min | 13 | 1.9 | 3.5 | 255 | 0.13 | 0.11 |
| over 30 min | 7 | 1.3 | 1.7 | 445 | 0.06 | 0.07 |

## The Bishop

- Night 8, every `bot: died` line: 0 HP heals in the 326 last casts of Bishop mates (390 entries)
  and in the 192 own last casts of the 304 dead Bishops. Elven and Shillien Elders cast 1011, 1015
  and 1027 hundreds of times, Prophets the same three, Warcryers 1229.
- The kit lists 1258, 1218, 1402, 1219, 1401, 1217 and 1020 (`bishopKit`,
  `internal/botclient/kits_healers.go`; the same in `bots-final.json`), and not the Cleric's 1011,
  1015 and 1027, which the Elder kits keep as fallbacks. A Prophet's own tree lacks those three
  too, and Prophets cast them: they learned them as Clerics.
- The books of 1217, 1218, 1219 and 1258 are in one buy list with no merchant (`buyLists.xml`,
  300525, `npcId` -1), and each drops from one monster. Elders, whose kit lists 1217 ahead of 1011
  at the same HP percent, cast 1011 282 times and 1217 twice.
- Inferred, not in any log: that a night 8 Bishop lacks 1217 and 1218 and knows 1011 and 1015. No
  line lists a bot's known skills.

Leader deaths an hour of party stays (2 or more), by the healers in the party, from
`outcomes.jsonl` linked to the leader's `party order lead` line (28 stays, 3.6 h, not linked):

| healers in the party | low: hours | deaths/h | near: hours | deaths/h |
| --- | --- | --- | --- | --- |
| an Elder | 547.6 | 0.13 (73) | 14.8 | 4.72 (70) |
| a Bishop, no Elder | 172.4 | 0.24 (41) | 6.6 | 2.73 (18) |
| a Prophet or Warcryer, no Elder or Bishop | 314.3 | 0.13 (42) | 16.7 | 2.16 (36) |
| none | 38.5 | 0.13 (5) | 2.2 | 3.56 (8) |

Low spots by leader level, deaths an hour, Bishop against Elder: 65 to 69, 0.47 (19 in 40 h)
against 0.29; 70 to 74, 0.18 against 0.17; 75 and up, 0.13 (13 in 98 h) against 0.03. At the
Elder's rates by level the Bishop parties would have had about 21 low spot leader deaths, not 41.

## Limits

- "About 20 leader deaths a night" is an upper estimate on small counts, not an expected gain.
  Parties with no healer also die at 0.13 in low spots (5 deaths only), and in near spots the
  Bishop parties die less than the Elder parties.
- Reach, idle, MP, monster count and whom they were on are written at deaths only. No line gives
  the same values for a party that did not die, so no rate can be given for any of them.
- A mate's position is the party window's and can be old: of the 253 out of reach, 118 were read
  within 2 s.
- Near spots are about 4 % of party stay hours and 45 % of leader deaths. That is the choice of
  spot (#1591), not this document.
