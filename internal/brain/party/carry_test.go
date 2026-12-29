package party

import (
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// carryMember is strandMember's level 5 bot, broke, in the party of a level 20 Leader
// reported far away, stranded before it joined when stranded (its latest pick found no
// spot of its level in walking reach and no trip its adena pays), in a process with
// claims. The party window comes after the pick, as the join does.
func carryMember(t *testing.T, stranded, slot bool) *srig {
	t.Helper()
	spot := spotAt("home", 300, 0, 3, 6)
	if stranded {
		// A spot of no level the bot has: the pick finds none in reach.
		spot = spotAt("home", 300, 0, 40, 50)
	}
	r := newSRig(t, 5, 0, mapOf(nil, strandGates(strandFare)...), openNav(t), spot)
	r.cfg.Persona.Spots.MaxTravel, r.cfg.Persona.Spots.Wander = 2000, 5000
	if stranded {
		r.sp.Rule(at(0))
		if !r.p.Stranded() {
			t.Fatal("the bot is not stranded where it stands: the pick left a spot or a reason that is none")
		}
	}
	if slot {
		r.p.SetSlot(joinSlot("Leader"))
	}
	r.join(at(time.Second), false)
	return r
}

// join is the party window of the Leader and the kernel's handler "partyEnd" after it.
func (r *srig) join(now time.Time, wasIn bool) {
	r.t.Helper()
	r.window(leadID, row(leadID, "Leader", 20), row(spMateID, "Mate", 5))
	r.report(leadID, Point{X: farTownX - 1000}, now)
	r.p.PartyEnd(wasIn, false, now)
}

// end is the party's end: its windows gone, and the handler "partyEnd" after it.
func (r *srig) end(now time.Time, member bool) {
	r.t.Helper()
	r.w.Apply(botclient.PartySmallWindowDeleteAll{}, now)
	r.p.PartyEnd(true, member, now)
}

func (r *srig) carriedBy(name string) bool { return r.cfg.PartyClaims.Carries([]string{name}) }

// TestCarried checks a bot that joined its party stranded is carried (#946): its leader
// leading it where it has no way back takes it out of no party (StrandTick), a bot
// party's or a player's, while one that joined with a spot of its level in reach leaves
// (#933). The carry is in the process's claims under its name for its bot leader, and
// ends with the party, PartyEndSettle after its windows are gone.
func TestCarried(t *testing.T) {
	for _, tt := range []struct {
		name     string
		stranded bool
		slot     bool
	}{
		{name: "stranded, a player's party", stranded: true},
		{name: "stranded, a bot party", stranded: true, slot: true},
		{name: "not stranded, a player's party"},
		{name: "not stranded, a bot party", slot: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := carryMember(t, tt.stranded, tt.slot)
			if r.p.Carried() != tt.stranded || r.carriedBy("Bot") != tt.stranded {
				t.Fatalf("carried %v, claims %v: want %v", r.p.Carried(), r.carriedBy("Bot"), tt.stranded)
			}
			now := at(2 * time.Second)
			r.p.StrandTick(now)
			if leaves := r.p.StrandLeft("Leader", now); leaves == tt.stranded {
				t.Fatalf("strandLeft %v: want leaving %v", leaves, !tt.stranded)
			}
			end := at(3 * time.Second)
			r.end(end, true)
			r.p.CarryTick(end.Add(botclient.PartyEndSettle - time.Millisecond))
			if r.p.Carried() != tt.stranded {
				t.Fatalf("carried %v within the settle: want %v", r.p.Carried(), tt.stranded)
			}
			r.p.CarryTick(end.Add(botclient.PartyEndSettle))
			if r.p.Carried() || r.carriedBy("Bot") {
				t.Fatal("carried after the party ended")
			}
		})
	}
}

