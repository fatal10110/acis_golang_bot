# The player hunting (`internal/brain/playerhunting`)

Notes of the `pvp-finding` lane (part of #1164 and #1092). `internal/brain/playerhunting` is the port of
`internal/botclient/pvp_finding.go` (436 lines) and of PK mode's hunt (`pvp_karma.go` `pkHunt`): the rules
`hunt` (the flagged, karma and war players of the bot's tier, PK mode's victim) and `challenge` (the bot's
own `RequestDuelStart`, first the whispered duel at its reaction, then the nearest non-bot player of its
tier at its spot), the answer to a challenge (`AnswerDuel`, `duels`' answerer), the finding's memory (the
whisper waiting, the players held, the 1940 block) and the player the party is told the bot hunts. Rule
names, attribution, every condition and constant are the present ones; the constants are botclient's, by
`surface_playerhunting.go` (`ChallengeEvery`, `ChallengeSameEvery`, `DeclineHold`, `DuelBlockHold`,
`DuelBlockMove`, `DuelRange`, `WhisperLapse`, `MarginNormal`). The package starts no goroutine and reads no
clock.

## The entry

`feature_playerhunting.go`: the place `playerhunting`, `FeaturePlayerHunting`, the tag `playerhunting`. It
supplies the rows `hunt` and `challenge` (the karma filter already skips `challenge`), the send hook
`challengeSent` (`ActDuelStart`: the challenge clocks, the process-wide `Challenges`, the duel asked) and sets
what it owns of the features below it: `duels.Hooks.Answer`, `orders.Hooks.HeardDuel`,
`pvp.Hooks.{DuelRefused, UnableToDuel, WhisperDropped}` and `party.Hooks.Hunted` (the hunted player and
combat's engaged one, `Combat.EngagedOn`). Each is nil where the feature below is not named.

## Choices

1. **No `Hooks` of its own.** What the present rules read from the modes (`arenaTrip.active`,
   `siegeState.fields`) are pvp's `Hooks.ArenaActive` and `Hooks.FieldSeen`, which the arena and siege
   features set (the siege lane sets `FieldSeen`: pos lies in a siege zone of a siege the bot saw run, wherever
   it stands, the present `siegeState.fields`; `FieldHolds` stays the flag guard's "the battlefield the bot
   stands in"); the player hunting reads them through `pvp.ArenaTripActive` and `pvp.DuelGroundAt`, so those
   features set nothing more (both are wired).
2. **The duel ground's point test is `pvp.DuelGroundAt`** (the present `duelGround`): the peace, town, Derby,
   arena and no-restart zones, the water, and the zone of a siege the bot saw run. pvp's step ground (`groundDist`,
   unchanged) keeps its own math; the point test is new beside it.
3. **`partyMayDuel` is here** (see duels.md, choice 2).
4. **The fight rule's kind** is `pvp.Kind` (the present `fightRule` plus the record `mayFight` writes: the hunt
   calls `Kind` then `MayFight`, which records the same value, so the opponent's record is the present one).
5. **`friend`** (PK mode's pick) is composed from `view.PartyMate`, `Channel.Mate` and the opponent's clan and
   alliance (pvp keeps its own `friend` private).
6. **`engages`** is `pvp.Fighters` and `pvp.PvPRows` over `charmodel.Engage`, with the build's spot margin or
   `MarginNormal`.
7. **`roams`** reads `Spots.Farm()` (held or beside), the kernel's errand fact, `view.InBotParty` and the
   panel's stay, follow and assist orders (`Orders.Staying`, `Following`, `Assisting`).
8. **A bot carried by its party** is `Party.Carried()` (nil: not carried).
9. **The PvP reaction of a whispered duel** is drawn from the brain's source (`view.Between` over
   `PvPReactMin`..`PvPReactMax`), as pvp's own reaction is; the whisper is kept at heard time and answered
   by the next decision at or after its due (the specs hold the wake).

## Pacing

The hunt's attack is `combat.Fight` (the frame pacer); PK mode's `pkEvery` and `pkCap` bound the PKs. The
answer is one `RequestDuelAnswerStart` per challenge (pvp's `duelAnswerSent` closes the challenge). The
challenge, which the server gates by nothing, is bounded by `ChallengeEvery` per bot (own and whispered),
`ChallengeSameEvery` per player, `DeclineHold` after a decline or refusal, and the process-wide
`ChallengeHolds` (one lock of its own) for the bots of a process.

## Rewrite rate

Present `pvp_finding.go` 436 lines and `pkHunt` (about 25) become `hunting.go` 607 lines (with the comments
the present file carries and the helpers `classTier`, `dist2`, `dist3`, `zoneHolds`), `doc.go` and the entry
(52); the helpers `playerNamed`, `friend` and the sit toggle are the ones the present brain shares.
