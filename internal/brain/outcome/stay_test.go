package outcome

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// arrivalRig is newRig with no stay and a spots value over a registry of two
// spots, the first of which the bot farms (a spots value that picked nothing
// farms the registry's index 0): Arrive opens the stay there.
func arrivalRig(t *testing.T) (*rig, *spots.Spots) {
	t.Helper()
	r := newRig(t)
	r.o.stay = stay{}
	r.o.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{
		{Maker: "first", Center: datapack.Point{X: 100, Y: 200}, MaximumNPCs: 3},
		{Maker: "second", Center: datapack.Point{X: 900, Y: 200}, MaximumNPCs: 3},
	}, 1)
	sp := spots.New(spots.Deps{World: r.w, Persona: r.o.p, Cfg: r.o.cfg})
	r.o.spots = sp
	return r, sp
}

func party(r *rig) {
	r.w.Apply(botclient.PartySmallWindowAll{LeaderID: selfID, Loot: 1, Members: []botclient.PartyMember{
		{ObjectID: player, Name: "Mate", Level: 20, HP: 100, MaxHP: 100},
	}}, t0)
}

// TestArriveOpensPausesAndResumes opens the stay at the spot farmed, keeps it
// across a pause and the next arrival at the same spot, and ends it, handing
// over one record, when the bot arrives at another spot.
func TestArriveOpensPausesAndResumes(t *testing.T) {
	r, _ := arrivalRig(t)
	o, st := r.o, &r.o.stay
	r.w.Self.ClassID, r.w.Self.Level = 18, 20
	o.Arrive(t0)
	if !st.open || !st.running() || st.idx != 0 || st.rec.Spot != "first" || st.rec.X != 100 || st.rec.Class != 18 || st.rec.Level != 20 || st.rec.Party != 1 {
		t.Fatalf("after Arrive the stay is %+v (running %v), want open at the first spot, class 18, level 20, alone", st.rec, st.running())
	}
	o.Pause(at(time.Minute))
	o.Arrive(at(3 * time.Minute))
	if !st.open || !st.running() || st.rec.Minutes != 1 || !st.since.Equal(at(3*time.Minute)) {
		t.Fatalf("resuming the same spot: minutes %v, since %v, want the record of 1 minute kept and running from minute 3", st.rec.Minutes, st.since)
	}
	if len(r.records()) != 0 {
		t.Fatal("resuming the same spot handed a record over")
	}
	// The spot farmed is the first again, so a stay open at another one ends.
	st.idx = 1
	o.Arrive(at(5 * time.Minute))
	got := r.records()
	if len(got) != 1 || got[0].Minutes != 3 {
		t.Fatalf("records %+v, want the one of the second spot's stay, 3 minutes", got)
	}
	if !st.open || st.idx != 0 || st.rec.Minutes != 0 || !st.since.Equal(at(5*time.Minute)) {
		t.Errorf("the new stay is %+v at index %d, want a fresh one at the first spot from minute 5", st.rec, st.idx)
	}
}

// TestArriveInAParty opens a stay as a party's: the record names the party's
// size and nothing feeds the spot table.
func TestArriveInAParty(t *testing.T) {
	r, _ := arrivalRig(t)
	r.o.cfg.SpotTable = botclient.NewSpotTable(botclient.DefaultDeathHours)
	party(r)
	r.o.Arrive(t0)
	st := &r.o.stay
	if st.rec.Party != 2 || !st.grouped {
		t.Fatalf("party %d grouped %v, want 2 and grouped", st.rec.Party, st.grouped)
	}
	r.o.Pause(at(20 * time.Minute))
	if h, d := r.o.cfg.SpotTable.Cell(0, r.w.Self.Level, r.o.p.Role, at(20*time.Minute)); h != 0 || d != 0 {
		t.Errorf("a grouped stay fed the table %v hours, %v deaths", h, d)
	}
}

// TestArriveReadsTheModel opens a stay on a margin above 0: the record holds
// the model's seconds and the crew was read at the arrival; with no margin it
// holds none and the crew is not read.
func TestArriveReadsTheModel(t *testing.T) {
	mob := datapack.Mob{Level: 10, Count: 5, Combat: datapack.Combat{HP: 200, PAtk: 20, PDef: 60, AtkSpd: 300, STR: 40, DEX: 30}}
	tests := []struct {
		name   string
		margin float64
		want   bool
	}{
		{"a margin", 2, true},
		{"no margin", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := arrivalRig(t)
			r.o.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{
				Maker: "wolves", Center: datapack.Point{X: 100, Y: 200}, MinLevel: 10, MaxLevel: 12, AggroLevel: 12, Aggressive: 10,
				AggroRange: 1000, ClanRange: 300, RunSpeed: 118.8, Area: 1.08e7, Mobs: []datapack.Mob{mob},
			}}, 1)
			sp := spots.New(spots.Deps{World: r.w, Persona: r.o.p, Cfg: r.o.cfg, Hooks: spots.Hooks{
				Profile: func() charmodel.Profile {
					return charmodel.Profile{MaxHP: 500, PAtk: 30, PDef: 100, PAtkSpd: 400, Accuracy: 50, Evasion: 40, RunSpeed: 120}
				},
			}})
			r.o.spots = sp
			var crewAt []time.Time
			sp.Hooks().Crew = func(now time.Time) spots.Crew {
				crewAt = append(crewAt, now)
				return spots.Crew{}
			}
			r.o.build = func() facts.Build {
				var b facts.Build
				b.Kit.SpotMargin = tt.margin
				return b
			}
			r.o.Arrive(t0)
			rec := r.o.stay.rec
			if got := rec.ModelKill != nil && rec.ModelDie != nil; got != tt.want {
				t.Fatalf("model kill %v die %v, want set %v", rec.ModelKill, rec.ModelDie, tt.want)
			}
			if tt.want && (*rec.ModelKill <= 0 || *rec.ModelDie <= 0) {
				t.Errorf("model kill %v s, die %v s, want both above 0", *rec.ModelKill, *rec.ModelDie)
			}
			wantReads := 0
			if tt.want {
				wantReads = 1
			}
			if len(crewAt) != wantReads || wantReads == 1 && !crewAt[0].Equal(t0) {
				t.Errorf("the crew was read at %v, want %d read at the arrival", crewAt, wantReads)
			}
		})
	}
}

