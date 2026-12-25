package botparty

import (
	"reflect"
	"slices"
	"testing"
	"time"
)

// The example recipe: Chain Mail Shirt's scroll (2204), two drop sources, a level 40 and a level 45
// monster, at one spot each, and a spoil-only source.
const (
	scrollShirt int32 = 2204
	npcLow      int32 = 20100
	npcHigh     int32 = 20200
	npcSpoil    int32 = 20300
)

func driveSource(npc, level int32, finds float64, spoil bool) DriveSource {
	return DriveSource{
		NPC: npc, Level: level, Spoil: spoil, Finds: finds,
		Spots: []OrderSpot{{Spot: spotOf(npc), Share: 1}},
	}
}

func spotOf(npc int32) string {
	switch npc {
	case npcLow:
		return "low_spot"
	case npcHigh:
		return "high_spot"
	}
	return "spoil_spot"
}

// shirt is the recipe with its three sources and no knower.
func shirt() DriveRecipe {
	return DriveRecipe{Scroll: scrollShirt, Recipe: 100, Sources: []DriveSource{
		driveSource(npcLow, 40, 0.02, false),
		driveSource(npcHigh, 45, 0.05, false),
		driveSource(npcSpoil, 40, 0.10, true),
	}}
}

// driver is c as a drive candidate: it attacks, plays the new brain and kills each of the sources'
// monsters in 30 s on the spot of each, and sells the scroll.
func driver(c Candidate) Candidate {
	c.Attacks, c.DriveBrain, c.EarnHour = true, true, 100
	c.Sells = []int32{scrollShirt}
	for _, npc := range []int32{npcLow, npcHigh, npcSpoil} {
		c.OrderKills = append(c.OrderKills, OrderKill{NPC: npc, Seconds: 30, Spots: []string{spotOf(npc)}})
	}
	return c
}

func earning(c Candidate, hour float64) Candidate { c.EarnHour = hour; return c }

func supporter(c Candidate) Candidate {
	c.DriveBrain = true
	return c
}

func drivePolicy(bots int) Policy {
	p := DefaultPolicy()
	p.FormPerPass = 0
	p.Drive.Bots = bots
	// A demand party is not in these specs.
	p.Demand.Parties = 0
	return p
}

// driveCands are the fighters 39, 40 and 41, a healer 40.
func driveCands() []Candidate {
	return []Candidate{
		driver(farmer("Fighter41", 41, 10)),
		driver(farmer("Fighter40", 40, 20)),
		driver(farmer("Fighter39", 39, 30)),
		supporter(healer("Healer", 40, 40)),
	}
}

// driven are the live drive parties as leader name to member names.
func driven(st State) map[string][]string {
	out := make(map[string][]string)
	for _, pt := range st.Parties {
		if pt.State != Broken && pt.Drive {
			out[pt.Leader.Character] = pt.memberNames()
		}
	}
	return out
}

// TestSpecPlanDriveForms: a drive party forms for a recipe no workshop knows: a leader that hits, a
// healer and a hitter, Hunt on the best source's spot with the scroll and a receiver; it is a drive
// party (no demand party's place) and holds on a pass that reads no hunt order.
func TestSpecPlanDriveForms(t *testing.T) {
	r := shirt()
	cs := driveCands()
	st, os := PlanDrive(State{}, cs, nil, []DriveRecipe{r}, drivePolicy(3), t0)
	got := driven(st)
	if len(got) != 1 {
		t.Fatalf("drive parties = %v, want one", got)
	}
	pt := st.Parties[0]
	// The high source finds 0.05 a kill against the low's 0.02, at the same kill time.
	want := &Hunt{NPC: npcHigh, Level: 45, Spot: "high_spot", Items: []int32{scrollShirt}, Receiver: pt.Hunt.Receiver}
	if !reflect.DeepEqual(pt.Hunt, want) || pt.Hunt.Receiver == "" || !pt.Keepers || !pt.Drive || pt.Units != 2 || pt.Worth <= 0 {
		t.Fatalf("party = %+v hunt %+v, want hunt %+v, keepers, drive, 2 units", pt, pt.Hunt, want)
	}
	// The members join first; the lead, with the hunt, follows the answers.
	answer(cs, os, AnswerOK)
	st, os = PlanDrive(st, cs, nil, []DriveRecipe{r}, drivePolicy(3), t0.Add(time.Second))
	if i := slices.IndexFunc(os, func(o Order) bool { return o.Kind == OrderLead }); i < 0 || os[i].Hunt == nil || os[i].Hunt.NPC != npcHigh {
		t.Fatalf("orders = %v, want the lead to carry the hunt", strs(os))
	}
	// A pass with no hunt order at all and the drive's recipe still missing keeps it.
	answer(cs, os, AnswerOK)
	st, _ = PlanDrive(st, cs, nil, []DriveRecipe{r}, drivePolicy(3), t0.Add(2*time.Second))
	if pt := st.Parties[0]; pt.State == Broken {
		t.Fatalf("drive party broke on a pass with no hunt order: %s", pt.Why)
	}
}

