package botclient

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// KillFalloff is the server's kill exp falloff (server.properties
// KillLevelPenaltyLevelGap and KillLevelPenaltyFactor, player/reward.go
// KillLevelFalloff, acis_golang#5638): a kill's exp falls by Factor a level
// once its killer, for a party its top member, is more than Gap levels above
// the monster, with no floor. Factor 1 pays the whole exp at any gap. The bot
// reads it as the -kill-falloff-gap and -kill-falloff-factor settings
// (#1039), which name the server's values.
type KillFalloff struct {
	Gap    int64
	Factor float64
}

// DefaultKillFalloff is the server's stock falloff
// (player.DefaultKillLevelGap and DefaultKillLevelFactor): 5 levels, 5/6.
func DefaultKillFalloff() KillFalloff { return KillFalloff{Gap: 5, Factor: 5.0 / 6.0} }

// Check refuses a gap below 0 or a factor outside (0, 1], NaN included, as
// the server's loader does (cmd/gameserver/config.go killLevelFalloff).
func (f KillFalloff) Check() error {
	if err := CheckKillFalloffGap(f.Gap); err != nil {
		return err
	}
	return CheckKillFalloffFactor(f.Factor)
}

// CheckKillFalloffGap refuses a kill falloff gap below 0.
func CheckKillFalloffGap(gap int64) error {
	if gap < 0 {
		return fmt.Errorf("kill falloff gap %d: want 0 or more", gap)
	}
	return nil
}

// CheckKillFalloffFactor refuses a kill falloff factor outside (0, 1], NaN
// included.
func CheckKillFalloffFactor(factor float64) error {
	if !(factor > 0 && factor <= 1) {
		return fmt.Errorf("kill falloff factor %s: want more than 0, at most 1", strconv.FormatFloat(factor, 'g', -1, 64))
	}
	return nil
}

// share is the share of a kill's exp the server pays a killer, or a party,
// of level top for a monster of level mob (KillRewardExpAndSp).
func (f KillFalloff) share(top, mob int) float64 {
	if d := int64(top - mob); d > f.Gap {
		return math.Pow(f.Factor, float64(d-f.Gap))
	}
	return 1
}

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
	b.cfg.Spots.Reweigh(v.idx, v.beside, old, n)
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

// shareLevel is the level whose drop share (dropShare) the bot's spot
// values take (spotWorth, huntValueBy, earnRate): the server pays a kill's
// drops and spoil by its highest attacker's level (HighestAttackerLevel),
// and a member under restraint never attacks a monster it outlevels by more
// than restraintGap (D59). So while the bot leads its bot party it is the
// highest level among the bot, unless its own order marks it a non-hitter,
// and its members not under restraint (mateRestrained), a player member
// counting as a hitter; the bot's own level when that leaves none and for
// a bot leading no bot party: a solo value is unchanged.
func (b *Brain) shareLevel() int {
	own := int(b.world.Self.Level)
	if !b.leadsBotParty() {
		return own
	}
	slot := b.cfg.link.party
	hi := 0
	if !slot.NonHitter || !b.persona.Party.Restrain {
		hi = own
	}
	for _, m := range b.world.Party.Members {
		if !slotNames(slot, m.Name) || !b.mateRestrained(m) {
			hi = max(hi, int(m.Level))
		}
	}
	if hi == 0 {
		return own
	}
	return hi
}

// mateRestrained reports whether bot member m of the party the bot leads
// is under restraint (underRestraint) as the leader can tell it from the
// member's class, its persona and order unread: a Healer row (partyHealer)
// or a class whose kit buffs other members (classBuffs), whose kit has no
// Spoil step (a spoiler hits), while the bot's own Persona.Party.Restrain,
// the persona default, stands for the member's. A member the hunt of the
// demand party the bot leads marks a non-hitter (PartyHunt.NonHitters, its
// own order's NonHitter, DH5) is under restraint whatever its class.
func (b *Brain) mateRestrained(m *PartyMate) bool {
	if !b.persona.Party.Restrain {
		return false
	}
	if l := b.cfg.link; l != nil && l.party.Hunt != nil && slices.Contains(l.party.Hunt.NonHitters, m.Name) {
		return true
	}
	kit, _, ok := ProfessionKit(m.ClassID)
	if base, isBase := datapack.BaseClass(m.ClassID); !ok && isBase {
		kit = LineKits[base]
	}
	if slices.ContainsFunc(kit.Rotation, func(st Step) bool { return st.Spoil }) {
		return false
	}
	row, ok := charmodel.ClassRow(m.ClassID, false)
	return ok && row.Archetype() == charmodel.Healer || len(classBuffs(m.ClassID, m.Level)) > 0
}