// TestCarriedLeaderChange checks a leader change keeps the carry (#946): the server
// resets the party windows on it (PartySmallWindowDeleteAll, then PartySmallWindowAll),
// and the bot, by then following its leader's jump or holding a spot, is not stranded
// where it stands; a party back within PartyEndSettle is the same party. One back past
// it is a new party, which carries the bot only stranded.
func TestCarriedLeaderChange(t *testing.T) {
	for _, tt := range []struct {
		name    string
		slot    bool
		back    time.Duration
		carried bool
	}{
		{name: "a player's party, back at once", back: 0, carried: true},
		{name: "a bot party, back at once", slot: true, back: 0, carried: true},
		{name: "a player's party, back within the settle", back: botclient.PartyEndSettle - time.Millisecond, carried: true},
		{name: "a player's party, back past the settle", back: botclient.PartyEndSettle},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := carryMember(t, true, tt.slot)
			// Not stranded where it stands any more: it follows its leader (a trip is
			// under way), and holds through the windows' reset.
			r.tr.Begin(0, botclient.Destination{})
			end := at(3 * time.Second)
			r.end(end, true)
			if tt.back > 0 {
				r.p.CarryTick(end.Add(tt.back))
			}
			r.join(end.Add(tt.back), false)
			if r.p.Carried() != tt.carried || r.carriedBy("Bot") != tt.carried {
				t.Fatalf("carried %v, claims %v: want %v", r.p.Carried(), r.carriedBy("Bot"), tt.carried)
			}
		})
	}
}

// TestCarriedLeaderIsNeverCarried checks a stranded bot that leads the party it joined
// leads it out: it is not carried.
func TestCarriedLeaderIsNeverCarried(t *testing.T) {
	r := carryMember(t, true, false)
	r.end(at(3*time.Second), true)
	r.p.CarryTick(at(10 * time.Second))
	r.window(selfID, row(spMateID, "Mate", 5))
	r.p.PartyEnd(false, false, at(11*time.Second))
	if r.p.Carried() || r.carriedBy("Bot") {
		t.Fatal("a leader carried")
	}
}

// TestStranded checks the stranding where the bot stands (#946): a bot holding a spot, on
// a trip, or given up on by the earning mode is not stranded, and neither is one whose pick
// has not run.
func TestStranded(t *testing.T) {
	r := carryMember(t, true, false)
	r.end(at(3*time.Second), true)
	if !r.p.Stranded() {
		t.Fatal("not stranded in no party with no spot of its level")
	}
	r.tr.Begin(0, botclient.Destination{})
	if r.p.Stranded() {
		t.Fatal("stranded on a trip")
	}
	if fresh := newSRig(t, 5, 0, mapOf(nil, strandGates(strandFare)...), openNav(t), spotAt("home", 300, 0, 3, 6)); fresh.p.Stranded() {
		t.Fatal("stranded before any pick")
	}
}

// TestStrandedHolds checks the states the stranding leaves alone: the bot holds a spot, or
// the earning mode gave up on it and holds it in town (Spots.Stuck). The pick clears its
// reason at its start (claim.go), so a spot a pick claims leaves none behind; a go order
// claims through Spots.GoTo, which sets the held spot and leaves the old reason, so the
// check of Held in stranded() is the one that answers "not stranded" for a bot sent to a spot.
// Stuck and Beside are defensive: no state of the exported surface leaves a reason with them.
func TestStrandedHolds(t *testing.T) {
	t.Run("a spot held", func(t *testing.T) {
		r := carryMember(t, false, false)
		r.sp.Rule(at(0))
		if !r.sp.Farm().Held {
			t.Fatal("the bot holds no spot of its level in reach")
		}
		r.end(at(3*time.Second), true)
		if r.p.Stranded() {
			t.Fatal("stranded holding a spot")
		}
	})
	t.Run("sent to a spot by a go order, the old reason standing", func(t *testing.T) {
		r := carryMember(t, true, false)
		r.end(at(3*time.Second), true)
		if _, err := r.sp.GoTo("home", at(4*time.Second)); err != nil {
			t.Fatal(err)
		}
		if !r.sp.Farm().Held || !r.sp.Stranding() {
			t.Fatalf("farm %+v, stranding %v: want a held spot and the pick's reason standing", r.sp.Farm(), r.sp.Stranding())
		}
		if r.p.Stranded() {
			t.Fatal("stranded holding the spot a go order sent it to")
		}
	})
	t.Run("given up on by the earning mode", func(t *testing.T) {
		r := carryMember(t, true, false)
		r.w.Self.DeathPenalty = 2
		start := at(time.Hour)
		r.sp.Rule(start)
		if f := r.sp.Farm(); !f.Held || !f.Earning {
			t.Fatalf("farm %+v, want an earning spot: the window of kills opened", f)
		}
		r.sp.Rule(start.Add(r.cfg.Persona.Spots.EarnGiveUp))
		if !r.sp.Stuck() {
			t.Fatal("the earning mode did not give up")
		}
		r.end(start.Add(r.cfg.Persona.Spots.EarnGiveUp), true)
		if r.p.Stranded() {
			t.Fatal("stranded where the earning mode gave up on it")
		}
	})
}

