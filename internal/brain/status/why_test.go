package status

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The strings the panel and the organizer read, pinned byte for byte against
// the present brain's (botclient spots_nospot.go, earn_giveup.go and spots'
// nospot.go).
func TestReasonsAreTheBrainsOwn(t *testing.T) {
	for _, tt := range []struct{ got, want string }{
		{noSpotTown, "no spot: town spell"},
		{noSpotPrep, "no spot: preparing in town"},
		{noSpotMember, "no spot: follows its party leader"},
		{stuckEarning, "stuck: death penalty unaffordable"},
		{noSpotNone, "no spot: none of its level in walking reach, no trip its adena pays"},
		{noSpotUnfit, "no spot: none on the map fits it by the model, none of its level in walking reach"},
		{noSpotUnplaced, "no spot: not on the navigation"},
		{noSpotWater, "no spot: in water, no landing in reach"},
		{noSpotRoute, "no spot: none of its level in walking reach, no trip its adena pays, every walk to a farther one passes aggressive monsters above its level"},
		{errandPrep, "preparing"},
		{errandTravel, "travel"},
		{errandStore, "store"},
	} {
		if tt.got != tt.want {
			t.Errorf("%q, want %q", tt.got, tt.want)
		}
	}
}

// TestNoWayOut holds which reasons leave the bot no way out of where it
// stands: those stranded holds and off the navigation or in water, not a full
// spot or a gate that lifts by itself.
func TestNoWayOut(t *testing.T) {
	for why, want := range map[string]bool{
		"": false, noSpotNone: true, noSpotRoute: true, noSpotUnfit: true, noSpotUnplaced: true, noSpotWater: true,
		"no spot: every spot of its level in reach is full": false,
		noSpotTown: false, noSpotPrep: false, noSpotMember: false, stuckEarning: false,
	} {
		if got := noWayOut(why); got != want {
			t.Errorf("noWayOut(%q) = %t, want %t", why, got, want)
		}
	}
}

// TestNoSpotGates holds the gates ahead of the latest pick, in the present
// order, and that a held spot, a trip and no registry say nothing.
func TestNoSpotGates(t *testing.T) {
	registry := func(r *rig) { r.spotsOn() }
	member := func(r *rig) {
		r.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandJoin, Arg: "Lead"})
		r.w.Party = botclient.Party{LeaderID: leaderID, Members: map[int32]*botclient.PartyMate{leaderID: {PartyMember: botclient.PartyMember{Name: "Lead"}}}}
	}
	leader := func(r *rig) {
		r.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandLead, Arg: "Mate"})
		r.w.Party = botclient.Party{LeaderID: selfID, Members: map[int32]*botclient.PartyMate{mateID: {PartyMember: botclient.PartyMember{Name: "Mate"}}}}
	}
	yes := func() bool { return true }
	tests := []struct {
		name string
		set  func(r *rig)
		want string
	}{
		{"no registry", func(r *rig) { r.hooks().TownSpell = yes }, ""},
		{"nothing holds it", registry, ""},
		{"a party member", func(r *rig) { registry(r); member(r) }, noSpotMember},
		{"a party leader is no member", func(r *rig) { registry(r); leader(r) }, ""},
		{"a town spell", func(r *rig) { registry(r); r.hooks().TownSpell = yes }, noSpotTown},
		{"the preparation", func(r *rig) { registry(r); r.hooks().Preparing = yes }, noSpotPrep},
		{"a member in a town spell", func(r *rig) { registry(r); member(r); r.hooks().TownSpell = yes }, noSpotMember},
		{"a town spell before the preparation", func(r *rig) { registry(r); r.hooks().TownSpell, r.hooks().Preparing = yes, yes }, noSpotTown},
		{"a trip under way", func(r *rig) { registry(r); member(r); r.hooks().TripActive = yes }, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			tt.set(r)
			r.status().Start(t0)
			if st := r.board(); st.NoSpot != tt.want || st.NoWayOut {
				t.Errorf("no-spot %q (no way out %t), want %q", st.NoSpot, st.NoWayOut, tt.want)
			}
		})
	}
}

// TestErrand holds the town errand in the present order: the rule of the
// decision when it stays, then the visit of the features above, the store, the
// bot's own trip, the preparation.
func TestErrand(t *testing.T) {
	yes := func() bool { return true }
	visit := func(name string) func(r *rig) {
		return func(r *rig) { r.hooks().Errand = func() string { return name } }
	}
	tests := []struct {
		name  string
		rule  string
		stays bool
		set   func(r *rig)
		want  string
		carry bool
	}{
		{name: "none", want: ""},
		{name: "a rule that stays", rule: "gear", stays: true, want: "gear"},
		{name: "classchange", rule: "classchange", want: "classchange"},
		{name: "supply", rule: "supply", want: "supply"},
		{name: "a rule that walks the bot nowhere", rule: "farm", want: ""},
		{name: "the rule before a visit", rule: "shop", stays: true, set: visit("train"), want: "shop"},
		{name: "a visit", rule: "rest", set: visit("train"), want: "train"},
		{name: "a visit before the store", set: func(r *rig) { visit("dyes")(r); r.w.Self.StoreType = 1 }, want: "dyes"},
		{name: "the store open", set: func(r *rig) { r.w.Self.StoreType = 1 }, want: "store"},
		{name: "the store before a trip", set: func(r *rig) { r.w.Self.StoreType = 1; r.hooks().TripActive = yes }, want: "store"},
		{name: "a trip of its own", set: func(r *rig) { r.hooks().TripActive = yes }, want: "travel"},
		{name: "a carry trip is none", set: func(r *rig) { r.hooks().TripActive, r.hooks().CarryTrip = yes, yes }, want: ""},
		{name: "the preparation", set: func(r *rig) { r.hooks().Preparing = yes }, want: "preparing"},
		{name: "a trip before the preparation", set: func(r *rig) { r.hooks().TripActive, r.hooks().Preparing = yes, yes }, want: "travel"},
		{name: "a carry trip over the preparation", set: func(r *rig) { r.hooks().TripActive, r.hooks().CarryTrip, r.hooks().Preparing = yes, yes, yes }, want: "preparing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.deps.Stays = func(rule string) bool { return tt.stays && rule == tt.rule }
			if tt.set != nil {
				tt.set(r)
			}
			r.status().Start(t0)
			r.decide(tt.rule, at(2e9))
			if st := r.board(); st.Errand != tt.want {
				t.Errorf("errand %q, want %q", st.Errand, tt.want)
			}
		})
	}
}
