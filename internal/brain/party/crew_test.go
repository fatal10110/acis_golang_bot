package party

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The class templates and skills of a leader's bot members (classes/*.xml,
// skills/1000-1099.xml, 1200-1299.xml): a human mystic (10) learns 1011 Heal level 4 at
// 14 (power 83, 4 + 13 MP, hit time 5 s, reuse 10 s), a human fighter (0) learns
// nothing, an Orc Shaman (50) 1229 Chant of Life level 1 at 20.
const (
	skillHeal      = 1011
	skillChantLife = 1229
)

var (
	humanMysticTmpl = datapack.Class{
		ID: 10, Parent: -1, STR: 22, CON: 27, DEX: 21, INT: 41, WIT: 20, MEN: 39, PAtk: 3, PDef: 54, MAtk: 6, MDef: 41, RunSpeed: 120,
		Skills: []datapack.SkillGrant{{ID: skillHeal, Level: 3, MinLevel: 7}, {ID: skillHeal, Level: 4, MinLevel: 14}},
	}
	humanFighterTmpl = datapack.Class{
		ID: 0, Parent: -1, STR: 40, CON: 43, DEX: 30, INT: 21, WIT: 11, MEN: 25, PAtk: 4, PDef: 72, MAtk: 2, MDef: 47, RunSpeed: 115,
		// classes/humanFighter.xml's hpTable to level 5.
		HPTable: []float64{80, 91.83, 103.79, 115.88, 128.1},
	}
	orcShamanTmpl = datapack.Class{
		ID: 50, Parent: 49, Race: 3, STR: 27, CON: 31, DEX: 24, INT: 31, WIT: 15, MEN: 42, PAtk: 4, PDef: 54, MAtk: 6, MDef: 41, RunSpeed: 121,
		Skills: []datapack.SkillGrant{{ID: skillChantLife, Level: 1, MinLevel: 20}},
	}
	healLevel4 = datapack.Skill{Type: "HEAL", Power: 83, MPInitialConsume: 4, MPConsume: 13, HitTime: 5 * time.Second, ReuseDelay: 10 * time.Second}
	chantLife1 = datapack.Skill{
		Type: "HOT", MPInitialConsume: 12, MPConsume: 47, HitTime: 7 * time.Second, ReuseDelay: 20 * time.Second,
		Effects: []datapack.Effect{{Name: "HealOverTime", Count: 15, Value: 12}},
	}
)

// leaderRig is a level 30 bot leading the party of rows under a lead order naming Abel,
// Beth and Cole, with the class templates above in its travel map.
func leaderRig(t *testing.T, rows ...botclient.PartyMember) *srig {
	t.Helper()
	classes := map[int32]datapack.Class{0: humanFighterTmpl, 10: humanMysticTmpl, 50: orcShamanTmpl}
	skills := map[datapack.SkillRef]datapack.Skill{{ID: skillHeal, Level: 4}: healLevel4, {ID: skillChantLife, Level: 1}: chantLife1}
	r := newSRig(t, 30, 0, mapWith(nil, classes, skills, strandGates(strandFare)...), nil, spotAt("near", 700, 0, 18, 40))
	r.p.SetSlot(leadSlot("Abel Beth Cole"))
	r.window(selfID, rows...)
	return r
}

// classed is a member row of class c at level lvl with mp.
func classed(id int32, lvl, c, mp int32) botclient.PartyMember {
	m := row(id, names[id], lvl)
	m.ClassID, m.MP, m.MaxMP = c, mp, 400
	return m
}