// TestPartyEndWakes checks the settle after a party ended wakes the brain: the head back
// and the end of a carry wait PartyEndSettle, and the alarm is spent once it is past.
func TestPartyEndWakes(t *testing.T) {
	r := carryMember(t, true, false)
	end := at(3 * time.Second)
	r.end(end, true)
	due, armed := r.p.StrandDue()
	if !armed || !due.Equal(end.Add(botclient.PartyEndSettle)) {
		t.Fatalf("wake at %v armed %v, want %v", due, armed, end.Add(botclient.PartyEndSettle))
	}
	r.p.StrandSpend(end.Add(botclient.PartyEndSettle - time.Millisecond))
	if _, armed := r.p.StrandDue(); !armed {
		t.Fatal("spent before its time")
	}
	r.p.StrandSpend(end.Add(botclient.PartyEndSettle))
	if _, armed := r.p.StrandDue(); armed {
		t.Fatal("armed after its time")
	}
}

// headBackBase is a level 20 bot at the origin of the split navigation, carrying adena:
// a gatekeeper at x 2000 takes it to x 9000 for 1000, across the wall, where the spot of
// its level is (x 8700); a spot of its level it fails lies in reach.
func headBackBase(t *testing.T, adena int32) *srig {
	t.Helper()
	gs := []gate{{npc: gkNear, at: Point{X: 2000}, dests: []gdest{{index: 2, at: Point{X: 9000}, price: 1000}}}}
	r := newSRig(t, 20, adena, mapOf(nil, gs...), splitNav(t), spotAt("low", 1000, 0, 1, 5), spotAt("far", 8700, 0, 18, 21))
	r.cfg.Persona.Spots.MaxTravel, r.cfg.Persona.Spots.Wander = 2000, 3000
	return r
}

// headBackRig is headBackBase whose party just ended with it a member.
func headBackRig(t *testing.T, adena int32) (*srig, time.Time) {
	t.Helper()
	r := headBackBase(t, adena)
	r.window(leadID, row(leadID, "Leader", 25))
	end := at(time.Second)
	r.end(end, true)
	return r, end
}

// TestHeadBackTick checks a member whose party ended far from a spot of its level plans
// its way back at once, while it carries the fare (#933): the gatekeeper takes it toward
// the spot for 1000.
func TestHeadBackTick(t *testing.T) {
	for _, tt := range []struct {
		name  string
		adena int32
		edit  func(r *srig)
		// hold, when set, holds the bot back at its first tick; release clears it for
		// the second.
		hold, release func(r *srig)
		trip          bool
		first         time.Duration
	}{
		{name: "fare carried", adena: 1000, trip: true},
		{name: "fare short", adena: 999},
		{name: "a spot of its level near", adena: 1000, edit: func(r *srig) { r.cfg.Persona.Spots.Wander = 40000 }},
		{name: "within the settle", adena: 1000, trip: true, first: botclient.PartyEndSettle - time.Millisecond},
		{
			name: "join hold, then cleared", adena: 1000, trip: true,
			hold: func(r *srig) { r.p.SetSlot(joinSlot("Leader")) }, release: func(r *srig) { r.p.Unparty() },
		},
		{
			name: "dead, then up", adena: 1000, trip: true,
			hold: func(r *srig) { r.w.Self.Dead = true }, release: func(r *srig) { r.w.Self.Dead = false },
		},
		{
			name: "in combat, then out", adena: 1000, trip: true,
			hold: func(r *srig) { r.w.Self.InCombat = true }, release: func(r *srig) { r.w.Self.InCombat = false },
		},
		{
			name: "within the trip gap, then past it", adena: 1000, trip: true,
			hold: func(r *srig) {
				r.cfg.Persona.Travel.Gap = time.Minute
				r.tr.End(at(time.Second), 0)
			},
			release: func(r *srig) { r.tr.End(at(time.Second-time.Minute), 0) },
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, end := headBackRig(t, tt.adena)
			if tt.edit != nil {
				tt.edit(r)
			}
			first := end.Add(botclient.PartyEndSettle)
			if tt.first > 0 {
				first = end.Add(tt.first)
			}
			if tt.hold != nil {
				tt.hold(r)
			}
			r.p.HeadBackTick(first)
			if tt.hold != nil || tt.first > 0 {
				if r.tr.Active() {
					t.Fatal("planned a trip while held")
				}
				if tt.release != nil {
					tt.release(r)
				}
				first = first.Add(time.Second)
				if tt.first > 0 {
					first = end.Add(botclient.PartyEndSettle)
				}
				r.p.HeadBackTick(first)
			}
			if got := r.tr.Active(); got != tt.trip {
				t.Fatalf("trip planned %v, want %v", got, tt.trip)
			}
			// One plan per party end: a trip ended is not planned again.
			if tt.trip {
				r.tr.End(first, 0)
				r.p.HeadBackTick(first.Add(time.Hour))
				if r.tr.Active() {
					t.Fatal("a second plan for one party end")
				}
			}
		})
	}
}

