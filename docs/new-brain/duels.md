# The duels (`internal/brain/duels`)

Notes of the `pvp-finding` lane (part of #1164 and #1092). `internal/brain/duels` is the port of
`internal/botclient/pvp_party_duel.go` and of the duel parts of `pvp_world.go` (`ruleDuel`, `declineDuel`,
`takesDuels`): the row `duel`, which declines the challenge a persona that takes no duels is asked, hands
the one it takes to the answerer, fights the opponent of a duel that is on (a party duel's foe picked as the
bot fights) and holds the bot there, every other rule below it waiting. The state of the duel, the open
challenge and the fight rule's rule 1 are `pvp`'s (`DuelRef`, `Asked`, `InDuel`, `DuelFoe`). The package
starts no goroutine, sends nothing itself and reads no clock. Rule name, attribution and every condition
are the present ones.

## The entry

`feature_duels.go`: the place `duels`, `FeatureDuels`, the tag `duels`, **an always part and no wire**. The
present row is `always: true` (`TestHunterRuleRows`), and the always part is the whole of the feature: it
builds the value (`duelsOf`), supplies the row and sets `pvp.Hooks.PartyDuelLive`, a field write (not a
`supply*`, which `gated` refuses there). The row is the whole of `ruleDuel`, not only the decline: a member of
a party is taken into its leader's duel (`MsgTransportedToDuelSite`) whatever its own persona names, and the
present row fights it. `PartyDuelLive` is set for the same reason: without it rule 1 of the fight rule would
refuse every foe of a party duel for a persona that names no duels. The value is `peek`-able only when the
set names the feature, so the player hunting sets `Hooks.Answer` only then; with the feature off the row
declines, as the present `takesDuels` is false.

## Choices

1. **`answerDuel` is the player hunting's** (docs/new-brain.md, D71 interface 14): `duels.Hooks.Answer`,
   set by `playerhunting`'s wire. With none (the player hunting off, or the persona's duels off the answerer
   is not reached) a persona that takes duels **declines at once** instead of never answering: the present
   `answerDuel` says no at once when it cannot say yes, and a challenge left open would hold the challenger
   for 15 s. The present brain accepts for a persona that names duels without the player hunting; the new one
   declines it. No preset names one without the other (`persona_parts.go`); recorded here, not settled by a
   spec.
2. **`partyMayDuel` moved to the player hunting.** It was in `pvp_party_duel.go` but only `answerDuel` and
   `ruleChallenge` call it, so it keeps with them, and the crossing `duels -> playerhunting: duelGround`
   (docs/new-brain.md, the table at "Crossings") is gone: the point test is `pvp.DuelGroundAt`, below both.
3. **`nearestPlayer`** is `view.NearestPlayer`, both packages use it (the other crossing of that row).
4. **`partyDuelFoe`'s focus** reads the party buffer's plan (`Target`, `Seen`) and the commander the bot
   assists by `Orders.Assisting` and the party leader (the buffer's own `assisted` is private; the five lines
   are the same). With the party buffer off the plan is nil and the focus never holds, as the present
   `b.assist` is empty for a brain that does not keep it.
5. **The new foe's fresh layer record** is `pvp.FreshFight` (the `Opponent.fight` field is private).
6. **The sit toggle** is the kernel's one `kit.SitStand`, taken by pointer from `kernelValues` and not through
   `sitStand`: the always part supplies no sent hook, and `sitStand` wires the kernel's `walkSent`. A set whose
   features never wire the kernel (no walker feature at all) does not record the toggle sent; the specs'
   persona and every preset wire it through combat.
7. **The answer sent hook is pvp's.** The present `send` closes the challenge on `ActDuelAnswer`
   (`pvp.asked = duelAsk{}`, and drops a declined challenge that was not the bot's own): `pvp.DuelAnswerSent`,
   the hook `duelAnswerSent`, supplied by pvp's wire (`feature_pvp.go`), because the challenge exists only
   with pvp on and the always part may not supply a send hook. Without it the row would decline again at every
   decision until the challenge lapsed.
8. **`takesDuels`** is `view.TakesDuels` (already there); the row's condition is the present one.

## Pacing

The decline and the answer are one `RequestDuelAnswerStart` per challenge: the server takes the first, the
sent hook closes the challenge, and the frame pacer bounds the frame. The fight is `combat.Fight`, bounded by
the frame pacer; the sit toggle by its settle window. The package sends no other frame.

## Rewrite rate

Present `pvp_party_duel.go` 86 lines and the duel row of `pvp_world.go` (about 70) become `duels.go` 226
lines, `doc.go` and the entry (45).
