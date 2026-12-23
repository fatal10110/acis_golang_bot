package party

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// A leader's spot fit with its bot members (docs/parties/model.md): a pack monster
// falls to the summed damage rate of the leader and every Damage member, and the
// leader, on whom the whole pack hits, lasts longer by what its healers restore
// while their MP pays. The margin stays the leader's row's; the spot claim's
// weight does not change. This file is the port of party_danger.go, partyhunt.go,
// party_member_fit.go and the exp rates of partyspot.go: the facts the spots read
// of the party (spots' Hooks.Crew, ClaimHunt, PartyExpRates, MemberDie and
// LogNoCarryTrip, death's Hooks.Crew).

// memberKey is a bot member's class and level, what its model derives from.
type memberKey struct{ class, level int32 }

// memberModel is what a bot member of a class and level brings to a fight,
// uncalibrated: its class template's profile at its level, wearing nothing the
// model knows of (charmodel.Model), and either the heals of its class's Support
// build or the attack of its Damage build, each skill at the highest level its
// class's tree grants by its level.
type memberModel struct {
	p charmodel.Profile
	// heals are the heals it casts on the leader; a member with one is a healer and
	// adds no damage.
	heals []charmodel.Heal
	// attack is the first step of its Damage rotation it casts on its target and
	// kills with (not a sustain step), skill false with none: it then fights in
	// melee alone.
	attack charmodel.Attack
	skill  bool
}

// Crew is the bot members present in the party the bot leads, as the fight model
// takes them (spots' Hooks.Crew, death's, and what rest and outcome read through
// spots): the members its lead slot names, alive, and in sight or last reported
// within LeadPolicy.FarAway of it (one away on a trip, or not reported yet, drops
// out until it is back). A player member adds nothing, nor a member whose class
// the travel map has no template for. The zero Crew while the bot leads none and
// off.
func (p *Party) Crew(now time.Time) spots.Crew {
	if !p.active() {
		return spots.Crew{}
	}
	return p.side.crew(now)
}

func (s *spotSide) crew(now time.Time) (c spots.Crew) {
	p := s.p
	if p.cfg.Travel == nil || !view.LeadsBotParty(p.w, p.slot()) {
		return c
	}
	slot, from := p.slot(), p.w.Self.Position(now)
	far := int64(p.p.Lead.WithDefaults().FarAway)
	ids := make([]int32, 0, len(p.w.Party.Members))
	for id := range p.w.Party.Members {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		pm := p.w.Party.Members[id]
		if !slotNames(slot, pm.Name) || pm.HP <= 0 {
			continue
		}
		if o := p.w.Objects[id]; o != nil {
			if o.Dead {
				continue
			}
		} else if pm.PosAt.IsZero() || sqDist(from, pm.Pos) > far*far {
			continue
		}
		mm, ok := s.memberModel(memberKey{pm.ClassID, pm.Level})
		switch {
		case !ok:
		case len(mm.heals) > 0:
			c.Healers = append(c.Healers, charmodel.CrewHealer{Profile: mm.p, Heals: mm.heals, MP: float64(pm.MP)})
		default:
			a := charmodel.CrewAttacker{Profile: mm.p}
			if mm.skill {
				a.Step = mm.attack
			}
			c.Attackers = append(c.Attackers, a)
		}
	}
	return c
}