// TestHeadBackTickLeader checks a bot that led its party plans no way back: the party's end
// arms the head back for a member only (PartyEnd).
func TestHeadBackTickLeader(t *testing.T) {
	r := headBackBase(t, 1000)
	r.window(selfID, row(spMateID, "Mate", 5))
	end := at(time.Second)
	r.end(end, false)
	r.p.HeadBackTick(end.Add(time.Minute))
	if r.tr.Active() {
		t.Fatal("planned a trip for a party it led")
	}
}

// TestHeadBackLeaderChange checks the party windows' reset on a leader change
// (PartySmallWindowDeleteAll, then PartySmallWindowAll) sends no member home (#933): the
// window back within the settle disarms the head back, so a party the bot then ends as
// its leader plans none either.
func TestHeadBackLeaderChange(t *testing.T) {
	r, end := headBackRig(t, 1000)
	r.window(leadID, row(leadID, "Leader", 25))
	r.p.PartyEnd(false, false, end.Add(100*time.Millisecond))
	// No tick between: a tick in the party disarms the head back by itself.
	r.end(end.Add(2*time.Minute), false)
	r.p.HeadBackTick(end.Add(3 * time.Minute))
	if r.tr.Active() {
		t.Fatal("a leader change sent the member home on a later party's end")
	}
}

// strongPack is a pack of level lvl that fails a bot of the stats of weakProfile.
func strongPack(sp datapack.Spot, lvl int) datapack.Spot {
	mob := datapack.Mob{NPCID: 90001, Level: lvl, Count: 6, Combat: datapack.Combat{
		HP: 150, PAtk: 4000, PDef: 20, MDef: 50, AtkSpd: 250, Crit: 4, STR: 40, CON: 43, DEX: 30, INT: 21, WIT: 20, MEN: 20,
	}}
	sp.Mobs, sp.Monsters = []datapack.Mob{mob}, []datapack.Mob{mob}
	sp.Aggressive, sp.AggroRange, sp.Area = 6, 600, 4_000_000
	return sp
}

// weakProfile is the stats of a bot the pack of strongPack fails.
func weakProfile() charmodel.Profile {
	return charmodel.Profile{MaxHP: 1000, PAtk: 300, PAtkSpd: 300, Accuracy: 100, Evasion: 30, PDef: 200}
}

// idleRig is a level 40 bot at the origin with 5000 adena and the stats the model judges a
// fight by, on the split navigation (#1425), whose party of a level 50 leader just ended:
// the spot "own" of its level in walking reach holds a pack that fails the model, and the
// gatekeeper's destination at x 9000, 1000 adena, lies by spots past the wall under its
// level window: "best" 15 levels under it, "nearer" 7 and "deep" 30.
func idleRig(t *testing.T, edit func(r *srig)) (*srig, time.Time) {
	t.Helper()
	own := strongPack(spotAt("own", 700, 0, 38, 42), 40)
	hooks := spots.Hooks{Profile: weakProfile}
	r := newSRigWith(t, hooks, 40, 5000, mapOf(nil, tripGates()[0]), splitNav(t), own,
		spotAt("nearer", 8800, 0, 30, 33), spotAt("best", 8600, 0, 22, 25), spotAt("deep", 9200, 0, 8, 10))
	r.cfg.Persona.Spots.Margin = 5
	if edit != nil {
		edit(r)
	}
	r.window(leadID, row(leadID, "Leader", 50))
	end := at(time.Second)
	r.end(end, true)
	return r, end
}

