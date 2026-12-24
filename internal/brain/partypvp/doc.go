// Package partypvp is the party's PvP on the new brain (docs/new-brain.md sections 1, 4
// and 5; docs/new-brain/partypvp.md): in any party, whoever leads it, the bot fights
// the party's enemy set, the enemy healer first, peels for its healer and leader, and
// its healer buffs and stands behind the leader (docs/pvp/party.md, X9). It is the port
// of the present brain's pvp_party.go.
//
// It keeps the party's hits (an attacker outside the party, a player or a summon, and
// the member it hit) and what the bot and its members struck, which pvp's world model
// feeds through its hooks (PartyStrike, HealSeen, Forget, ForgetPet and ForgetAll), and
// the rows "party buff" and "party fight". It answers what combat reads (PartyFoe, the
// D71 interface Hooks.PartyFoes, SelfHealer, Peels) and what pvp's cast order reads
// (PartyFight, PartySleep, Sleeps).
//
// Everything is owned by the brain's goroutine and takes its time as an argument. It
// adds no sender: every cast goes through combat's one cast path (CastOn, Fight, the
// side cast), every walk through the walker, under the frame pacer, so the party's PvP
// is bound by the same limits as the fight: the skill's reuse, castTimeout and the frame
// pacer. A buff on a patient waits buffRetry.
package partypvp