// memberModel is the model of a bot member of k's class and level, kept for the
// brain's life (the travel map is fixed); not ok without its class template.
func (s *spotSide) memberModel(k memberKey) (memberModel, bool) {
	if mm, ok := s.members[k]; ok {
		return mm, true
	}
	m := s.p.cfg.Travel
	cl, ok := m.Classes()[k.class]
	if !ok {
		return memberModel{}, false
	}
	race, _ := datapack.ClassRace(k.class)
	level := int(k.level)
	mm := memberModel{p: charmodel.Model(charmodel.Build{Class: cl, Level: level, Mage: charmodel.MageClass(m.Classes(), k.class)})}
	learned := func(id int32) (datapack.Skill, bool) {
		lv := botclient.GrantedLevel(cl, id, level)
		if lv == 0 {
			return datapack.Skill{}, false
		}
		sk, ok := m.Skills()[datapack.SkillRef{ID: id, Level: int32(lv)}]
		return sk, ok
	}
	for _, h := range botclient.CompileBuild(race, k.class, k.level, botclient.RoleSupport, botclient.BranchChoice{}).Kit.Heals {
		if sk, ok := learned(h.Skill); ok {
			if heal, ok := botclient.HealOf(sk); ok {
				mm.heals = append(mm.heals, heal)
			}
		}
	}
	if len(mm.heals) == 0 {
		for _, st := range botclient.CompileBuild(race, k.class, k.level, botclient.RoleDamage, botclient.BranchChoice{}).Kit.Rotation {
			if st.Target != botclient.TargetEnemy {
				continue
			}
			if sk, ok := learned(st.Skill); ok {
				if a, ok := botclient.KillAttack(st, sk); ok {
					mm.attack, mm.skill = a, true
					break
				}
			}
		}
	}
	if s.members == nil {
		s.members = make(map[memberKey]memberModel)
	}
	s.members[k] = mm
	return mm, true
}

// ClaimHunt values the candidates of a workshop leading its bot party by its hunt
// at the party's kill rate: the kill time with the bot members present (Crew), as
// PartyExpRates prices it (#1008, spots' Hooks.ClaimHunt). The candidates already
// fit the party's band. A solo bot, or a leader of another preset, values them by
// its own kill time (Spots.HuntValues). Off: nil.
func (p *Party) ClaimHunt(cands []spots.Cand, now time.Time) map[int]float64 {
	if !p.active() || p.spots == nil {
		return nil
	}
	if !view.Workshops(p.p, p.cfg.Travel) || !view.LeadsBotParty(p.w, p.slot()) {
		return p.spots.HuntValues(cands, now)
	}
	s := &p.side
	bd, c := s.build(), s.crew(now)
	return p.spots.HuntValuesBy(cands, func(sp *datapack.Spot) (float64, bool) { return s.crewKill(sp, &bd, c) }, now)
}

// crewKill is the mean time in seconds a party with crew c, the bot of build bd
// among it, takes to kill a monster of sp by the earning mode's survival bound
// (spots.EarnMargin): PackFight over every monster, as the bot's own kill time
// alone. Not ok when the party cannot last a kill there or the fight cannot be
// judged.
func (s *spotSide) crewKill(sp *datapack.Spot, bd *facts.Build, c spots.Crew) (float64, bool) {
	all := *sp
	all.Mobs = sp.Monsters
	kill, die, ok := s.p.spots.PackFight(&all, bd, spots.EarnMargin, c)
	if !ok || kill <= 0 || die < spots.EarnMargin*kill {
		return 0, false
	}
	return kill, true
}

// partyTop is the party level the server's falloff prices a kill at: its highest
// member's, the bot's and every party window member's, players too (server
// npcs_party_rewards.go grantParty: the highest rewarded member).
func (s *spotSide) partyTop() int {
	top := int(s.p.w.Self.Level)
	for _, m := range s.p.w.Party.Members {
		top = max(top, int(m.Level))
	}
	return top
}

