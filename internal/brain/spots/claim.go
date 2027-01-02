package spots

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The claim (claimSpot, claimOrder, claimOwn, logNoBandSpot, claimLower,
// farmBeside, moveOn, failedWalk, diedAtSpot and leaveSpot of spots.go,
// claimEarn of earn.go, claimStarter and takeStarter of starter.go). Every
// claim is counted in the SpotRegistry the bots of the process share, and
// every call a feature above answers is a hook (Hooks), whose off answer is
// the present brain with that feature off.

// claimSpot claims one of cands as pickSpot says; here is where the bot stands
// for a trip, nil for none.
func (s *Spots) claimSpot(cands []Cand, now time.Time, here *walk.NavPoint) {
	r, v, p := s.registry(), &s.visit, &s.p.Spots
	v.why, v.farUnsafe = "", false
	w, party := s.spotWeight(), s.leadsBotMembers()
	// A demand party's leader claims its hunt's spot first (DH5); with that not
	// to be had, a re-pick for it alone keeps the spot the bot holds.
	// A hunt spot just refused for its walk ends the run too: the next one reads its
	// candidates again, without it.
	if party && s.partyHunt() != nil && (s.claimHuntSpot(here, now) || !v.toBand || v.route.again) {
		return
	}
	// A solo bot ranks the lower spots holding a want's source with those of its
	// level (demandCands, DH1); the fallbacks below see its level's.
	var low []Cand
	if here != nil && !party && s.hooks.DemandCands != nil {
		low = s.hooks.DemandCands(*here, now)
	}
	all := cands
	if len(low) > 0 {
		all = slices.Concat(cands, low)
	}
	// Every spot of its level and every demand spot is one it would die at for what it pays: a lower
	// spot that pays is taken first (#1572); with none, the thin spot is its spot, as it was.
	if here != nil && !party && s.allThin(all, now) && s.claimLowerBy(*here, now, true) {
		return
	}
	isLow := func(i int) bool { return slices.ContainsFunc(low, func(c Cand) bool { return c.I == i }) }
	order, n := s.claimOrderWants(all, s.wantSpots(low), now)
	parts := s.riskyLast(order, n, here, now)
	order = slices.Concat(parts[:]...)
	var i int
	var ok, over bool
	for _, part := range parts {
		if i, ok = r.ClaimN(part, w); ok {
			break
		}
	}
	if !ok {
		order = slices.DeleteFunc(order, isLow)
		onward := 0
		// No candidate left: the run of unreachable walks ends, its spots avoided
		// only as long as moveOn said.
		v.retryAt, v.failed = now.Add(spotRetry), v.failed[:0]
		if here != nil {
			// A leader's members take the same teleport. With no spot of the band
			// in reach, and none of the band held or farmed beside, it may travel
			// to one at its cap or limit (#860): a band spot in reach it
			// overflows or farms beside here, and one it holds or farms beside it
			// keeps, rather than teleport from one full spot to another. A
			// pre-nuke mystic's starter trip takes the onward count it had. A
			// leader carrying a stranded member (carrying, #946) takes one too:
			// the bots of its party hand the member the fee it lacks before the
			// jump (#970). After a call none paid it takes none for fareRetry, and
			// walks (claimFar).
			if s.hooks.Onward != nil {
				onward = s.hooks.Onward()
			}
			if !party || !s.carrying() || !now.Before(s.unpaidUntil()) {
				if s.hooks.PlanTrip != nil {
					s.hooks.PlanTrip(*here, now, party && len(cands) == 0 && !s.farmsBand())
				}
			}
		}
		if s.hooks.TripActive != nil && s.hooks.TripActive() {
			// A bot on a trip farms near its destination: it gives back the spot it
			// holds (outlevelled, or shared past its cap) rather than block a place
			// there for the trip and walk back to it.
			s.leaveSpot()
			return
		}
		unfit := s.outleveled() || s.misfit()
		if len(cands) == 0 && here != nil {
			if party {
				// A leader carrying a stranded member with no trip takes the far
				// walk to a spot of the band on a route safe for its lowest member
				// (#970).
				if s.carrying() {
					if s.claimFar(*here, now) {
						return
					}
					if s.hooks.LogNoCarryTrip != nil {
						s.hooks.LogNoCarryTrip(now)
					}
				}
				// Its members' band fits no spot in reach (#849): it falls back to a
				// spot of its own level, kept or claimed, else gives back a spot that
				// fits neither rather than keep it for good; the spot fails the fit,
				// so it is not claimed again.
				// Counted here, while the bot holds what the scan saw: claimOwn and
				// leaveSpot change it.
				refused := s.bandRefusals(*here, now)
				own := s.claimOwn(*here, now)
				// With none of its level either, a lower spot it holds stays (#1373);
				// it takes one last, after the pick's yields (pickPartyLower).
				low := !own && s.keepPartyLower(*here, now)
				if !own && !low && unfit {
					s.leaveSpot()
				}
				s.logNoBandSpot(now, refused)
				if own || low || unfit {
					return
				}
			} else if s.claimLower(*here, now) || s.claimStarter(*here, now) {
				return
			} else if s.starterTrip(*here, now, onward) || s.lowerTrip(*here, now, onward) {
				// A trip's bot gives back the spot it holds, as the planTrip branch
				// above does: it neither blocks a place nor walks back.
				s.leaveSpot()
				return
			} else if (!v.held || v.earning) && s.claimEarn(*here, now) {
				return
			} else if s.claimFar(*here, now) {
				return
			}
		}
		if v.held && !unfit {
			return
		}
		if p.Overflow {
			i, ok = r.ClaimOverN(order, w)
			over = ok
		}
		if !ok {
			if !v.held {
				s.farmBeside(cands, order, w)
			}
			if !v.farming() && !party {
				s.logNoSpot(now, len(cands), here)
			}
			return
		}
	}
	claim := routeClaim{i: i, at: candAt(all, i), kind: "pick", over: over}
	if isLow(i) {
		claim.kind = "demand"
	}
	// The route question may give the bot a spot it refused earlier in this run instead
	// (routeSpare).
	claim, ok = s.routeTake(claim, w, false)
	if !ok {
		return
	}
	// A lower claim is the fallback of a demand claim past the budget (routeFallback): held as
	// claimLower's.
	i, lower, fallback := claim.i, claim.kind == "demand", claim.kind == "lower"
	// A spot claimed after a landing ends the path the trip was on.
	s.endOnward()
	s.leaveSpot()
	if !lower && !fallback {
		v.tiered = false
	}
	v.idx, v.held, v.at, v.weight = i, true, claim.at, w
	if fallback {
		v.lower = true
		return
	}
	if s.hooks.ClaimWantsAt == nil {
		return
	}
	// The want claims go with the spot; a lower spot is held only for one, so
	// with none taken (others filled it first) it goes back at once.
	switch took := s.hooks.ClaimWantsAt(i, lower, now); {
	case lower && took:
		v.lower, v.demand = true, true
		// A want's source can lie far off through packs: by a gatekeeper the bot walks from the
		// landing instead (#1769), and the walk the route question read is not walked.
		if s.hooks.SpotTrip != nil && s.hooks.SpotTrip(*here, now, i) {
			v.way = v.way[:0]
		}
	case lower:
		s.leaveSpot()
	}
}

func (s *Spots) claimHuntSpot(here *walk.NavPoint, now time.Time) bool {
	return s.hooks.ClaimHuntSpot != nil && s.hooks.ClaimHuntSpot(here, now)
}

func (s *Spots) starterTrip(here walk.NavPoint, now time.Time, onward int) bool {
	return s.hooks.StarterTrip != nil && s.hooks.StarterTrip(here, now, onward)
}

// lowerTrip is the trip of a solo bot that fits no spot of its level by the model
// and has none under its level window in walking reach (claimLower found none,
// #1425): it holds no spot that fits, else it keeps it, and it takes the
// gatekeeper only where no lower spot is within reach, so it never leaves one
// for another (Hooks.LowerTrip plans it).
func (s *Spots) lowerTrip(here walk.NavPoint, now time.Time, onward int) bool {
	if s.hooks.LowerTrip == nil {
		return false
	}
	defer s.closeFights(s.openFights(now))
	v := &s.visit
	// A bot holding a spot that fits it, of its level or under its level window (a
	// fallback claimLower keeps), has one: lowerCands leaves out the spot it holds.
	if v.held && (s.spotFits(s.spotAt(v.idx), now) || s.lowerFits(s.spotAt(v.idx), now)) || s.claimableLower(here, now) {
		return false
	}
	if !s.hooks.LowerTrip(here, now, onward) {
		return false
	}
	// The claim where it lands, and its later picks, keep to the tiers (#1457).
	v.tiered = true
	return true
}

// claimableLower reports whether a spot under the bot's level window that passes
// the model (lowerCands) lies in walking reach with room for it as claimLower
// takes one: under its cap, else with SpotPolicy.Overflow within its limit. A
// reach whose lower spots are all full (Rune, many bots at one landing) leaves
// the bot idle beside them, so it takes the trip to one with room.
func (s *Spots) claimableLower(here walk.NavPoint, now time.Time) bool {
	r, over := s.registry(), s.p.Spots.Overflow
	return slices.ContainsFunc(s.lowerCands(here, now), func(c Cand) bool {
		return r.HasRoomFor(c.I, 1) || over && r.WithinLimit(c.I, 1)
	})
}

func (s *Spots) unpaidUntil() time.Time {
	if s.hooks.UnpaidUntil == nil {
		return time.Time{}
	}
	return s.hooks.UnpaidUntil()
}

// endOnward ends the path a trip was on: a spot is claimed after a landing.
func (s *Spots) endOnward() {
	if s.hooks.Claimed != nil {
		s.hooks.Claimed()
	}
}

// carrying reports whether the bot leads a party a member of which joined it
// stranded (view.Carrying).
func (s *Spots) carrying() bool { return view.Carrying(s.w, s.cfg) }

// claimOrder is the order claimSpot claims cands in at now, their indexes: an
// undead hunter's undead spots first, then for a leader of a wide band
// (leadsWide) the exp an hour the party earns there (Hooks.PartyExpRates, #1007)
// unless a workshop leader's hunt ranks them (huntLeads, #1008), then the spot
// value (claimHunt: the adena an hour and the hunt, #980), then the walk (with
// none of them the walk's alone), the n within MaxTravel in straight line before
// those beyond.
func (s *Spots) claimOrder(cands []Cand, now time.Time) (order []int, n int) {
	return s.claimOrderWants(cands, nil, now)
}

// wantSpots are the indexes of the demand cands low as the claim orders them by their
// level (nearerWants): none unless the persona takes the demand near its level
// (Persona.DemandNearLevel, #1501).
func (s *Spots) wantSpots(low []Cand) map[int]bool {
	if !s.p.DemandNearLevel || len(low) == 0 {
		return nil
	}
	want := make(map[int]bool, len(low))
	for _, c := range low {
		want[c.I] = true
	}
	return want
}

// nearerWants puts each run of consecutive want spots of cands, which the order has
// ranked, nearest the bot's level first (the gap to the highest monster, the order the value
// gave kept between spots as near). A plain spot is no want spot and
// keeps its place: no want spot passes one, which outranked it on the adena an hour.
// A run ends where the undead tier changes (undead), whose spots stay first. cands are
// the spots of one claim part (within MaxTravel, or beyond it): the parts are claimed
// apart, so a spot of the other part splits no run.
func (s *Spots) nearerWants(cands []Cand, want, undead map[int]bool) {
	level := int(s.w.Self.Level)
	gap := func(c Cand) int { return level - s.spotAt(c.I).MaxLevel }
	for i := 0; i < len(cands); {
		if !want[cands[i].I] {
			i++
			continue
		}
		j := i
		for j < len(cands) && want[cands[j].I] && undead[cands[j].I] == undead[cands[i].I] {
			j++
		}
		slices.SortStableFunc(cands[i:j], func(x, y Cand) int { return cmp.Compare(gap(x), gap(y)) })
		i = j
	}
}

// claimOrderWants is claimOrder with the cands that are want spots (nearerWants), none
// for nil.
func (s *Spots) claimOrderWants(cands []Cand, want map[int]bool, now time.Time) (order []int, n int) {
	return s.claimOrderBy(cands, want, s.leadsWide(), now)
}

// claimOrderBy is claimOrderWants with byExp saying whether the party's exp an
// hour ranks the cands, as a wide band's do and a party's lower fallback does
// (claimPartyLower); a workshop leader's hunt still leads it (huntLeads).
func (s *Spots) claimOrderBy(cands []Cand, want map[int]bool, byExp bool, now time.Time) (order []int, n int) {
	hunt, undead := s.claimHunt(cands, now), s.undeadSpots(cands)
	var exp map[int]float64
	if byExp && !s.huntLeads(hunt) && s.hooks.PartyExpRates != nil {
		exp = s.hooks.PartyExpRates(cands, now)
	}
	s.tableScale(hunt, now)
	s.tableScale(exp, now)
	slices.SortStableFunc(cands, func(x, y Cand) int {
		return cmp.Or(boolCmp(undead[y.I], undead[x.I]), cmp.Compare(exp[y.I], exp[x.I]), cmp.Compare(hunt[y.I], hunt[x.I]), cmp.Compare(x.D, y.D))
	})
	var reach, beyond []Cand
	for _, c := range cands {
		if c.Line <= float64(s.p.Spots.MaxTravel) {
			reach = append(reach, c)
		} else {
			beyond = append(beyond, c)
		}
	}
	if len(want) > 0 {
		s.nearerWants(reach, want, undead)
		s.nearerWants(beyond, want, undead)
	}
	order = make([]int, 0, len(cands))
	for _, part := range [][]Cand{reach, beyond} {
		for _, c := range part {
			order = append(order, c.I)
		}
	}
	return order, len(reach)
}

// claimHunt is claimOrder's spot value: a workshop leading its bot party values
// the spots by its hunt at the party's kill rate (Hooks.ClaimHunt, #1008); a
// solo bot, or a leader of another preset, values them by its own kill time.
func (s *Spots) claimHunt(cands []Cand, now time.Time) map[int]float64 {
	if s.hooks.ClaimHunt != nil && s.workshops() && view.LeadsBotParty(s.w, s.slot()) {
		return s.hooks.ClaimHunt(cands, now)
	}
	return s.huntValuesBy(cands, s.killTime, now)
}

// huntLeads reports whether hunt, claimHunt's values, ranks a leader's spots
// ahead of the party's exp an hour: a workshop's party farms its crafting loot
// (#1008), so a workshop leader of a wide band ranks by its hunt targets
// wherever one of its spots has a value.
func (s *Spots) huntLeads(hunt map[int]float64) bool { return s.workshops() && len(hunt) > 0 }

// undeadSpots are the cands that are undead spots for a bot that hunts undead
// (combat's UndeadSpots).
func (s *Spots) undeadSpots(cands []Cand) map[int]bool {
	if s.combat == nil {
		return nil
	}
	ids := make([]int, len(cands))
	for k, c := range cands {
		ids[k] = c.I
	}
	return s.combat.UndeadSpots(s.registry().Spots(), ids)
}

// tableScale scales values, a value an hour by spot index, by the table's
// multiplier of each spot for this bot at now. Its keys stay, so a bot ranked by
// the walk alone (no value) is not touched, and the order the orders compare
// their keys in does not change. The table's Factors are 1s while its price is
// 0.
func (s *Spots) tableScale(values map[int]float64, now time.Time) {
	t := s.cfg.SpotTable
	if t == nil || len(values) == 0 {
		return
	}
	spots := make([]int, 0, len(values))
	for i := range values {
		spots = append(spots, i)
	}
	for k, f := range t.Factors(spots, s.w.Self.Level, s.p.Role, now) {
		values[spots[k]] *= f
	}
}

// boolCmp orders false before true.
func boolCmp(x, y bool) int {
	switch {
	case x == y:
		return 0
	case x:
		return 1
	}
	return -1
}

// claimOwn is claimSpot's fallback for a leader whose bot members' band (fitBand)
// fits spots of the map but none it can claim from here, with no trip either
// (#849): it fits spots by its own level, as a solo bot does, for its whole
// party (spotWeight). It keeps a held spot the band or its own level fits (by
// level, as misfit reads it): one of the band left on a re-pick (overCap,
// overRisk) with no other in reach, and one of its level so it does not hop
// between spots of its level while it looks for one of the band every
// spotRetry. Else it claims one of its level (spotCands' test), past its cap
// with every one full (SpotPolicy.Overflow), or farms beside one (farmBeside),
// giving back a held spot that fits neither in the same pick. It reports whether
// the bot holds or farms beside such a spot.
func (s *Spots) claimOwn(here walk.NavPoint, now time.Time) bool {
	r, v, p := s.registry(), &s.visit, &s.p.Spots
	own := int(s.w.Self.Level)
	if _, _, band := s.fitBand(); !band {
		// The candidates were already its own level's.
		return false
	}
	if v.held && (!s.misfit() || p.Fits(s.spotAt(v.idx), own)) {
		return true
	}
	cands := s.candsNear(here, now, s.spotFits)
	order, n := s.claimOrder(cands, now)
	w := s.spotWeight()
	i, ok := r.ClaimN(order[:n], w)
	if !ok {
		i, ok = r.ClaimN(order[n:], w)
	}
	if !ok && p.Overflow {
		i, ok = r.ClaimOverN(order, w)
	}
	if !ok {
		if len(order) > 0 {
			// A spot still held here fits neither: farmBeside gives it back.
			s.farmBeside(cands, order, w)
			return v.beside
		}
		return false
	}
	if !s.routeKeeps(i, w, "own", false) {
		return false
	}
	s.endOnward()
	s.leaveSpot()
	v.idx, v.held, v.at, v.weight, v.tiered = i, true, candAt(cands, i), w, false
	return true
}

// logNoBandSpot logs that the leader found no spot of its members' band to claim
// from where it stands and no trip (#849): its band, the spot it farms instead
// and refused, the counts of what refused the band's spots (refused, of
// bandRefusals), at INFO while it farms none, else at DEBUG; the counts are
// asked for only for a line the logger writes. claimSpot runs it once per
// spotRetry at most (retryAt).
func (s *Spots) logNoBandSpot(now time.Time, refused func() []any) {
	lo, hi, band := s.fitBand()
	v, level := &s.visit, slog.LevelDebug
	spot := ""
	if v.farming() {
		spot = s.spotAt(v.idx).Maker
	} else {
		level = slog.LevelInfo
	}
	log := s.logger()
	if !log.Enabled(context.Background(), level) {
		return
	}
	log.Log(context.Background(), level, "party leader: no spot of its band in reach, no trip",
		append([]any{"lo", lo, "hi", hi, "band", band, "spot", spot, "beside", v.beside, "retry", v.retryAt.Sub(now)}, refused()...)...)
}

// claimLower is pickSpot's fallback for a bot with no spot of its level to
// claim and no trip (#446): every spot of its level fails the model
// (packFits) or the bot outlevelled them. It claims the spot under its level
// window that passes the model (lowerCands) that is worth most, the one with
// the highest monsters, the nearest among the equal (lowerWorth: the pick's
// value, which takes the drop share and what the bot's deaths there cost it,
// #1572; none of them worth anything, the highest monsters first): a monster
// more than 5 levels under its killer cuts its drop and spoil chances by 18 % a
// level (server item/drop.go LevelPenaltyMultiplier), and the highest that fits
// is the one the model passes at its edge, where the recipe night's bots died
// 3.8 times an hour. It claims part by part of
// the order (claimParts; a part is the spots of one trip tier and one reading,
// below), and in a part run by run (a run is the spots of one MaxLevel next to
// each other) (SpotRegistry.ClaimTiers), so an empty spot is taken before a
// shared one only among spots of one level and one reading. With every such
// spot full it shares, past its cap, in the first part with one within its
// limit, the one its bots fill least (SpotPolicy.Overflow). A bot holding a spot of its level that fits keeps
// it, and one holding a spot under its level window that fits (a fallback,
// or the spot it outlevelled) keeps it until a higher one that fits has
// room under its cap. A bot that took a lower trip (lowerTrip, #1457) ranks
// the spots by the trip's tiers (LowerTier) first, the highest monsters within
// a tier: it claims the tier it went for where it lands, and leaves a
// held spot only for a better tier or a higher one of its own, never for a spot
// 4 to 10 levels under it from one further under. That order lasts until it
// claims a spot of its level. A spot the pack reading with the neighbors added
// fails (readFits, #1659) ranks after every one it passes, within its trip's
// tier: a preference and no refusal, so no bot is left without a spot for it.
// The caps come before the reading: a spot it fails that has room under its cap
// goes before a passing one of its tier shared past its cap.
// It reports whether the bot holds a fallback.
func (s *Spots) claimLower(here walk.NavPoint, now time.Time) bool {
	return s.claimLowerBy(here, now, false)
}

// claimLowerBy is claimLower; paying leaves out the spots that pay nothing (lowerWorth 0): the claim
// of a bot whose spots of its level are all thin (allThin, #1572) takes a lower spot only if one pays.
func (s *Spots) claimLowerBy(here walk.NavPoint, now time.Time, paying bool) bool {
	r, v, p := s.registry(), &s.visit, &s.p.Spots
	if v.held && s.spotFits(s.spotAt(v.idx), now) {
		return false
	}
	cands := s.lowerCands(here, now)
	// The lower spot the bot holds is not among the candidates: with none left that pays, a bot that
	// took one keeps it rather than go back to a thin spot of its level at the next pick.
	holds := paying && v.held && s.lowerFits(s.spotAt(v.idx), now)
	if len(cands) == 0 && !holds {
		return false
	}
	// A bot that took a lower trip ranks by its tiers (LowerTier) first; then every
	// bot by whether it lasts with the neighbors attacking too, each tier split in two.
	tier := s.lowerTierOf(now)
	hunt := s.lowerWorth(cands, now)
	if paying {
		cands = slices.DeleteFunc(cands, func(c Cand) bool { return hunt[c.I] <= 0 })
		if holds && hunt[v.idx] > 0 && len(cands) == 0 {
			s.heldLower()
			return true
		}
		if len(cands) == 0 {
			return false
		}
	}
	s.sortLower(cands, tier, hunt)
	// A held fallback that fits is left only for a better one with room: one of a
	// better tier, or of its tier worth more, or as much with higher monsters, never
	// for one as good or worse, nor past a cap, so the bot does not hop between
	// fallbacks, or climb back to the spots 4 to 10 levels under it from the tier a
	// trip took it to.
	keep := v.held && s.lowerFits(s.spotAt(v.idx), now)
	order := make([]int, 0, len(cands))
	for _, c := range cands {
		if !keep || s.lowerBefore(c.I, v.idx, tier, hunt) {
			order = append(order, c.I)
		}
	}
	// A part for each value of tier: the registry reads caps and limits only, so a run or an overflow
	// over both readings would take an empty or less filled crowded spot before a passing one.
	i, ok := claimParts(order, tier, func(part []int) (int, bool) { return r.ClaimTiers(part, 1) })
	if !ok && keep {
		s.heldLower()
		return true
	}
	if !ok && p.Overflow {
		i, ok = claimParts(order, tier, func(part []int) (int, bool) { return r.ClaimOverN(part, 1) })
	}
	if !ok {
		return false
	}
	if !s.routeKeeps(i, 1, "lower", false) {
		return true
	}
	s.endOnward()
	s.leaveSpot()
	v.idx, v.held, v.lower, v.at = i, true, true, candAt(cands, i)
	return true
}

// claimParts claims with claim one part of order at a time, a part being the spots next to each other
// of one tier, and reports the first spot claimed.
func claimParts(order []int, tier func(int) int, claim func([]int) (int, bool)) (int, bool) {
	for lo := 0; lo < len(order); {
		hi := lo + 1
		for hi < len(order) && tier(order[hi]) == tier(order[lo]) {
			hi++
		}
		if i, ok := claim(order[lo:hi]); ok {
			return i, true
		}
		lo = hi
	}
	return 0, false
}

// lowerWorth is the value of each of cands for claimLower's order (the pick's value, huntValuesBy:
// the adena an hour and the hunt, less what the bot's deaths there cost it, payShare, #1572) and of the
// spot the bot holds, which a fallback it keeps is judged against: none when nothing is worth anything,
// which leaves the order the highest monsters'.
func (s *Spots) lowerWorth(cands []Cand, now time.Time) map[int]float64 {
	v := &s.visit
	held := v.held && v.idx >= 0 && s.lowerFits(s.spotAt(v.idx), now)
	hunt := s.huntValuesBy(cands, s.killTime, now)
	wants := s.huntWants(now)
	if held && s.travel() != nil && (len(wants) > 0 || s.p.Spots.HuntWeight > 0) {
		// A demand spot the bot holds whose want's hold is over is judged by its worth without the want
		// that took it there: a worth the want adds would keep it at a spot the next picks, which
		// rank without it, walk it off. With the hold live (the pick is called for another cause, a
		// spot over its cap) the want still counts.
		want := wants
		if s.holdEnded() {
			want = nil
		}
		if w := s.huntValueBy(v.idx, want, s.killTime, s.shareLevel(), s.dropRates(), s.price.gap, now); w > 0 {
			if hunt == nil {
				hunt = make(map[int]float64)
			}
			hunt[v.idx] = w
		}
	}
	s.tableScale(hunt, now)
	return hunt
}

// holdEnded reports whether the spot the bot holds was taken for a want whose hold is over
// (demandHolds): a live hold is not, whatever called the pick.
func (s *Spots) holdEnded() bool { return s.visit.demand && !s.demandHolds() }

// heldLower keeps the lower spot the bot holds as its fallback: a demand spot whose hold ended is
// one now, so the want claims go back with it (Hooks.ReleaseWants) as they do with any spot it leaves.
func (s *Spots) heldLower() {
	v := &s.visit
	if s.holdEnded() {
		if s.hooks.ReleaseWants != nil {
			s.hooks.ReleaseWants()
		}
		v.demand = false
	}
	v.lower = true
}

// lowerBefore reports whether lower spot i ranks before j in claimLower's order: of a lower tier, else
// worth more (hunt), else higher monsters. A spot is no better than itself.
func (s *Spots) lowerBefore(i, j int, tier func(int) int, hunt map[int]float64) bool {
	if ti, tj := tier(i), tier(j); ti != tj {
		return ti < tj
	}
	if hi, hj := hunt[i], hunt[j]; hi != hj {
		return hi > hj
	}
	return s.spotAt(i).MaxLevel > s.spotAt(j).MaxLevel
}

// sortLower puts cands in claimLower's order (lowerBefore), the claim part within MaxTravel before
// the one beyond it, then the nearest, among the equal.
func (s *Spots) sortLower(cands []Cand, tier func(int) int, hunt map[int]float64) {
	beyond := func(c Cand) int {
		if c.Line > float64(s.p.Spots.MaxTravel) {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(cands, func(x, y Cand) int {
		switch {
		case s.lowerBefore(x.I, y.I, tier, hunt):
			return -1
		case s.lowerBefore(y.I, x.I, tier, hunt):
			return 1
		}
		return cmp.Or(cmp.Compare(beyond(x), beyond(y)), cmp.Compare(x.D, y.D))
	})
}

// claimStarter is pickSpot's fallback for a mystic its row gives no nuke at its
// level (PreNuke, #777), with no death penalty, holding no spot, with no spot of
// its level that fits, no trip and no fallback under its level window
// (claimLower): its melee is priced, fails every starter spot by its row's margin
// and the bot would stand in town until its first nuke. It claims a spot of its
// level by the level alone (StarterFits), the lowest monsters first as the
// earning mode's step 2 (LowestFirst), under its cap (ClaimTiers), with every
// one full past it as claimLower (SpotPolicy.Overflow), never one it avoids. The
// repeated-death breaker is the safety net (#773): its deaths there bar the spots
// its stats do not clear. A death penalty hands the bot to the earning mode
// (claimEarn) instead. It keeps the spot as any other until one fits by the
// model (the pick looks every spotRetry, overRisk) or it outlevels it. It
// reports whether the bot claimed one.
func (s *Spots) claimStarter(here walk.NavPoint, now time.Time) bool {
	return s.StarterMode() && s.takeStarter(s.candsNear(here, now, s.StarterFits))
}

// takeStarter claims the starter spot of cands (StarterFits passed) as
// claimStarter says and reports whether it claimed one.
func (s *Spots) takeStarter(cands []Cand) bool {
	r, v := s.registry(), &s.visit
	order := s.LowestFirst(cands)
	i, ok := r.ClaimTiers(order, 1)
	if !ok && s.p.Spots.Overflow {
		i, ok = r.ClaimOverN(order, 1)
	}
	if !ok {
		return false
	}
	if !s.routeKeeps(i, 1, "starter", false) {
		return true
	}
	s.endOnward()
	s.leaveSpot()
	v.idx, v.held, v.at, v.weight, v.tiered = i, true, candAt(cands, i), 1, false
	return true
}

// claimEarn is pickSpot's last fallback, the earning mode (#527): a bot with a
// death penalty, no spot of its level that fits, no trip and no fallback under
// its level window (claimLower) would stand forever, too weak for every spot and
// too poor for a Scroll: Recovery. It claims (1) the spot in reach that earns it
// the most adena an hour by a looser survival bound (EarnOrder rich, EarnRate),
// else (2) the one with the lowest monsters (EarnOrder low), whatever its pack.
// Both honour the spots it avoids and claim under their caps, so penalized bots
// do not stack on a newbie spot past its cap; with every one full it claims none
// and looks again after spotRetry. A bot holding an earning spot keeps it while
// its penalty lasts; the pick looks every spotRetry for a spot that fits, which
// ends the mode, as does the penalty lifted: the spot it holds is then an
// ordinary one. The first claim opens the mode's window of kills (earnWindow):
// with none in SpotPolicy.EarnGiveUp the mode gives up (earnGaveUp, #772). It
// reports whether the bot holds an earning spot.
func (s *Spots) claimEarn(here walk.NavPoint, now time.Time) bool {
	r, v := s.registry(), &s.visit
	if s.w.Self.DeathPenalty <= 0 {
		v.earning = false
		return false
	}
	if v.held && v.earning {
		return true
	}
	all := s.candsWhere(here, now, func(sp *datapack.Spot, now time.Time) bool { return !sp.Unfarmable() && !s.halfOff(sp, now) })
	rich, low := s.EarnOrder(all, now)
	i, ok := r.ClaimN(rich, 1)
	if !ok {
		i, ok = r.ClaimTiers(low, 1)
	}
	if !ok {
		return false
	}
	if !s.routeKeeps(i, 1, "earn", false) {
		return true
	}
	s.endOnward()
	s.leaveSpot()
	v.idx, v.held, v.earning, v.at = i, true, true, candAt(all, i)
	v.earn.open(now)
	return true
}

// farmBeside makes a bot holding no spot, with every spot of order (the
// candidates, best first) full, farm beside one of them with no claim
// (SpotPolicy.Beside), counting w (spotWeight): the one it farms beside while
// that one is still a candidate, else the one the bots beside fill least per
// monster. With none, or Beside off, it farms beside none.
func (s *Spots) farmBeside(cands []Cand, order []int, w int) {
	r, v := s.registry(), &s.visit
	if v.beside && slices.Contains(order, v.idx) {
		return
	}
	s.leaveSpot()
	if !s.p.Spots.Beside {
		return
	}
	if i, ok := r.FarmBesideN(order, w); ok && s.routeKeeps(i, w, "beside", true) {
		v.idx, v.beside, v.at, v.weight = i, true, candAt(cands, i), w
	}
}

// MoveOn gives the spot the bot farms up and avoids it for d: farming's move
// after an idle stretch (Persona.Spots.Idle) with nothing to fight. Nothing
// for a feature that is off.
func (s *Spots) MoveOn(now time.Time, d time.Duration) {
	if !s.active() {
		return
	}
	s.moveOn(now, d)
}

// moveOn gives the spot up and avoids it for d.
func (s *Spots) moveOn(now time.Time, d time.Duration) {
	v := &s.visit
	v.avoid.Prune(now)
	v.avoid.Set(v.idx, now.Add(d))
	s.leaveSpot()
}

// failedWalk gives the spot up after its walk ended unreachable, avoiding it for
// walkRetry. Every spotFailMax walks in a row that so end, the bot looks for no
// spot for spotRetry, the whole run's spots avoided past that, so each window
// tries the next spotFailMax candidates: at most spotFailMax route plans to spots
// per spotRetry (#497). A spot that fails again within the run (its avoid ran
// out during a long walk) is not added twice, so the run holds each spot once;
// the candidates are cycling, so it waits too.
func (s *Spots) failedWalk(now time.Time) {
	v := &s.visit
	if s.hooks.KarmaWalkFailed != nil {
		s.hooks.KarmaWalkFailed(v.idx)
	}
	repeat := slices.Contains(v.failed, v.idx)
	if !repeat {
		v.failed = append(v.failed, v.idx)
	}
	s.moveOn(now, walkRetry)
	if !repeat && len(v.failed)%spotFailMax != 0 {
		return
	}
	v.retryAt = now.Add(spotRetry)
	until := v.retryAt.Add(walkRetry)
	for _, i := range v.failed {
		v.avoid.Extend(i, until)
	}
}

// Died gives back the spot the bot holds or farms beside, if any, on its death,
// avoiding it, and the packs like it (learnPack), for SpotPolicy.DeathAvoid
// (diedAtSpot). Nothing for a feature that is off.
func (s *Spots) Died(now time.Time) {
	if !s.active() || s.registry() == nil {
		return
	}
	k := s.visit.killer
	s.visit.killer = killer{}
	if d := s.p.Spots.DeathAvoid; s.visit.farming() && d > 0 {
		s.learnPack(s.spotAt(s.visit.idx), now)
		s.learnRoute(k, now, d)
		s.moveOn(now, d)
		return
	}
	s.leaveSpot()
}

// Leave gives back the spot the bot holds or farms beside, if any, its whole
// weight (a leader's party): on a move, on death, when the party's join takes it
// from its spot and when the brain stops (the stop of rule "spot"). It ends the
// spot stay the outcome log records. Nothing for a feature that is off.
func (s *Spots) Leave() {
	if !s.active() {
		return
	}
	s.leaveSpot()
}

func (s *Spots) leaveSpot() {
	v := &s.visit
	if s.hooks.StayEnd != nil {
		s.hooks.StayEnd(s.now())
	}
	if r := s.registry(); r != nil {
		switch {
		case v.held:
			r.ReleaseN(v.idx, v.claimWeight())
		case v.beside:
			r.LeaveBesideN(v.idx, v.claimWeight())
		}
	}
	// The want claims go back with the spot (market's ReleaseWants), and the
	// flag that a lower spot is held for one goes whether or not market is on:
	// it is the spots' own (demandHolds starts from it).
	if s.hooks.ReleaseWants != nil {
		s.hooks.ReleaseWants()
	}
	if s.hooks.Left != nil {
		s.hooks.Left()
	}
	v.idx, v.held, v.beside, v.lower, v.demand, v.earning, v.at, v.arrived, v.weight = 0, false, false, false, false, false, Point{}, false, 0
	v.ordered = time.Time{}
}

// now is the clock's time, the zero time without one.
func (s *Spots) now() time.Time {
	if s.clock == nil {
		return time.Time{}
	}
	return s.clock.Now()
}

// logger is the logger of the spot lines.
func (s *Spots) logger() *slog.Logger {
	if s.log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return s.log
}