// TestSpecPlanDriveSource: the source is the one with the most scrolls an hour for the bots there
// are: the monster's finds a kill times the spot's share, the level rule at the group's top attacker,
// and a spoil source only with a spoiler.
func TestSpecPlanDriveSource(t *testing.T) {
	spoiler := func(cs []Candidate) {
		find(cs, "fighter40").Spoils = true
	}
	tests := []struct {
		name  string
		edit  func(*DriveRecipe)
		cands func([]Candidate)
		want  int32
	}{
		{name: "the likelier drop", want: npcHigh},
		{name: "the share of the spot", edit: func(r *DriveRecipe) { r.Sources[1].Spots[0].Share = 0.1 }, want: npcLow},
		{
			// Every hitter is level 39 to 41: the level 30 monster (gap 5 over it) cuts 90 %: 0.05 * 0.1 < 0.02 * 1.
			name: "the level rule", edit: func(r *DriveRecipe) { r.Sources[1].Level = 30; r.Sources[0].Level = 38 }, want: npcLow,
		},
		{name: "a spoil source without a spoiler is no source", edit: func(r *DriveRecipe) { r.Sources = r.Sources[2:] }},
		{name: "a spoil source with a spoiler", cands: spoiler, edit: func(r *DriveRecipe) { r.Sources = r.Sources[2:] }, want: npcSpoil},
		{name: "the spoil source finds more", cands: spoiler, want: npcSpoil},
		{name: "a source out of every bot's report", edit: func(r *DriveRecipe) { r.Sources = r.Sources[:1]; r.Sources[0].NPC = 999 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, cs := shirt(), driveCands()
			if tt.edit != nil {
				tt.edit(&r)
			}
			if tt.cands != nil {
				tt.cands(cs)
			}
			st, _ := PlanDrive(State{}, cs, nil, []DriveRecipe{r}, drivePolicy(3), t0)
			var npc int32
			if len(st.Parties) > 0 {
				npc = st.Parties[0].Hunt.NPC
			}
			if npc != tt.want {
				t.Fatalf("drive hunts %d, want %d (parties %v)", npc, tt.want, driven(st))
			}
		})
	}
}

