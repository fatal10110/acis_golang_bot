# Party heals no bot can learn (#1766)

The new brain's party model counts a bot member's heals from its class tree
([parties model](parties/model.md)), learned or not. A bot learns a skill only with its spellbook,
where the server asks one (`SpBookNeeded`, at a skill's first level), and no merchant sells the
books above 1011 Heal, 1015 Battle Heal, 1027 Group Heal and 1229 Chant of Life. This is the replay
of the leaders' claims of nights 7 and 8 with the model as it is against the heals a bot can learn.

## Conclusion

**No rule.** The replay does not pay on both nights.

- Few picks move: 81 of 2,899 claims on night 7 (16.7 of 829.9 h) and 111 of 3,668 on night 8
  (22.7 of 1,027.3 h), although two thirds of the claims have a member that loses a heal.
- **Deaths fall on night 8 only.** Over the claims that change, night 7 reads 1.75 -> 1.81 deaths
  an hour on record and 1.97 -> 1.86 with the gaps filled, neither apart from no change; night 8
  reads 0.64 -> 0.09 and 1.41 -> 0.78.
- **Adena falls on both nights** over the changed claims, and exp less death losses rises on both.
  Over all claims each moves by 3 % or less.
- **More claims end with no spot**: night 7 loses 9 and gains 8, night 8 loses 20 and gains 2. 27 of
  the 29 lost are likely party breaks. The two arms' rates are read over claims with a spot in both,
  so they do not price this.

The model therefore still credits Bishops and Elders with Greater and Major heals no bot has.

## What was compared

`TestReplayPartyHeals` (`internal/brain/spots/replay_partyheals_test.go`), one run a night: night 7
(`run-db26cd5-night7`) and night 8 (`run-92e72e4-night8`), today's code and datapack.

- Every party claim the logs join to a leader, of every gap, picked again with the rule `spot` and
  the party's hooks from where the leader was. The spots other stays held are left out. A stay that
  fits no leader, or more than one, is dropped: 440 stays (85 h, 25 leader deaths) on night 7 and
  474 (89 h, 19) on night 8.
- The stays at `godard04_2416` (#1688) are left out of the claims and of the record: 402 (62.7 h,
  121 of 325 leader deaths) on night 7 and 631 (82.5 h, 144 of 445) on night 8.
- **Control**: the crew's heals from the class trees. **Learnable**: from the trees less every heal
  whose book no spawned merchant sells. Both are scaled to what the run's stay recorded, by the
  control's scale; the leader's own model is the same in both.
- A pick is judged by the other leaders' party stays at the spot ("on record"), or, with the gaps
  filled, by their stays of the same gap class where the spot has none.
- The heals the trees lose: 262 Holy Blessing, 1020 Vitalize, 1217 Greater Heal, 1218 Greater Battle
  Heal, 1219 Greater Group Heal, 1256 The Heart of Pa'agrio, 1401 Major Heal, 1402 Major Group Heal.
- A claim none of whose members loses a heal counts as unchanged; 223 of them were replayed under
  both arms and none picked differently.

## The changed claims

Rates are the control's pick -> the learnable pick, an hour. Net is exp less death losses. In
brackets, the 5th to 95th percentile of the difference over resamples of the leaders.

| night, record | claims, hours | deaths | exp | net | adena |
|---|---|---|---|---|---|
| 7, on record | 14, 5.7 | 1.75 -> 1.81 (-0.13..+0.15) | 17.4M -> 20.9M (-2.0..+13.6) | 12.4M -> 15.8M | 10.8M -> 9.4M (-3.2..+1.1) |
| 7, filled | 64, 14.7 | 1.97 -> 1.86 (-0.50..+0.19) | 17.1M -> 20.3M (+0.4..+6.5) | 8.1M -> 12.7M | 10.9M -> 9.6M (-2.9..+0.2) |
| 8, on record | 18, 5.2 | 0.64 -> 0.09 (-0.94..-0.16) | 30.6M -> 33.7M (-1.9..+7.5) | 27.2M -> 33.3M | 10.1M -> 3.5M (-15.5..+0.2) |
| 8, filled | 89, 20.0 | 1.41 -> 0.78 (-1.23..-0.26) | 20.9M -> 21.9M (-0.6..+2.9) | 14.4M -> 19.2M | 8.1M -> 5.0M (-6.5..-0.8) |

Over all claims, filled: night 7 deaths 0.215 -> 0.213, exp 14.99M -> 15.05M, adena 1.99M -> 1.96M
(2,818 claims, 815 h); night 8 deaths 0.241 -> 0.229, exp 15.99M -> 16.01M, adena 2.03M -> 1.97M
(3,567 claims, 1,013 h).

### By the gap of the spot the run claimed

Near: the leader at most 8 levels over the spot's highest monster. Low: 18 or more. Changed claims,
filled:

| night, gap | claims | picks lost, gained | deaths | net | adena |
|---|---|---|---|---|---|
| 7, near | 45 | 8, 0 | 2.79 -> 2.87 | 4.7M -> 5.2M | 16.1M -> 13.9M |
| 8, near | 64 | 16, 0 | 2.67 -> 1.98 | 8.8M -> 11.0M | 16.6M -> 10.3M |
| 7, low | 36 | 1, 8 | 1.20 -> 0.89 | 11.4M -> 19.8M | 5.9M -> 5.4M |
| 8, low | 46 | 4, 2 | 0.74 -> 0.15 | 17.3M -> 23.5M | 3.6M -> 2.3M |

The middle gaps changed one pick on the two nights.

### The near claims the honest model refuses

| night | near claims | run's spot accepted: control, learnable | refused | their hours, own deaths |
|---|---|---|---|---|
| 7 | 182 (25.5 h, 93 deaths) | 135, 115 | 24 (4 more admitted) | 3.4 h, 15 |
| 8 | 261 (40.6 h, 133 deaths) | 219, 170 | 49 | 6.6 h, 25 |

The refused claims hold 16 % and 19 % of the near claims' own deaths. The lost picks of the near
claims are all likely party breaks.

### The Paladin

The rule is not about Bishops and Elders alone. A Paladin's one heal in the model is Holy Blessing,
so under the rule it becomes an attacker (127 members over the claims of night 7, 192 over those of
night 8). The changed claims split, filled:

| night, members | changed | picks lost, gained | deaths | net |
|---|---|---|---|---|
| 7, no Paladin turns | 44 | 9, 0 | 2.53 -> 2.56 | 5.2M -> 10.9M |
| 7, a Paladin turns | 37 | 0, 8 | 1.56 -> 1.34 | 10.3M -> 13.9M |
| 8, no Paladin turns | 74 | 19, 0 | 1.56 -> 0.92 | 15.9M -> 20.3M |
| 8, a Paladin turns | 37 | 1, 2 | 1.28 -> 0.66 | 13.0M -> 18.2M |

Every pick gained is a party with a Paladin. The healers' part alone (no Paladin turns) loses picks
and gains none, and its deaths fall on night 8 only.

## The sit decision

The leader skips an MP rest when its healers' MP pays for the HP the plain hit fight costs. At the
run's own spot that verdict (without the persona's gates) holds on 2,655 claims of night 7 under
the control and 2,622 under the learnable heals, and on 3,492 and 3,436 of night 8; among near
claims 123 and 105, 202 and 161. The replay does not sit, so what those rests are worth is not
measured. The rule stays one for both uses, so nothing changes here either.

