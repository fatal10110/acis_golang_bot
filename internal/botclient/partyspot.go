package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// A leader's spot for its bot party (docs/parties/spots.md): it claims room
// for the whole party, fits spots to its bot members' levels, takes its
// gatekeeper trips with its party (partytravel.go) and waits at its spot
// for far members. A bot that leads
// no bot party is a solo bot: weight 1, its own level, its trips.

// leadsBotParty reports whether the bot leads its bot party: its slot is a
// lead and the window names it leader.
func (b *Brain) leadsBotParty() bool {
	l := b.cfg.link
	return l != nil && l.party.Kind == CommandLead && b.leading()
}

// spotWeight is how many places of a spot the bot takes: its party
// window's size, players included, while it leads its bot party, else 1. A
// member's death, raise or trip leaves the window as it is, so only a
// window add or delete, the party's end or the slot's change weighs it anew
// (reweighSpot).
func (b *Brain) spotWeight() int {
	if !b.leadsBotParty() {
		return 1
	}
	return 1 + len(b.world.Party.Members)
}

// reweighSpot moves the count the bot holds or farms beside to its weight
// in one step, keeping the spot: on every event (a window add or delete,
// the party's end) and slot change. A held count weighed up may pass the
// spot's cap; the spot rule then looks for room for the party (overCap).
func (b *Brain) reweighSpot() {
	v := &b.spot
	if b.cfg.Spots == nil || !v.farming() {
		return
	}
	old, n := v.claimWeight(), b.spotWeight()
	if n == old {
		return
	}
	b.cfg.Spots.reweigh(v.idx, v.beside, old, n)
	v.weight = n
}

// botLevels are the lowest and highest levels of the bot and the bot
// members of the party it leads, the names its lead slot lists; ok false
// while it leads no bot member. A player member counts for none.
func (b *Brain) botLevels() (lo, hi int, ok bool) {
	if !b.leadsBotParty() {
		return 0, 0, false
	}
	slot := b.cfg.link.party
	lo, hi = int(b.world.Self.Level), int(b.world.Self.Level)
	for _, m := range b.world.Party.Members {
		if slotNames(slot, m.Name) {
			lo, hi, ok = min(lo, int(m.Level)), max(hi, int(m.Level)), true
		}
	}
	return lo, hi, ok
}

// fitBand is the levels a spot must fit (SpotPolicy.fitsBand): those of the
// bot members it leads (botLevels) while a spot of the map fits them, by
// level only; else the bot's own. band reports the members'. Band spots
// only beyond reach leave the candidates empty: claimSpot then takes a trip
// to one, else falls back to the bot's own level (claimOwn, #849).
func (b *Brain) fitBand() (lo, hi int, band bool) {
	own := int(b.world.Self.Level)
	lo, hi, ok := b.botLevels()
	if !ok {
		return own, own, false
	}
	r, p := b.cfg.Spots, &b.persona.Spots
	for i := range r.spots {
		// A Seven Signs dungeon spot opens to no band: only to a member
		// (spotOpen).
		if r.spots[i].Event == "" && p.fitsBand(&r.spots[i], lo, hi) {
			return lo, hi, true
		}
	}
	return own, own, false
}

// misfit reports whether the spot the bot holds fails its members' band
// while a spot of the map fits it: the leader looks for one that does, as
// an outlevelled bot does, every spotRetry, and keeps it while it fits its
// own level and none of the band is in reach (claimOwn). A spot farmed
// beside is no claim to keep.
func (b *Brain) misfit() bool {
	v := &b.spot
	if !v.held {
		return false
	}
	lo, hi, band := b.fitBand()
	return band && !b.persona.Spots.fitsBand(&b.cfg.Spots.spots[v.idx], lo, hi)
}

// farmsBand reports whether the bot holds or farms beside a spot that fits
// the levels it seeks (fitBand): a leader there takes no trip to a full spot
// (planTrip's full).
func (b *Brain) farmsBand() bool {
	v := &b.spot
	if !v.farming() {
		return false
	}
	lo, hi, _ := b.fitBand()
	return b.persona.Spots.fitsBand(&b.cfg.Spots.spots[v.idx], lo, hi)
}