// fitBand is the levels a spot must fit (SpotPolicy.fitsBand): those of the
// bot members it leads (botLevels) while a spot of the map fits them, by
// level only; else the bot's own. band reports the members'. Band spots
// only beyond reach leave the candidates empty: claimSpot then takes a trip
// to one, else falls back to the bot's own level (claimOwn, #849). A band
// wider than any spot keeps its top member near (SpotPolicy.wideBand) fits
// every spot safe for its lowest member (#1007).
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
		if r.spots[i].Event == "" && p.FitsBand(&r.spots[i], lo, hi) {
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
	return band && !b.persona.Spots.FitsBand(&b.cfg.Spots.spots[v.idx], lo, hi)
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
	return b.persona.Spots.FitsBand(&b.cfg.Spots.spots[v.idx], lo, hi)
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
	return b.holdSince(b.memberBehind(now, b.persona.Lead.WithDefaults()), since, now)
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
	return now.Sub(*since) < b.persona.Lead.WithDefaults().GatherWait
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

// FitsBand reports whether s fits bots of levels lo to hi: Below and
// AggroAbove (Newbie) against lo, so it is safe for the lowest, and Above
// against hi, which keeps the top member close to the monsters' level, short
// of the server's kill exp falloff (KillFalloff.Gap at its stock 5). A band wider than Below
// plus Above (wideBand) has no spot that does both: it fits every spot safe
// for lo, and its leader prices the falloff instead, ranking them by the exp
// an hour they pay the party (partyExpRates, #1007), rather than finding
// none. fits is a band of one.
func (p *SpotPolicy) FitsBand(s *datapack.Spot, lo, hi int) bool {
	return s.MaxLevel <= lo+p.Below && s.AggroLevel <= lo+p.AggroAboveOf(lo) && (s.MaxLevel >= hi-p.Above || p.WideBand(lo, hi))
}

// WideBand reports whether no spot fits bots of levels lo to hi by both
// bounds of fitsBand: its lowest is more than Below plus Above under its top.
func (p *SpotPolicy) WideBand(lo, hi int) bool { return hi-lo > p.Below+p.Above }

// leadsWide reports whether the bot leads bot members whose band is wide
// (SpotPolicy.wideBand) while a spot of the map fits it (fitBand): its spots
// rank by the party's exp an hour first (claimOrder) and it outlevels none of
// them (outleveled).
func (b *Brain) leadsWide() bool {
	lo, hi, band := b.fitBand()
	return band && b.persona.Spots.WideBand(lo, hi)
}

// partyTop is the party level the server's falloff prices a kill at: its
// highest member's, the bot's and every party window member's, players too
// (server npcs_party_rewards.go grantParty: the highest rewarded member).
func (b *Brain) partyTop() int {
	top := int(b.world.Self.Level)
	for _, m := range b.world.Party.Members {
		top = max(top, int(m.Level))
	}
	return top
}

// partyExpRates is the exp an hour each of cands pays the party the bot leads,
// by spot index, as the server pays it (#1007): each monster's kill exp
// (datapack.Mob.Exp) cut by the falloff at the party's top level (partyTop,
// KillFalloff, the spot registry's at this pick), averaged over the spot's monsters by their spawn totals,
// times the party's kills an hour there: packFight with the bot members
// present (partyCrew) by the earning mode's survival bound, as killTime. The
// party bonus, and the cutoff that decides who counts for it, scale every
// spot of one party alike, so the rank leaves them out. A spot packFight
// cannot judge, or that pays nothing, has no rate and is left out.
func (b *Brain) partyExpRates(cands []spotCand, now time.Time) map[int]float64 {
	if len(cands) == 0 {
		return nil
	}
	top, bd, c, f := b.partyTop(), b.build(), b.partyCrew(now), b.cfg.Spots.KillFalloff()
	var out map[int]float64
	for _, cd := range cands {
		s := &b.cfg.Spots.spots[cd.i]
		var n, exp float64
		for _, mob := range s.Monsters {
			n += float64(mob.Count)
			exp += float64(mob.Count) * mob.Exp * f.share(top, mob.Level)
		}
		if n == 0 || exp <= 0 {
			continue
		}
		kill, ok := b.crewKill(s, &bd, &c)
		if !ok {
			continue
		}
		if out == nil {
			out = make(map[int]float64)
		}
		out[cd.i] = exp / n * 3600 / kill
	}
	return out
}

// AggroAboveOf is how far above level an aggressive monster may be for a bot
// of level: AggroAbove, or Below up to Newbie.
func (p *SpotPolicy) AggroAboveOf(level int) int {
	if level <= p.Newbie {
		return max(p.AggroAbove, p.Below)
	}
	return p.AggroAbove
}