// TestCrew checks the bot members present in the party the bot leads (#1007, docs/parties/model.md):
// the members its lead slot names, alive, in sight or last reported within FarAway; a
// healer is a healer with its MP and its heals, a Damage member an attacker, a player
// or a member whose class the travel map has no template for nothing.
func TestCrew(t *testing.T) {
	near := func(id int32) func(r *srig) {
		return func(r *srig) { r.report(id, Point{X: 500}, t0) }
	}
	dead := func(m botclient.PartyMember) botclient.PartyMember { m.HP = 0; return m }
	tests := []struct {
		name               string
		rows               []botclient.PartyMember
		set                func(r *srig)
		attackers, healers int
		mp                 float64
	}{
		{name: "alone"},
		{name: "a healer at full MP", rows: []botclient.PartyMember{classed(abelID, 14, 10, 300)}, set: near(abelID), healers: 1, mp: 300},
		{name: "a healer with no MP left", rows: []botclient.PartyMember{classed(abelID, 14, 10, 0)}, set: near(abelID), healers: 1, mp: 0},
		{name: "a dead healer", rows: []botclient.PartyMember{dead(classed(abelID, 14, 10, 300))}, set: near(abelID)},
		{
			name: "a healer away on a trip", rows: []botclient.PartyMember{classed(abelID, 14, 10, 300)},
			set: func(r *srig) { r.report(abelID, Point{X: 20000}, t0) },
		},
		{name: "a healer not reported yet", rows: []botclient.PartyMember{classed(abelID, 14, 10, 300)}},
		{
			name: "a healer in sight", rows: []botclient.PartyMember{classed(abelID, 14, 10, 300)},
			set:     func(r *srig) { r.w.Objects[abelID] = &botclient.Object{} },
			healers: 1, mp: 300,
		},
		{
			name: "a dead healer in sight", rows: []botclient.PartyMember{classed(abelID, 14, 10, 300)},
			set: func(r *srig) { r.w.Objects[abelID] = &botclient.Object{Dead: true} },
		},
		{name: "a player healer", rows: []botclient.PartyMember{classed(talbotID, 14, 10, 300)}, set: near(talbotID)},
		{name: "a fighter", rows: []botclient.PartyMember{classed(bethID, 5, 0, 0)}, set: near(bethID), attackers: 1},
		{name: "an Orc Shaman's Chant of Life", rows: []botclient.PartyMember{classed(abelID, 20, 50, 400)}, set: near(abelID), healers: 1, mp: 400},
		{name: "a class with no template", rows: []botclient.PartyMember{classed(abelID, 14, 11, 300)}, set: near(abelID)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := leaderRig(t, tt.rows...)
			if tt.set != nil {
				tt.set(r)
			}
			c := r.p.Crew(at(time.Second))
			if len(c.Attackers) != tt.attackers || len(c.Healers) != tt.healers {
				t.Fatalf("crew of %d attackers and %d healers, want %d and %d", len(c.Attackers), len(c.Healers), tt.attackers, tt.healers)
			}
			for _, h := range c.Healers {
				if len(h.Heals) == 0 || h.MP != tt.mp {
					t.Errorf("healer with %d heals and MP %v, want heals and MP %v", len(h.Heals), h.MP, tt.mp)
				}
			}
		})
	}
	t.Run("a bot that leads no bot party", func(t *testing.T) {
		r := leaderRig(t, classed(abelID, 14, 10, 300))
		r.report(abelID, Point{X: 500}, t0)
		r.p.ClearSlot()
		if c := r.p.Crew(at(time.Second)); len(c.Attackers)+len(c.Healers) != 0 {
			t.Fatalf("crew %+v with no lead slot, want none", c)
		}
	})
	t.Run("the model is kept", func(t *testing.T) {
		r := leaderRig(t, classed(abelID, 14, 10, 300))
		r.report(abelID, Point{X: 500}, t0)
		r.p.Crew(at(time.Second))
		r.p.Crew(at(2 * time.Second))
		if n := len(r.p.side.members); n != 1 {
			t.Fatalf("%d models kept for one class and level, want 1", n)
		}
	})
}