// TestSpecPlanDriveGroup: the group is the bots within HitGap of the monster first, and where there
// are none the ones that lose the least: a hitter higher up cuts the drops of the whole party, so it
// is taken only where its kills outweigh the cut; the group is at most the bots the setting leaves.
func TestSpecPlanDriveGroup(t *testing.T) {
	wide := func(p *Policy) { p.Band, p.MaxSpread, p.Size = 20, 20, 4 }
	// A level 30 monster, one source.
	one := func() DriveRecipe {
		return DriveRecipe{Scroll: scrollShirt, Sources: []DriveSource{driveSource(npcLow, 30, 0.05, false)}}
	}
	at := func(c Candidate, level int32) Candidate { c.Level = level; return c }
	tests := []struct {
		name   string
		cands  []Candidate
		policy func(*Policy)
		bots   int
		want   map[string][]string
	}{
		{
			name: "within five levels first: the level 50 hitter's cut (0.1) outweighs its kills",
			cands: []Candidate{
				driver(farmer("Fighter34", 34, 10)), driver(farmer("Fighter35", 35, 20)),
				at(driver(farmer("Fighter50", 50, 30)), 50), supporter(healer("Healer", 34, 40)),
			},
			policy: wide, bots: 6,
			want: map[string][]string{"Fighter34": {"Healer", "Fighter35"}},
		},
		{
			name: "a hitter 6 levels over cuts 18 %: its kills (3 against 2) outweigh the cut",
			cands: []Candidate{
				driver(farmer("Fighter34", 34, 10)), driver(farmer("Fighter35", 35, 20)),
				supporter(healer("Healer", 34, 40)), driver(farmer("Fighter36", 36, 30)),
			},
			policy: wide, bots: 6,
			want: map[string][]string{"Fighter34": {"Healer", "Fighter35", "Fighter36"}},
		},
		{
			name: "none within five levels: the lowest cut leads, the hitter that cuts the drops to 10 % stays out",
			cands: []Candidate{
				driver(farmer("Fighter38", 38, 10)), driver(farmer("Fighter41", 41, 20)), supporter(healer("Healer", 38, 40)),
			},
			policy: wide, bots: 6,
			want: map[string][]string{"Fighter38": {"Healer"}},
		},
		{
			name: "every hitter 15 levels over finds alike: the ones that earn the least go",
			cands: []Candidate{
				earning(driver(farmer("Fighter60a", 60, 10)), 500), earning(driver(farmer("Fighter60b", 60, 20)), 100),
				earning(driver(farmer("Fighter61", 61, 30)), 300), supporter(healer("Healer", 60, 40)),
			},
			policy: wide, bots: 3,
			want: map[string][]string{"Fighter60b": {"Healer", "Fighter61"}},
		},
		{
			name: "the bots the setting leaves: one pair",
			cands: []Candidate{
				driver(farmer("Fighter34", 34, 10)), driver(farmer("Fighter35", 35, 20)), supporter(healer("Healer", 34, 40)),
			},
			bots: 2,
			want: map[string][]string{"Fighter34": {"Healer"}},
		},
		{
			name: "a pair is the least",
			cands: []Candidate{
				driver(farmer("Fighter34", 34, 10)), driver(farmer("Fighter35", 35, 20)), supporter(healer("Healer", 34, 40)),
			},
			bots: 1,
			want: map[string][]string{},
		},
		{
			name: "a bot of the present brain is not drawn",
			cands: []Candidate{
				driver(farmer("Fighter34", 34, 10)), func() Candidate { c := driver(farmer("Fighter35", 35, 20)); c.DriveBrain = false; return c }(),
				supporter(healer("Healer", 34, 40)),
			},
			bots: 6,
			want: map[string][]string{"Fighter34": {"Healer"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := drivePolicy(tt.bots)
			if tt.policy != nil {
				tt.policy(&p)
			}
			st, _ := PlanDrive(State{}, tt.cands, nil, []DriveRecipe{one()}, p, t0)
			got := driven(st)
			for _, ms := range got {
				slices.Sort(ms)
			}
			for _, ms := range tt.want {
				slices.Sort(ms)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("drive parties = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestSpecPlanDriveEnds: a drive party ends when two workshops know its recipe, when the scrolls
// held and found cover it, on the hold (the source and the members then cool down), with the drive
// off; the next recipe is hunted after.
func TestSpecPlanDriveEnds(t *testing.T) {
	tests := []struct {
		name   string
		after  time.Duration
		edit   func(*DriveRecipe)
		cands  func([]Candidate)
		policy func(*Policy)
		why    string
	}{
		{name: "two workshops know it", after: time.Minute, edit: func(r *DriveRecipe) { r.Knowers = 2 }, why: WhyDriveDone},
		{name: "one knows it and one is held", after: time.Minute, edit: func(r *DriveRecipe) { r.Knowers, r.Covered = 1, 1 }, why: WhyDriveCovered},
		{name: "one knows it: one more to find", after: time.Minute, edit: func(r *DriveRecipe) { r.Knowers = 1 }},
		{name: "two are held", after: time.Minute, edit: func(r *DriveRecipe) { r.Covered = 2 }, why: WhyDriveCovered},
		{name: "the recipe left the drive", after: time.Minute, edit: func(r *DriveRecipe) { r.Scroll = 1 }, why: WhyDriveDone},
		{name: "a member found a scroll", after: time.Minute, cands: mod("fighter39", func(c *Candidate) { c.Found = []int32{scrollShirt} }), why: WhyDemandFound},
		{name: "past the hold", after: time.Hour, why: WhyDemandHold},
		{name: "the drive off", after: time.Minute, policy: func(p *Policy) { p.Drive.Bots = 0 }, why: WhyDriveOff},
		{name: "kept", after: 30 * time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, cs := shirt(), driveCands()
			st, os := PlanDrive(State{}, cs, nil, []DriveRecipe{r}, drivePolicy(3), t0)
			answer(cs, os, AnswerOK)
			lead := find(cs, st.Parties[0].Leader.Account)
			lead.Leader, lead.Members, lead.Spot = lead.Character, st.Parties[0].memberNames(), st.Parties[0].Hunt.Spot
			if tt.cands != nil {
				tt.cands(cs)
			}
			if tt.edit != nil {
				tt.edit(&r)
			}
			p := drivePolicy(3)
			if tt.policy != nil {
				tt.policy(&p)
			}
			st, _ = PlanDrive(st, cs, nil, []DriveRecipe{r}, p, t0.Add(tt.after))
			pt := st.Parties[0]
			switch {
			case tt.why == "" && pt.State == Broken:
				t.Fatalf("party broke: %s", pt.Why)
			case tt.why != "" && (pt.State != Broken || pt.Why != tt.why):
				t.Fatalf("party %v %q, want broken %q", pt.State, pt.Why, tt.why)
			}
		})
	}
}

// TestSpecPlanDriveMovesOn: after the hold the source and the members cool for the demand cooldown
// (D59): the next source of the recipe is hunted at once by the other bots, and the first again, by
// its members, only after the cooldown.
func TestSpecPlanDriveMovesOn(t *testing.T) {
	r := shirt()
	cs := driveCands()
	st, os := PlanDrive(State{}, cs, nil, []DriveRecipe{r}, drivePolicy(6), t0)
	if st.Parties[0].Hunt.NPC != npcHigh {
		t.Fatalf("first source = %d, want the high one", st.Parties[0].Hunt.NPC)
	}
	answer(cs, os, AnswerOK)
	st, _ = PlanDrive(st, cs, nil, []DriveRecipe{r}, drivePolicy(6), t0.Add(time.Hour))
	if pt := st.Parties[0]; pt.Why != WhyDemandHold {
		t.Fatalf("party %v %q, want broken on the hold", pt.State, pt.Why)
	}
	for i := range cs {
		cs[i].Slot, cs[i].Sent, cs[i].Leader, cs[i].Members = "", Sent{}, "", nil
	}
	// Past the pair cooldown (Policy.Cooldown), inside the demand cooldown: its members hunt nothing.
	st, _ = PlanDrive(st, cs, nil, []DriveRecipe{r}, drivePolicy(6), t0.Add(time.Hour+10*time.Minute))
	if got := driven(st); len(got) != 0 {
		t.Fatalf("drive parties inside the cooldown = %v, want none", got)
	}
	// Other bots take the next source while the first cools.
	others := []Candidate{driver(farmer("Other40", 40, 50)), driver(farmer("Other41", 41, 60)), supporter(healer("Aid", 40, 70))}
	cs = append(cs, others...)
	st, _ = PlanDrive(st, cs, nil, []DriveRecipe{r}, drivePolicy(6), t0.Add(time.Hour+11*time.Minute))
	got := driven(st)
	if len(got) != 1 || st.Parties[0].Hunt == nil {
		t.Fatalf("drive parties = %v, want the others'", got)
	}
	for _, pt := range st.Parties {
		if pt.State != Broken && pt.Hunt.NPC == npcHigh {
			t.Fatalf("the cooling source is hunted again: %+v", pt.Hunt)
		}
	}
	// The cooldown over, the first members hunt the best source again.
	cs = cs[:4]
	st, _ = PlanDrive(State{DriveCool: nil}, cs, nil, []DriveRecipe{r}, drivePolicy(6), t0.Add(2*time.Hour+time.Minute))
	if got := driven(st); len(got) != 1 {
		t.Fatalf("drive parties past the cooldown = %v, want one", got)
	}
}

// TestSpecPlanDriveNoSpot: a leader that holds no claim on the source's spot (the fight model, the
// reach) breaks the party on no spot, and the source cools, so the next best is hunted.
func TestSpecPlanDriveNoSpot(t *testing.T) {
	r := shirt()
	cs := driveCands()
	st, os := PlanDrive(State{}, cs, nil, []DriveRecipe{r}, drivePolicy(3), t0)
	answer(cs, os, AnswerOK)
	st, os = PlanDrive(st, cs, nil, []DriveRecipe{r}, drivePolicy(3), t0.Add(time.Second))
	answer(cs, os, AnswerOK)
	lead := find(cs, st.Parties[0].Leader.Account)
	lead.Leader, lead.Members, lead.Spot = lead.Character, st.Parties[0].memberNames(), "band_spot"
	st, _ = PlanDrive(st, cs, nil, []DriveRecipe{r}, drivePolicy(3), t0.Add(2*time.Second))
	st, _ = PlanDrive(st, cs, nil, []DriveRecipe{r}, drivePolicy(3), t0.Add(16*time.Minute))
	if pt := st.Parties[0]; pt.Why != WhyNoSpot {
		t.Fatalf("party %v %q, want broken on no spot", pt.State, pt.Why)
	}
	if until := st.DriveCool[DriveKey{scrollShirt, npcHigh}]; !until.After(t0.Add(16 * time.Minute)) {
		t.Fatalf("cooldown of the source = %v, want one past the break", until)
	}
	if _, ok := st.OrderCool[npcHigh]; ok {
		t.Fatalf("a drive party cooled a demand order: %v", st.OrderCool)
	}
}

// TestSpecPlanDriveBesideDemand: a drive party holds no demand party's place and a demand party holds
// none of the drive's bots: with one demand party allowed, both form.
func TestSpecPlanDriveBesideDemand(t *testing.T) {
	cs := append(driveCands(), demandCands()...)
	for i := range cs {
		if cs[i].Account == "healer" && cs[i].Level == 30 {
			cs[i].Account, cs[i].Character = "healer30", "Healer30"
		}
	}
	p := drivePolicy(3)
	p.Demand.Parties = 1
	// The drive forms first (no hunt order yet); the demand party follows beside it.
	st, _ := PlanDrive(State{}, cs, nil, []DriveRecipe{shirt()}, p, t0)
	st, _ = PlanDrive(st, cs, []HuntOrder{order1804(1, "")}, []DriveRecipe{shirt()}, p, t0.Add(time.Second))
	var drive, demand int
	for _, pt := range st.Parties {
		switch {
		case pt.Drive:
			drive++
		case pt.Hunt != nil:
			demand++
		}
	}
	if drive != 1 || demand != 1 {
		t.Fatalf("drive parties %d, demand parties %d, want one each (%+v)", drive, demand, st.Parties)
	}
}

// TestSpecPlanDriveCovered: a recipe two workshops know, or whose scrolls are held or found, forms no party.
func TestSpecPlanDriveCovered(t *testing.T) {
	for _, tt := range []struct {
		name string
		edit func(*DriveRecipe)
		want int
	}{
		{"missing", func(*DriveRecipe) {}, 1},
		{"two workshops know it", func(r *DriveRecipe) { r.Knowers = 2 }, 0},
		{"two scrolls are held", func(r *DriveRecipe) { r.Covered = 2 }, 0},
		{"one knows it and one is held", func(r *DriveRecipe) { r.Knowers, r.Covered = 1, 1 }, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := shirt()
			tt.edit(&r)
			st, _ := PlanDrive(State{}, driveCands(), nil, []DriveRecipe{r}, drivePolicy(3), t0)
			if got := len(driven(st)); got != tt.want {
				t.Fatalf("drive parties = %d, want %d (%v)", got, tt.want, driven(st))
			}
		})
	}
}

// TestSpecPlanDriveOff: with no drive recipe, or the drive off, the plan is PlanDemand's.
func TestSpecPlanDriveOff(t *testing.T) {
	cs := driveCands()
	p := drivePolicy(0)
	st, os := PlanDrive(State{}, slices.Clone(cs), nil, []DriveRecipe{shirt()}, p, t0)
	wantSt, wantOs := PlanDemand(State{}, slices.Clone(cs), nil, p, t0)
	if !reflect.DeepEqual(st, wantSt) || !reflect.DeepEqual(os, wantOs) {
		t.Fatalf("plan = %+v, want PlanDemand's %+v", st, wantSt)
	}
	p = drivePolicy(6)
	st, _ = PlanDrive(State{}, slices.Clone(cs), nil, nil, p, t0)
	wantSt, _ = PlanDemand(State{}, slices.Clone(cs), nil, p, t0)
	if !reflect.DeepEqual(st, wantSt) {
		t.Fatalf("plan with no recipe = %+v, want PlanDemand's", st)
	}
}

// TestDropShareMirrorsServer: the level rule of item.LevelPenaltyMultiplier at fixed vectors:
// whole up to 5 levels over the monster, 18 % a level past, 10 % at least.
func TestDropShareMirrorsServer(t *testing.T) {
	for _, tt := range []struct {
		top, mob int32
		want     float64
	}{{40, 40, 1}, {45, 40, 1}, {46, 40, 0.82}, {50, 40, 0.1}, {70, 40, 0.1}, {30, 40, 1}} {
		if got := DropShare(tt.top, tt.mob); got < tt.want-1e-9 || got > tt.want+1e-9 {
			t.Errorf("DropShare(%d, %d) = %v, want %v", tt.top, tt.mob, got, tt.want)
		}
	}
}

// TestSpecPlanDriveSecondParty: a recipe short of two scrolls has two parties, each at a source of
// its own, while the setting leaves the bots; a recipe short of one has one, and a recipe with a
// single source has one however many scrolls it lacks. That is how the setting reaches past one
// party a recipe.
func TestSpecPlanDriveSecondParty(t *testing.T) {
	others := func() []Candidate {
		return []Candidate{driver(farmer("Other40", 40, 50)), driver(farmer("Other41", 41, 60)), supporter(healer("Aid", 40, 70))}
	}
	tests := []struct {
		name string
		edit func(*DriveRecipe)
		bots int
		want int
	}{
		{"short of two", func(*DriveRecipe) {}, 6, 2},
		{"short of one", func(r *DriveRecipe) { r.Covered = 1 }, 6, 1},
		{"one source", func(r *DriveRecipe) { r.Sources = r.Sources[:1] }, 6, 1},
		{"the setting leaves bots for one party", func(*DriveRecipe) {}, 3, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := shirt()
			tt.edit(&r)
			cs := append(driveCands(), others()...)
			st, os := PlanDrive(State{}, cs, nil, []DriveRecipe{r}, drivePolicy(tt.bots), t0)
			answer(cs, os, AnswerOK)
			st, _ = PlanDrive(st, cs, nil, []DriveRecipe{r}, drivePolicy(tt.bots), t0.Add(time.Second))
			var npcs []int32
			for _, pt := range st.Parties {
				if pt.State != Broken && pt.Drive {
					npcs = append(npcs, pt.Hunt.NPC)
				}
			}
			if len(npcs) != tt.want || (len(npcs) == 2 && npcs[0] == npcs[1]) {
				t.Fatalf("drive parties at %v, want %d, each at a source of its own", npcs, tt.want)
			}
		})
	}
}