// leadsBotMembers reports whether the bot leads its bot party with a bot
// member in it: such a leader gathers them before its gatekeeper teleport
// and regroups them after it (docs/parties/spots.md, "Gatekeeper trip").
func (b *Brain) leadsBotMembers() bool {
	_, _, ok := b.botLevels()
	return ok
}

// gathering reports whether the leader at its spot holds its next farm
// target for a bot member behind (memberBehind), or for a buff of a buffer
// member due on the party (slotBuffsDue, #949): each at most GatherWait from
// when it began, on a clock of its own (each due buff on its own, buffHold),
// so a buff that never lands ends only its own hold.
func (b *Brain) gathering(now time.Time) bool {
	v := &b.spot
	behind := b.gatherHold(&v.gatherSince, now)
	var due []buffKey
	if b.leadsBotParty() {
		due = b.slotBuffsDue(b.cfg.link.party, now)
	}
	return b.buffHold(due, &v.buffSince, now) || behind
}

// gatherHold reports whether the leader holds for a bot member behind
// (memberBehind), at most GatherWait from since, when it fell behind: at its
// spot (gathering) and at the gatekeeper before its teleport (ruleTravel).
func (b *Brain) gatherHold(since *time.Time, now time.Time) bool {
	return b.holdSince(b.memberBehind(now, b.persona.Lead.withDefaults()), since, now)
}

// holdSince reports whether a gather hold runs at now: a member is behind,
// at most GatherWait from since, when it fell behind; since is cleared once
// none is.
func (b *Brain) holdSince(behind bool, since *time.Time, now time.Time) bool {
	if !behind {
		*since = time.Time{}
		return false
	}
	if since.IsZero() {
		*since = now
	}
	return now.Sub(*since) < b.persona.Lead.withDefaults().GatherWait
}

// memberBehind reports whether a living bot member of the party the bot
// leads is farther from it than GatherRange and no farther than FarAway
// (botsBehind).
func (b *Brain) memberBehind(now time.Time, pol LeadPolicy) bool {
	return b.leadsBotParty() && b.botsBehind(b.cfg.link.party, b.world.Self.Position(now), now, pol)
}

// botsBehind reports whether a living party member slot names is farther
// from from than GatherRange, a buffer (bufferMate) than partyBuffReach
// (#949), and no farther than FarAway: where it is in sight, else where it
// was last reported (PartyMemberPosition, every 12 s). A member neither in
// sight nor reported yet, or dead, holds nothing.
func (b *Brain) botsBehind(slot Command, from Point, now time.Time, pol LeadPolicy) bool {
	far := int64(pol.FarAway) * int64(pol.FarAway)
	for id, m := range b.world.Party.Members {
		if !slotNames(slot, m.Name) || m.HP <= 0 {
			continue
		}
		near := int64(pol.GatherRange)
		if bufferMate(m) {
			near = min(near, partyBuffReach)
		}
		near *= near
		pos := m.Pos
		if o := b.world.Objects[id]; o != nil {
			if o.Dead {
				continue
			}
			pos = o.Position(now)
		} else if m.PosAt.IsZero() {
			continue
		}
		if d := dist2(from, pos); d > near && d <= far {
			return true
		}
	}
	return false
}

// fitsBand reports whether s fits bots of levels lo to hi: Below and
// AggroAbove (Newbie) against lo, Above against hi. fits is a band of one.
func (p *SpotPolicy) fitsBand(s *datapack.Spot, lo, hi int) bool {
	return s.MaxLevel <= lo+p.Below && s.AggroLevel <= lo+p.aggroAbove(lo) && s.MaxLevel >= hi-p.Above
}

// aggroAbove is how far above level an aggressive monster may be for a bot
// of level: AggroAbove, or Below up to Newbie.
func (p *SpotPolicy) aggroAbove(level int) int {
	if level <= p.Newbie {
		return max(p.AggroAbove, p.Below)
	}
	return p.AggroAbove
}
