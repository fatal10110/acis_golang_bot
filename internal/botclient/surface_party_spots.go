package botclient

import (
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// What the new brain's party package takes from kept code that stays
// unexported here (docs/new-brain/party-spots.md): the stranding's two clocks,
// the two texts of a leader carrying with no trip, the falloff's share, and the
// two helpers of a crew member's model. Names and wrappers, no logic of their
// own.

// PartyStrandHold is how long the bot does not join again a leader whose party it
// left as stranding it, and PartyEndSettle how long after its party ended the
// head back and the carry wait.
const (
	PartyStrandHold = partyStrandHold
	PartyEndSettle  = partyEndSettle
)

// NoTripUnpaid and NoTripNone are the two reasons a leader carrying a stranded
// member logs for taking no carry trip (logNoCarryTrip).
const (
	NoTripUnpaid = noTripUnpaid
	NoTripNone   = noTripNone
)

// Share is the share of a kill's exp the server pays a killer, or a party, of
// level top for a monster of level mob (KillRewardExpAndSp).
func (f KillFalloff) Share(top, mob int) float64 { return f.share(top, mob) }

// GrantedLevel is the highest level of skill id cl's tree grants by character
// level, 0 for none.
func GrantedLevel(cl datapack.Class, id int32, level int) int { return grantedLevel(cl, id, level) }

// HealOf is sk as a heal on the leader of a party (a crew member's model), not
// ok for a skill that is no heal or costs no MP.
func HealOf(sk datapack.Skill) (charmodel.Heal, bool) { return healOf(sk) }