// TestMemberDie checks the lowest-lived member's die time (#1013): the shortest lived of
// the bot members of level lo the lead slot names against a spot's pack, by its model
// alone; not ok with none of level lo whose class template the map has, for a player, and
// for a bot that leads none.
func TestMemberDie(t *testing.T) {
	brute := datapack.Combat{HP: 1500, PAtk: 60, PDef: 90, AtkSpd: 247.42, Crit: 4, STR: 40, CON: 43, DEX: 30}
	toad := datapack.Combat{HP: 80, PAtk: 10.92, PDef: 48, AtkSpd: 247.42, Crit: 8, STR: 40, CON: 43, DEX: 30}
	pack := func(c datapack.Combat) *datapack.Spot {
		s := spotAt("pack", 1000, 0, 7, 7)
		s.Mobs = []datapack.Mob{{NPCID: 20121, Level: 7, Count: 5, Combat: c}}
		s.Monsters = s.Mobs
		return &s
	}
	fighter := classed(abelID, 5, 0, 0)
	r := leaderRig(t, fighter)
	weak, strong := pack(toad), pack(brute)
	dw, ok := r.p.MemberDie(weak, 5)
	if !ok {
		t.Fatal("no die time of a level 5 fighter against toads")
	}
	ds, ok := r.p.MemberDie(strong, 5)
	if !ok || ds >= dw {
		t.Fatalf("die time %v against brutes, %v against toads: want it shorter against the brutes", ds, dw)
	}
	if _, ok := r.p.MemberDie(weak, 6); ok {
		t.Error("a die time for level 6, where no member stands")
	}
	if _, ok := r.p.MemberDie(nil, 5); ok {
		t.Error("a die time against no spot")
	}
	for name, m := range map[string]botclient.PartyMember{
		"a player": classed(talbotID, 5, 0, 0), "a class with no template": classed(abelID, 5, 11, 0),
	} {
		if _, ok := leaderRig(t, m).p.MemberDie(weak, 5); ok {
			t.Errorf("%s: a die time, want none", name)
		}
	}
	// The lowest lived of two members of level 5 is the one a die time reports.
	mystic := classed(bethID, 5, 10, 300)
	two := leaderRig(t, fighter, mystic)
	d2, ok := two.p.MemberDie(strong, 5)
	if !ok || d2 > ds {
		t.Fatalf("two members' die time %v, the fighter's alone %v: want the shorter", d2, ds)
	}
}

// The hunt fixture's templates: Full Plate Armor, its recipe, the recipe's scroll, the ore it
// takes and the far toads' template.
const (
	huntPlate       int32 = 356
	huntPlateRcp    int32 = 9141
	huntPlateScroll int32 = 2231
	huntOre         int32 = 1864
	huntToad        int32 = 20002
	createItem      int32 = 172
)

// giantToad are the combat stats of a giant toad (npcs 20000-20999.xml).
var giantToad = datapack.Combat{HP: 80, PAtk: 10.92, PDef: 48, AtkSpd: 247.42, Crit: 8, STR: 40, CON: 43, DEX: 30}

// toadSpot is a spot of five level 5 giant toads of the template npc at x.
func toadSpot(name string, x, npc int32) datapack.Spot {
	s := spotAt(name, x, 0, 5, 5)
	s.AggroLevel, s.Aggressive, s.AggroRange, s.ClanRange, s.RunSpeed, s.Area = 5, 5, 1000, 300, 99, 3.15e6
	s.Mobs = []datapack.Mob{{NPCID: npc, Level: 5, Count: 5, Combat: giantToad}}
	s.Monsters = s.Mobs
	return s
}

// workshopRig is a level 6 squire at the origin playing the workshop with Create Item 1 and
// the recipe of Full Plate Armor in its book, whose scroll the far toads drop in a DROP
// category; with leads, it leads the party of Beth, a level 6 human fighter beside it.
func workshopRig(t *testing.T, leads bool) *srig {
	t.Helper()
	recipes := map[int32]datapack.Recipe{huntPlateRcp: {
		ID: huntPlateRcp, ScrollID: huntPlateScroll, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: huntOre, Count: 2}}, Product: datapack.Ingredient{ItemID: huntPlate, Count: 1},
	}}
	tm := mapData(nil, map[int32]datapack.Class{0: humanFighterTmpl}, nil, func(dp *datapack.Datapack) {
		dp.Recipes = recipes
		dp.Prices = map[int32]int32{huntPlate: 1_000_000, huntOre: 300}
		dp.NPCs[huntToad] = datapack.NPC{Drops: []datapack.DropCategory{{
			Kind: datapack.DropKindDrop, Chance: 70, Drops: []datapack.Drop{{ItemID: huntPlateScroll, Min: 1, Max: 3, Chance: 2}},
		}}}
	}, strandGates(strandFare)...)
	hooks := spots.Hooks{
		Profile: func() charmodel.Profile {
			// The squire's stats with HP for a toad pack to leave it lasting 8 kills and more: a spot
			// where it lasts 2 pays nothing for its deaths (spots' payShare, #1572), and these specs
			// are of the hunt's worth.
			return charmodel.Profile{MaxHP: 1000, PAtk: 6, PDef: 79, Evasion: 38, Accuracy: 38, PAtkSpd: 416}
		},
		WorkshopGear: func() map[int32]int64 { return map[int32]int64{huntPlate: 1} },
	}
	r := newSRigWith(t, hooks, 6, 0, tm, nil, toadSpot("near", 1000, 20000), toadSpot("far", 3000, huntToad))
	r.cfg.Persona.Workshop = botclient.WorkshopPolicy{HuntMin: time.Hour, HuntMax: time.Hour, TownMin: time.Hour, TownMax: time.Hour, Reach: 8000}
	r.w.Recipes = botclient.RecipeBook{DwarvenKnown: true, CommonKnown: true}
	r.w.Skills[createItem] = botclient.KnownSkill{ID: createItem, Level: 1}
	if leads {
		r.p.SetSlot(leadSlot("Abel Beth Cole"))
		r.window(selfID, classed(bethID, 6, 0, 0))
		r.report(bethID, Point{X: 100}, t0)
	}
	return r
}

