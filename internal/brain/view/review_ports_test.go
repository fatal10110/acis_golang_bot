package view

import (
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestUnarmedBow checks a bow is unarmed only when no arrows of its grade are
// carried and the shop errand's policy never buys them.
func TestUnarmedBow(t *testing.T) {
	m := travelMap()
	for _, tt := range []struct {
		name     string
		id       int32
		carried  int32
		min, max int32
		m        *botclient.TravelMap
		want     bool
	}{
		{"no arrows, the shop buys none (max 0)", bowItem, 0, 100, 0, m, true},
		{"no arrows, the shop buys none (min 0)", bowItem, 0, 0, 500, m, true},
		{"no arrows, the shop buys some", bowItem, 0, 100, 500, m, false},
		{"arrows carried", bowItem, 5, 0, 0, m, false},
		{"not a bow", shadowItem, 0, 0, 0, m, false},
		{"no travel map", bowItem, 0, 0, 0, nil, false},
	} {
		w := newWorld(t)
		if tt.carried > 0 {
			carry(w, 20, arrowItem, tt.carried, false)
		}
		p := &botclient.Persona{}
		p.Shop.ArrowsMin, p.Shop.ArrowsMax = tt.min, tt.max
		if got := UnarmedBow(w, p, tt.m, tt.id); got != tt.want {
			t.Errorf("%s: UnarmedBow = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestArrowBuys checks the restock rule: under ArrowsMin carried and room up
// to ArrowsMax, never for template 0.
func TestArrowBuys(t *testing.T) {
	for _, tt := range []struct {
		name     string
		id       int32
		carried  int32
		min, max int32
		want     bool
	}{
		{"none carried", arrowItem, 0, 100, 500, true},
		{"at the minimum", arrowItem, 100, 100, 500, false},
		{"under the minimum, the maximum no higher", arrowItem, 50, 100, 50, false},
		{"id 0", 0, 0, 100, 500, false},
	} {
		w := newWorld(t)
		if tt.carried > 0 {
			carry(w, 20, arrowItem, tt.carried, false)
		}
		p := &botclient.Persona{}
		p.Shop.ArrowsMin, p.Shop.ArrowsMax = tt.min, tt.max
		if got := arrowBuys(w, p, tt.id); got != tt.want {
			t.Errorf("%s: arrowBuys = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestCraftStock checks the crafting stock keeps the unequipped items a recipe
// uses or makes and leaves the bot's own supplies out.
func TestCraftStock(t *testing.T) {
	const (
		ore    = int32(1870)
		shot   = int32(1463)
		potion = int32(1060)
		extra  = int32(1061) // a persona potion outside the datapack's healing list
	)
	dp := &datapack.Datapack{
		Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{},
		EtcItems: map[int32]datapack.EtcItem{shot: {ID: shot, Kind: datapack.EtcSoulshot}},
		Recipes: map[int32]datapack.Recipe{recipeID: {
			ID: recipeID, ScrollID: 1900, Product: datapack.Ingredient{ItemID: 1901},
			Materials: []datapack.Ingredient{
				{ItemID: ore, Count: 2},
				{ItemID: shot, Count: 1},
				{ItemID: adenaID, Count: 1},
				{ItemID: scrollOfEscape, Count: 1},
				{ItemID: potion, Count: 1},
				{ItemID: extra, Count: 1},
			},
		}},
	}
	m := botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	p := &botclient.Persona{Potions: []int32{potion}, Shots: []int32{extra}}
	w := newWorld(t)
	carry(w, 10, ore, 3, false)
	carry(w, 11, ore, 4, false)
	carry(w, 12, ore, 9, true)
	carry(w, 13, 1901, 1, false)
	carry(w, 14, 9999, 5, false)
	carry(w, 15, shot, 100, false)
	carry(w, 16, adenaID, 1000, false)
	carry(w, 17, scrollOfEscape, 2, false)
	carry(w, 18, potion, 20, false)
	carry(w, 19, extra, 7, false)

	got := CraftStock(w, p, m)
	want := map[int32]int64{ore: 7, 1901: 1}
	if len(got) != len(want) {
		t.Fatalf("CraftStock = %v, want %v", got, want)
	}
	for id, n := range want {
		if got[id] != n {
			t.Errorf("CraftStock[%d] = %d, want %d", id, got[id], n)
		}
	}
	if got := CraftStock(w, p, nil); len(got) != 0 {
		t.Errorf("CraftStock without a travel map = %v, want none", got)
	}
}

// TestLeaderStands checks a sitting member of its bot party sees its leader
// standing, and each condition that rules it out.
func TestLeaderStands(t *testing.T) {
	join := botclient.Command{Kind: botclient.CommandJoin, Arg: "alpha"}
	lead := botclient.Command{Kind: botclient.CommandLead, Arg: "alpha"}
	sit := func(w *botclient.World, self, leader bool) *botclient.World {
		w.Self.Sitting = self
		w.Objects = map[int32]*botclient.Object{2: {Kind: botclient.KindPlayer, Sitting: leader}}
		return w
	}
	rest := &botclient.Persona{RestWithParty: true, Role: botclient.RoleDamage}
	for _, tt := range []struct {
		name string
		w    *botclient.World
		p    *botclient.Persona
		slot botclient.Command
		want bool
	}{
		{"sitting, the leader stands", sit(partyWorld(t, 2, mateA), true, false), rest, join, true},
		{"standing itself", sit(partyWorld(t, 2, mateA), false, false), rest, join, false},
		{"the leader sits too", sit(partyWorld(t, 2, mateA), true, true), rest, join, false},
		{"the leader out of sight", func() *botclient.World {
			w := sit(partyWorld(t, 2, mateA), true, false)
			w.Objects = nil
			return w
		}(), rest, join, false},
		{"the leader dead", func() *botclient.World {
			w := sit(partyWorld(t, 2, mateA), true, false)
			w.Objects[2].Dead = true
			return w
		}(), rest, join, false},
		{"leading the party", sit(partyWorld(t, selfID, mateA), true, false), rest, lead, false},
		{"no party slot", sit(partyWorld(t, 2, mateA), true, false), rest, botclient.Command{}, false},
		{"not resting with the party", sit(partyWorld(t, 2, mateA), true, false), &botclient.Persona{Role: botclient.RoleDamage}, join, false},
		{"a support role", sit(partyWorld(t, 2, mateA), true, false), &botclient.Persona{RestWithParty: true}, join, false},
		{"a persona that fights players", sit(partyWorld(t, 2, mateA), true, false), &botclient.Persona{
			RestWithParty: true, Role: botclient.RoleDamage, PvP: botclient.PvPPolicy{Hunt: true, Arenas: true, Siege: true},
		}, join, true},
		{"rest levels of its own", sit(partyWorld(t, 2, mateA), true, false), &botclient.Persona{RestWithParty: true, Role: botclient.RoleDamage, SitMP: 30}, join, false},
		{"a pvp persona with a level of its own", sit(partyWorld(t, 2, mateA), true, false), &botclient.Persona{
			RestWithParty: true, Role: botclient.RoleDamage, StandMP: 80, PvP: botclient.PvPPolicy{Hunt: true},
		}, join, false},
		{"no party", sit(newWorld(t), true, false), rest, join, false},
	} {
		if got := LeaderStands(tt.w, tt.p, tt.slot); got != tt.want {
			t.Errorf("%s: LeaderStands = %v, want %v", tt.name, got, tt.want)
		}
	}
}