## Limits

- The record is what other leaders did at a spot with their own parties. On record covers 14 and 18
  of the changed claims; the filled reading takes a gap class's average for a spot nobody else
  farmed.
- Held spots are left out, so no claim is pushed off a spot by another party.
- Both arms may still pick `godard04_2416`, and such a pick is judged by its gap class's average
  although the run has a record of it. Few changed claims have one: night 7, 2 under the control
  (0.2 h) and 3 under the learnable heals (0.3 h); night 8, 1 (under 0.1 h) and none. Without those
  claims the filled deaths read 1.94 -> 1.82 on night 7 and 1.41 -> 0.78 on night 8, so neither
  night's result turns on them.
- A book that drops can be learned; the rule counts bought books only (night 8: Elders cast 1217
  twice against 1011 282 times, #1761).
- The nights predate #1767, which put 1015 and 1027 in the Bishop's build; the replay runs today's
  builds in both arms.
- The scale maps the replay's model to the run's at the run's spot. The uncalibrated model was not
  replayed.

## To run it

As `TestReplayPartyNear` (`BOT_DATAPACK_XML`, `BOT_THIN_RUN`, `BOT_NAV_*`), one night a run, about
six to eight minutes:

```
go test ./internal/brain/spots -run '^TestReplayPartyHeals$' -v -timeout 12m
```