// TestWorkshopPartyHuntValue checks a workshop leader's hunt value (#1008): its hunt targets'
// worth a kill over the party's kill time, with its fighter member killing faster than the
// workshop alone, so the far toads that drop its recipe scroll are worth more an hour than to
// a solo workshop, whose value stays the spots' HuntValues.
func TestWorkshopPartyHuntValue(t *testing.T) {
	cands := []spots.Cand{{I: 0}, {I: 1}}
	now := at(time.Second)

	solo := workshopRig(t, false)
	if got, want := solo.p.ClaimHunt(cands, now)[1], solo.sp.HuntValues(cands, now)[1]; got != want || got <= 0 {
		t.Fatalf("solo workshop value %v, want HuntValues' %v", got, want)
	}

	r := workshopRig(t, true)
	s := r.sp.Spot(1)
	alone, ok := r.sp.KillTime(s)
	if !ok {
		t.Fatal("no kill time alone at the far toads")
	}
	bd, c := r.p.side.build(), r.p.Crew(now)
	party, ok := r.p.side.crewKill(s, &bd, c)
	if !ok || party >= alone {
		t.Fatalf("party kill time %v (%v), want under %v alone", party, ok, alone)
	}
	want := r.sp.HuntWants(now)
	each := 0.70 * 0.02 * 2.0
	// The worth over the kills an hour with the time between kills, less what the leader's deaths there
	// cost it (spots' KillsAnHour and PayShare, #1572).
	if got, exp := r.p.ClaimHunt(cands, now)[1], each*want[huntPlateScroll]*r.sp.KillsAnHour(party)*r.sp.PayShare(s, now); got <= 0 || math.Abs(got-exp) > 1e-6*exp {
		t.Fatalf("party hunt value %v, want %v", got, exp)
	}
	// A bot of another preset leading a bot party values by its own kill time.
	r.cfg.Persona.Workshop.TownMax = 0
	if got, want := r.p.ClaimHunt(cands, now)[1], r.sp.HuntValues(cands, now)[1]; got != want {
		t.Fatalf("a leader of another preset values %v, want HuntValues' %v", got, want)
	}
}

