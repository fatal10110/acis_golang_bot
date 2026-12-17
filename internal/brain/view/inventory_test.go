package view

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

func TestBagCounts(t *testing.T) {
	w := newWorld(t)
	carry(w, 10, 57, 500, false)
	carry(w, 11, 1060, 3, false)
	carry(w, 12, 1060, 2, false)
	carry(w, 13, 1060, 4, true) // a worn stack counts for Carried only
	for _, tt := range []struct {
		name      string
		got, want int64
	}{
		{"adena", Adena(w), 500},
		{"carried, every stack", int64(Carried(w, 1060)), 9},
		{"carried, none", int64(Carried(w, 999)), 0},
		{"loose, unequipped only", CarriedLoose(w, 1060), 5},
		{"loose, none", CarriedLoose(w, 999), 0},
	} {
		if tt.got != tt.want {
			t.Errorf("%s = %d, want %d", tt.name, tt.got, tt.want)
		}
	}
	empty := newWorld(t)
	if got := Adena(empty); got != 0 {
		t.Errorf("Adena of an empty bag = %d, want 0", got)
	}
}

func TestBagFull(t *testing.T) {
	tests := []struct {
		name  string
		limit int32
		items int
		want  bool
	}{
		{"limit unknown", 0, 100, false},
		{"room left", 80, 74, false},
		{"within bagNear", 80, 75, true},
		{"at the limit", 80, 80, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.Self.InvLimit = tt.limit
			for i := range tt.items {
				carry(w, int32(100+i), int32(2000+i), 1, false)
			}
			if got := BagFull(w); got != tt.want {
				t.Errorf("BagFull = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMissingItem(t *testing.T) {
	w := newWorld(t)
	carry(w, 10, 1060, 2, false)
	reqs := []botclient.SkillRequirement{{ItemID: 0, Count: 5}, {ItemID: 1060, Count: 2}, {ItemID: 3000, Count: 0}, {ItemID: 3001, Count: 4}}
	got, ok := MissingItem(w, reqs)
	if !ok || got.ItemID != 3000 {
		t.Errorf("MissingItem = %+v %v, want the first missing, 3000 (a count of 0 asks for one)", got, ok)
	}
	if _, ok := MissingItem(w, reqs[:2]); ok {
		t.Error("MissingItem reported a requirement the bot meets")
	}
}

func TestHold(t *testing.T) {
	w := newWorld(t)
	it := botclient.Item{ObjectID: 7, TemplateID: 1060}
	p := botclient.DefaultPersona()
	p.Holds = nil
	if got := Hold(w, &p, it); got != (botclient.Hold{}) {
		t.Errorf("Hold without a hook = %+v, want zero", got)
	}
	p.Holds = func(_ *botclient.World, it botclient.Item) botclient.Hold {
		return botclient.Hold{Keep: it.TemplateID == 1060}
	}
	if got := Hold(w, &p, it); !got.Keep {
		t.Errorf("Hold = %+v, want the hook's answer", got)
	}
}

func TestBookRoomAndLearnable(t *testing.T) {
	recipes := map[int32]datapack.Recipe{
		1: {ID: 1, Level: 3, Dwarven: true},
		2: {ID: 2, Level: 5, Dwarven: true},
		3: {ID: 3, Level: 2},
	}
	tests := []struct {
		name         string
		dwarfLevel   int32
		commonLevel  int32
		limits       botclient.StorageLimits
		known        []int32 // dwarven page
		recipe       int32
		ahead        int32
		wantLearn    bool
		wantDwarvenR int32
	}{
		{name: "level reached", dwarfLevel: 3, recipe: 1, wantLearn: true, wantDwarvenR: 50},
		{name: "level not reached", dwarfLevel: 3, recipe: 2},
		{name: "ahead lets it pass", dwarfLevel: 3, recipe: 2, ahead: 2, wantLearn: true},
		{name: "no craft skill", recipe: 1},
		{name: "common page uses its own skill", commonLevel: 2, recipe: 3, wantLearn: true},
		{name: "already in the book", dwarfLevel: 5, known: []int32{1}, recipe: 1},
		{name: "page full by the server's limit", dwarfLevel: 5, limits: botclient.StorageLimits{DwarfRecipe: 1}, known: []int32{9}, recipe: 1, wantDwarvenR: 1},
		{name: "room by the server's limit", dwarfLevel: 5, limits: botclient.StorageLimits{DwarfRecipe: 2}, known: []int32{9}, recipe: 1, wantLearn: true, wantDwarvenR: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.Skills = map[int32]botclient.KnownSkill{skillCreateItem: {Level: tt.dwarfLevel}, skillCommonCraft: {Level: tt.commonLevel}}
			w.Self.StorageLimits = tt.limits
			w.Recipes.Dwarven = tt.known
			if dw, cm := BookRoom(w); tt.wantDwarvenR != 0 && dw != tt.wantDwarvenR || cm != 50 {
				t.Errorf("BookRoom = %d, %d, want %d, 50", dw, cm, tt.wantDwarvenR)
			}
			if got := LearnableBy(w, recipes, tt.recipe, tt.ahead); got != tt.wantLearn {
				t.Errorf("LearnableBy = %v, want %v", got, tt.wantLearn)
			}
			if tt.ahead == 0 {
				if got := Learnable(w, recipes, tt.recipe); got != tt.wantLearn {
					t.Errorf("Learnable = %v, want %v", got, tt.wantLearn)
				}
			}
			if got, want := CraftLevel(w, true), tt.dwarfLevel; got != want {
				t.Errorf("CraftLevel(dwarven) = %d, want %d", got, want)
			}
			if got, want := CraftLevel(w, false), tt.commonLevel; got != want {
				t.Errorf("CraftLevel(common) = %d, want %d", got, want)
			}
		})
	}
}

func TestManufactureWork(t *testing.T) {
	w := newWorld(t)
	if ManufactureWork(w) {
		t.Error("ManufactureWork with an empty book")
	}
	w.Recipes.Common = []int32{3}
	if !ManufactureWork(w) {
		t.Error("no ManufactureWork with a recipe in the book")
	}
}

func TestLiveServitor(t *testing.T) {
	w := newWorld(t)
	if LiveServitor(w) != nil {
		t.Error("LiveServitor without one")
	}
	w.Servitor = &botclient.Servitor{ObjectID: 5, Dead: true}
	if LiveServitor(w) != nil {
		t.Error("LiveServitor of a dead one")
	}
	w.Servitor.Dead = false
	if got := LiveServitor(w); got == nil || got.ObjectID != 5 {
		t.Errorf("LiveServitor = %+v, want the servitor", got)
	}
}

// TestSlowed checks the weight bands: the half-speed band starts at 66.6 %.
func TestSlowed(t *testing.T) {
	tests := []struct {
		name          string
		load, maxLoad int32
		want          bool
	}{
		{"limit unknown", 5000, 0, false},
		{"light", 100, 1000, false},
		{"just under 66.6 %", 665, 1000, false},
		{"66.6 %", 666, 1000, true},
		{"80 %", 800, 1000, true},
		{"over the limit", 1500, 1000, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.Self.Load, w.Self.MaxLoad = tt.load, tt.maxLoad
			if got := Slowed(w); got != tt.want {
				t.Errorf("Slowed = %v, want %v", got, tt.want)
			}
		})
	}
}