// TestSharedKills marks a kill shared by the other attackers' hits and casts,
// before and after the bot's first hit, and by nothing a monster did.
func TestSharedKills(t *testing.T) {
	const mob3 = int32(0x7000003)
	r := newRig(t)
	r.w.Apply(botclient.CharInfo{ObjectID: player, Name: "other"}, t0)
	r.w.Apply(botclient.NPCInfo{ObjectID: mob3, NPCID: 20001, Attackable: true}, t0)
	st := &r.o.stay

	// A monster's hit on another monster shares nothing; the bot then hits mob1.
	r.feed(time.Second, hitOn(mob2, mob1))
	r.feed(2*time.Second, hitOn(selfID, mob1))
	// A repeated hit keeps the first time.
	r.feed(5*time.Second, hitOn(selfID, mob1))
	if h := st.hits[mob1]; !h.first.Equal(at(2*time.Second)) || h.shared {
		t.Errorf("mob1 followed as %+v, want first hit at 2 s, not shared", h)
	}
	// Another player's hit after the bot's marks the kill shared.
	r.feed(6*time.Second, hitOn(player, mob1))
	if !st.hits[mob1].shared {
		t.Error("another's hit after the bot's did not share the kill")
	}
	// A hit on a player, and a hit by the bot on one, follow nothing.
	r.feed(7*time.Second, hitOn(selfID, player))
	r.feed(7*time.Second, hitOn(player, selfID))
	if _, ok := st.hits[player]; ok || len(st.others) != 0 {
		t.Errorf("hits %v others %v, want a non-monster target followed by no one", st.hits, st.others)
	}
	// Another player's cast on mob2 before the bot's: shared; the bot's own
	// cast counts from the cast's end.
	r.feed(8*time.Second, botclient.MagicSkillUse{CasterID: player, TargetID: mob2, SkillID: 1})
	r.feed(9*time.Second, botclient.MagicSkillUse{CasterID: selfID, TargetID: mob2, SkillID: 1, HitTime: 3 * time.Second})
	if h := st.hits[mob2]; !h.first.Equal(at(12*time.Second)) || !h.shared {
		t.Errorf("mob2 followed as %+v, want first at 12 s (the cast's end), shared", h)
	}
	// A cast on itself shares nothing.
	r.feed(10*time.Second, botclient.MagicSkillUse{CasterID: player, TargetID: player, SkillID: 1})
	if len(st.others) != 0 {
		t.Errorf("a cast on itself noted %v", st.others)
	}
	// A followed monster that leaves the world is forgotten, so is one only
	// another hit.
	r.feed(11*time.Second, hitOn(player, mob3))
	if _, ok := st.others[mob3]; !ok {
		t.Fatal("another's hit on mob3 was not noted")
	}
	r.feed(12*time.Second, botclient.DeleteObject{ObjectID: mob3})
	r.feed(13*time.Second, botclient.DeleteObject{ObjectID: mob1})
	if len(st.others) != 0 || len(st.hits) != 1 {
		t.Errorf("after the deletes hits %v others %v, want mob2 alone followed", st.hits, st.others)
	}
	r.feed(20*time.Second, botclient.Die{ObjectID: mob2})
	if st.rec.Kills != 1 || st.rec.Shared != 1 || st.soloSum != 0 || st.killSum != 8 {
		t.Errorf("kills %d shared %d killSum %v soloSum %v, want 1, 1, 8 and 0", st.rec.Kills, st.rec.Shared, st.killSum, st.soloSum)
	}
}

// TestFeedOnJoiningAParty feeds the solo hours of a stay once when the bot
// joins a party in the middle of it, and nothing after.
func TestFeedOnJoiningAParty(t *testing.T) {
	r := newRig(t)
	table := botclient.NewSpotTable(botclient.DefaultDeathHours)
	r.o.cfg.SpotTable = table
	r.w.Self.Level = 20
	role := r.o.p.Role
	r.o.feed(at(2*time.Minute), false)
	if st := &r.o.stay; st.fedMin != 0 || st.grouped {
		t.Fatalf("fed %v grouped %v before the party, want none", st.fedMin, st.grouped)
	}
	party(r)
	r.o.feed(at(3*time.Minute), false)
	st := &r.o.stay
	if !st.grouped || st.fedMin != 3 {
		t.Fatalf("grouped %v fed %v minutes, want grouped and the 3 solo minutes fed", st.grouped, st.fedMin)
	}
	r.o.feed(at(30*time.Minute), true)
	if h, _ := table.Cell(3, 20, role, at(30*time.Minute)); h < 0.04 || h > 0.06 {
		t.Errorf("the table holds %v hours, want the 3 minutes of the solo stretch alone (0.05)", h)
	}
}
