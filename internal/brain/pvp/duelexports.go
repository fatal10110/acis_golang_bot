package pvp

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// What the duels and the player hunting (the two features above pvp that play
// its duel state, docs/new-brain/duels.md and playerhunting.md) read and write
// of it, beside the duel's own state in duel.go. Each is nil-safe.

// AskOpen is how long a duel challenge stays open for an answer
// (docs/pvp/server-duels.md): the duels feature's decline and the hunting's
// answer ask for it only within that time.
const AskOpen = duelAskOpen

// DuelAnswerSent keeps the bot's answer to the open duel challenge a, sent at
// now (the sent hook "duelAnswerSent"): the server takes the challenge with the
// first answer, so the challenge is closed, and a challenge declined that the
// bot did not make is dropped with its duel record; an acceptance keeps the
// record, with its challenger's name, for 1930, ExDuelReady or a refusal to move
// on. Off: nothing.
func (p *Pvp) DuelAnswerSent(a Action, now time.Time) {
	if p == nil {
		return
	}
	p.asked = duelAsk{}
	if d := p.live(now); d.Phase == DuelAsked && !d.Challenged && !a.Yes() {
		*d = Duel{Result: d.Result}
	}
}

// FreshFight starts a fresh layer record of player id: the resists and landings
// of an earlier fight with it do not count (docs/pvp/layer.md "PvP order"). The
// duels feature calls it when it picks a party duel's new foe. Off: nothing.
func (p *Pvp) FreshFight(id int32) {
	if p == nil {
		return
	}
	if r := p.opponents[id]; r != nil {
		r.fight = layerFight{}
	}
}

// ArenaTripActive reports whether the bot's arena trip is under way
// (Hooks.ArenaActive, which the arena feature sets). Off, or no trip: no.
func (p *Pvp) ArenaTripActive() bool {
	return p != nil && p.hooks.ArenaActive != nil && p.hooks.ArenaActive()
}

// DuelGroundAt reports whether a duellist may stand at pt at now
// (docs/pvp/finding.md "Where a duel is allowed"): in no peace, town, Derby
// track, arena, no-restart or water zone, nor in the zone of a siege the bot
// saw run, wherever it stands (Hooks.FieldSeen, not FieldHolds, which only
// holds for the battlefield the bot stands in). Without a travel map only the
// water and the siege hold. Off: yes.
func (p *Pvp) DuelGroundAt(pt Point, now time.Time) bool {
	if p == nil {
		return true
	}
	if n := p.cfg.Nav; n != nil && n.Water != nil && n.Water.Contains(int(pt.X), int(pt.Y), int(pt.Z)) {
		return false
	}
	if m := p.travel(); m != nil {
		zs := m.Zones()
		for _, set := range [...][]datapack.Zone{zs.Peace, zs.Towns, zs.DerbyTracks, zs.Arenas, zs.NoRestart} {
			if zonesHold(set, pt) {
				return false
			}
		}
	}
	return p.hooks.FieldSeen == nil || !p.hooks.FieldSeen(pt, now)
}

// zonesHold reports whether a zone of set holds pt.
func zonesHold(set []datapack.Zone, pt botclient.Point) bool {
	for _, z := range set {
		if z.Contains(pt.X, pt.Y, pt.Z) {
			return true
		}
	}
	return false
}
