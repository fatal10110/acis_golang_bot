package botparty

import (
	"slices"
	"testing"
	"time"
)

// The part of a recipe a workshop knows (#1575): Mithril Boots' (recipe 96, scroll 2203), whose part
// is Mithril Boots Design (1958), dropped by the low monster and spoiled from the spoil one.
const (
	partBoots   int32 = 1958
	scrollBoots int32 = 2203
)

// bootsPart is the part's hunt: two workshops know the recipe, the part has a drop source and a spoil one.
func bootsPart() DriveRecipe {
	return DriveRecipe{Scroll: partBoots, Recipe: 96, Knowers: 2, Units: 1, Part: true, Sources: []DriveSource{
		driveSource(npcLow, 40, 0.3, false),
		driveSource(npcSpoil, 40, 0.5, true),
	}}
}

// partCands are driveCands that sell the part and the shirt's scroll.
func partCands() []Candidate {
	cs := driveCands()
	for i := range cs {
		cs[i].Sells = append(cs[i].Sells, partBoots)
	}
	return cs
}

// TestSpecPlanDrivePartForms: a part of a recipe two workshops know is hunted, which a scroll is not:
// one party, at the monster with the most parts an hour, with the part as its item and one unit however
// many parts a piece takes; a spoil source is the better one only with a spoiler in the group.
func TestSpecPlanDrivePartForms(t *testing.T) {
	for _, tt := range []struct {
		name    string
		spoiler bool
		npc     int32
	}{
		{"the drop, with no spoiler", false, npcLow},
		{"the spoil source, with a spoiler", true, npcSpoil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cs := partCands()
			if tt.spoiler {
				find(cs, "fighter40").Spoils = true
			}
			st, _ := PlanDrive(State{}, cs, nil, []DriveRecipe{bootsPart()}, drivePolicy(6), t0)
			got := driven(st)
			if len(got) != 1 {
				t.Fatalf("drive parties = %v, want one", got)
			}
			pt := st.Parties[0]
			if pt.Hunt.NPC != tt.npc || !slices.Equal(pt.Hunt.Items, []int32{partBoots}) || pt.Units != 1 || pt.Hunt.Receiver == "" || !pt.Keepers {
				t.Fatalf("party hunts %+v units %d, want the part at npc %d with a receiver, keepers", pt.Hunt, pt.Units, tt.npc)
			}
			// A second pass, the party live, forms no second party for the one part, whatever the bots left.
			st, _ = PlanDrive(st, cs, nil, []DriveRecipe{bootsPart()}, drivePolicy(6), t0.Add(time.Second))
			if got := driven(st); len(got) != 1 {
				t.Fatalf("drive parties = %v, want the part's one", got)
			}
		})
	}
}

// TestSpecPlanDrivePartChoice: the rule of the drive's choice between a recipe and a part
// (docs/recipe-drive.md): the entries come in the order the organizer hands them, the parts of
// known recipes first, so a part is hunted before a recipe is, and once the part is covered the
// recipe is.
func TestSpecPlanDrivePartChoice(t *testing.T) {
	tests := []struct {
		name    string
		recipes []DriveRecipe
		want    int32
	}{
		{"the part first", []DriveRecipe{bootsPart(), shirt()}, partBoots},
		{"the recipe first", []DriveRecipe{shirt(), bootsPart()}, scrollShirt},
		{"the part covered", []DriveRecipe{func() DriveRecipe { r := bootsPart(); r.Covered = 1; return r }(), shirt()}, scrollShirt},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st, _ := PlanDrive(State{}, partCands(), nil, tt.recipes, drivePolicy(6), t0)
			if len(st.Parties) != 1 || st.Parties[0].Hunt.Items[0] != tt.want {
				t.Fatalf("parties = %+v, want one hunting %d", st.Parties, tt.want)
			}
		})
	}
}

// TestSpecPlanDrivePartEnds: a part's party ends when the recipe's workshops no longer ask for it (the
// organizer hands no entry), when a find of it is on its way (covered), on a member's find, on the hold
// (the source and the members then cool down) and with the drive off; a recipe two workshops know
// does not end it, as it ends a scroll's.
func TestSpecPlanDrivePartEnds(t *testing.T) {
	tests := []struct {
		name   string
		after  time.Duration
		edit   func(*DriveRecipe)
		cands  func([]Candidate)
		policy func(*Policy)
		gone   bool
		why    string
	}{
		{name: "two workshops know the recipe: kept", after: time.Minute},
		{name: "no workshop asks for the part", after: time.Minute, gone: true, why: WhyDriveDone},
		{name: "a find is on its way", after: time.Minute, edit: func(r *DriveRecipe) { r.Covered = 1 }, why: WhyDriveCovered},
		{name: "a member found the part", after: time.Minute, cands: mod("fighter39", func(c *Candidate) { c.Found = []int32{partBoots} }), why: WhyDemandFound},
		{name: "past the hold", after: time.Hour, why: WhyDemandHold},
		{name: "the drive off", after: time.Minute, policy: func(p *Policy) { p.Drive.Bots = 0 }, why: WhyDriveOff},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, cs := bootsPart(), partCands()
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
			recipes := []DriveRecipe{r}
			if tt.gone {
				recipes = nil
			}
			now := t0.Add(tt.after)
			st, _ = PlanDrive(st, cs, nil, recipes, p, now)
			pt := st.Parties[0]
			switch {
			case tt.why == "" && pt.State == Broken:
				t.Fatalf("party broke: %s", pt.Why)
			case tt.why != "" && (pt.State != Broken || pt.Why != tt.why):
				t.Fatalf("party %v %q, want broken %q", pt.State, pt.Why, tt.why)
			}
			if tt.why == WhyDemandHold && !st.DriveCool[DriveKey{partBoots, npcLow}].After(now) {
				t.Fatalf("source cooling = %v, want the part's source cooling after the hold", st.DriveCool)
			}
		})
	}
}

// TestSpecPlanDrivePartBesideDemand: a part a demand party hunts already is held: the drive forms no
// second party for it, and the recipe behind it is hunted.
func TestSpecPlanDrivePartBesideDemand(t *testing.T) {
	cs := append(driveCands(), demandCands()...)
	for i := range cs {
		if cs[i].Account == "healer" && cs[i].Level == 30 {
			cs[i].Account, cs[i].Character = "healer30", "Healer30"
		}
		cs[i].Sells = append(cs[i].Sells, partBoots)
	}
	hunt := order1804(1, "")
	hunt.Items = []int32{partBoots}
	p := drivePolicy(3)
	p.Demand.Parties = 1
	st, _ := PlanDrive(State{}, cs, []HuntOrder{hunt}, []DriveRecipe{bootsPart(), shirt()}, p, t0)
	var parts, scrolls, demand int
	for _, pt := range st.Parties {
		switch {
		case pt.Drive && pt.Hunt.Items[0] == partBoots:
			parts++
		case pt.Drive:
			scrolls++
		case pt.Hunt != nil && pt.Hunt.Items[0] == partBoots:
			demand++
		}
	}
	if parts != 0 || demand != 1 || scrolls != 1 {
		t.Fatalf("drive part parties %d, demand %d, scroll %d, want 0, 1, 1 (%+v)", parts, demand, scrolls, st.Parties)
	}
}
