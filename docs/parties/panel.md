# Panel and supervisor calls

Ships in P7. Party mode and pins: [organizer](organizer.md#pinned-parties).

- **Supervisor:** `Parties(ctx)` returns each party: id, leader, members (bots and players, from
  the leader's snapshot), the leader's spot, state and reason, since when, pinned. The leader's
  snapshot carries member names only (`Status.Members []string`, `status.go:80-83`, filled with
  `m.Name`, `status.go:155-159`), so a bot member's class, level and role come from its own
  snapshot and registry row (matched by the record's exact names), and a player member is a name
  only. `FormParty(ctx, leader, members, pin)`, `DissolveParty(ctx, id)`, `SetPartyMode(ctx,
  account, mode)` and the organizer's on/off switch go through `request` like the others.
- **`FormParty`:** refuses a bot offline, in a party the organizer did not form, set `off`, or
  one the party weights put at 0 (#1008; an auto party also a leader that is no Damage bot, or a
  bot its preset calls back, `PartyCall`). It takes each
  named bot out of any other record as a drop without cool-down (that record breaks when the bot
  led it or was its last bot member, a pin's rows rewritten as [pins](organizer.md#pinned-parties)
  say), and the new record orders such a bot only once that `unparty` was answered nil and its
  snapshot shows no party, so the player-led-party rule never clears the new slot. With `pin` false
  the record is an auto party: band, composition and every break apply, and the switch off
  dissolves it.
- **Auto switch:** governs auto parties only. Off: the next pass forms no auto party and dissolves
  every auto party as `DissolveParty` does (an `unparty` to each member, the leader first, one
  order at a time by the `Sent` rule), so no leader keeps re-inviting declining members; pinned
  parties are kept. On: auto parties form from the next pass, each freed bot after its `Cooldown`.
- **API:** `GET /api/parties`, `POST /api/parties`, `DELETE /api/parties/{id}`,
  `POST /api/bots/{account}/party`, `POST /api/parties/auto`.
- **Page:** a Parties page (each party with its bot members' class, level and role and its player
  members' names, the spot, its state; the free pool by town; form by hand, dissolve, auto on or
  off), and the party slot on the Bots table and the Bot detail.
- **Metrics:** parties formed and broken by reason.
- **Band and spread** (#1006): the Settings page's `party_band` and `party_max_spread` (flags
  `-party-band`, `-party-max-spread`; [cli](../cli.md#bot-parties)). The supervisor owns its copy
  of the policy: `SetSettings` changes it on the supervisor goroutine, and the next pass and
  `FormParty` read it. A band over the spread in effect is refused (`ErrSetting`); a lowered spread
  breaks every auto party over it on the next pass as `level spread`.
- **Exp cutoff** (#1007): the Settings page's `party_xp_cutoff` (flag `-party-xp-cutoff`), a text
  setting: `none`, `auto`, `level N` or `percentage P`, saved in one form (`Level  20` is
  `level 20`); one the server does not name is refused (`ErrSetting`). The next pass and
  `FormParty` read it: an auto party with a bot member a stricter one leaves out breaks as
  `xp cutoff`, and `FormParty` refuses such an auto party.
- **Halves**: the panel's organizer keeps bots on different brains out of each other's parties
  (`Candidate.NewBrain`), whether a share split them or `preset_brains` names a preset's brain
  ([composition](composition.md#halves-of-a-split-run)). Each bot's half is the brain its run
  started with.
- **Weights** (#1008): the Settings page's `party_weights` (flag `-party-weights`), a text setting of
  `preset=weight` entries and optional `role:damage|healer|support` factors
  ([composition](composition.md#grouping)), saved in one form (presets, then roles, each in name
  order); an unknown name, one named twice or a value out of 0 to 100 is refused (`ErrSetting`).
  The next pass reads it: a member weighted to 0 is dropped and a party whose leader is breaks as
  `leader ineligible`. The free pool lists only bots that weigh more than 0 and whose preset
  farms.
- **Kill falloff** (#1039): the Settings page's `kill_falloff_gap` (0 or more) and
  `kill_falloff_factor` (a number in (0, 1]; flags `-kill-falloff-gap`, `-kill-falloff-factor`),
  the server's `KillLevelPenaltyLevelGap` and `KillLevelPenaltyFactor`; anything else is refused
  (`ErrSetting`). They are not the organizer's: `ApplySettings` sets them on the spot registry,
  under its lock, and a wide band's leader prices its next spot pick by them
  ([spots](spots.md#fit-by-level)).
- **Drop rates** (#1556): the Settings page's `drop_rate_items`, `drop_rate_spoil` and
  `drop_rate_currency` (a number from 0 to 1,000,000; flags `-drop-rate-items`, `-drop-rate-spoil`,
  `-drop-rate-currency`), the server's `RateDropItems`, `RateDropSpoil` and `RateDropCurrency`;
  anything else, NaN included, is refused (`ErrSetting`), each field on its own. They are not the
  organizer's: `ApplySettings` sets them on the spot registry (`SetDropRates`), which the new brain
  reads from its next decision ([crafter-market](../crafter-market.md#drop-rates-1549)); the present brain
  stays at rate 1. A rate never saved by the panel is unset, so the run's flag is in effect: a run
  that passes `-drop-rate-items 100` keeps it however many other settings the panel saves.
- **Demand hunt** (#1054): the Settings page's `demand_weight` (a number from 0 to 100),
  `demand_hold` (minutes, 1 or more) and `demand_cooldown` (minutes, 0 or more; flags
  `-demand-weight`, `-demand-hold`, `-demand-cooldown`); anything else is refused (`ErrSetting`).
  Like the kill falloff they are not the organizer's: `ApplySettings` sets them on the spot
  registry, under its lock, and the bots read them at their next spot pick and demand check
  ([demand hunts](../demand-hunts.md#dh1-workshop-wants)).

## Tests

- `TestSupervisorPartyCalls` (unit, injected clock, fake runs, `-race` in CI): `FormParty` writes a
  record into the `State` and the next pass orders it; a member of an auto party leaves that
  record, gets `unparty`, then `join` once partyless, and keeps its new slot; a bot in a player's
  party, a `crafter` or an `off` bot is refused; with `pin` false a spread of 6 breaks it; `DissolveParty` breaks it (a pin's
  rows cleared); `SetPartyMode` `off` drops the bot; the switch off forms no auto party, orders
  `unparty` to every member of each auto party (the leader first), so no leader keeps its `lead`
  slot, and keeps pinned ones; switched on, a freed bot is grouped only after its `Cooldown`.
- Panel (unit, `httptest`): the party endpoints through the supervisor; no secret in any response.
  Vitest: the Parties page and the form dialog.

## As shipped (P7)

- `FormParty` also refuses, for an auto party (`pin` false), a leader that is no `farmer` (the
  record would break as `leader ineligible` on the next pass), a bot with a standing order, a level
  spread over `MaxSpread` (it would break as `level spread`, the bots' old records already broken),
  and any while the auto switch is off; a whispered bot is refused either way (no pin order replaces a
  whispered one). A pin's group is its leader's character name.
- Every bot of a hand-formed record waits in `Party.Await` until it is online with no slot, no order
  pending and no party: one holding a slot gets `unparty` first. A free bot clears it on the next
  pass; a bot taken from another record joins only once out of the server's party. An awaiting bot
  that is online with no slot and no order pending in a party no bot leads (a player's party, which
  no `unparty` takes it out of) is dropped, a pin's rows cleared; as the leader it breaks the record
  (`leader in a player's party`).
- `DissolveParty` and a record broken by `FormParty` (`Party.Dissolve`) break on the next pass, so
  the sweep sends `unparty` leader first. The auto switch is `State.AutoOff`, in the supervisor's
  memory like the auto parties: every panel start has it on.
- Metrics: `parties_formed_total` and `parties_broken_total` (by reason) on the dashboard snapshot;
  `party_buffs_lapsed_total`, the kit buffs a buffer put on a member that lapsed (#949). Each party
  shows `buffs_lapsed_hour` (its buffers' lapses of the last hour) and each of its bots
  `missing_buffs`, the kit buffs its buffers miss on it ([members](members.md#buffers)).
- API errors: a malformed call 400, an unknown party 404, a refused bot or no organizer 409.