// TestLogNoCarryTrip checks the level of each no-carry-trip line (#1045): INFO for a new
// reason, DEBUG for the same one within NoSpotLogEvery, INFO again once NoSpotLogEvery
// passed or the reason changed.
func TestLogNoCarryTrip(t *testing.T) {
	r := leaderRig(t, classed(abelID, 20, 0, 0))
	steps := []struct {
		at     time.Duration
		unpaid bool
		level  string
		why    string
	}{
		{at: 0, level: "INFO", why: botclient.NoTripNone},
		{at: time.Minute, level: "DEBUG", why: botclient.NoTripNone},
		{at: spots.NoSpotLogEvery - time.Second, level: "DEBUG", why: botclient.NoTripNone},
		{at: spots.NoSpotLogEvery, level: "INFO", why: botclient.NoTripNone},
		{at: spots.NoSpotLogEvery + time.Minute, unpaid: true, level: "INFO", why: botclient.NoTripUnpaid},
		{at: spots.NoSpotLogEvery + 2*time.Minute, unpaid: true, level: "DEBUG", why: botclient.NoTripUnpaid},
		{at: spots.NoSpotLogEvery + 3*time.Minute, level: "INFO", why: botclient.NoTripNone},
	}
	for i, s := range steps {
		now := at(s.at)
		r.tr.Unpaid(time.Time{})
		if s.unpaid {
			r.tr.Unpaid(now.Add(time.Minute))
		}
		r.logs.Reset()
		r.p.LogNoCarryTrip(now)
		if want := "level=" + s.level + " msg=\"" + s.why + "\""; !strings.Contains(r.logs.String(), want) {
			t.Fatalf("step %d (at %v): logged %q, want %q", i, s.at, r.logs.String(), want)
		}
	}
}

// knight30 is a level 30 human fighter in gear its level wears, as its UserInfo might carry it.
func knight30() charmodel.Profile {
	return charmodel.Profile{MaxHP: 2000, PAtk: 120, PAtkSpd: 416, Accuracy: 70, Evasion: 70, PDef: 300}
}

// TestPartyExpRates checks the exp an hour each spot pays the party the bot leads (#1007):
// each monster's kill exp cut by the falloff at the party's top level, a player member
// counted, over the party's kill time; a spot that pays nothing or whose fight cannot be
// judged has no rate.
func TestPartyExpRates(t *testing.T) {
	toads := func(name string, x, level int32, exp float64) datapack.Spot {
		s := spotAt(name, x, 0, int(level), int(level))
		s.Mobs = []datapack.Mob{{NPCID: 20121, Level: int(level), Count: 5, Exp: exp, Combat: datapack.Combat{HP: 80, PAtk: 10.92, PDef: 48, AtkSpd: 247.42, Crit: 8, STR: 40, CON: 43, DEX: 30}}}
		s.Monsters = s.Mobs
		return s
	}
	blind := toads("blind", 4000, 10, 100)
	blind.Mobs, blind.Monsters = []datapack.Mob{{NPCID: 20122, Level: 10, Count: 5, Exp: 100}}, []datapack.Mob{{NPCID: 20122, Level: 10, Count: 5, Exp: 100}}
	sps := []datapack.Spot{toads("twice", 1000, 10, 200), toads("low", 2000, 10, 100), toads("broke", 3000, 10, 0), blind}
	hooks := spots.Hooks{Profile: func() charmodel.Profile { return knight30() }}
	newRate := func(rows ...botclient.PartyMember) *srig {
		r := newSRigWith(t, hooks, 30, 0, mapOf(nil, strandGates(strandFare)...), nil, sps...)
		r.p.SetSlot(leadSlot("Abel Beth Cole"))
		r.window(selfID, rows...)
		return r
	}
	cands := []spots.Cand{{I: 0}, {I: 1}, {I: 2}, {I: 3}}
	f := botclient.DefaultKillFalloff()
	solo := newRate(row(abelID, "Abel", 20)).p.PartyExpRates(cands, t0)
	if len(solo) != 2 || solo[0] <= 0 || solo[1] <= 0 {
		t.Fatalf("rates %v, want the two spots that pay and can be judged", solo)
	}
	if got := solo[0] / solo[1]; got < 1.999 || got > 2.001 {
		t.Fatalf("the spot of twice the exp pays %.4f of the other's, want 2", got)
	}
	// A player member of a higher level raises the party's top: the falloff cuts both.
	high := newRate(row(abelID, "Abel", 20), row(talbotID, "Talbot", 40)).p.PartyExpRates(cands, t0)
	if got, want := high[1]/solo[1], f.Share(40, 10)/f.Share(30, 10); got < want*0.999 || got > want*1.001 {
		t.Fatalf("with a level 40 player the low spot pays %.4f of what it did, want %.4f", got, want)
	}
	if r := newRate(row(abelID, "Abel", 20)); r.p.PartyExpRates(nil, t0) != nil {
		t.Fatal("rates for no candidates")
	}
}
