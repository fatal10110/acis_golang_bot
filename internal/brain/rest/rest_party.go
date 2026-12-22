package rest

// The party's rest rules (rule "rest"; docs/composition.md, FE2 "The party
// rules only remove holds"), behind Persona.RestWithParty: a leader whose party
// is healthy takes no MP rest, and a member stands when its leader stands, then
// takes no MP rest for restGap. They send nothing of their own: the sit and
// stand toggles stay the rule's, one in flight at a time (kit.ToggleSettle),
// and restGap bounds a rest the leader ends to two toggles a restGap.

import (
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// restGap is Persona.RestGap unset: how long a member that stood with its
// leader takes no MP rest.
const restGap = 30 * time.Second

// restsWithParty reports whether the party's rest rules are the persona's:
// RestWithParty and restsByParty.
func (r *Rest) restsWithParty() bool {
	return r.p.RestWithParty && r.restsByParty()
}

// restsByParty reports whether the party's rest rules may apply: a damage
// dealer that names no rest level of its own. Unlike restsByFight it is open to
// a persona that fights players (PvPPolicy): the party rules move no level.
// They remove a hold, and a hunt, an arena or a siege still starts only above
// the row's stand levels (aboveStand), so a leader that skips an MP rest takes
// no player fight at the MP it skipped it for (#1068, #1370).
func (r *Rest) restsByParty() bool {
	p := r.p
	return p.Role == botclient.RoleDamage && p.SitMP == 0 && p.StandMP == 0
}

// restsAsMember reports whether the bot rests as a member of its bot party.
func (r *Rest) restsAsMember() bool {
	return view.RestsAsMember(r.w, r.p, r.slot())
}

// leading reports whether the bot leads a party.
func (r *Rest) leading() bool { return view.Leading(r.w) }

// partyCarries reports whether the bot leads a healthy bot party, so its own MP
// needs no rest: the fight at the spot it holds passes its margin with the
// plain hit alone (plainHitFight), and the crew has healers, the MP of each
// paying for the heals that fight needs.
func (r *Rest) partyCarries(bd *facts.Build, now time.Time) bool {
	if !r.restsWithParty() || !view.LeadsBotParty(r.w, r.slot()) {
		return false
	}
	f, in, ok := r.plainHitFight(bd, now)
	return ok && len(in.Healers) > 0 && !slices.ContainsFunc(in.Healers, func(h charmodel.CrewHealer) bool {
		return paidHeals(h) < f.HPLost
	})
}

// paidHeals is the HP h's MP pays for with the heal that restores most.
func paidHeals(h charmodel.CrewHealer) float64 {
	var hp float64
	for _, heal := range h.Heals {
		hp = max(hp, math.Floor(h.MP/heal.MPCost)*charmodel.HealAmount(h.Profile, heal))
	}
	return hp
}

// leaderStands reports whether the bot is a member sitting while its leader is
// seen standing. A leader out of sight has no known posture.
func (r *Rest) leaderStands() bool {
	return view.LeaderStands(r.w, r.p, r.slot())
}

// inRestGap reports whether the member stood with its leader within restGap of
// now: it then takes no MP rest.
func (r *Rest) inRestGap(now time.Time) bool {
	gap := r.p.RestGap
	if gap <= 0 {
		gap = restGap
	}
	return !r.stoodWithLeader.IsZero() && now.Sub(r.stoodWithLeader) < gap && r.restsAsMember()
}
