package death

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The wait of a dead bot in no party for a player to raise it (#1604,
// docs/parties/members.md, "Events").

// soloReason is why a dead bot in no party may restart at now: "" while it
// waits, inside Recover.BystanderWait of its death with a player in reach
// (bystander). A bot that never waited restarts as a bot in no party does.
func (d *Death) soloReason(now time.Time) string {
	wait := d.persona.Recover.BystanderWait
	over := now.Sub(d.w.Prompts.Restart.At) >= wait
	switch {
	case wait > 0 && !over && d.bystander(now):
		return ""
	case !d.waited:
		return restartNoParty
	case over:
		return restartBystanderWaitOut
	}
	return restartBystanderGone
}

// bystander reports whether a living player character, a bot or not, other
// than the one who killed the bot lies within Recover.BystanderReach of it at
// now. It reports none where a death is left as it was: to a bot with karma,
// and in a combat zone.
func (d *Death) bystander(now time.Time) bool {
	s := &d.w.Self
	reach := int64(d.persona.Recover.BystanderReach)
	if reach <= 0 || s.Karma > 0 || d.combatZone {
		return false
	}
	from := s.Position(now)
	for id, o := range d.w.Objects {
		if id == s.ObjectID || o.Kind != botclient.KindPlayer || o.Dead || d.slayer != "" && o.Name == d.slayer {
			continue
		}
		if dist2(from, o.Position(now)) <= reach*reach {
			return true
		}
	}
	return false
}

// InCombatZone reports whether the bot is in a combat zone, as the server last
// told it: the party's raise leaves strangers alone there. Off: no.
func (d *Death) InCombatZone() bool { return d != nil && d.combatZone }
