# The PvP modes' live scenarios on the new brain

Notes of the `pvp-live` lane (part of #1164; leaves #1092, #1165, #735 open). The form is the town, party and
market lanes': a function over an arm per scenario, the original test unchanged as the zero arm (the scenario's own
persona on the present brain), no `-race`, no default changed.

## The persona

`botclient.HunterPvPPersona()` (`internal/botclient/hunter_pvp.go`) is
`ComposePersona(HuntingPart, suppliesPart, errandsPart, partyPart, pvpPart)` in the Damage role: the hunter in a party
and the PvP part's six features (duels, Olympiad, party PvP, arena, siege, player hunting). It is no preset
(`persona_parts.go`, `cmd/bots` untouched): a run's PvP is the `pvp` preset's, on the present brain.
`TestHunterPvPFeatures` and `TestHunterPvPRuleRows` (botclient) pin its features and the rows beside the party's
(`arena`, `arena fight`, `arena leave`, `challenge`, `duel`, `hunt`, `olympiad`, `olympiad entry`, `olympiad wait`,
`party buff`, `party fight`, `siege`, `siege fight`, `siege leave`); `TestNewAcceptsTheHunterPvPSet` (brain) finds
`Supports` accepting it and `New` wiring the six features. `TestHunterRuleRows` is unchanged.

## The scenarios

`internal/e2e/pvp_arms_live_test.go` holds the arms (`armPvPPresent`, suffix `h`; `armPvPNewBrain`, suffix `n`), the
locks and `TestLivePvPChallenge`; the other arms are beside their scenarios in `pvp_live_test.go` and
`olympiad_live_test.go`. Table and reasons: `docs/e2e-live.md`, "The scenarios of the hunter at the PvP modes".

- Duel, fight back, healer (the party's PvP: `party fight`, `party buff`), arena and Olympiad: the arm's persona with the
  scenario's PvP policy and cuts, the steps and assertions unchanged.
- Challenge (new): the client whispers `duel`; the bot's `challenge` row answers it with a `RequestDuelStart`, which is
  the bot-challenges-client direction. The whispered duel skips the engage estimate and the `roams` test that the bot's
  own challenge needs.
- Own challenge (new, `TestLivePvPOwnChallenge...`, `pvp_own_challenge_live_test.go`, #1520): no whisper. The bot holds a
  level 1 to 3 spot with no monster at `pvpGround` (`roams`) and wears the Falchion (headroom: the starter gear's
  estimate passes too, with none to spare); the client, which logs in at `pvpGround` in the bot's sight, is first parked
  healed in Gludin's town before the bot starts, then recalled into its sight, and the bot's `challenge` row asks it
  for a duel (no earlier ask can wait in the client's inbox or expire). The client
  accepts and the duel plays out (`playChallengedDuel`, shared with the whispered challenge). Both brains ask.
- Hunt (new, `TestLivePvPHunt`): the GM gives the bot a Falchion (68, a sword, no grade) and waits until it is worn (the
  scenario's persona has `Gear.Equip` on: the PvP cut turns the gear errand off), which lifts the engage estimate over
  the margin (below level 20 the reference opponent is bare: starter gear ratio 2.05, with the Falchion about 10.8);
  the GM then sets the client's karma, the bot's `hunt` hits the client, which never attacked, and the karma is taken
  off again (the client's account is the duel's).
- Not written: the siege (#735); the CP
  store (the market's).

## Locks and names

The scenarios that meet at `pvpGround` hold `pvpField`, the arena's hold `pvpArena`, and the healer takes the class
master's `townNPCs` first. The clients share the zero arm's account of each group on every arm (the candidate names of
`pvpNames` are too few for one client per arm), which the lock makes safe.

## Run

The arms of the duel, challenge, fight back, arena and healer scenarios ran on the documented stack (the lane's
logs `e2e-4157e0a.log` and `e2e-8820f92-healer.log`) and passed on both brains, the zero arms too. The Olympiad's arms
ran only to their skip: the window opens at 18:00 UTC, and they are "not run" until a run inside it. A failure the
brain causes on a later run is fixed inside its package if small, else filed.