// PartyExpRates is the exp an hour each of cands pays the party the bot leads, by
// spot index, as the server pays it (#1007, spots' Hooks.PartyExpRates): each
// monster's kill exp cut by the falloff at the party's top level (the spot
// registry's at this pick), averaged over the spot's monsters by their spawn
// totals, times the party's kills an hour there: PackFight with the bot members
// present by the earning mode's survival bound, as the kill time. The party bonus,
// and the cutoff that decides who counts for it, scale every spot of one party
// alike, so the rank leaves them out. A spot the fight cannot be judged at, or
// that pays nothing, has no rate and is left out. Off: nil.
func (p *Party) PartyExpRates(cands []spots.Cand, now time.Time) map[int]float64 {
	if !p.active() || p.spots == nil || p.cfg.Spots == nil || len(cands) == 0 {
		return nil
	}
	s := &p.side
	top, bd, c, f := s.partyTop(), s.build(), s.crew(now), p.cfg.Spots.KillFalloff()
	var out map[int]float64
	for _, cd := range cands {
		sp := p.spots.Spot(cd.I)
		if sp == nil {
			continue
		}
		var n, exp float64
		for _, mob := range sp.Monsters {
			n += float64(mob.Count)
			exp += float64(mob.Count) * mob.Exp * f.Share(top, mob.Level)
		}
		if n == 0 || exp <= 0 {
			continue
		}
		kill, ok := s.crewKill(sp, &bd, c)
		if !ok {
			continue
		}
		if out == nil {
			out = make(map[int]float64)
		}
		out[cd.I] = exp / n * 3600 / kill
	}
	return out
}

// MemberDie is how long, in seconds, the shortest lived of the bot members of level
// lo the bot leads, the names its lead slot lists, lasts against sp's likely pack
// by its model (no gear, potions or heals), present or not, as the band counts it
// (spots' Hooks.MemberDie, which the running pick keeps); not ok with none whose
// class template the travel map has, or nothing in sp to judge by. The bot itself
// at lo is its own fit. Off: not ok.
func (p *Party) MemberDie(sp *datapack.Spot, lo int) (die float64, ok bool) {
	if !p.active() || sp == nil || p.cfg.Travel == nil || !view.LeadsBotParty(p.w, p.slot()) {
		return 0, false
	}
	slot := p.slot()
	for _, pm := range p.w.Party.Members {
		if !slotNames(slot, pm.Name) || int(pm.Level) != lo {
			continue
		}
		mm, known := p.side.memberModel(memberKey{pm.ClassID, pm.Level})
		if !known {
			continue
		}
		if d, judged := memberDie(&mm.p, sp); judged && (!ok || d < die) {
			die, ok = d, true
		}
	}
	return die, ok
}

// memberDie is how long, in seconds, a member of profile p lasts against s's
// likely pack, as the fight has the leader last with nothing to heal it: no
// potions, healers or margin. charmodel.PackFight holds the arithmetic. Not ok
// without HP, P.Def, attack speed or a monster in s with HP and P.Def.
func memberDie(p *charmodel.Profile, s *datapack.Spot) (float64, bool) {
	f, ok := charmodel.PackFight(charmodel.FightInput{Self: *p, Targets: s.Mobs, Threats: s.Mobs, Minions: s.Minions, Neighbors: s.Neighbors, OwnShare: s.OwnShare()})
	return f.Die, ok
}

// LogNoCarryTrip logs why a leader carrying a stranded member (view.Carrying)
// takes no carry trip from where it stands and no far walk (#1045, spots'
// Hooks.LogNoCarryTrip): a fare call that failed within the trip's retry
// (Trip.UnpaidUntil), else no trip its adena and the persona pay to a spot of the
// band. Its party's no-spot timer runs meanwhile. It logs at INFO when the reason
// changed or spots.NoSpotLogEvery passed since the last INFO line, else at DEBUG.
// Off: nothing.
func (p *Party) LogNoCarryTrip(now time.Time) {
	if !p.active() {
		return
	}
	s := &p.side
	why := botclient.NoTripNone
	unpaid := p.trip.UnpaidUntil()
	if now.Before(unpaid) {
		why = botclient.NoTripUnpaid
	}
	level := slog.LevelDebug
	if why != s.noTrip || now.Sub(s.noTripAt) >= spots.NoSpotLogEvery {
		level, s.noTrip, s.noTripAt = slog.LevelInfo, why, now
	}
	lo, hi, band := p.spots.FitBand()
	s.logger().Log(context.Background(), level, why, "lo", lo, "hi", hi, "band", band, "adena", view.Adena(p.w),
		"trip_max", p.p.Travel.MaxPrice, "unpaid", max(unpaid.Sub(now), 0), "retry", p.spots.RetryLeft(now))
}
