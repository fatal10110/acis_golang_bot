package spots

import (
	"cmp"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// earnMargin is the earning mode's survival bound (#527): the bot lasts
// against a spot's likely pack at least as long as it takes to kill one of its
// monsters, every monster counted (packFight with margin 1), where PackFits
// asks its row's margin (1.5 to 3) of the aggressive ones only.
const earnMargin = 1.0

// adenaID is the adena's item template.
const adenaID int32 = 57

// sellValue is what a unit of item is worth sold: adena at face value, any
// other item half its reference price, what a merchant pays (server
// inventory/sell.go).
func sellValue(item int32, prices map[int32]int32) float64 {
	if item == adenaID {
		return 1
	}
	return float64(prices[item] / 2)
}

// dropShare is the share of its drops a monster of level mob gives a killer of
// level killer: a monster more than 5 levels under its killer cuts them by 18
// % a level, to 10 % at least (server item/drop.go LevelPenaltyMultiplier).
func dropShare(killer, mob int) float64 {
	gap := killer - mob - 5
	if gap <= 0 {
		return 1
	}
	return max(0.1, 1-0.18*float64(gap))
}

// EarnRate is the adena an hour the bot earns farming sp by its earning mode's
// survival bound (earnMargin): the worth of a kill (RatedKillValues at the
// server's drop rates, #1549, cut by dropShare at the share level) averaged over
// sp's monsters by their spawn totals, over its mean kill time (packFight over
// every monster, aggressive or not) and the time between kills, less what its
// deaths there cost (payPrice, #1572, at that bound's odds, where the pick's value
// takes the row's). Not ok when the bot cannot last a kill there, packFight cannot judge it
// (stats not in, an unpriced caster) or no travel map prices its drops. The
// spawn rate is left out: a bot under a death penalty kills slower than a spot
// respawns.
func (s *Spots) EarnRate(sp *datapack.Spot) (float64, bool) {
	if !s.active() {
		return 0, false
	}
	rate, _, ok := s.earnRate(sp, s.dropRates(), s.price.gap)
	return rate, ok
}

// EarnRateStock is EarnRate at the stock drop rates (botclient.DefaultDropRates),
// the unit of the hunt orders (Ledger.Orders, #1549), which the organizer weighs
// a demand party's earnings against: with no time between kills, as HuntValueStock.
func (s *Spots) EarnRateStock(sp *datapack.Spot) (float64, bool) {
	if !s.active() {
		return 0, false
	}
	rate, _, ok := s.earnRate(sp, botclient.DefaultDropRates(), 0)
	return rate, ok
}

// earnRate is EarnRate with the drop rates and the seconds between kills it counts; worth is the rate
// before the deaths, which the earning mode ranks the spots that pay nothing by.
func (s *Spots) earnRate(sp *datapack.Spot, rates botclient.DropRates, gap float64) (rate, worth float64, ok bool) {
	m := s.travel()
	if m == nil || len(sp.Monsters) == 0 {
		return 0, 0, false
	}
	kill, die, ok := s.killOdds(sp)
	if !ok {
		return 0, 0, false
	}
	level, kills := s.shareLevel(), m.RatedKillValues(rates)
	var n, v float64
	for _, mob := range sp.Monsters {
		c := float64(mob.Count)
		n += c
		v += c * kills[mob.NPCID] * dropShare(level, mob.Level)
	}
	if n == 0 {
		return 0, 0, false
	}
	worth = v / n * killsAnHour(kill, gap)
	// The bound's odds are of the bot alone (killOdds), so are the deaths.
	return worth * s.price.shareOn(sp, true, kill, die), worth, true
}

// KillTime is the bot's mean time in seconds to kill a monster of sp by the
// earning mode's survival bound (earnMargin): packFight over every monster,
// aggressive or not. Not ok when the bot cannot last a kill there or packFight
// cannot judge it.
func (s *Spots) KillTime(sp *datapack.Spot) (float64, bool) {
	if !s.active() {
		return 0, false
	}
	return s.killTime(sp)
}

func (s *Spots) killTime(sp *datapack.Spot) (float64, bool) {
	kill, _, ok := s.killOdds(sp)
	return kill, ok
}

// killOdds is killTime with the time the bot lasts against the same fight (die).
func (s *Spots) killOdds(sp *datapack.Spot) (kill, die float64, ok bool) {
	bd := s.built()
	all := *sp
	all.Mobs = sp.Monsters
	kill, die, ok = s.packFight(&all, &bd, earnMargin, Crew{})
	if !ok || kill <= 0 || die < earnMargin*kill {
		return 0, 0, false
	}
	return kill, die, true
}

// EarnFits reports whether sp may be an earning spot by its rate (claimEarn
// step 1): not above the bot's level window (SpotPolicy.Above) and no pack a
// death taught it to pass over.
func (s *Spots) EarnFits(sp *datapack.Spot, now time.Time) bool {
	if !s.active() {
		return false
	}
	return s.earnFits(sp, now)
}

func (s *Spots) earnFits(sp *datapack.Spot, now time.Time) bool {
	self := &s.w.Self
	level := int(self.Level)
	return sp.MaxLevel <= level+s.p.Spots.Above && !s.visit.pack.covers(sp, level, self.RunSpeed, now)
}

// EarnOrder sorts cands (spots in reach, none avoided) for the earning mode:
// rich are those EarnFits passes that are worth anything, the best paid first
// (EarnRate), then those whose deaths take all of it, by the worth before them
// (#1572); low are all of cands, the lowest monsters first (MaxLevel), within
// MaxTravel before beyond it, then the nearest. Neither holds a spot the
// repeated-death breaker bars (Hooks.DeathBars, #773) or the fleet's record bars
// (fleetBars): the looser bound of step 1 and step 2's "whatever its pack" are what walk a weak bot back to the packs
// that kill it.
func (s *Spots) EarnOrder(cands []Cand, now time.Time) (rich, low []int) {
	if !s.active() || s.registry() == nil {
		return nil, nil
	}
	// The fleet's bar holds whatever the bot's own breaker says: a bot with a
	// death penalty is one that has just died, and a spot the fleet died at is
	// the one it would be sent back to. The breaker's own bar only when broken.
	broke := s.deathsBroke(now)
	cands = slices.DeleteFunc(slices.Clone(cands), func(c Cand) bool {
		sp := s.spotAt(c.I)
		if broke {
			return s.deathBars(sp, now)
		}
		return s.fleetBars(sp, now, fleetPick)
	})
	// A spot whose deaths take all it earns (rate 0) stays in rich, after those that pay, by its worth
	// before them: the mode is for a bot that lasts little, and step 2 is the lowest monsters whatever
	// the pack.
	type paid struct {
		c           Cand
		rate, worth float64
	}
	var ranked []paid
	for _, c := range cands {
		sp := s.spotAt(c.I)
		if !s.earnFits(sp, now) {
			continue
		}
		if rate, worth, ok := s.earnRate(sp, s.dropRates(), s.price.gap); ok && worth > 0 {
			ranked = append(ranked, paid{c, rate, worth})
		}
	}
	if t := s.cfg.SpotTable; t != nil && len(ranked) > 0 {
		spots := make([]int, len(ranked))
		for k, e := range ranked {
			spots[k] = e.c.I
		}
		for k, f := range t.Factors(spots, s.w.Self.Level, s.p.Role, now) {
			ranked[k].rate *= f
			ranked[k].worth *= f
		}
	}
	slices.SortStableFunc(ranked, func(x, y paid) int {
		return cmp.Or(cmp.Compare(y.rate, x.rate), cmp.Compare(y.worth, x.worth), cmp.Compare(x.c.D, y.c.D))
	})
	for _, e := range ranked {
		rich = append(rich, e.c.I)
	}
	return rich, s.LowestFirst(cands)
}

// LowestFirst is the spots of cands, the lowest monsters first (MaxLevel),
// within MaxTravel before beyond it, then the nearest: the order the earning
// mode's step 2 (EarnOrder) and a pre-nuke mystic's starter spot claim in.
func (s *Spots) LowestFirst(cands []Cand) []int {
	if !s.active() || s.registry() == nil {
		return nil
	}
	p := &s.p.Spots
	beyond := func(c Cand) int {
		if c.Line > float64(p.MaxTravel) {
			return 1
		}
		return 0
	}
	sorted := slices.Clone(cands)
	slices.SortStableFunc(sorted, func(x, y Cand) int {
		return cmp.Or(cmp.Compare(s.spotAt(x.I).MaxLevel, s.spotAt(y.I).MaxLevel), cmp.Compare(beyond(x), beyond(y)), cmp.Compare(x.D, y.D))
	})
	out := make([]int, 0, len(sorted))
	for _, c := range sorted {
		out = append(out, c.I)
	}
	return out
}
