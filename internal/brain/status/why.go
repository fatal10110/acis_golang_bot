package status

import (
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The reasons a bot holds no spot that are the status's, and the stuck text:
// the strings the panel and the organizer read, byte for byte the present
// brain's (botclient spots_nospot.go, earn_giveup.go). The reasons of the
// latest pick are spots'.
const (
	noSpotTown   = "no spot: town spell"
	noSpotPrep   = "no spot: preparing in town"
	noSpotMember = "no spot: follows its party leader"

	// stuckEarning is Status.Stuck while the earning mode gave up.
	stuckEarning = "stuck: death penalty unaffordable"
)

// The reasons of spots' pick (spots' nospot.go, botclient spots_nospot.go)
// that leave the bot no way out of where it stands (noWayOut).
const (
	noSpotNone     = "no spot: none of its level in walking reach, no trip its adena pays"
	noSpotUnfit    = "no spot: none on the map fits it by the model, none of its level in walking reach"
	noSpotUnplaced = "no spot: not on the navigation"
	noSpotWater    = "no spot: in water, no landing in reach"
	noSpotRoute    = "no spot: none of its level in walking reach, no trip its adena pays, every walk to a farther one passes aggressive monsters above its level"
	noSpotCutOff   = "no spot: cut off, no gatekeeper or spot reachable from where it stands"
)

// The values of Status.Errand that are not the rule of a decision.
const (
	errandPrep   = "preparing"
	errandTravel = "travel"
	errandStore  = "store"
)

// why is why the bot holds no spot now, for Status.NoSpot (#905): "" while it
// farms one or travels to one (a trip under way), else the gate that holds it
// (a party member, a town spell, the town preparation) or its latest pick's
// reason; "" while the earning mode gave up, which Status.Stuck reports, and
// for a brain with no spot registry (spotWhy).
func (s *Status) why(farming, tripActive bool) string {
	if s.cfg.Spots == nil || farming || tripActive || s.spots.Stuck() {
		return ""
	}
	switch {
	case view.InBotParty(s.w, view.Slot(s.cfg)) && !view.Leading(s.w):
		return noSpotMember
	case call(s.hooks.TownSpell):
		return noSpotTown
	case call(s.hooks.Preparing):
		return noSpotPrep
	}
	return s.spots.Why()
}

// noWayOut reports whether why, the bot's NoSpot, leaves it no way out of
// where it stands to a spot (Status.NoWayOut, #1045): every reason stranded
// holds, off the navigation, in water with no landing and on cut off ground. A full spot, a
// town spell, the preparation or following a leader is none such: the bot
// moves on by itself.
func noWayOut(why string) bool {
	switch why {
	case noSpotNone, noSpotRoute, noSpotUnfit, noSpotUnplaced, noSpotWater, noSpotCutOff:
		return true
	}
	return false
}

// errand is the town errand that holds the bot off a spot (Status.Errand,
// #1045), "" for none: the rule of its latest decision when it walks the bot
// to a town NPC away from a party farming out of town (a rule that stays,
// "classchange" and "supply"), else the errand of a visit the features above
// hold (Hooks.Errand), a private store opening or open, a gatekeeper trip of
// its own (a leader's carry trip is none), else the town preparation.
func (s *Status) errand(tripActive, carryTrip bool) string {
	if s.rule != "" && (s.rule == "classchange" || s.rule == "supply" || s.stays != nil && s.stays(s.rule)) {
		return s.rule
	}
	if s.hooks.Errand != nil {
		if e := s.hooks.Errand(); e != "" {
			return e
		}
	}
	switch {
	case s.w.Self.StoreType != 0:
		return errandStore
	case tripActive && !carryTrip:
		return errandTravel
	case call(s.hooks.Preparing):
		return errandPrep
	}
	return ""
}
