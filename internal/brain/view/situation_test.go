package view

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

func TestMayFlee(t *testing.T) {
	tests := []struct {
		name    string
		outrun  bool
		npcRun  int32
		hitAt   time.Duration // when the creature hit the bot, from t0
		dead    bool
		noHit   bool
		want    bool
		unknown bool // an attacker the world does not show
	}{
		{name: "FleeOutrun off", npcRun: 200, want: true},
		{name: "a slower attacker", outrun: true, npcRun: 90, want: true},
		{name: "an equal speed attacker", outrun: true, npcRun: 100, want: false},
		{name: "a faster attacker", outrun: true, npcRun: 150, want: false},
		{name: "a faster one that stopped attacking", outrun: true, npcRun: 150, hitAt: -time.Minute, want: true},
		{name: "a dead one", outrun: true, npcRun: 150, dead: true, want: true},
		{name: "nobody attacks", outrun: true, noHit: true, want: true},
		{name: "an attacker out of sight", outrun: true, unknown: true, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.Apply(botclient.NPCInfo{ObjectID: 20, NPCID: 20001, RunSpeed: tt.npcRun, Dead: tt.dead}, t0)
			id := int32(20)
			if tt.unknown {
				id = 21
			}
			if !tt.noHit {
				w.HitBy(id, 5, t0.Add(tt.hitAt))
			}
			p := botclient.DefaultPersona()
			p.FleeOutrun = tt.outrun
			if got := MayFlee(w, &p, t0); got != tt.want {
				t.Errorf("MayFlee = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSafeToEscape(t *testing.T) {
	w := newWorld(t)
	if !SafeToEscape(w, t0) {
		t.Error("not safe with nothing attacking")
	}
	w.HitBy(20, 5, t0)
	if SafeToEscape(w, t0) {
		t.Error("safe while an attacker hit just now")
	}
	if !SafeToEscape(w, t0.Add(botclient.AttackerWindow+time.Second)) {
		t.Error("not safe once the hit left the attacker window")
	}
}

func TestImmobile(t *testing.T) {
	tests := []struct {
		name  string
		buffs botclient.Buffs
		want  bool
	}{
		{"none", nil, false},
		{"another buff", botclient.Buffs{1: {}}, false},
		{"running with no end", botclient.Buffs{botclient.SkillUltimateDefense: {}}, true},
		{"running until later", botclient.Buffs{botclient.SkillUltimateDefense: t0.Add(time.Second)}, true},
		{"ended", botclient.Buffs{botclient.SkillUltimateDefense: t0}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.Buffs = tt.buffs
			if got := Immobile(w, t0); got != tt.want {
				t.Errorf("Immobile = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNearestNPC(t *testing.T) {
	w := newWorld(t)
	w.Apply(botclient.NPCInfo{ObjectID: 20, NPCID: 30001, Pos: botclient.Point{X: 500}}, t0)
	w.Apply(botclient.NPCInfo{ObjectID: 21, NPCID: 30001, Pos: botclient.Point{X: 100}}, t0)
	w.Apply(botclient.NPCInfo{ObjectID: 22, NPCID: 30001, Pos: botclient.Point{X: 10}, Dead: true}, t0)
	w.Apply(botclient.NPCInfo{ObjectID: 23, NPCID: 30002, Pos: botclient.Point{X: 1}}, t0)
	w.Apply(botclient.CharInfo{ObjectID: 24, Name: "p", Pos: botclient.Point{X: 2}}, t0)
	tests := []struct {
		name string
		npc  int32
		at   botclient.Point
		want int32
	}{
		{"nearest live one of the template", 30001, botclient.Point{}, 21},
		{"nearest to another point", 30001, botclient.Point{X: 450}, 20},
		{"another template", 30002, botclient.Point{}, 23},
		{"none in sight", 30003, botclient.Point{}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NearestNPC(w, tt.npc, tt.at, t0); got != tt.want {
				t.Errorf("NearestNPC = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestInTradeRange checks the bound is tradeRange less its margin, 3D.
func TestInTradeRange(t *testing.T) {
	const reach = tradeRange - tradeRangeMargin
	tests := []struct {
		name string
		at   botclient.Point
		want bool
	}{
		{"on the bot", botclient.Point{}, true},
		{"at the reach", botclient.Point{X: reach}, true},
		{"past the reach", botclient.Point{X: reach + 1}, false},
		{"height counts", botclient.Point{X: reach, Z: 1}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.Apply(botclient.CharInfo{ObjectID: 30, Name: "p", Pos: tt.at}, t0)
			if got := InTradeRange(w, 30, t0); got != tt.want {
				t.Errorf("InTradeRange = %v, want %v", got, tt.want)
			}
		})
	}
	if InTradeRange(newWorld(t), 31, t0) {
		t.Error("InTradeRange of a player out of sight")
	}
}

func TestPersonaReads(t *testing.T) {
	p := botclient.DefaultPersona()
	p.PvP.Duels, p.Project.Share, p.Gear.SaveFrom, p.Spots.RecipeValueMax = true, 25, 50, 1000
	p.Supply.TripMinutes, p.Supply.Margin = 10, 20
	p.Shop.Restock = []botclient.Restock{{Item: 1060, Min: 2, Max: 9, For: botclient.MysticClasses}, {Item: 1061, Min: 1, Max: 4}}
	p.SevenSigns.Members = []string{"bot"}
	w := newWorld(t)
	w.Self.ClassID = 10 // a human mystic
	p.Features = botclient.FeatureSet(1) << botclient.FeatureDuels

	if !TakesDuels(&p) {
		t.Error("TakesDuels with the feature and the policy")
	}
	p.Features = botclient.FeatureSet(1) << botclient.FeatureCrafting
	if TakesDuels(&p) {
		t.Error("TakesDuels without the feature")
	}
	p.PvP.Duels = false
	if TakesDuels(&p) {
		t.Error("TakesDuels with the policy off")
	}
	for _, tt := range []struct {
		name      string
		got, want int64
	}{
		{"ProjectShare of 1000", ProjectShare(&p, 1000), 250},
		{"ProjectShare of a debt", ProjectShare(&p, -5), 0},
		{"RecipeWorth under the cap", RecipeWorth(&p, craftplan.Target{Value: 400}), 400},
		{"RecipeWorth over the cap", RecipeWorth(&p, craftplan.Target{Value: 4000}), 1000},
		{"TripCount", int64(TripCount(&p, 1.5)), 18}, // 1.5 * 10 * 120 / 100
	} {
		if tt.got != tt.want {
			t.Errorf("%s = %d, want %d", tt.name, tt.got, tt.want)
		}
	}
	for _, tt := range []struct {
		name              string
		price, left, from int64
		want              bool
	}{
		{"half the price", 1000, 500, 50, true},
		{"just under", 1000, 499, 50, false},
		{"saving off", 1000, 5000, 0, false},
		{"nothing left", 1000, 0, 50, false},
	} {
		p.Gear.SaveFrom = int32(tt.from)
		if got := Reaches(&p, tt.price, tt.left); got != tt.want {
			t.Errorf("Reaches %s = %v, want %v", tt.name, got, tt.want)
		}
	}
	if r, ok := RestockOf(w, &p, 1060); !ok || r.Max != 9 {
		t.Errorf("RestockOf(mystic row) = %+v %v, want the row", r, ok)
	}
	w.Self.ClassID = 0 // a fighter
	if _, ok := RestockOf(w, &p, 1060); ok {
		t.Error("RestockOf a mystic row for a fighter")
	}
	if r, ok := RestockOf(w, &p, 1061); !ok || r.Max != 4 {
		t.Errorf("RestockOf(any class row) = %+v %v", r, ok)
	}
	if !SignsMode(w, &p) {
		t.Error("SignsMode for a named member")
	}
	w.Self.Name = "other"
	if SignsMode(w, &p) {
		t.Error("SignsMode for an unnamed character")
	}
}