// TestHeadBackLowerTrip checks the member whose party ended (#933) among spots of its level
// that fail the model (#1425): where nothing near fits it, it takes the lower trip at once,
// and says why when it plans none: the fare, or no spot on the map that fits it by the model.
func TestHeadBackLowerTrip(t *testing.T) {
	short := func(r *srig) {
		r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000060, TemplateID: adenaTpl, Count: 999}}}, t0)
	}
	near := spotAt("near", 1000, 0, 3, 6)
	tests := []struct {
		name string
		edit func(r *srig)
		trip bool
		log  string
	}{
		{name: "the fare carried", trip: true, log: "heading back"},
		{name: "the fare short", edit: short, log: "no way back its adena pays"},
		{name: "no spot fits it by the model", edit: func(r *srig) { r.cfg.Spots = botclient.NewSpotRegistry(r.cfg.Spots.Spots()[:1], 1) }, log: "none on the map fits it by the model"},
		{name: "a lower spot in reach: no trip, and not the fare named", edit: func(r *srig) {
			r.cfg.Spots = botclient.NewSpotRegistry(append(r.cfg.Spots.Spots(), near), 1)
			short(r)
		}, log: "a lower spot that fits is in reach"},
		{name: "a spot of its level that fits near", edit: func(r *srig) { r.cfg.Persona.Spots.Margin = -1 }},
		// #1678: behind the wall of splitNav from every gatekeeper and spot.
		{name: "cut off, and not the fare named", edit: func(r *srig) {
			r.cfg.Spots = botclient.NewSpotRegistry(r.cfg.Spots.Spots()[:1], 1)
			r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: 12000}}, t0)
		}, log: "cut off, no gatekeeper or spot reachable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, end := idleRig(t, tt.edit)
			r.p.HeadBackTick(end.Add(botclient.PartyEndSettle))
			if got := r.tr.Active(); got != tt.trip {
				t.Fatalf("trip %v, want %v (log %q)", got, tt.trip, r.logs.String())
			}
			if tt.log == "" && r.logs.Len() != 0 || !strings.Contains(r.logs.String(), tt.log) {
				t.Fatalf("log %q, want %q", r.logs.String(), tt.log)
			}
		})
	}
}

// TestHeadBackStarterTrip checks the member whose party ended plans the starter trip of a
// pre-nuke mystic when only it can (#915): a level 1 orc mystic fits no spot by its melee,
// its starter spot past Wander, and the gatekeeper takes it toward the spot for its fare.
func TestHeadBackStarterTrip(t *testing.T) {
	for _, tt := range []struct {
		name  string
		adena int32
		trip  bool
	}{
		{name: "the fare carried", adena: 1000, trip: true},
		{name: "the fare short", adena: 50},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gs := []gate{{npc: gkNear, at: Point{X: 500}, dests: []gdest{{index: 0, at: Point{X: 7000}, price: 100}}}}
			r := newSRigWith(t, spots.Hooks{Profile: weakProfile}, 1, tt.adena, mapOf(nil, gs...), splitNav(t), strongPack(spotAt("wolves", 7500, 0, 1, 3), 2))
			r.w.Self.ClassID = 49
			r.cfg.Persona.Role = botclient.RoleDamage
			r.cfg.Persona.Spots.Margin = 5
			r.cfg.Persona.Spots.MaxTravel, r.cfg.Persona.Spots.Wander, r.cfg.Persona.Spots.FarWalk = 2000, 3000, 0
			r.w.Apply(botclient.EtcStatusUpdate{}, t0)
			r.window(leadID, row(leadID, "Leader", 25))
			end := at(time.Second)
			r.end(end, true)
			r.p.HeadBackTick(end.Add(botclient.PartyEndSettle))
			if got := r.tr.Active(); got != tt.trip || tt.trip && r.tr.Dest().At().X != 7000 {
				t.Fatalf("trip %v to %v, want %v to X 7000 (log %q)", got, r.tr.Dest().At(), tt.trip, r.logs.String())
			}
		})
	}
}
