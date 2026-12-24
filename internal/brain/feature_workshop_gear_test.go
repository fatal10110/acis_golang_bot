package brain

import (
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/fatal10110/acis_golang/shared/data/xml"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/crafting"
	"github.com/fatal10110/acis_golang_bot/internal/brain/workshop"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	gearBoots, gearOre, gearSteel     int32 = 9301, 9302, 9303
	gearBootsRcp, gearSteelRcp        int32 = 9311, 9312
	gearVendor                        int32 = 30001
	gearSkillCreate, gearSkillCrystal int32 = 172, 248
)

// gearRig is a workshop brain over a merchant selling D-grade boots (38 Crystal D, 22990 adena)
// and two learned recipes: steel from a Crystal D, and the boots from ore. It carries adena and
// the pair of boots it had; with no Crystal D its chains lack one, so the shop errand's supply
// buys a pair.
func gearRig(t *testing.T) *rig {
	t.Helper()
	html, _, err := xml.LoadHTMLFS(fs.FS(fstest.MapFS{
		"merchant/30001.htm": {Data: []byte(`<a action="bypass -h npc_%objectId%_Buy 1">Buy</a>`)},
	}))
	if err != nil {
		t.Fatal(err)
	}
	dp := &datapack.Datapack{
		Items: map[int32]datapack.Item{
			gearBoots: {ID: gearBoots, Type: "Armor", BodyPart: "feet", Grade: 1, CrystalCount: 38, Price: 15000},
			gearSteel: {ID: gearSteel, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 9000},
		},
		Prices: map[int32]int32{gearBoots: 15000, gearSteel: 9000, gearOre: 10, botclient.CrystalD: 650},
		Recipes: map[int32]datapack.Recipe{
			gearSteelRcp: {
				ID: gearSteelRcp, Level: 1, SuccessRate: 100, Dwarven: true,
				Materials: []datapack.Ingredient{{ItemID: botclient.CrystalD, Count: 1}}, Product: datapack.Ingredient{ItemID: gearSteel, Count: 1},
			},
			gearBootsRcp: {
				ID: gearBootsRcp, Level: 1, SuccessRate: 100, Dwarven: true,
				Materials: []datapack.Ingredient{{ItemID: gearOre, Count: 2}}, Product: datapack.Ingredient{ItemID: gearBoots, Count: 1},
			},
		},
		HTML:      html,
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Spawns: []datapack.Spawn{{NPCID: gearVendor, Positions: []datapack.Position{{X: 1000}}}}}}},
		NPCs:      map[int32]datapack.NPC{gearVendor: {Type: "Merchant"}},
		BuyLists:  []datapack.BuyList{{ID: 1, NPCID: gearVendor, Products: []datapack.Product{{ItemID: gearBoots, Price: 22990}}}},
	}
	var cfg botclient.BrainConfig
	cfg.Persona = botclient.WorkshopPersona()
	cfg.Persona.Workshop.TownMax = cfg.Persona.Workshop.TownMin + 1
	for _, f := range workshopFeatures() {
		cfg.Persona.Features |= 1 << f
	}
	cfg.Travel = botclient.NewTravelMap(dp, botclient.SupplyConfig{})
	var table []featureEntry
	for _, e := range features() {
		if slices.Contains(workshopPlaces, e.place) {
			table = append(table, e)
		}
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	w.Skills[gearSkillCreate] = botclient.KnownSkill{ID: gearSkillCreate, Level: 1}
	w.Skills[gearSkillCrystal] = botclient.KnownSkill{ID: gearSkillCrystal, Level: 1}
	w.Recipes = botclient.RecipeBook{Dwarven: []int32{gearSteelRcp, gearBootsRcp}, DwarvenKnown: true, CommonKnown: true, MaxMP: 100}
	w.Apply(botclient.ItemList{Items: []botclient.Item{
		{ObjectID: 1, TemplateID: 57, Count: 1_000_000},
		{ObjectID: 949, TemplateID: gearBoots, Count: 1, BodySlot: 4},
	}}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	return r
}

// TestWorkshopNoteShopGear holds the handler noteShopGear end to end with the workshop's stamp of
// its products: a pair of boots the shop errand bought of the crystal supply is marked bought on
// the merchant's ItemList, so the craft step crystallizes it though the boots are a learned
// product and the gear errand never wears it; the pair carried before is none of them, and a
// stamp between the buy and the answer ends the note.
func TestWorkshopNoteShopGear(t *testing.T) {
	const bought = int32(950)
	boots := func(obj int32) botclient.Item {
		return botclient.Item{ObjectID: obj, TemplateID: gearBoots, Count: 1, BodySlot: 4}
	}
	tests := []struct {
		name   string
		stamp  bool // the workshop's StampProducts between the buy and the answer
		update bool // the answer is an InventoryUpdate, not the ItemList
		want   bool
	}{
		{name: "the ItemList answering the buy", want: true},
		{name: "an InventoryUpdate", update: true, want: true},
		{name: "a stamp ended the note", stamp: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := gearRig(t)
			w, cr := peek[*workshop.Workshop](r.b, "workshop"), peek[*crafting.Crafting](r.b, "crafting")
			own := boots(949)
			if w.Bought(own.ObjectID) || w.Reads().Unwanted(own) || r.b.cfg.Persona.Holds(r.b.world, own).NoWear {
				t.Fatal("the pair carried before the buy is bought, unwanted or never worn, want a learned product kept")
			}
			rows := cr.CrystalGearWants()
			if !slices.Equal(rows, []botwire.BuyRow{{Item: gearBoots, Count: 1}}) {
				t.Fatalf("CrystalGearWants = %+v, want one pair of boots", rows)
			}
			cr.NoteBuy(rows)
			if tt.stamp {
				w.StampProducts(t0)
			}
			got := boots(bought)
			var ev any = botclient.ItemList{Items: []botclient.Item{own, got, {ObjectID: 1, TemplateID: 57, Count: 1_000_000}}}
			if tt.update {
				ev = botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: got}}}
			}
			r.b.world.Apply(ev.(botclient.Event), t0)
			r.b.lists.handlers["noteShopGear"].fn(ev, t0)
			if got := w.Bought(bought); got != tt.want {
				t.Fatalf("the new pair bought = %v, want %v", got, tt.want)
			}
			if tt.want {
				if !w.Reads().Unwanted(got) || !r.b.cfg.Persona.Holds(r.b.world, got).NoWear {
					t.Errorf("the bought pair: unwanted %v hold %+v, want crystallized and never worn", w.Reads().Unwanted(got), r.b.cfg.Persona.Holds(r.b.world, got))
				}
			}
			if w.Bought(own.ObjectID) || w.Reads().Unwanted(own) {
				t.Error("the pair carried before the buy is marked bought")
			}
		})
	}
}
