package pvp

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// What the Olympiad and the party PvP (docs/new-brain/olympiad.md, partypvp.md) read
// of pvp's cast order and reaction. Each is nil-safe.

// React is when a reaction to a PvP event at now is due: PvPReactMin to
// PvPReactMax later (D35). The Olympiad's wake and the party's hits ask for it
// where the present brain called pvpReact. Off: zero, none due.
func (p *Pvp) React(now time.Time) time.Time {
	if p == nil {
		return time.Time{}
	}
	return p.react(now)
}

// InReach reports whether a hit of reach rng from the bot reaches id at now: the
// 3D distance within rng and both collision radii. Off: no.
func (p *Pvp) InReach(id int32, rng float64, now time.Time) bool {
	return p != nil && p.inReach(id, rng, now)
}

// ControlDue reports whether the bot's control step of skill goes on player id
// at now, as the PvP order asks it (controlDue): bot and opp are Fighters' pair
// and fighters whether it had one. Off: no, no cast goes.
func (p *Pvp) ControlDue(id, skill int32, bot, opp charmodel.Fighter, fighters bool, now time.Time) bool {
	return p != nil && p.controlDue(id, skill, bot, opp, fighters, now)
}

// Steps are the steps a row plays against a player: its PvP row's steps, then its
// rotation's steps of the skills the PvP row does not name (the cast order's
// pvpSteps).
func Steps(pvp, rot []botclient.Step) []botclient.Step { return pvpSteps(pvp, rot) }

// Lands reports whether s is of type typ or lands an effect named name.
func Lands(s datapack.Skill, typ, name string) bool { return lands(s, typ, name) }
