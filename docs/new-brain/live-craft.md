# The clan crafter and the clan member, live (`craft-live`)

Notes of the `craft-live` lane (part of #1164). The crafting (`docs/new-brain/crafting.md`) and the clan member
(`docs/new-brain/clan.md`) are on the new brain; this lane plays them in the live scenarios that run a crafter or a
clan member, on both brains.

## The persona

`botclient.HunterCraftPersona()` (`hunter_craft.go`) is `HuntingPart`, the supplies, the town errands and
`clanCraftPart`: `FeatureClanMember` and `FeatureCrafting`, no value. `craftingPart` of `DefaultParts` also holds
`FeatureRecipeProject` and `FeatureWorkshop`, which have no entry on the new brain (`brain.Supports` refuses a persona
that names them), so the persona that plays on the new brain declares the smaller part in its own file and leaves
`persona_parts.go` alone. No party, market, trade, store, valuables or PvP feature: the crafting needs the warehouse,
the shop and the multisell (the errands and the supplies), and the party's, the trade's and the market's hooks it
reads are nil-safe.

The persona is role-neutral. The crafter's cycle (`Persona.Crafter`, the gate of `view.Crafting`, not the role), the
clan invitation answer (`JoinClan`) and the member option (`ClanMember`) are the scenario's or a preset's: a persona
with the cycle set plays the crafter, with the option the member. Both roles carry both features: the clan entry sets
crafting's `ShotGrades`, so a crafter without the member's feature publishes no shot grade to the board, which
`TestLiveClanMember` waits for (docs/new-brain/clan.md).

No preset names it: the crafter and the merchant presets keep `DefaultPersona` and stay refused on `-brain new`.

Unit tests: `hunter_craft_test.go` (the features, the roles left to the scenario, the rows beside the town hunter's:
`announce`, `craft`, `member`, `recipe`) and `TestNewAcceptsTheHunterCraftSet` in `internal/brain` (`Supports`, `New`
and `Session` build for the hunter, a crafter and a member of it, with crafting and the clan wired and the shot grades
hook set).

## The arms

`internal/e2e/craft_arms_live_test.go`: `armCraftPresent` (suffix `h`) and `armCraftNewBrain` (suffix `n`,
`brain.Session`), over the zero arm (`armPresent`: the scenario's own persona on the present brain, the test
unchanged). Each scenario is a function over an arm; the same steps and assertions run on all three.

| Test | Arms | Bot on the arm |
| --- | --- | --- |
| `TestLiveCrafter` | `…`, `…HunterCraft`, `…NewBrain` | the crafter (`crafter`: the arm's persona cut as `partyPersona` is, with `crafterPersona`'s cycle) |
| `TestLiveCrystallize` | the same | the crafter |
| `TestLiveClanMember` | the same | the crafter (`clanCrafter`: it accepts any clan invitation) and the member (`clanMember`: `memberTuning`, `memberPersona`'s values); the leader is a scripted client |

Accounts are the scenario's group beside the arm's suffix (`crfh1`, `crfn1`, `crzh1`, `cmn2`, ...): an account in game
is evicted by a second login, so the arms keep apart. The recorder of `TestLiveCrafter` writes into a directory of the
arm's suffix. The three arms of `TestLiveClanMember` take the newbie spots' lock (`alone`), as the zero arm did.

The zero arm's persona is `DefaultPersona`'s, with every feature. The arm's has neither the workshop nor the recipe
project, and the new brain's workshop and project hooks are nil, so the crystal supply C and D (a workshop's) and the
sale of scrolls are off on the arm: the three scenarios use neither (a Steel recipe, a Saber crystallized, a Soulshot D
craft from ore and the Crystal D the crafter carries).

## What ran

The nine scenarios ran on the live server at `ca08191` and all passed, none skipped (the review agent's run, log
`e2e-ca08191-review1.log`): `TestLiveCrafter` 326 s, `TestLiveCrafterHunterCraft` 328 s, `TestLiveCrafterNewBrain`
344 s, `TestLiveCrystallize` 331 s, `TestLiveCrystallizeHunterCraft` 330 s, `TestLiveCrystallizeNewBrain` 331 s,
`TestLiveClanMember` 967 s, `TestLiveClanMemberHunterCraft` 1782 s (it includes the wait for the `newbieSpots` lock
while the new-brain arm ran), `TestLiveClanMemberNewBrain` 1065 s. `TestLiveClanMember` needs the datapack and a server
with `MembersCanWithdrawFromClanWH`.
